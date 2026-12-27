# Reproduce R0.3

For R0.6 follow the [build record](../preserved-evidence-r06/PROVENANCE.md) and [owner guide](PHYSICAL_ACCEPTANCE.md). Below are historical commands, counts and assumptions.

All paths are relative to `android-rescue-remote/companion-r03/`. Nothing needs an account, a deployment or internet access beyond package registries, the Android SDK site, Maven Central and the Gradle sites.

## 1. Relay (local only)

```bash
cd relay-worker
npm ci
npm test                       # deploy guard + 25 tests on local workerd
cd ..
```

## 2. Go core and desktop client

```bash
cd core
go vet ./... && go test ./... && go test -race ./...         # 29 tests (R0.4, Go 1.26.12); relay tests need step 1
go build -o bin/ ./cmd/...
./bin/arr-qualify --out evidence/run --trials 2 --suites all  # about 15 minutes on 8 cores
python3 scripts/summarize.py evidence/run > evidence/run/SUMMARY.md
bash scripts/demo.sh                                          # single-host demonstration
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/arr-desktop-macos-arm64 ./cmd/arr-desktop
cd ..
```

Suites: `nat`, `loss`, `resilience`, `relayfail`, `large`, `concurrency`. Add `--quick` for a smoke run.

## 3. Android app

```bash
cd android
. scripts/env.sh                                    # sets JAVA_HOME, ANDROID_HOME, GRADLE_USER_HOME, NDK, GOBIN
sdkmanager --install "platform-tools" "platforms;android-36" "build-tools;36.0.0" "ndk;27.2.12479018"
scripts/build-apk.sh ../core                        # gomobile AAR, tests, lint, policy, release + debug APKs
ls out/apk/                                          # SHA256SUMS included
```

`scripts/env.sh` points at the sandbox locations used in R0.3. On another machine, set `ANDROID_HOME`, `JAVA_HOME` (JDK 21) and `GRADLE_USER_HOME` before sourcing it, or edit it (see `android/README.md`).

## 4. Transport comparison

```bash
cd bench/transport
cat README.md     # udpem forwarder, Go candidates, iroh crate, run commands
```

Building the iroh benchmark needs cargo with crates.io access. The iroh no-direct shim (`shim/nodirect.c`) needs gcc.

## 5. Install on a phone (physical acceptance)

```bash
cd acceptance && ./accept-mac.sh   # R0.4: installs the debug APK over USB, runs every check
```

The procedure is in `docs/PHYSICAL_ACCEPTANCE.md`. R0.4 records: `docs/QUALIFICATION_R04.md`.
