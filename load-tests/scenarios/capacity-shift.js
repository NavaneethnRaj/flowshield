// Capacity shift: constant 1.5× nominal load while backend capacity changes.
//   t=0–50 s    worker exhaustion: 4 of 16 workers   (capacity ≈ 80 req/s)
//   t=50–110 s  full capacity                        (≈ 320 req/s)
//   t=110–170 s slowdown ×2.5, 16 workers            (≈ 128 req/s)
//   t=170–220 s full capacity                        (≈ 320 req/s)
// An adaptive controller must find each regime without prior knowledge.
import { applyFault, baseOptions, dur, faultTimeline, makeSummary, resetBackend, rps, secs, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const R = rps(1.5);
export const options = baseOptions(Object.assign({
  load: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(220), exec: 'run', ...vus(R) },
}, faultTimeline([
  { at: 0, faults: { worker_capacity_factor: 0.25, duration_s: secs(50) } },
  { at: 110, faults: { latency_multiplier: 2.5, duration_s: secs(60) } },
])));
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export { applyFault };
export const handleSummary = makeSummary('capacity-shift',
  'Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).',
  `constant ${R} req/s for ${dur(220)}; workers×0.25 t=0–${secs(50)}s; latency×2.5 t=${secs(110)}–${secs(170)}s`);
