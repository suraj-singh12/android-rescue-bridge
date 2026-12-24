# R0.3 transport bench: summary

Source: `results/raw/runs.jsonl` (132 runs). Medians over trials (n shown). All runs: separate OS processes, fixed 127.0.0.1 ports, every packet through udpem; identical udpem seed per (scenario, trial) for all candidates.

Goodput = verified payload bytes received by the desktop / (last byte − request sent). Runs that hit the time cap report goodput over the cap; their received prefix is verified against the regenerated PRNG stream (`integrity`).

## Goodput (MiB/s, median)

| scenario | udpem impairment | cap | pion-dc | pion-dc-tuned | ice-quic | iroh |
|---|---|---|---|---|---|---|
| baseline | `none` | 60 s | 86.00 (n=3) | 80.01 (n=3) | 161.39 (n=3) | 319.11 (n=3) |
| rtt100 | `--delay 50ms` | 12 s | 20.46 (n=3) | 29.52 (n=3) | 80.19 (n=3) | 96.17 (n=3) |
| rtt300 | `--delay 150ms` | 12 s | 9.60 (n=3) | 11.56 (n=3) | 28.19 (n=3) | 43.20 (n=3) |
| loss1 | `--delay 25ms --loss 0.01` | 12 s | 0.36 (n=3) | 4.68 (n=3) | 0.39 (n=3) | 0.33 (n=3) |
| loss5 | `--delay 25ms --loss 0.05` | 12 s | 0.11 (n=3) | 4.30 (n=3) | 0.17 (n=3) | 0.14 (n=3) |
| loss10 | `--delay 25ms --loss 0.10` | 12 s | 0.02 (n=3) | 3.81 (n=3) | 0.12 (n=3) | 0.09 (n=3) |
| burst | `--delay 25ms --ge-p 0.0045 --ge-r 0.222` | 12 s | 0.42 (n=3) | 4.63 (n=3) | 0.64 (n=3) | 0.60 (n=3) |
| rate20 | `--delay 25ms --rate 20M --queue-ms 100` | 12 s | 2.05 (n=3) | 2.18 (n=3) | 2.26 (n=3) | 2.25 (n=3) |
| blackout5 | `--delay 25ms --rate 20M --queue-ms 100 --blackout-at 2s --blackout-for 5s --sched-after-bytes 524288` | 17 s | 1.03 (n=3) | 1.46 (n=3) | 1.01 (n=3) | 1.23 (n=3) |
| blackout20 | `--delay 25ms --rate 20M --queue-ms 100 --blackout-at 2s --blackout-for 20s --sched-after-bytes 524288` | 32 s | 0.38 (n=3) | 0.28 (n=3) | 0.30 (n=3) | 0.63 (n=3) |
| rebind | `--delay 25ms --rate 20M --queue-ms 100 --rebind-at 2s --sched-after-bytes 524288` | 12 s | 0.30 (n=3) | 1.89 (n=3) | 1.82 (n=3) | 0.44 (n=3) |

## Connect time (ms, median; spawn of both processes → stream usable on both sides)

| scenario | pion-dc | pion-dc-tuned | ice-quic | iroh |
|---|---|---|---|---|
| baseline | 12.4 | 11.9 | 10.5 | 9.7 |
| rtt100 | 671.9 | 671.7 | 364.1 | 171.4 |
| rtt300 | 1972.0 | 1972.5 | 1066.3 | 487.2 |
| loss1 | 346.2 | 345.1 | 188.1 | 88.4 |
| loss5 | 396.7 | 504.5 | 190.1 | 87.7 |
| loss10 | 396.8 | 396.9 | 189.8 | 91.7 |
| burst | 345.8 | 345.8 | 187.5 | 92.6 |
| rate20 | 346.8 | 346.3 | 193.3 | 94.4 |
| blackout5 | 347.6 | 350.1 | 190.7 | 97.5 |
| blackout20 | 347.2 | 347.9 | 192.2 | 98.0 |
| rebind | 349.3 | 347.3 | 191.3 | 89.6 |

## Bytes delivered and integrity

| scenario | pion-dc | pion-dc-tuned | ice-quic | iroh |
|---|---|---|---|---|
| baseline | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 |
| rtt100 | 245.6 MiB, ok 3/3, full 1/3 | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 |
| rtt300 | 115.2 MiB, ok 3/3, full 0/3 | 138.7 MiB, ok 3/3, full 0/3 | 256.0 MiB, ok 3/3, full 3/3 | 256.0 MiB, ok 3/3, full 3/3 |
| loss1 | 4.4 MiB, ok 3/3, full 0/3 | 56.2 MiB, ok 3/3, full 0/3 | 4.6 MiB, ok 3/3, full 0/3 | 4.0 MiB, ok 3/3, full 0/3 |
| loss5 | 1.4 MiB, ok 3/3, full 0/3 | 51.6 MiB, ok 3/3, full 0/3 | 2.0 MiB, ok 3/3, full 0/3 | 1.7 MiB, ok 3/3, full 0/3 |
| loss10 | 0.3 MiB, ok 3/3, full 0/3 | 45.8 MiB, ok 3/3, full 0/3 | 1.4 MiB, ok 3/3, full 0/3 | 1.1 MiB, ok 3/3, full 0/3 |
| burst | 5.0 MiB, ok 3/3, full 0/3 | 55.6 MiB, ok 3/3, full 0/3 | 7.7 MiB, ok 3/3, full 0/3 | 7.1 MiB, ok 3/3, full 0/3 |
| rate20 | 24.6 MiB, ok 3/3, full 0/3 | 26.1 MiB, ok 3/3, full 0/3 | 27.1 MiB, ok 3/3, full 0/3 | 27.0 MiB, ok 3/3, full 0/3 |
| blackout5 | 17.5 MiB, ok 3/3, full 0/3 | 24.8 MiB, ok 3/3, full 0/3 | 17.1 MiB, ok 3/3, full 0/3 | 20.9 MiB, ok 3/3, full 0/3 |
| blackout20 | 4.5 MiB, ok 3/3, full 0/3 | 4.9 MiB, ok 3/3, full 0/3 | 5.3 MiB, ok 3/3, full 0/3 | 20.2 MiB, ok 3/3, full 0/3 |
| rebind | 3.6 MiB, ok 3/3, full 0/3 | 22.7 MiB, ok 3/3, full 0/3 | 21.9 MiB, ok 3/3, full 0/3 | 5.3 MiB, ok 3/3, full 0/3 |

## CPU and memory (baseline, 256 MiB, no impairment)

CPU = user+sys from the child's rusage (whole process lifetime: startup, keys/certs, handshake, transfer; the receiver's `cpu_ms_at_end` excludes its post-transfer verification). Includes ChaCha8 generation and SHA-256 on both sides, identical work for every candidate. RSS = ru_maxrss (peak).

| candidate | sender CPU s/GiB | receiver CPU s/GiB (at end of transfer) | sender peak RSS MiB | receiver peak RSS MiB |
|---|---|---|---|---|
| pion-dc | 29.95 | 24.43 | 44.7 | 22.6 |
| pion-dc-tuned | 29.50 | 23.87 | 45.3 | 41.5 |
| ice-quic | 11.42 | 9.42 | 18.0 | 18.0 |
| iroh | 4.69 | 4.56 | 55.7 | 18.9 |

Peak RSS across all scenarios (max of medians):

| candidate | sender | receiver |
|---|---|---|
| pion-dc | 44.7 | 27.1 |
| pion-dc-tuned | 45.3 | 41.5 |
| ice-quic | 42.1 | 34.3 |
| iroh | 87.0 | 75.9 |

## Resilience (survival without application reconnect)

Event at ~2 s into the transfer (schedule clock starts after 512 KiB forwarded), rtt50 + rate20. `survived` = no transport error and a 1 s window after the event end carries ≥50% of pre-event goodput; `recovery` = event end (blackout end / rebind instant) → start of that window. `death` = event start → transport error.

| scenario | candidate | survived | recovery ms (median) | death after ms (median) | error |
|---|---|---|---|---|---|
| blackout5 | pion-dc | 3/3 | 2817 | – | – |
| blackout5 | pion-dc-tuned | 3/3 | 436 | – | – |
| blackout5 | ice-quic | 3/3 | 4382 | – | – |
| blackout5 | iroh | 3/3 | 2390 | – | – |
| blackout20 | pion-dc | 0/3 | – | 9402 | EOF |
| blackout20 | pion-dc-tuned | 0/3 | – | 15145 | EOF |
| blackout20 | ice-quic | 0/3 | – | 15230 | timeout: no recent network activity |
| blackout20 | iroh | 3/3 | 2693 | – | – |
| rebind | pion-dc | 0/3 | – | 9434 | EOF |
| rebind | pion-dc-tuned | 3/3 | 1537 | – | – |
| rebind | ice-quic | 3/3 | 2379 | – | – |
| rebind | iroh | 0/3 | – | – | (no error; stalled until cap) |

## Forwarder accounting (bypass check)

p2d bytes forwarded by udpem / payload bytes received (≥1.0 means every payload byte crossed udpem; the excess is headers, ACK-less retransmissions and handshake). iroh: `nodirect.so` dropped its QNT holepunch probes to the peer's real port (packets shown).

| candidate | min ratio | median ratio | max ratio | iroh shim drops (median pkts, desktop/phone) |
|---|---|---|---|---|
| pion-dc | 1.061 | 1.071 | 1.592 | – |
| pion-dc-tuned | 1.061 | 1.082 | 1.252 | – |
| ice-quic | 1.023 | 1.027 | 1.065 | – |
| iroh | 1.023 | 1.033 | 1.051 | 9 / 11 |

## Extra: iroh with stock flow-control windows (1 trial)

| scenario | iroh-stock MiB/s | iroh (64 MiB windows) median MiB/s |
|---|---|---|
| rtt100 | 10.70 | 96.17 |
| rtt300 | 3.07 | 43.20 |
