"""Analyse one k6 scenario run (stdlib only; runs in the pinned Python image).

Inputs (in RUN_DIR):
  k6.csv.gz     raw per-request k6 samples (--out csv)
  summary.json  k6 end-of-test summary
  scenario.json scenario metadata written by handleSummary
  stats.jsonl   `docker stats` samples taken during the run (optional)

Outputs (in RUN_DIR):
  analysis.json   all computed figures
  timeline.csv    per-bucket offered/completed/success/goodput/errors/latency
  endpoints.csv   per-endpoint breakdown
  report.md       human-readable report section

Accounting rules (docs/architecture/08-performance-objectives.md):
  success  = status expected for the endpoint (k6 `expected_response` tag)
  goodput  = success AND client-side duration <= SLO
  failures are reported, never dropped; their latency is kept separately.
  Requests are bucketed by *completion* time (k6 sample timestamp).
"""

from __future__ import annotations

import csv
import gzip
import json
import math
import re
import sys
from collections import defaultdict
from pathlib import Path

BUCKET_S = 5
TIMEOUT_CODE = "1050"


def pct(values: list[float], p: float) -> float | None:
    if not values:
        return None
    values = sorted(values)
    k = max(0, min(len(values) - 1, math.ceil(p / 100 * len(values)) - 1))
    return values[k]


def lat(values: list[float]) -> dict[str, float | None]:
    return {"count": len(values), "p50": pct(values, 50), "p95": pct(values, 95),
            "p99": pct(values, 99), "max": max(values) if values else None}


def fmt(x: float | None, nd: int = 1) -> str:
    return "–" if x is None else f"{x:.{nd}f}"


class Acc:
    def __init__(self) -> None:
        self.n = self.success = self.goodput = self.timeouts = self.s5xx = self.s4xx = self.net = 0
        self.lat_all: list[float] = []
        self.lat_ok: list[float] = []
        self.lat_fail: list[float] = []

    def add(self, row: dict[str, str], slo: float) -> None:
        d = float(row["metric_value"])
        self.n += 1
        self.lat_all.append(d)
        if row.get("expected_response") == "true":
            self.success += 1
            self.lat_ok.append(d)
            if d <= slo:
                self.goodput += 1
            return
        self.lat_fail.append(d)
        status = row.get("status") or "0"
        if row.get("error_code") == TIMEOUT_CODE:
            self.timeouts += 1
        elif status == "0":
            self.net += 1
        elif status.startswith("5"):
            self.s5xx += 1
        else:
            self.s4xx += 1

    def as_dict(self) -> dict:
        return {"requests": self.n, "success": self.success, "goodput": self.goodput,
                "success_slo_violation": self.success - self.goodput,
                "failed": self.n - self.success, "timeouts": self.timeouts, "status_5xx": self.s5xx,
                "status_4xx_unexpected": self.s4xx, "network_errors": self.net,
                "latency_all_ms": lat(self.lat_all), "latency_success_ms": lat(self.lat_ok),
                "latency_failed_ms": lat(self.lat_fail)}


def parse_pct(s: str) -> float:
    return float(s.strip().rstrip("%") or 0)


UNITS = {"B": 1, "KiB": 1024, "MiB": 1024**2, "GiB": 1024**3, "kB": 1000, "MB": 1000**2, "GB": 1000**3}


def parse_mem(s: str) -> float:
    m = re.match(r"([\d.]+)\s*([A-Za-z]+)", s.split("/")[0].strip())
    return float(m.group(1)) * UNITS.get(m.group(2), 1) if m else 0.0


def resource_stats(path: Path) -> dict[str, dict[str, float]]:
    if not path.exists():
        return {}
    per: dict[str, dict[str, list[float]]] = defaultdict(lambda: {"cpu": [], "mem": []})
    for line in path.read_text().splitlines():
        try:
            s = json.loads(line)
        except json.JSONDecodeError:
            continue
        name = re.sub(r"^flowshield-|-run-[0-9a-f]+$|-\d+$", "", s.get("Name", "?"))
        per[name]["cpu"].append(parse_pct(s.get("CPUPerc", "0%")))
        per[name]["mem"].append(parse_mem(s.get("MemUsage", "0B")))
    return {n: {"samples": len(v["cpu"]), "cpu_avg_pct": sum(v["cpu"]) / len(v["cpu"]),
                "cpu_max_pct": max(v["cpu"]), "mem_max_mib": max(v["mem"]) / 1024**2}
            for n, v in per.items() if v["cpu"]}


def controller_stats(path: Path, t0: int | None) -> dict | None:
    """Limit time series (Prometheus, 5 s) → range, changes, direction reversals."""
    if not path.exists() or t0 is None:
        return None
    try:
        data = json.loads(path.read_text())
        res = data["flowshield_concurrency_limit"]["data"]["result"]
        if res and res[0]["metric"].get("mode") == "observe":  # report the recommendation
            res = data["flowshield_concurrency_recommended"]["data"]["result"]
    except (json.JSONDecodeError, KeyError, TypeError):
        return None
    if not res:
        return None
    series = [(int(float(ts)), float(v)) for ts, v in res[0]["values"]]
    vals = [v for _, v in series]
    changes = reversals = 0
    last_dir = 0
    for (_, a), (_, b) in zip(series, series[1:]):
        if b != a:
            changes += 1
            d = 1 if b > a else -1
            if last_dir and d != last_dir:
                reversals += 1
            last_dir = d
    by_offset = {}
    for ts, v in series:
        off = ts - t0
        if off >= 0:
            by_offset[str(off - off % 5)] = v
    return {"algorithm": res[0]["metric"].get("algorithm"), "mode": res[0]["metric"].get("mode"),
            "limit_min": min(vals), "limit_max": max(vals), "limit_mean": sum(vals) / len(vals),
            "limit_changes_5s": changes, "direction_reversals_5s": reversals, "points": len(vals),
            "limit_by_offset": by_offset}


def main(run_dir: Path) -> None:
    meta = json.loads((run_dir / "scenario.json").read_text())
    summary = json.loads((run_dir / "summary.json").read_text())
    slo = float(meta["cfg"]["sloMs"])

    total = Acc()
    per_ep: dict[str, Acc] = defaultdict(Acc)
    buckets: dict[int, Acc] = defaultdict(Acc)
    dropped_b: dict[int, float] = defaultdict(float)
    t0: int | None = None
    dropped = 0.0

    with gzip.open(run_dir / "k6.csv.gz", "rt", newline="") as fh:
        for row in csv.DictReader(fh):
            metric = row["metric_name"]
            if metric not in ("http_req_duration", "dropped_iterations"):
                continue
            ts = int(float(row["timestamp"]))
            t0 = ts if t0 is None else min(t0, ts)
            b = ts
            if metric == "dropped_iterations":
                dropped += float(row["metric_value"])
                dropped_b[b] += float(row["metric_value"])
                continue
            name = row.get("name", "")
            if not name.startswith("/api"):
                continue  # setup / fault-control requests
            total.add(row, slo)
            per_ep[name].add(row, slo)
            buckets[b].add(row, slo)

    duration_s = summary["state"]["testRunDurationMs"] / 1000
    iterations = summary["metrics"].get("iterations", {}).get("values", {}).get("count", 0)
    t0 = t0 or 0
    # Re-bucket per-second data into BUCKET_S windows relative to t0.
    tl: dict[int, Acc] = defaultdict(Acc)
    tl_drop: dict[int, float] = defaultdict(float)
    for ts, acc in buckets.items():
        k = (ts - t0) // BUCKET_S
        t = tl[k]
        t.n += acc.n; t.success += acc.success; t.goodput += acc.goodput; t.timeouts += acc.timeouts
        t.s5xx += acc.s5xx; t.s4xx += acc.s4xx; t.net += acc.net
        t.lat_ok += acc.lat_ok; t.lat_fail += acc.lat_fail; t.lat_all += acc.lat_all
    for ts, v in dropped_b.items():
        tl_drop[(ts - t0) // BUCKET_S] += v

    timeline = []
    for k in range(0, (max(tl) if tl else -1) + 1):
        a = tl[k]
        timeline.append({"t_start_s": k * BUCKET_S, "completed_rps": a.n / BUCKET_S,
                         "dropped_per_s": tl_drop[k] / BUCKET_S,
                         "success_rps": a.success / BUCKET_S, "goodput_rps": a.goodput / BUCKET_S,
                         "timeouts_per_s": a.timeouts / BUCKET_S, "status_5xx_per_s": a.s5xx / BUCKET_S,
                         "success_p50_ms": pct(a.lat_ok, 50), "success_p95_ms": pct(a.lat_ok, 95),
                         "success_p99_ms": pct(a.lat_ok, 99)})

    tot = total.as_dict()
    offered = iterations + dropped
    result = {
        "scenario": meta["scenario"], "description": meta["description"], "schedule": meta["schedule"],
        "config": meta["cfg"], "duration_s": duration_s,
        "offered_iterations": offered, "offered_rps": offered / duration_s,
        "generated_rps": tot["requests"] / duration_s, "dropped_iterations": dropped,
        "success_rps": tot["success"] / duration_s, "goodput_rps": tot["goodput"] / duration_s,
        "goodput_ratio": tot["goodput"] / offered if offered else None,
        "totals": tot,
        "target": meta["cfg"].get("baseUrl"),
        "gateway_rejected": meta.get("gateway_rejected", 0),
        "gateway_upstream_error": meta.get("gateway_upstream_error", 0),
        "endpoints": {k: v.as_dict() for k, v in sorted(per_ep.items())},
        "resources": resource_stats(run_dir / "stats.jsonl"),
        "timeline_bucket_s": BUCKET_S,
        "controller": controller_stats(run_dir / "controller.json", t0),
    }
    if result["controller"]:
        lim = result["controller"]["limit_by_offset"]
        for row in timeline:
            row["limit"] = lim.get(str(row["t_start_s"] - row["t_start_s"] % 5))
    (run_dir / "analysis.json").write_text(json.dumps(result, indent=1))

    with (run_dir / "timeline.csv").open("w", newline="") as fh:
        fields = list(timeline[0].keys()) if timeline else ["t_start_s"]
        if any("limit" in r for r in timeline) and "limit" not in fields:
            fields.append("limit")
        w = csv.DictWriter(fh, fieldnames=fields)
        w.writeheader()
        for r in timeline:
            w.writerow({k: (f"{v:.2f}" if isinstance(v, float) else v) for k, v in r.items()})
    with (run_dir / "endpoints.csv").open("w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["endpoint", "requests", "success", "goodput", "timeouts", "5xx", "4xx_unexpected",
                    "success_p50_ms", "success_p95_ms", "success_p99_ms"])
        for k, v in result["endpoints"].items():
            ls = v["latency_success_ms"]
            w.writerow([k, v["requests"], v["success"], v["goodput"], v["timeouts"], v["status_5xx"],
                        v["status_4xx_unexpected"], fmt(ls["p50"]), fmt(ls["p95"]), fmt(ls["p99"])])

    (run_dir / "report.md").write_text(render(result, timeline))


def render(r: dict, timeline: list[dict]) -> str:
    t = r["totals"]
    d = r["duration_s"]
    la, ls, lf = t["latency_all_ms"], t["latency_success_ms"], t["latency_failed_ms"]
    c = r["config"]
    out = [
        f"## {r['scenario']}", "", r["description"], "",
        f"- Schedule: {r['schedule']}",
        f"- Target: `{r.get('target')}`",
        f"- SLO {c['sloMs']} ms · client timeout {c['timeout']} · nominal capacity {c['capacity']} req/s · "
        f"duration scale {c['scale']} · run {d:.1f} s",
        "", "| Measure | Count | Avg rate (/s) |", "|---|---:|---:|",
        f"| Offered (iterations started + dropped) | {r['offered_iterations']:.0f} | {r['offered_rps']:.1f} |",
        f"| Generated requests | {t['requests']} | {r['generated_rps']:.1f} |",
        f"| Dropped iterations | {r['dropped_iterations']:.0f} | {r['dropped_iterations'] / d:.1f} |",
        f"| Successful | {t['success']} | {t['success'] / d:.1f} |",
        f"| **Goodput** (successful ≤ SLO) | {t['goodput']} | **{r['goodput_rps']:.1f}** |",
        f"| Successful but > SLO | {t['success_slo_violation']} | {t['success_slo_violation'] / d:.1f} |",
        f"| Failed | {t['failed']} | {t['failed'] / d:.1f} |",
        f"| ↳ timeouts | {t['timeouts']} | {t['timeouts'] / d:.1f} |",
        f"| ↳ 5xx | {t['status_5xx']} | {t['status_5xx'] / d:.1f} |",
        f"| ↳ unexpected 4xx | {t['status_4xx_unexpected']} | {t['status_4xx_unexpected'] / d:.1f} |",
        f"| ↳ network errors | {t['network_errors']} | {t['network_errors'] / d:.1f} |",
        f"| Failures produced by FlowShield: rejections (429/503/413…) | {r['gateway_rejected']:.0f} | {r['gateway_rejected'] / d:.1f} |",
        f"| Failures produced by FlowShield: upstream errors (502/504) | {r['gateway_upstream_error']:.0f} | {r['gateway_upstream_error'] / d:.1f} |",
        "", f"Goodput / offered: **{fmt(100 * r['goodput_ratio'] if r['goodput_ratio'] is not None else None)} %**",
        "", "| Client latency (ms) | n | p50 | p95 | p99 | max |", "|---|---:|---:|---:|---:|---:|",
        f"| All | {la['count']} | {fmt(la['p50'])} | {fmt(la['p95'])} | {fmt(la['p99'])} | {fmt(la['max'])} |",
        f"| Successful | {ls['count']} | {fmt(ls['p50'])} | {fmt(ls['p95'])} | {fmt(ls['p99'])} | {fmt(ls['max'])} |",
        f"| Failed | {lf['count']} | {fmt(lf['p50'])} | {fmt(lf['p95'])} | {fmt(lf['p99'])} | {fmt(lf['max'])} |",
    ]
    if len(r["endpoints"]) > 1:
        out += ["", "| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |",
                "|---|---:|---:|---:|---:|---:|---:|"]
        for k, v in r["endpoints"].items():
            out.append(f"| `{k}` | {v['requests']} | {v['success']} | {v['goodput']} | {v['timeouts']} | "
                       f"{v['status_5xx']} | {fmt(v['latency_success_ms']['p95'])} |")
    if r["resources"]:
        out += ["", "| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |", "|---|---:|---:|---:|---:|"]
        for k, v in sorted(r["resources"].items()):
            out.append(f"| {k} | {v['cpu_avg_pct']:.1f} | {v['cpu_max_pct']:.1f} | {v['mem_max_mib']:.0f} | {v['samples']} |")
        out.append("")
        out.append("CPU % is relative to one core (100 % = one full core).")
    ctl = r.get("controller")
    if ctl:
        out += ["", f"Controller ({ctl['algorithm']}/{ctl['mode']}, Prometheus 5 s samples): limit min {ctl['limit_min']:.0f}, "
                f"mean {ctl['limit_mean']:.1f}, max {ctl['limit_max']:.0f}; {ctl['limit_changes_5s']} changes between samples, "
                f"{ctl['direction_reversals_5s']} direction reversals."]
    out += ["", f"<details><summary>Timeline ({r['timeline_bucket_s']} s buckets, by completion time)</summary>", "",
            "| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |",
            "|---:|---:|---:|---:|---:|---:|---:|---:|---:|"]
    for row in timeline:
        lim = row.get("limit")
        out.append(f"| {row['t_start_s']} | {row['completed_rps']:.0f} | {row['success_rps']:.0f} | "
                   f"{row['goodput_rps']:.0f} | {row['timeouts_per_s']:.0f} | {row['status_5xx_per_s']:.0f} | "
                   f"{row['dropped_per_s']:.0f} | {fmt(row['success_p95_ms'], 0)} | {'' if lim is None else f'{lim:.0f}'} |")
    out += ["", "</details>", ""]
    return "\n".join(out)


def summary_row(run_dir: Path, link: str) -> str:
    r = json.loads((run_dir / "analysis.json").read_text())
    t, res = r["totals"], r["resources"]
    ls = t["latency_success_ms"]

    def f(x: float | None) -> str:
        return "–" if x is None else f"{x:.0f}"

    k6 = res.get("k6-bench", {}).get("cpu_max_pct")
    be = res.get("demo-backend", {}).get("cpu_max_pct")
    gw = res.get("gateway", {}).get("cpu_max_pct")
    ratio = 100 * (r["goodput_ratio"] or 0)
    return (f"| [{r['scenario']}]({link}) | {r['offered_rps']:.0f} | {r['generated_rps']:.0f} | "
            f"{r['dropped_iterations']:.0f} | {r['success_rps']:.0f} | {r['goodput_rps']:.0f} | {ratio:.1f} % | "
            f"{t['timeouts']} | {t['status_5xx']} | {r.get('gateway_rejected', 0):.0f} | {f(ls['p50'])} | {f(ls['p99'])} | "
            f"{f(k6)} | {f(be)} | {f(gw)} |")


if __name__ == "__main__":
    if sys.argv[1] == "--summary-row":
        print(summary_row(Path(sys.argv[2]), sys.argv[3]))
    else:
        main(Path(sys.argv[1]))
