// Failure and recovery: steady 0.5× load with two incidents:
//   t=30 s  temporary unavailability for 30 s (all requests 503)
//   t=90 s  resource exhaustion: 75 % of workers lost for 30 s (capacity 0.25× < load 0.5×)
import { applyFault, baseOptions, dur, faultTimeline, makeSummary, resetBackend, rps, secs, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const R = rps(0.5);
export const options = baseOptions(Object.assign({
  load: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(180), exec: 'run', ...vus(R) },
}, faultTimeline([
  { at: 30, faults: { unavailable: true, duration_s: secs(30) } },
  { at: 90, faults: { worker_capacity_factor: 0.25, duration_s: secs(30) } },
])));
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export { applyFault };
export const handleSummary = makeSummary('recovery',
  'Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.',
  `constant ${R} req/s for ${dur(180)}; unavailable t=${secs(30)}–${secs(60)}s; workers×0.25 t=${secs(90)}–${secs(120)}s`);
