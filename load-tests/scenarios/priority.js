// Two workload classes under 2× overload: half "interactive", half "batch",
// identified by an X-Workload header (the benchmark gateway config maps it to
// workloads; see configs/bench/phase4-workloads.yaml). Without workloads the
// gateway treats both the same; with them, interactive has priority.
import { baseOptions, dur, get, makeSummary, resetBackend, rps, vus } from '../lib/common.js';

const rate = rps(2.0);
export const options = baseOptions({
  priority: { executor: 'constant-arrival-rate', rate, timeUnit: '1s', duration: dur(120), exec: 'run', ...vus(rate) },
});
export function setup() { resetBackend(); }
export function run() {
  const cls = Math.random() < 0.5 ? 'interactive' : 'batch';
  // The name must start with /api: the analyser counts only application requests.
  get('/api/slow', `/api/slow (${cls})`, [200], { 'X-Workload': cls });
}
export const handleSummary = makeSummary('priority',
  'Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.',
  `${rate} req/s for ${dur(120)}`);
