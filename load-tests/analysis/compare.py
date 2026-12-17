"""Build COMPARISON.md from <root>/<config>/<scenario>[-runN]/analysis.json (stdlib only)."""

from __future__ import annotations

import json
import statistics
import sys
from collections import defaultdict
from pathlib import Path

ORDER = ["direct", "proxy", "ratelimit", "fixed", "fixed256", "aimd", "gradient", "observe", "queue", "workloads"]
LABEL = {"direct": "Direct to backend (unprotected)", "proxy": "Gateway, unrestricted", "fixed": "Gateway, fixed 16 (oracle-tuned)",
         "ratelimit": "Gateway, static rate limit 300/s", "fixed256": "Gateway, fixed 256 (untuned default)",
         "aimd": "Gateway, AIMD", "gradient": "Gateway, gradient",
         "observe": "Gateway, gradient observe-only (limit = recommendation; enforced 256)",
         "queue": "Gateway, gradient + bounded FIFO queue (256, 250 ms)",
         "workloads": "Gateway, gradient + workloads (interactive high / batch low, queued)"}
SCEN_ORDER = ["overhead", "normal", "spike", "burst", "overload", "priority", "degradation", "recovery", "capacity-shift"]


def f(x: float | None, nd: int = 1) -> str:
    return "–" if x is None else f"{x:.{nd}f}"


def gw_cpu(rs: list[dict], c: str) -> str:
    if c == "direct":
        return "–"
    avg = [r["resources"].get("gateway", {}).get("cpu_avg_pct") for r in rs]
    mx = [r["resources"].get("gateway", {}).get("cpu_max_pct") for r in rs]
    avg, mx = [a for a in avg if a is not None], [m for m in mx if m is not None]
    return f"{statistics.median(avg):.0f}/{statistics.median(mx):.0f}" if avg else "–"


def lim(rs: list[dict]) -> str:
    cs = [r.get("controller") for r in rs if r.get("controller")]
    if not cs:
        return "–"
    return (f"{statistics.median([c['limit_min'] for c in cs]):.0f}/{statistics.median([c['limit_mean'] for c in cs]):.0f}/"
            f"{statistics.median([c['limit_max'] for c in cs]):.0f}")


def main(root: Path) -> None:
    runs: dict[tuple[str, str], list[dict]] = defaultdict(list)
    for a in sorted(root.glob("*/*/analysis.json")):
        config = a.parent.parent.name
        scenario = a.parent.name.split("-run")[0]
        runs[(scenario, config)].append(json.loads(a.read_text()))
    scenarios = sorted({s for s, _ in runs}, key=lambda s: SCEN_ORDER.index(s) if s in SCEN_ORDER else 99)
    configs = [c for c in ORDER if any(c == k[1] for k in runs)]
    configs += sorted({k[1] for k in runs} - set(configs))  # unknown configs are shown, never dropped
    out = ["# Comparison: direct vs gateway configurations", "",
           f"Source: per-config reports in this directory ({', '.join(configs)}). "
           "Values are medians across runs when a scenario ran more than once (n shown).", "",
           "Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield "
           "(`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.", ""]
    for s in scenarios:
        out += [f"## {s}", "",
                "| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | "
                "Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | "
                "Limit min/mean/max | Limit reversals |",
                "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"]
        for c in configs:
            rs = runs.get((s, c))
            if not rs:
                continue
            med = lambda fn: statistics.median([fn(r) for r in rs if fn(r) is not None]) if any(fn(r) is not None for r in rs) else None  # noqa: E731
            ok = lambda k: (lambda r: r["totals"]["latency_success_ms"][k])  # noqa: E731
            bad = lambda k: (lambda r: r["totals"]["latency_failed_ms"][k])  # noqa: E731
            out.append(
                f"| {LABEL.get(c, c)} | {len(rs)} | {f(med(lambda r: r['offered_rps']), 0)} | {f(med(lambda r: r['goodput_rps']), 0)} | "
                f"{f(med(lambda r: 100 * (r['goodput_ratio'] or 0)))} % | {f(med(ok('p50')))} | {f(med(ok('p95')))} | "
                f"{f(med(ok('p99')))} | {f(med(bad('p50')))} | {f(med(bad('p99')))} | "
                f"{f(med(lambda r: r['totals']['timeouts']), 0)} | {f(med(lambda r: r['totals']['status_5xx']), 0)} | "
                f"{f(med(lambda r: r.get('gateway_rejected', 0)), 0)} | "
                f"{gw_cpu(rs, c)} | {f(med(lambda r: r['resources'].get('gateway', {}).get('mem_max_mib')), 0) if c != 'direct' else '–'} | "
                f"{lim(rs)} | {f(med(lambda r: (r.get('controller') or {}).get('direction_reversals_5s')), 0)} |")
        out.append("")
    # Added latency (gateway overhead) for sub-capacity scenarios.
    out += ["## Added latency of the gateway (unrestricted proxy − direct)", "",
            "| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |",
            "|---|---:|---:|---:|---:|---:|---:|"]
    for s in scenarios:
        d, p = runs.get((s, "direct")), runs.get((s, "proxy"))
        if not d or not p:
            continue
        q = lambda rs, k: statistics.median([r["totals"]["latency_success_ms"][k] for r in rs])  # noqa: E731
        out.append(f"| {s} | {len(d)}/{len(p)} | {q(p, 'p50') - q(d, 'p50'):+.2f} | {q(p, 'p95') - q(d, 'p95'):+.2f} | "
                   f"{q(p, 'p99') - q(d, 'p99'):+.2f} | {q(d, 'p50'):.1f}/{q(d, 'p99'):.1f} | {q(p, 'p50'):.1f}/{q(p, 'p99'):.1f} |")
    out.append("")
    out.append("Only meaningful where the backend is below capacity (overhead, normal); under overload the "
               "difference reflects queueing, not gateway cost.")
    (root / "COMPARISON.md").write_text("\n".join(out) + "\n")


if __name__ == "__main__":
    main(Path(sys.argv[1]))
