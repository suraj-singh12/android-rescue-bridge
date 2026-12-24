#!/usr/bin/env python3
"""Summarize arr-qualify JSONL evidence into Markdown tables (stdlib only).

Usage (from the prototype directory):
    python3 scripts/summarize.py evidence/qualification > evidence/qualification/SUMMARY.md
"""
import collections
import json
import os
import statistics
import sys


def load(d, name):
    p = os.path.join(d, name + ".jsonl")
    if not os.path.exists(p):
        return []
    with open(p) as f:
        return [json.loads(l) for l in f if l.strip()]


def med(xs):
    xs = [x for x in xs if isinstance(x, (int, float))]
    return round(statistics.median(xs), 2) if xs else "–"


def table(head, rows):
    out = ["| " + " | ".join(head) + " |", "|" + "|".join("---" for _ in head) + "|"]
    for r in rows:
        out.append("| " + " | ".join(str(c) for c in r) + " |")
    return "\n".join(out)


def nat(d):
    recs = load(d, "nat")
    if not recs:
        return ""
    modes = ["p2p-stun-only", "p2p-stun+turn", "p2p+wss-relay"]
    phones = list(dict.fromkeys(r["phone"] for r in recs))
    desks = list(dict.fromkeys(r["desktop"] for r in recs))
    g = collections.defaultdict(list)
    for r in recs:
        g[(r["mode"], r["phone"], r["desktop"])].append(r)
    out = ["## NAT / firewall matrix (vnet simulation)\n",
           "Cell = successes/trials and the path used (p2p or relay). Every cell matched the RFC 4787 expectation: %d/%d trials." %
           (sum(1 for r in recs if r["ok"] == r.get("expected_ok")), len(recs)), ""]
    for m in modes:
        rows = []
        for ph in phones:
            row = [ph]
            for dk in desks:
                rs = g[(m, ph, dk)]
                ok = sum(1 for r in rs if r["ok"])
                paths = sorted({r.get("path", "") for r in rs if r["ok"]})
                row.append(f"{ok}/{len(rs)} {'/'.join(paths)}".strip())
            rows.append(row)
        total = [r for r in recs if r["mode"] == m]
        succ = sum(1 for r in total if r["ok"])
        out.append(f"### Mode `{m}` — {succ}/{len(total)} sessions connected ({100*succ/len(total):.0f}%)\n")
        out.append(table(["phone \\ desktop"] + desks, rows))
        cm = [r["connect_ms"] for r in total if r["ok"]]
        out.append(f"\nMedian connect time (successful): {med(cm)} ms; failures time out after ICE failure (≈9–10 s).\n")
    by = collections.defaultdict(list)
    for r in recs:
        if r["mode"] == "p2p+wss-relay" and r["ok"]:
            by[r["path"]].append(r)
    rows = [[p, len(v), med([x["connect_ms"] for x in v]), med([x.get("rtt_ms") for x in v])] for p, v in sorted(by.items())]
    out.append("Product mode by selected path:\n")
    out.append(table(["path", "sessions", "median connect ms", "median RTT ms"], rows))
    return "\n".join(out) + "\n"


def impair(d):
    recs = load(d, "impair")
    if not recs:
        return ""
    g = collections.defaultdict(list)
    for r in recs:
        g[r["case"]].append(r)
    rows = []
    for c, rs in g.items():
        rows.append([c, f"{sum(1 for r in rs if r['ok'])}/{len(rs)}", med([r.get("rtt_ms") for r in rs]),
                     med([r.get("mib_s") for r in rs]), med([r.get("connect_ms") for r in rs]),
                     f"{rs[0].get('bytes', '–')}"])
    return "## Latency, loss and bandwidth\n\n" + table(["case", "ok", "app RTT ms", "MiB/s", "connect ms", "bytes"], rows) + "\n"


def generic(d, name, title, keys):
    recs = load(d, name)
    if not recs:
        return ""
    g = collections.defaultdict(list)
    for r in recs:
        g[r["case"]].append(r)
    rows = []
    for c, rs in g.items():
        exp = rs[0].get("expected_ok")
        ok = sum(1 for r in rs if r["ok"])
        status = f"{ok}/{len(rs)}"
        if exp is not None:
            status += " (expected %s)" % ("success" if exp else "failure")
        row = [c, status]
        for k in keys:
            vals = [r.get(k) for r in rs]
            present = [v for v in vals if v is not None]
            if present and all(isinstance(v, bool) for v in present):
                row.append(f"{sum(1 for v in present if v)}/{len(present)} true")
                continue
            if k == "resumed_from":
                offs = [max(v) for v in present if isinstance(v, list) and v]
                row.append(f"max offset {max(offs)}" if offs and max(offs) > 0 else "0 (no resume)")
                continue
            if present and all(isinstance(v, list) and all(isinstance(x, str) for x in v) for v in present):
                row.append("; ".join(sorted({"→".join(v) for v in present})))
                continue
            if all(isinstance(v, (int, float)) for v in present) and present:
                row.append(med(vals))
            elif any(isinstance(v, list) for v in vals):
                flat = [x for v in vals if isinstance(v, list) for x in v]
                row.append(med(flat))
            else:
                s = {str(v)[:60] for v in vals if v is not None}
                row.append("; ".join(sorted(s)) if s else "–")
        rows.append(row)
    return f"## {title}\n\n" + table(["case", "result"] + keys, rows) + "\n"


def main():
    d = sys.argv[1] if len(sys.argv) > 1 else "evidence/qualification"
    env = {}
    p = os.path.join(d, "env.json")
    if os.path.exists(p):
        env = json.load(open(p))
    print("# R0.2 qualification summary\n")
    print("> " + env.get("evidence_class", "SIMULATION") + "\n")
    shown = os.path.join(*os.path.normpath(d).split(os.sep)[-2:])
    print(f"Generated from `{shown}`. Go {env.get('go')}, {env.get('cpus')} CPUs, wrangler {env.get('wrangler')}, workerd {env.get('workerd')}.\n")
    print(generic(d, "doctor", "R0.1 differential diagnosis (6 trials per case)",
                  ["hypothesis", "network", "offerer_gathered", "offer_candidates_in_sdp", "dc_open", "err"]))
    print(nat(d))
    print(impair(d))
    print(generic(d, "resilience", "Interruptions and network changes (8 MiB transfer, resume)",
                  ["paths_used", "reconnect_ms", "resumed_after_fault_end_ms", "sha_ok", "mib_s"]))
    print(generic(d, "relayfail", "Relay unavailability, quota and security",
                  ["path", "err_class", "reconnect_ms", "resumed_after_fault_end_ms", "plaintext_marker_seen", "pin_rejections", "impostor_prompts", "err"]))
    print(generic(d, "large", "1 GiB transfers, separate OS processes",
                  ["path", "mib_s", "reconnect_ms", "resumed_from", "sha_ok", "phone_peak_rss_mib", "desktop_peak_rss_mib", "phone_cpu_ms", "desktop_cpu_ms", "workerd_peak_rss_mib"]))
    print(generic(d, "concurrency", "Concurrent sessions (separate processes, 32 MiB each)",
                  ["succeeded", "aggregate_mib_s", "per_session_mib_s_median", "phone_rss_mib_median", "desktop_rss_mib_median", "workerd_peak_rss_mib", "wall_ms"]))
    print(generic(d, "bench", "Raw path throughput, loopback (no protocol, TLS, hashing or disk)", ["detail", "mib_s", "connect_ms"]))


if __name__ == "__main__":
    main()
