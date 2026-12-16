# Concurrent operations and interactive terminals

## Operation engine

`rescue_app.operations.OperationManager` is the single scheduling boundary for background product work. It exists so a transfer, scan, targeted fetch, diagnostic export or other authorized operation does not monopolize the application.

### Lifecycle

```mermaid
stateDiagram-v2
    [*] --> queued
    queued --> preparing: scheduler admits operation
    preparing --> running: process/callable starts
    running --> verifying: verification phase where an operation uses one
    running --> paused: operator pause for supported process operations
    paused --> running: operator resume
    running --> retrying: bounded retry policy, where applicable
    retrying --> running
    running --> completed: success
    running --> partial: reviewed copy has exclusions or unresolved files
    running --> interrupted: application/transport interruption
    running --> cancelled: operator cancellation or shutdown
    running --> failed: unrecoverable operation failure
    queued --> cancelled: cancelled before admission
```

Every operation has a unique identifier, type, device serial, description, timestamps, progress dictionary, error text, attempt count and bounded output tail. `paused` is supported only for process operations where macOS `SIGSTOP`/`SIGCONT` semantics are meaningful; file-level resume after interruption remains the reliable acquisition recovery mechanism.

### Scheduling and backpressure

- Total concurrent operations are bounded (`max_workers`, default 3).
- Concurrent operations per device are bounded (`max_per_device`, default 2).
- Queuing is FIFO but the scheduler skips operations whose device is already at capacity.
- Child processes use independent process groups so cancellation terminates the intended operation tree rather than unrelated sessions.
- stdout/stderr capture is bounded. Large output is truncated after preserving a tail; memory does not grow without limit.
- Operation state is journaled locally. On restart, previously active operations are restored as **interrupted**, never as complete.

### Independence rules

- Operations are bound to a device serial and must validate identity through the central connection manager at meaningful boundaries.
- Closing or cancelling one operation must not close another operation.
- Operations must not overwrite each other's case results; acquisition code continues to use exact source-to-local mappings and collision handling.
- SQLite access uses short transactions. The case database preserves acquisition mappings, and the reviewed transfer journal owns scoped outcomes and receipts. See [transfer integrity, API and recovery](TRANSFER_INTEGRITY.md).
- The scheduler does not automatically replay interrupted work. Operators explicitly retry eligible failed/incomplete work.

## Persistent terminal subsystem

`rescue_app.terminal.TerminalManager` creates independent PTY-backed `adb shell` sessions. Each session owns its own subprocess, master file descriptor, reader thread, scrollback, input history and lifecycle.

Supported behaviour:

- interactive shell input/output through a real PTY;
- directory navigation and ordinary shell commands within the device permissions already granted to ADB;
- multiple independent sessions;
- tab completion/line editing where the remote shell supports it;
- Ctrl-C interruption of the current command in one terminal only;
- terminal resizing through `TIOCSWINSZ` and a targeted `SIGWINCH` to the ADB client;
- bounded scrollback, search, local export and command-history privacy clearing;
- clean termination of one terminal without affecting another terminal or a transfer;
- explicit failed, disconnected and closed states with retained scrollback.

Phone Shell renders raw PTY bytes through a persistent [xterm.js emulator](TERMINAL_DEPENDENCIES.md). A single browser poll carries incremental output from all attached Phone Shell views. It waits at most 800 ms when idle and returns on new output or a state change. Acknowledgements are the next requested byte offsets, sent after the emulator parses each chunk. The server limits output to 16 KiB per session per response, and allows up to four concurrent polls. This leaves browser HTTP connections available for input, scanning and copy status.

The PTY reader uses 128 KiB and 32 KiB output watermarks while acknowledgement is advancing. After one second without acknowledgement advancement, it lets the shell run and retains the last 512 KiB for replay. An offset gap makes the browser view read-only with an explicit notice. Reload can reconstruct a grid from the beginning of the retained stream when all bytes remain available. The emulator keeps 3,000 scrollback lines. A reload starts with fresh browser view geometry, and historical terminal queries are suppressed during replay. Plain-text output remains available for export. Remove ended tabs to free the eight Phone Shell slots.

## Terminal disconnection rule

Mac ADB supports [reviewed push, install and install-multiple](OUTBOUND.md#mac-adb) and the existing exact-file pull command. The following behavior applies to pull. The tab prints help, checks one path and displays the phone file, size and destination inline. The prompt reads **Proceed with copy? [y/N]**. A `y` or `yes` response is sent with the matching server review token. The server binds it to the tab, generation, reviewed file and destination. Enter, `n` and `no` discard the pending approval. Ctrl+C affects the tab’s active check, approval or copy. The token expires after 30 minutes and a consumed token cannot start another attempt. Terminal menus, Basic/Power switching and drawer resizing leave the prompt and saved output in the same tab. [Mac ADB protocol](TRANSFER_INTEGRITY.md#reviewed-transfer-api)

A new Phone Shell starts as `starting`. Its ADB command requests a dedicated PTY and executes a fixed bootstrap on the selected transport. That bootstrap emits a per-session marker and execs the interactive Android shell. The reader removes the marker and retains other startup output. Only a complete response line carrying that marker makes the tab `ready`. A spawn error, early exit or eight-second readiness timeout leaves a read-only `failed` tab.

Loss or retirement of the verified transport makes its live tabs `disconnected`, clears queued input and closes the ADB processes. Normal exit or an operator closing a tab produces `closed`. Ended tabs retain bounded scrollback. A verified return enables **New shell**. The old shell ID and its transcript remain tied to the old generation.

### Workspace API and input

- `GET /api/terminal/list?summary=1` returns tab metadata. The original list response and `GET /api/terminal/transcript?id=…&generation=…` include bounded plain-text output and recorded input history.
- `POST /api/terminal/output` accepts `{cursors: [{id, generation, offset, state}]}`. Each returned row contains the session state, next byte offset, current head, and base64 bytes, or an explicit gap. Retired output is read-only and requires the original session generation.
- `POST /api/terminal/new` takes the current connection `generation` and returns a new `id` and `connection_generation`. Admission rechecks the generation before and after a fresh connection probe. Remote shell readiness remains a separate PTY response.
- `input`, `interrupt` and `resize` require `id` and `generation`. The tab must be ready on that verified generation. A stale request returns HTTP 409. A successful input response acknowledges staging in the bounded PTY queue. It does not acknowledge command completion. The reader writes nonblocking under the same generation guard.
- The browser coalesces input into ordered requests of up to 16 KiB. The server stages up to 64 KiB per shell and wakes the reader for nonblocking delivery. On loss or uncertain delivery the browser discards pending input. Tab, Escape and editing keys go to the phone. F6 and Shift-Tab move focus to the session tabs. The browser retains the layout and emulator when switching between the drawer and Power.

## Concurrency acceptance model

The required concurrent combination is supported by independent execution contexts:

```text
OperationManager process/thread contexts  <-> device transport
TerminalManager PTY sessions              <-> independent adb shell processes
```

A file-transfer worker can continue while a terminal reader thread processes shell output. Closing the terminal only terminates its own `adb shell` process. Interrupting a terminal command writes Ctrl-C to that terminal's PTY only. Conversely, terminal termination does not signal operation process groups.

Synthetic tests currently establish this independence without claiming physical-device throughput. Real-device transport capacity and latency remain final acceptance measurements.
