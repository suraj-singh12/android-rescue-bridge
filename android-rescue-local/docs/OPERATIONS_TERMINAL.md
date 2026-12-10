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
- terminal resizing through `TIOCSWINSZ`;
- bounded scrollback, search, local export and command-history privacy clearing;
- clean termination of one terminal without affecting another terminal or a transfer;
- explicit failed, disconnected and closed states with retained scrollback.

The host interface must render output through `sanitize_output`, which strips terminal escape/control sequences before inserting text into a host widget. This protects the host display; it does not sandbox device shell commands and operators remain responsible for commands they deliberately run.

## Terminal disconnection rule

A new Phone Shell starts as `starting`. Its ADB command requests a dedicated PTY and executes a fixed bootstrap on the selected transport. That bootstrap emits a per-session marker and execs the interactive Android shell. The reader removes the marker and retains other startup output. Only a complete response line carrying that marker makes the tab `ready`. A spawn error, early exit or eight-second readiness timeout leaves a read-only `failed` tab.

Loss or retirement of the verified transport makes its live tabs `disconnected`, clears queued input and closes the ADB processes. Normal exit or an operator closing a tab produces `closed`. Ended tabs retain bounded scrollback. A verified return enables **New shell**. The old shell ID and its transcript remain tied to the old generation.

### Workspace API and input

- `GET /api/terminal/list` returns each tab’s `id`, `serial`, `connection_generation`, `state`, `error`, `scrollback`, `command_history` and existing display metadata.
- `POST /api/terminal/new` takes the current connection `generation` and returns a new `id` and `connection_generation`. Admission rechecks the generation before and after a fresh connection probe. Remote shell readiness remains a separate PTY response.
- `input`, `interrupt` and `resize` require `id` and `generation`. The tab must be ready on that verified generation. A stale request returns HTTP 409. A successful input response acknowledges staging in the bounded PTY queue. It does not acknowledge command completion. The reader writes nonblocking under the same generation guard.
- The browser serializes input requests for each tab, including paste, Enter, editing keys and Ctrl-C. On loss or uncertain delivery it discards pending input without retrying. The focused terminal accepts Tab for shell completion, Esc to focus the tab controls and Shift-Tab to leave direct input. macOS Command-C is left to the browser’s normal copy behavior.

## Concurrency acceptance model

The required concurrent combination is supported by independent execution contexts:

```text
OperationManager process/thread contexts  <-> device transport
TerminalManager PTY sessions              <-> independent adb shell processes
```

A file-transfer worker can continue while a terminal reader thread processes shell output. Closing the terminal only terminates its own `adb shell` process. Interrupting a terminal command writes Ctrl-C to that terminal's PTY only. Conversely, terminal termination does not signal operation process groups.

Synthetic tests currently establish this independence without claiming physical-device throughput. Real-device transport capacity and latency remain final acceptance measurements.
