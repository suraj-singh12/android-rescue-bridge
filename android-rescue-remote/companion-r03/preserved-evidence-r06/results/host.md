# R0.6 acceptance rehearsal on a host (SIMULATION, not device evidence)

Date 2026-12-27T04:36Z; Linux/x86_64; go1.26.12; relay loopback; large file 96 MiB.

| Step | Result | Detail |
|---|---|---|
| Relay: private proxy, workerd loopback | PASS | runtime ready |
| Relay key absent from the command line | PASS | not in ps args |
| A3 Recovery (23 files, 96 MiB, no-clobber) | PASS |   path: relay; connect 1548 ms; files 23/23 verified   ARR-Test:big-96MiB.bin: 49.9 MiB/s, reconnects 0, resumed from [0]   listing: 22 entries ; planted IMG_0002.jpg unchanged; copies saved as 'IMG_0002 (1).jpg' and 'IMG_0001 (1).jpg' |
| Session 1 path | INFO | relay wss-relay |
| A9 Second key refused | PASS | certificate_refused |
| A9 phone side: one prompt in session 1 | PASS | {"bytes_served":112958530,"connections":2,"event":"stopped","peak_rss_mib":16.1171875,"prompts":1,"state":"revoked"} |
| A7 Stop mid-transfer (relay path) | PASS | path relay; 0 complete copies before Stop, no partial file published; ended 1 s after the prompt (includes reaction time) |
| Relay path: file identical | PASS | path relay, IMG_0003.jpg identical |
| A6 5 s wait, then small and large file | PASS | verified, 21.5 MiB/s; connection stayed up during the wait and first copy |
| A5-LAN (no interruption simulated: expect the FAIL branch) | PASS (negative) | exit 0; second copy reconnects 0 (-1 = not verified, 0 = no interruption seen) |
| A8 Refused after expiry | PASS | expired |
| No relay key in evidence | PASS | grep found none |
| No invite in desktop evidence | PASS | grep found none outside the simulated phone's own output |
