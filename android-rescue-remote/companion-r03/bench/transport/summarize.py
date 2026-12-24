#!/usr/bin/env python3
"""Build results/SUMMARY.md from results/raw/runs.jsonl (medians over trials)."""
import json, statistics, sys, os
from collections import defaultdict

root = os.path.dirname(os.path.abspath(__file__))
raw = os.path.join(root, "results/raw/runs.jsonl")
rows = [json.loads(l) for l in open(raw) if l.strip()]
CANDS = ["pion-dc", "pion-dc-tuned", "ice-quic", "iroh"]
SCEN = ["baseline", "rtt100", "rtt300", "loss1", "loss5", "loss10", "burst", "rate20", "blackout5", "blackout20", "rebind"]
MiB = 1 << 20
g = defaultdict(list)
for r in rows:
    g[(r["scenario"], r["candidate"])].append(r)


def med(xs):
    xs = [x for x in xs if x is not None]
    return statistics.median(xs) if xs else None


def fmt(x, nd=2):
    return "–" if x is None else f"{x:.{nd}f}"


out = []
w = out.append
w("# R0.3 transport bench: summary\n")
w(f"Source: `results/raw/runs.jsonl` ({len(rows)} runs). Medians over trials (n shown). "
  "All runs: separate OS processes, fixed 127.0.0.1 ports, every packet through udpem; "
  "identical udpem seed per (scenario, trial) for all candidates.\n")
w("Goodput = verified payload bytes received by the desktop / (last byte − request sent). "
  "Runs that hit the time cap report goodput over the cap; their received prefix is verified "
  "against the regenerated PRNG stream (`integrity`).\n")

w("## Goodput (MiB/s, median)\n")
w("| scenario | udpem impairment | cap | " + " | ".join(CANDS) + " |")
w("|---|---|---|" + "---|" * len(CANDS))
for s in SCEN:
    ex = next((g[(s, c)][0] for c in CANDS if g[(s, c)]), None)
    if not ex:
        continue
    cells = []
    for c in CANDS:
        rs = g[(s, c)]
        cells.append(f"{fmt(med([r['mib_s'] for r in rs]))} (n={len(rs)})")
    w(f"| {s} | `{ex['udpem_args'] or 'none'}` | {ex['cap_s']:.0f} s | " + " | ".join(cells) + " |")

w("\n## Connect time (ms, median; spawn of both processes → stream usable on both sides)\n")
w("| scenario | " + " | ".join(CANDS) + " |")
w("|---|" + "---|" * len(CANDS))
for s in SCEN:
    w(f"| {s} | " + " | ".join(fmt(med([r['connect_ms'] for r in g[(s, c)]]), 1) for c in CANDS) + " |")

w("\n## Bytes delivered and integrity\n")
w("| scenario | " + " | ".join(CANDS) + " |")
w("|---|" + "---|" * len(CANDS))
for s in SCEN:
    cells = []
    for c in CANDS:
        rs = g[(s, c)]
        okn = sum(1 for r in rs if r["integrity_ok"])
        comp = sum(1 for r in rs if r["complete"])
        cells.append(f"{fmt(med([r['bytes'] / MiB for r in rs]), 1)} MiB, ok {okn}/{len(rs)}, full {comp}/{len(rs)}")
    w(f"| {s} | " + " | ".join(cells) + " |")

w("\n## CPU and memory (baseline, 256 MiB, no impairment)\n")
w("CPU = user+sys from the child's rusage (whole process lifetime: startup, keys/certs, handshake, transfer; "
  "the receiver's `cpu_ms_at_end` excludes its post-transfer verification). Includes ChaCha8 generation and "
  "SHA-256 on both sides, identical work for every candidate. RSS = ru_maxrss (peak).\n")
w("| candidate | sender CPU s/GiB | receiver CPU s/GiB (at end of transfer) | sender peak RSS MiB | receiver peak RSS MiB |")
w("|---|---|---|---|---|")
for c in CANDS:
    rs = [r for r in g[("baseline", c)] if r["complete"]]
    if not rs:
        continue
    gib = lambda r: r["bytes"] / (1 << 30)
    w(f"| {c} | {fmt(med([r['sender_cpu_ms'] / 1000 / gib(r) for r in rs]))} | "
      f"{fmt(med([r['receiver_cpu_ms_at_end'] / 1000 / gib(r) for r in rs]))} | "
      f"{fmt(med([r['sender_rss_mib'] for r in rs]), 1)} | {fmt(med([r['receiver_rss_mib'] for r in rs]), 1)} |")
w("\nPeak RSS across all scenarios (max of medians):\n")
w("| candidate | sender | receiver |")
w("|---|---|---|")
for c in CANDS:
    sm = max((med([r['sender_rss_mib'] for r in g[(s, c)]]) or 0) for s in SCEN)
    rm = max((med([r['receiver_rss_mib'] for r in g[(s, c)]]) or 0) for s in SCEN)
    w(f"| {c} | {sm:.1f} | {rm:.1f} |")

w("\n## Resilience (survival without application reconnect)\n")
w("Event at ~2 s into the transfer (schedule clock starts after 512 KiB forwarded), rtt50 + rate20. "
  "`survived` = no transport error and a 1 s window after the event end carries ≥50% of pre-event goodput; "
  "`recovery` = event end (blackout end / rebind instant) → start of that window. "
  "`death` = event start → transport error.\n")
w("| scenario | candidate | survived | recovery ms (median) | death after ms (median) | error |")
w("|---|---|---|---|---|---|")
for s in ["blackout5", "blackout20", "rebind"]:
    for c in CANDS:
        rs = g[(s, c)]
        if not rs:
            continue
        sv = sum(1 for r in rs if r.get("survived"))
        errs = sorted({(r["error"] or "")[:45] for r in rs if r["error"]})
        if sv == 0 and not errs:
            errs = ["(no error; stalled until cap)"]
        w(f"| {s} | {c} | {sv}/{len(rs)} | {fmt(med([r.get('recovery_ms') for r in rs if r.get('survived')]), 0)} | "
          f"{fmt(med([r.get('time_to_death_ms') for r in rs]), 0)} | {'; '.join(errs) or '–'} |")

w("\n## Forwarder accounting (bypass check)\n")
w("p2d bytes forwarded by udpem / payload bytes received (≥1.0 means every payload byte crossed udpem; "
  "the excess is headers, ACK-less retransmissions and handshake). iroh: `nodirect.so` dropped its QNT "
  "holepunch probes to the peer's real port (packets shown).\n")
w("| candidate | min ratio | median ratio | max ratio | iroh shim drops (median pkts, desktop/phone) |")
w("|---|---|---|---|---|")
for c in CANDS:
    rs = [r for r in rows if r["candidate"] == c and r.get("udpem_p2d_over_payload")]
    ratios = [r["udpem_p2d_over_payload"] for r in rs]
    shim = "–"
    if c == "iroh":
        d = med([(r.get("shim_desktop") or {}).get("dropped_pkts") for r in rs])
        p = med([(r.get("shim_phone") or {}).get("dropped_pkts") for r in rs])
        shim = f"{fmt(d, 0)} / {fmt(p, 0)}"
    w(f"| {c} | {min(ratios):.3f} | {statistics.median(ratios):.3f} | {max(ratios):.3f} | {shim} |")

extra = os.path.join(root, "results/raw/extra-iroh-stock.jsonl")
if os.path.exists(extra):
    w("\n## Extra: iroh with stock flow-control windows (1 trial)\n")
    w("| scenario | iroh-stock MiB/s | iroh (64 MiB windows) median MiB/s |")
    w("|---|---|---|")
    for l in open(extra):
        r = json.loads(l)
        w(f"| {r['scenario']} | {r['mib_s']:.2f} | {fmt(med([x['mib_s'] for x in g[(r['scenario'], 'iroh')]]))} |")

open(os.path.join(root, "results/SUMMARY.md"), "w").write("\n".join(out) + "\n")
print("\n".join(out))
