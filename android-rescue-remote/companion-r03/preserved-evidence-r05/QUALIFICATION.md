# R0.5 qualification on 26 December 2026

[Evidence index](README.md) · [Provenance](PROVENANCE.md) · [Gallery](gallery/README.md) · [G1 instructions](PHYSICAL_ACCEPTANCE.md)

These results come from the original Linux host runs. Preservation reused the reports. The tables retain case names, outcomes and elapsed times. No raw logs, absolute paths, payloads, environment dumps, invitations or keys are included.

## Android

Both debug and release JVM suites passed **49 of 49** with zero failures, errors or skips. Each number is a passing case’s elapsed time in seconds from Gradle JUnit XML. A zero means below the reporting precision. Release tests preceded the last removal of a redundant relay field label. The debug tests also ran after that edit. Release unit tests do not exercise the installed minified APK.

| Suite | Test | Debug (s) | Release (s) |
| --- | --- | ---: | ---: |
| ApprovalActivityTest | `allowOnlyAfterConfirmation` | 2.823 | 3.337 |
| ApprovalActivityTest | `denyIsAlwaysAvailable` | 0.288 | 0.454 |
| ApprovalActivityTest | `dismissedWhenCoreTimesOut` | 0.166 | 0.144 |
| ApprovalActivityTest | `dismissedWhenSessionEnds` | 0.162 | 0.32 |
| ApprovalActivityTest | `finishesImmediatelyWithoutPendingRequest` | 0.205 | 0.253 |
| ApprovalActivityTest | `staysOpenWhenAnotherConnectionReturnsToWaiting` | 0.514 | 0.368 |
| CompanionSessionServiceTest | `androidFgsTimeoutStopsSession` | 0.022 | 0.028 |
| CompanionSessionServiceTest | `approvalRequestPostsNotificationAndIsDismissedByCoreState` | 0.882 | 0.707 |
| CompanionSessionServiceTest | `coreFailureEndsWithError` | 0.037 | 0.033 |
| CompanionSessionServiceTest | `endedEventFromCoreStopsService` | 0.029 | 0.028 |
| CompanionSessionServiceTest | `eventsAfterEndAreIgnored` | 0.031 | 0.032 |
| CompanionSessionServiceTest | `networkChangesAreDebouncedAndCallbackUnregisteredOnStop` | 0.052 | 0.033 |
| CompanionSessionServiceTest | `startGoesForegroundWithOngoingNotificationAndStopAction` | 0.021 | 0.027 |
| CompanionSessionServiceTest | `stateAndProgressEventsUpdateModel` | 0.04 | 0.055 |
| CompanionSessionServiceTest | `stopActionStopsSessionAndService` | 0.041 | 0.056 |
| CompanionSessionServiceTest | `transferFilenameArrivesOnStateBeforeByteCounts` | 0.05 | 0.059 |
| EntryJsonTest | `contractShape` | 0.016 | 0.008 |
| EntryJsonTest | `escaping` | 0.002 | 0.0 |
| EntryJsonTest | `folderSizeIsZeroAndNegativesClamped` | 0.017 | 0.0 |
| EntryJsonTest | `largeValuesStayExact` | 0.001 | 0.001 |
| EntryJsonTest | `lists` | 0.0 | 0.0 |
| GalleryTest | `journey` | 39.896 | 17.176 |
| LanRelayUrlTest | `privateLanParser` | 0.001 | 0.002 |
| LanRelayUrlTest | `privateLanWsOnlyWhenAllowed` | 0.0 | 0.0 |
| MainActivityTest | `addFolderDeDuplicatesNamesAndDoesNotPersistGrant` | 0.938 | 0.649 |
| MainActivityTest | `api31UsesNotificationSwitchInsteadOfRuntimePermission` | 10.728 | 6.185 |
| MainActivityTest | `missingRelayGuidesOwnerAndRotationKeepsReview` | 14.603 | 1.477 |
| MainActivityTest | `startRequiresFoldersThenNotificationPermission` | 0.776 | 0.502 |
| PathValidatorTest | `names` | 0.0 | 0.001 |
| PathValidatorTest | `rejectsOverlongInput` | 0.001 | 0.001 |
| PathValidatorTest | `rejectsTraversalAndMalformed` | 0.001 | 0.001 |
| PathValidatorTest | `rootIsEmptyList` | 0.0 | 0.0 |
| PathValidatorTest | `scopes` | 0.0 | 0.001 |
| PathValidatorTest | `splitsValidPaths` | 0.007 | 0.005 |
| SafFileSourceTest | `folderVsFileOperations` | 0.065 | 0.039 |
| SafFileSourceTest | `listsRootSortedAndSkipsUnaddressableNames` | 0.186 | 0.09 |
| SafFileSourceTest | `listsSubfolder` | 0.032 | 0.03 |
| SafFileSourceTest | `noScopesNothingReachable` | 10.335 | 5.162 |
| SafFileSourceTest | `opensReadOnlyAndReadsContent` | 0.118 | 0.07 |
| SafFileSourceTest | `rejectsBadPathsUnknownScopesAndMissingFiles` | 0.087 | 0.043 |
| SafFileSourceTest | `stat` | 0.088 | 0.031 |
| ScopeNamesTest | `deDuplicates` | 0.004 | 0.002 |
| ScopeNamesTest | `sanitizesToValidScopeNames` | 0.002 | 0.001 |
| SessionConfigTest | `defaultJsonMatchesContract` | 0.0 | 0.0 |
| SessionConfigTest | `rejectsBadScopes` | 0.0 | 0.001 |
| SessionConfigTest | `relayAndDemo` | 0.0 | 0.0 |
| SessionConfigTest | `relayUrlPolicy` | 0.003 | 0.0 |
| SessionConfigTest | `tokenDroppedWithoutRelay` | 0.0 | 0.0 |
| SessionConfigTest | `ttlChoicesOnly` | 0.0 | 0.0 |

The debug lint report ended with “No issues found.” Both manifest policies passed with the same five permissions. The native gallery test asserts visibility, minimum 48 × 48 px at mdpi and horizontal containment of the specified action for each capture. It does not assert that every view fits without scrolling. Real gestures, keyboards, TalkBack, system pickers, foreground notifications and rotation still need device evaluation.

- `android.permission.ACCESS_NETWORK_STATE`
- `android.permission.FOREGROUND_SERVICE`
- `android.permission.FOREGROUND_SERVICE_DATA_SYNC`
- `android.permission.INTERNET`
- `android.permission.POST_NOTIFICATIONS`

## Go core

Go vet passed. The six tested packages below passed in the recorded Go suite. Other packages reported no test files. Race and transport qualification remained [R0.4 evidence](../docs/QUALIFICATION_R04.md). No new physical transfer was performed.

| Package | Result | Duration |
| --- | --- | ---: |
| `internal/desktop` | Pass | 0.027s |
| `internal/e2e` | Pass | 35.651s |
| `internal/harness` | Pass | 202.946s |
| `internal/phone` | Pass | 2.983s |
| `internal/transport` | Pass | 85.550s |
| `mobile` | Pass | 76.042s |

## Local relay

The deployment guard passed. The original concurrent run had **seven failures**. Five connection cases failed together, including a disabled relay response where the test expected an enabled fixture. Two governor cases exceeded timing bounds. A rate-limit burst check also failed on retry. Treat local worker isolation and timing variance as unresolved. The relay maintainer should investigate before relying on concurrent results. No test threshold or relay logic changed.

| Run | Scope | Passed |
| --- | --- | ---: |
| A | Full npm suite with four concurrent suites | 18/25 |
| B | Serial suites 03, 05, 06, 07 and 08 | 10/13 |
| C | Serial suites 05, 06 and 07 | 6/7 |
| D | Fault suite 06 alone | 2/2 |

Each cell shows the recorded outcome and milliseconds from the local test harness. A dash means the test was omitted from that run. All 25 cases have at least one pass across runs. There is no single 25/25 run in this evidence.

| Suite | Case | A | B | C | D |
| --- | --- | ---: | ---: | ---: | ---: |
| 01-guard | check-deploy-disabled fails on mutated copies | Pass 7806 | — | — | — |
| 01-guard | check-deploy-disabled passes on the repository config | Pass 667 | — | — | — |
| 01-guard | disabled: /healthz reports enabled:false | Pass 784 | — | — | — |
| 01-guard | disabled: every other route returns 503 relay_disabled | Pass 1680 | — | — | — |
| 02-token | missing RELAY_KEY: desktops refused unless TEST_MODE=1 and ALLOW_NO_TOKEN=1 | Pass 815 | — | — | — |
| 02-token | phone-only room never forwards (no token-holding desktop) | Pass 13812 | — | — | — |
| 02-token | token format: worked example and JS reference interop | Pass 24 | — | — | — |
| 02-token | token-holding desktop pairs with phone and forwards both ways | Pass 1623 | — | — | — |
| 02-token | token: phone role needs no token | Pass 354 | — | — | — |
| 02-token | token: valid / wrong key / wrong route / expired / too far / missing / malformed | Pass 3072 | — | — | — |
| 03-relay | error contract: 404 / 426 / 400 are JSON bad_request | **Fail** 589 | Pass 136 | — | — |
| 03-relay | message larger than MAX_MESSAGE_BYTES closes with 1009 | **Fail** 406 | Pass 197 | — | — |
| 03-relay | ordered binary forwarding: 32 MiB in 256 KiB messages, credit window 4 MiB, ack per 1 MiB, SHA-256 match | **Fail** 819 | Pass 3617 | — | — |
| 03-relay | reconnecting role replaces the old socket with 4009 (sig and data) | **Fail** 263 | Pass 26474 | — | — |
| 03-relay | signaling forwards text both ways; ping auto-responds pong; peer_left on close | **Fail** 401 | Pass 7037 | — | — |
| 04-limits | room byte budget: data sockets closed 4008, new data upgrade gets 429 room_budget | Pass 15846 | — | — | — |
| 04-limits | room lifetime: message after expiry closes 4004, new upgrade gets 410 room_expired | Pass 6192 | — | — | — |
| 05-quota | day rollover via /test/clock restores admission; counters reset | Pass 4503 | Pass 702 | Pass 1394 | — |
| 05-quota | request budget: active data sockets closed 4029, new upgrades 503 quota_exhausted with Retry-After until 00:00 UTC | **Fail** 22268 | **Fail** 10891 | Pass 11839 | — |
| 05-quota | upgrade budget: the (budget+1)th upgrade of the day is refused | Pass 1189 | Pass 13962 | Pass 4798 | — |
| 06-fault | governor exception: new upgrades 503 quota_unavailable, active data sockets closed 4029 | **Fail** 12183 | **Fail** 14842 | **Fail** 11816 | Pass 11653 |
| 06-fault | simulated platform exhaustion (/test/quota): 429 'error code: 1027', active sockets closed 4029, reset restores | Pass 6140 | Pass 14870 | Pass 5175 | Pass 3739 |
| 07-ratelimit | burst of 10 admitted, 11th gets 429 rate_limited with Retry-After; other IPs unaffected; recovers after refill | Pass 3753 | **Fail** 3692 | Pass 3010 | — |
| 07-ratelimit | rate-limit memory is bounded (RATE_LIMIT_MAX_KEYS) and holds no raw IPs | Pass 89437 | Pass 28377 | Pass 17551 | — |
| 08-persist | governor counters survive a restart (alarm flush of small changes) | Pass 57072 | Pass 76719 | — | — |

The fault test expected at most 12 messages before closure. Runs A, B and C recorded 15, 19 and 22 respectively. Both sockets closed with code 4029 in each of these attempts. The final fault suite passed. Check the [original assertions](../relay-worker/test/06-fault.test.mjs) before interpreting latency on another host.
