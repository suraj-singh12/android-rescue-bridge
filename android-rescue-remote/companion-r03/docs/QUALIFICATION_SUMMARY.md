# R0.3 qualification summary

> Historical (R0.3, Go 1.25.1). Not re-run in R0.4; see `QUALIFICATION_R04.md`.

> SIMULATION — Pion vnet virtual networks, userspace TCP proxy, local workerd. Not physical-device evidence.

Generated from `evidence/qualification`. Go go1.25.1, 8 CPUs, wrangler None, workerd None.

## NAT / firewall matrix (vnet simulation)

Cell = successes/trials and the path used (p2p or relay). Every cell matched the RFC 4787 expectation: 160/160 trials.

### Mode `direct-only` — 34/80 sessions connected (42%)

| phone \ desktop | open | port-restricted | symmetric | double-nat | udp-blocked |
|---|---|---|---|---|---|
| open | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 p2p | 0/2 |
| full-cone | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 p2p | 0/2 |
| port-restricted | 2/2 p2p | 2/2 p2p | 0/2 | 2/2 p2p | 0/2 |
| symmetric | 2/2 p2p | 0/2 | 0/2 | 0/2 | 0/2 |
| cgnat-eim | 2/2 p2p | 2/2 p2p | 0/2 | 2/2 p2p | 0/2 |
| cgnat-symmetric | 2/2 p2p | 0/2 | 0/2 | 0/2 | 0/2 |
| double-nat-sym | 2/2 p2p | 0/2 | 0/2 | 0/2 | 0/2 |
| udp-blocked | 0/2 | 0/2 | 0/2 | 0/2 | 0/2 |

Median connect time (successful): 622.0 ms; failures time out after ICE failure (≈9–10 s).

### Mode `direct+relay` — 80/80 sessions connected (100%)

| phone \ desktop | open | port-restricted | symmetric | double-nat | udp-blocked |
|---|---|---|---|---|---|
| open | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 relay |
| full-cone | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 p2p | 2/2 relay |
| port-restricted | 2/2 p2p | 2/2 p2p | 2/2 relay | 2/2 p2p | 2/2 relay |
| symmetric | 2/2 p2p | 2/2 relay | 2/2 relay | 2/2 relay | 2/2 relay |
| cgnat-eim | 2/2 p2p | 2/2 p2p | 2/2 relay | 2/2 p2p | 2/2 relay |
| cgnat-symmetric | 2/2 p2p | 2/2 relay | 2/2 relay | 2/2 relay | 2/2 relay |
| double-nat-sym | 2/2 p2p | 2/2 relay | 2/2 relay | 2/2 relay | 2/2 relay |
| udp-blocked | 2/2 relay | 2/2 relay | 2/2 relay | 2/2 relay | 2/2 relay |

Median connect time (successful): 1527.0 ms; failures time out after ICE failure (≈9–10 s).

Product mode by selected path:

| path | sessions | median connect ms | median RTT ms |
|---|---|---|---|
| p2p | 34 | 632.5 | 0.04 |
| relay | 46 | 1535.0 | 1.6 |

## Packet loss on the full direct stack: 8 x 1 MiB photos, 1 lane vs 4 QUIC lanes

| case | result | lanes_used | files_ok | mib_s | transfer_ms | phone_prompts |
|---|---|---|---|---|---|---|
| rtt50|lanes=1 | 2/2 | 1.0 | 8.0 | 8.9 | 899.0 | 1.0 |
| rtt50|lanes=4 | 2/2 | 4.0 | 8.0 | 10.98 | 728.0 | 1.0 |
| rtt50-loss1|lanes=1 | 2/2 | 1.0 | 8.0 | 0.41 | 19349.0 | 1.0 |
| rtt50-loss1|lanes=4 | 2/2 | 4.0 | 8.0 | 1.68 | 4774.0 | 1.0 |
| rtt50-loss5|lanes=1 | 2/2 | 1.0 | 8.0 | 0.16 | 49826.0 | 1.0 |
| rtt50-loss5|lanes=4 | 2/2 | 4.0 | 8.0 | 0.63 | 12807.5 | 1.0 |
| rtt50-loss10|lanes=1 | 2/2 | 1.0 | 8.0 | 0.09 | 84916.5 | 1.0 |
| rtt50-loss10|lanes=4 | 2/2 | 4.0 | 8.0 | 0.38 | 20800.5 | 1.0 |
| rtt50-20mbps|lanes=1 | 2/2 | 1.0 | 8.0 | 2.16 | 3700.0 | 1.0 |
| rtt50-20mbps|lanes=4 | 2/2 | 4.0 | 8.0 | 2.08 | 3846.5 | 1.0 |

## Interruptions and network changes (8 MiB transfer, resume)

| case | result | paths_used | reconnect_ms | resumed_after_fault_end_ms | sha_ok | mib_s |
|---|---|---|---|---|---|---|
| p2p-blackout-2s | 2/2 | p2p | – | – | 2/2 true | 1.19 |
| p2p-blackout-15s | 2/2 | p2p→p2p | 9665.0 | 777.5 | 2/2 true | 0.4 |
| netchange-wifi-to-cgnat-sym+callback | 2/2 | p2p→relay | 1518.5 | 1530.0 | 2/2 true | 1.41 |
| netchange-wifi-to-fullcone+callback | 2/2 | p2p→p2p | 862.0 | 872.5 | 2/2 true | 1.52 |
| netchange-wifi-to-cgnat-sym | 2/2 | p2p→relay | 1519.0 | 7615.0 | 2/2 true | 0.69 |
| netchange-wifi-to-fullcone | 2/2 | p2p→p2p | 778.5 | 6900.0 | 2/2 true | 0.72 |
| relay-cut | 2/2 | relay→relay | 87.5 | 88.0 | 2/2 true | 1.31 |
| relay-blackhole-12s | 2/2 | relay→relay | 9223.5 | 3218.0 | 2/2 true | 0.41 |

## Relay v0.3 unavailability, quota, fail-closed controls and security

| case | result | path | err_class | class_ok | resumed_after_fault_end_ms | plaintext_marker_seen | pin_rejections | impostor_prompts |
|---|---|---|---|---|---|---|---|---|
| relay-down-at-start|port-restricted | 0/2 (expected failure) | – | relay-unavailable | – | – | – | – | – |
| relay-down-manual-signal|port-restricted | 2/2 (expected success) | p2p | – | – | – | – | – | – |
| relay-down-at-start|symmetric | 0/2 (expected failure) | – | relay-unavailable | – | – | – | – | – |
| relay-down-manual-signal|symmetric | 0/2 (expected failure) | – | – | – | – | – | – | – |
| quota-exhausted-at-start | 0/2 (expected failure) | – | relay-quota | – | – | – | – | – |
| quota-exhausted-mid-transfer-then-reset | 2/2 | relay | – | – | 1822.5 | – | – | – |
| relay-process-killed-mid-transfer | 2/2 | relay | – | – | 2084.5 | – | – | – |
| room-byte-budget-exceeded | 0/1 (expected failure) | relay | relay-byte-budget | – | – | – | – | – |
| relay-disabled-by-operator | 0/1 (expected failure) | – | relay-disabled | 1/1 true | – | – | – | – |
| relay-wrong-admission-key | 0/1 (expected failure) | – | relay-bad-token | 1/1 true | – | – | – | – |
| relay-governor-daily-budget-exhausted | 0/1 (expected failure) | relay | relay-quota | 1/1 true | – | – | – | – |
| relay-rate-limited-ip | 0/1 (expected failure) | – | relay-rate-limited | 1/1 true | – | – | – | – |
| relay-sees-only-ciphertext | 1/1 | relay | – | – | – | 0/1 true | – | – |
| impostor-phone-on-route | 1/1 | – | – | – | – | – | 3 | 0 |

## 1 GiB transfers, separate OS processes

| case | result | path | mib_s | reconnect_ms | resumed_from | sha_ok | phone_peak_rss_mib | desktop_peak_rss_mib | phone_cpu_ms | desktop_cpu_ms | workerd_peak_rss_mib |
|---|---|---|---|---|---|---|---|---|---|---|---|
| p2p-loopback-clean | 1/1 | p2p | 187.7 | – | 0 (no resume) | 1/1 true | 16.77 | 17.3 | 11257 | 11026 | 542.1 |
| p2p-loopback-interrupt40 | 1/1 | p2p | 173.2 | 12.8 | max offset 429457408 | 1/1 true | 16.36 | 67.68 | 11338 | 11253 | 586.4 |
| relay-clean | 1/1 | relay | 181.4 | – | 0 (no resume) | 1/1 true | 16.55 | 17.96 | 3474 | 5885 | 652.6 |
| relay-interrupt40 | 1/1 | relay | 162.8 | 32.7 | max offset 428670976 | 1/1 true | 16.22 | 28.36 | 3751 | 6994 | 652.1 |

## Concurrent sessions (separate processes, 32 MiB each)

| case | result | succeeded | aggregate_mib_s | per_session_mib_s_median | phone_rss_mib_median | desktop_rss_mib_median | workerd_peak_rss_mib | wall_ms |
|---|---|---|---|---|---|---|---|---|
| relay|n=10 | 1/1 | 10 | 217.5 | 29.9 | 15.9 | 16.2 | 636.6 | 1471 |
| relay|n=25 | 1/1 | 25 | 248.2 | 12.8 | 16.2 | 16.9 | 718.5 | 3223 |
| p2p-loopback|n=10 | 1/1 | 10 | 202.7 | 28.3 | 14.5 | 16.4 | 752.6 | 1578 |
| p2p-loopback|n=25 | 1/1 | 25 | 290 | 15 | 14.3 | 16.8 | 757 | 2759 |

