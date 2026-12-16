// Backend degradation: steady 0.7× load; at t=30 s the backend slows down 2.5×
// (effective capacity ≈ 0.4×) for 60 s, then recovers.
import { applyFault, baseOptions, dur, faultTimeline, makeSummary, resetBackend, rps, secs, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const R = rps(0.7);
export const options = baseOptions(Object.assign({
  load: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(150), exec: 'run', ...vus(R) },
}, faultTimeline([{ at: 30, faults: { latency_multiplier: 2.5, duration_s: secs(60) } }])));
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export { applyFault };
export const handleSummary = makeSummary('degradation',
  'Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.',
  `constant ${R} req/s for ${dur(150)}; slowdown ×2.5 from t=${secs(30)}s for ${secs(60)}s`);
