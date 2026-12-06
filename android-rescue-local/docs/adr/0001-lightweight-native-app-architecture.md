# ADR 0001: Lightweight native operator application with isolated Python workers

## Status

Accepted for implementation in the Android Rescue Local product programme.

## Context

Android Rescue Local is currently a standard-library Python CLI. It contains useful acquisition, SQLite recovery, collision handling and reporting logic, but the interaction model is sequential and terminal-bound. The product must become a polished macOS operator workbench with concurrent operations and persistent interactive terminals while remaining offline-capable and easy to install.

## Alternatives considered

### Keep CLI only

Lowest implementation cost and preserves compatibility, but cannot satisfy persistent workspace navigation, concurrent operation visibility, approachable first-time use or integrated terminal management.

### Electron or heavyweight web application

Can produce a rich interface but adds a large runtime dependency, installation complexity, significant memory use and unnecessary offline-product infrastructure. It is disproportionate for this repository and resource-constrained Macs.

### Native SwiftUI application

Best long-term macOS integration, but introduces a separate build toolchain and would require rewriting or bridging mature Python acquisition logic. It is too large a migration for the current reliability-focused programme.

### Lightweight Tkinter desktop shell with Python services

Uses the Python runtime already required by the product, remains offline-capable, supports native macOS controls sufficiently when carefully designed, and allows incremental extraction around the proven acquisition engine.

## Decision

Implement the primary operator interface as a carefully designed Tkinter macOS application. Keep `android_rescue.py` as the compatibility CLI and reusable acquisition engine. Add modular connection, operation, terminal, scan/browser and transfer services. Run substantial acquisition passes in isolated worker subprocesses; use supervised threads only for lightweight UI-adjacent enumeration and control tasks.

## Rationale

- Preserves useful tested acquisition logic instead of rewriting it speculatively.
- Provides genuine process isolation and cancellation for blocking ADB operations.
- Avoids heavy third-party dependencies and cloud/services infrastructure.
- Fits macOS systems with limited memory and the existing Python/ADB prerequisite model.
- Permits progressive hardening and testable service boundaries.

## Trade-offs

- Tkinter requires disciplined layout and interaction design to feel polished; it is not automatically a premium interface.
- Python 3.9 compatibility constrains newer language/library features.
- PTY terminal behaviour differs subtly across shells and transport failures; implementation must be conservative and explicit.
- SQLite concurrency must use short transactions and migration-aware schema handling because independent workers may write state.

## Consequences

- The `.command` launcher will open the operator application by default while retaining a documented CLI path.
- Each acquisition operation receives explicit lifecycle state and ownership rather than writing directly to one interactive terminal.
- UI claims must be validated in the running application, not inferred from compilation.
- Documentation must describe both the operator application and compatibility CLI.
