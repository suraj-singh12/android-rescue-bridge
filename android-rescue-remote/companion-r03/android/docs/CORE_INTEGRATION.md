# Core integration notes (for the Go core engineer)

Contract: `r03/spec/mobile_api.go`. The app talks to the AAR only through
`companion/src/main/java/com/androidrescue/remote/companion/core/GomobileCoreBridge.java`.
Everything else uses the `CoreBridge` / `CoreSession` / `CoreFileSource` /
`CoreListener` interfaces in the same package, so tests can use a fake.

## Building the real core into the app

```sh
cd /projects/sandbox/r03/android
scripts/build-core-aar.sh /path/to/core-module companion/libs/arrcore.aar
scripts/build-apk.sh            # or: scripts/build-apk.sh /path/to/core-module
```

The module must contain package `./mobile`. If its `go.mod` does not require
`golang.org/x/mobile`, the script runs `go get golang.org/x/mobile/bind@<pinned>`,
which edits that `go.mod`/`go.sum`. Add the requirement yourself to avoid that.

Exact command run by the script, from the module directory:

```sh
gomobile bind -target=android/arm64,android/amd64 -androidapi 31 \
  -javapkg com.androidrescue.core \
  -ldflags="-s -w -checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" \
  -trimpath -o <out.aar> ./mobile
```

`-extldflags=-Wl,-z,max-page-size=16384` was added to the baseline command.
NDK r27c links with 4 KB ELF segment alignment by default. Lint then reports
`Aligned16KB`, and the library would not load on Android 15+ devices that use
16 KB pages. The script now checks with `llvm-readelf` that every LOAD segment
is aligned to at least 0x4000 and fails if one is not.

Pinned toolchain: gomobile/gobind `golang.org/x/mobile v0.0.0-20260821151724-5c0595f4cdbb`.
This is the last commit whose go.mod still accepts Go 1.25. The next commit,
`b994778`, raised it to `go 1.26.0`, and `@latest` fails with Go 1.25.1.
R0.4 builds the same commit with Go 1.26.12, which the core now requires
(SR-12 in `../../docs/SECURITY_REVIEW_R04.md`); the AAR build is reproducible.
NDK is 27.2.12479018 (r27c).

## Generated Java API (javap of the AAR, `out/logs/gomobile-java-api.txt`)

```java
package com.androidrescue.core.mobile;

public abstract class Mobile {
  public static void touch();
  public static native Session newSession(String configJSON, FileSource fs, Listener l) throws Exception;
  public static native String version();
}
public final class Session implements go.Seq.Proxy {
  public Session(String, FileSource, Listener);   // generated "constructor" from NewSession, see below
  public native String invite();
  public native void start() throws Exception;
  public native void approve(long requestID);
  public native void deny(long requestID);
  public native void stop();
  public native void networkChanged();
  public native long expiresAtUnixMs();
  public native String state();
}
public interface FileSource {
  String listJSON(String scope, String path) throws Exception;
  String statJSON(String scope, String path) throws Exception;
  long openFd(String scope, String path) throws Exception;
}
public interface Listener {
  void onApprovalRequest(long requestID, String desktopName, String desktopKey, String sas);
  void onEvent(String json);
}
```

Also in the AAR: `go.Seq*`, `go.Universe`, `go.error`, and `Mobile$proxyFileSource` / `Mobile$proxyListener`.
The native libraries are `jni/arm64-v8a/libgojni.so` and `jni/x86_64/libgojni.so`. R8 keeps
`go.**`, `com.androidrescue.core.**` and the app's `GomobileCoreBridge*` adapters
(`companion/proguard-rules.pro`). The release APK was checked with `apkanalyzer`.

## Parts of the contract that are awkward from Java, and how the app handles them

1. **Go `int` becomes Java `long`.** `requestID` and the `OpenFd` return value are
   `long` in Java. The app passes `ParcelFileDescriptor.detachFd()` (an `int`) back as a
   `long`. If you want Java `int`, use `int32` in Go. Nothing has to change otherwise.
2. **`NewSession` also generates a constructor.** Because `NewSession` returns
   `(*Session, error)`, gomobile also generates `new Session(String, FileSource, Listener)`.
   That constructor reports errors as an unchecked exception. The app only calls
   `Mobile.newSession(...)`, which declares `throws Exception`.
3. **The contract has no "approval request closed" event.** Nothing says that request N
   timed out. The app closes the approval dialog and notification when any of these happens:
   - `{"type":"approval_closed","request_id":N}` arrives (the core timed the request out),
   - a `state` event with `connected` arrives (the request was approved),
   - `ended` arrives,
   - the owner answers.

   **R0.4 (SR-02):** `waiting` and `transferring` no longer close the dialog. The real core
   emits them when unrelated connections end, for example the losing side of the
   direct/relay race, and that used to remove a prompt the owner was still reading. The
   real core and the stub both emit `approval_closed` on timeout.
4. **Concurrent requests.** The app shows only the newest request. When a new one arrives,
   it calls `Deny(oldID)` on the older one first. `Approve` and `Deny` with stale or unknown
   ids must be ignored silently.
5. **Threads.** `Listener` callbacks may arrive on any Go thread. The app copies the data
   and posts it to the main thread. `Approve`, `Deny`, `Stop`, `NetworkChanged`, `Invite`,
   `ExpiresAtUnixMs` and `State` are called on the Android main thread, so they must not
   block (blocking for more than about 5 s causes an ANR). `NewSession` and `Start` are
   also called on the main thread from the service and must stay non-blocking, as the
   contract says.
6. **FileSource calls can block.** `FileSource` methods run on the calling Go thread and do
   SAF/Binder I/O. Cloud-backed providers can take seconds, or download the file before
   `OpenFd` returns. Call them from worker goroutines, with your own timeouts and
   concurrency limits.
7. **The fd from `OpenFd` may not be seekable.** For virtual or cloud documents, providers
   can return a pipe or socket instead of a regular file. Do not rely on `Seek`/`pread`/`fstat`
   sizes. `size` in List/Stat is `0` when the provider does not report it (`COLUMN_SIZE` is
   null). Go owns the fd and must close it, for example with `os.NewFile(uintptr(fd), name)`
   and then `Close()`.
8. **List/Stat semantics in `SafFileSource`.**
   - `ListJSON` returns the whole folder as one JSON string, sorted by name
     (`String.compareTo`). Very large folders produce large strings across JNI; consider a
     paged variant in a later contract.
   - Child names that cannot be expressed as a path segment are left out of listings and
     cannot be reached. These are names containing `/`, `\` or NUL, `.`, `..`, and empty names.
   - SAF allows two children with the same display name. Path lookup returns the first one
     in provider order.
   - `StatJSON(scope, "")` returns the scope root with `"name"` set to the scope name, which
     can differ from the folder's display name after de-duplication, for example `DCIM (2)`.
   - `mtime` is `COLUMN_LAST_MODIFIED` in milliseconds, or `0` if unknown. `size` is `0`
     for folders.
   - Errors are Java exceptions, which arrive in Go as `error` values with the exception
     message: `IllegalArgumentException("invalid path: dot segment")`, `"unknown scope"`,
     `"not a folder"`, `"is a folder"`, and `FileNotFoundException("not found")`. Do not
     forward these messages to the helper verbatim if that matters to you.
9. **Config keys.** The app sends `scopes`, `ttl_seconds` (900, 1800 or 3600), `relay_url`
   (`""` when there is no relay), `relay_token` (`""` unless a relay is set), `stun`
   (`["stun:stun.cloudflare.com:3478"]`) and `p2p:true`. Debug builds add `"demo":true` when
   the debug-only checkbox is ticked. The real core should ignore unknown keys, or the
   checkbox must stay unticked. `relay_url` is either `wss://` or, in debug builds only,
   `ws://127.0.0.1[:port]` or `ws://10.0.2.2[:port]`.
10. **Cleartext and TLS policy.** Android's `network_security_config` does not apply to
    sockets opened by Go. The core must enforce `wss://` and do certificate validation
    itself. The app only validates the URL before it builds the config.
11. **Expiry.** The countdown uses `ExpiresAtUnixMs()` read right after `Start()`, so it
    must be non-zero by then. If the core has not sent `ended` within 5 s after that time,
    the app calls `Stop()` itself and shows "time is up".
12. **`Stop()` after `ended`.** When the core reports `ended`, the app still calls `Stop()`
    once. That is safe because the contract says Stop is idempotent.
13. **Other reasons the app stops the session.** Each of these calls `Stop()`: the owner taps
    Stop (in the app or the notification), the owner swipes the app away from Recents
    (`onTaskRemoved`), the Android 15+ dataSync time limit is reached
    (`Service.onTimeout(int,int)`), or the service is destroyed. Nothing restarts the
    session (`START_NOT_STICKY`, no boot receiver).
14. **`NetworkChanged()`** is called at most once per 300 ms burst of default-network
    `onAvailable`/`onLost` callbacks or changes in the validated capability. The initial
    `onAvailable` that comes with registration is ignored.
15. **Display.** `desktopName`, `desktopKey` and `sas` are shown verbatim, with `sas` at
    56 sp in monospace. Please send `sas` already formatted as `"557 059"`.
