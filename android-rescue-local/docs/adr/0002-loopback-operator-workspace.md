# ADR 0002: Loopback operator workspace

## Status

Accepted for M3; supersedes the Tkinter presentation-shell portion of ADR 0001. ADR 0001's isolated-worker and standard-library constraints remain in force.

## Context

The initial plan selected Tkinter to avoid third-party dependencies. During implementation on the target macOS host, simple Tk `Label` and `Text` widgets did not render text even in a minimal reproduction, while native buttons did. A rescue tool cannot ship a shell whose instructions, evidence and terminal output may be invisible.

## Decision

Use a standard-library Python local web application for the operator shell. The Python backend owns device state and work; the browser provides rendering. The server:

- binds only to `127.0.0.1`;
- requires an unguessable per-launch token;
- serves an embedded offline UI without CDN dependencies;
- is not an internet service, remote-access relay or ADB exposure mechanism.

Acquisition remains in isolated worker subprocesses and terminals remain independent PTY processes. The current R3.1 workspace uses pinned offline xterm.js for Phone Shell and a restricted terminal-native Mac ADB interface for reviewed pulls. [Architecture](../../ARCHITECTURE.md)

## Consequences

The browser shell is more robust, accessible and inspectable on macOS while preserving the no-dependency architecture. The shell depends on a local browser, and the Python process must remain running while the workspace is in use. Any future packaged native shell must satisfy the same loopback/no-relay boundary.
