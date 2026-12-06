# Advanced operations, Rescue History and diagnostics

Advanced operations use ordinary authorized ADB capabilities only. They do not bypass locks, permissions, sandboxing, encryption or user consent.

## Operations

- **APK export** preserves installed APK/split APK files where Android permits reading them; it does not expose private app data.
- **Run-as app data** archives only apps that Android explicitly permits through `run-as` (normally debuggable apps). Inaccessible apps are reported, not bypassed.
- **Provider exports** query call/SMS/MMS/contact/calendar providers only within granted ADB permissions. Sensitive operations require the operator acknowledgement in the Rescue surface.
- **Metadata and bugreport** can contain sensitive device information and are written only inside the selected case.
- **Hash manifest** verifies the local acquired output with SHA-256. It is not proof that a live source file remained unchanged during acquisition.
- **scrcpy** is optional interactive control. Operator actions through scrcpy can change the device, so it is not part of a write-blocked acquisition claim.

Every worker records its operation in case metadata and finalizes counts, failures and pending rows even when interrupted where possible.

## Rescue History

Rescue History reads case metadata directly and shows the operation, device association, status, failure count, pending count, verification state and output location. Operators can open output or resume eligible incomplete work. Resume remains protected by device/build identity and verified file-level state.

## Diagnostics

Diagnostics combine operator-readable connection state, operation errors and technical detail. Common conditions are translated into guidance. The exported copy redacts device serials and network endpoints; no pairing secret is collected or exported.
