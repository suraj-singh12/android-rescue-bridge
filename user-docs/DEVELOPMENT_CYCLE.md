# Android Rescue Bridge · development cycle

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

```mermaid
flowchart TD
  Issue[One issue] --> Branch[Branch from dev]
  Branch --> PR[Review PR to dev]
  PR --> Checks[Local suite and archives]
  PR --> Browser[Browser and Android shell]
  PR --> Remote[Remote syntax]
  Checks --> Dev[Merge to dev]
  Browser --> Dev
  Remote --> Dev
  Dev --> Main[Owner-approved PR to main and CI]
```

Use disposable examples. Simulator results describe the simulated environment. Only an authorized phone can establish actual permissions and transport behavior. [Test guide](../android-rescue-local/docs/TESTING.md)
