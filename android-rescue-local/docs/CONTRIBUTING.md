# Contributing

Read the [repository instructions](../../AGENTS.md) and [Local instructions](../AGENTS.md). Use one issue-specific branch from the live `dev` ref and one reviewed PR back into `dev`. The owner separately approves stable promotion. [Branch policy](RELEASING.md#branch-ownership)

- Preserve the authorized ADB model, verified generations, immutable reviewed scope, collision safety and truthful copy outcomes.
- Keep changes small and reuse the existing acquisition engine, scheduler, state and browser components.
- Use disposable synthetic data. Keep personal cases, logs, phone identifiers and secrets out of Git and CI.
- Run the relevant focused checks, then the required CI. Record the tested SHA, runner, architecture and evidence boundary. [Validation guide](TESTING.md)
- Update the authoritative contract for any behavior change. Keep current and historical results identifiable by version or SHA.
