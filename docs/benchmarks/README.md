# Benchmarks

Results are produced by `make benchmark` (all scenarios), `make benchmark-quick` and
`make benchmark-repeat` into `results/<UTC timestamp>-<label>/`. Each run directory has a
`REPORT.md`. The environment, scenarios and metric definitions are described in
[`../architecture/09-simulation-environment.md`](../architecture/09-simulation-environment.md).

Phase 1 baseline results (backend **without** FlowShield) are linked from the
[Phase 1 completion report](../phases/phase-1-completion.md).

Methodology, reference environment and proposed targets are defined in
[`../architecture/08-performance-objectives.md`](../architecture/08-performance-objectives.md).

Rules:

- Each run lives in `results/<UTC timestamp>-<label>/` with `REPORT.md`, `metadata.md` and
  one directory per scenario (k6 `summary.json`, `analysis.json`, `timeline.csv`,
  `endpoints.csv`, `stats.jsonl`, `k6-stdout.txt`). Per-request `k6.csv.gz` stays local (git-ignored).
- Reports include successful, rejected and failed requests, with their latencies kept
  separate as well as combined.
- No result is quoted anywhere in the repository without a link to its raw data.
