// Micro-bursts: 4 s at 0.5× capacity, then 1 s at 2.5×, repeated. The
// average load (0.9×) is below capacity; only the bursts exceed it. A
// bounded queue should absorb them instead of rejecting.
import { baseOptions, makeSummary, resetBackend, rps, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const low = rps(0.5), high = rps(2.5);
const stages = [];
for (let i = 0; i < 24; i++) {
  stages.push({ target: low, duration: '100ms' }, { target: low, duration: '3900ms' },
              { target: high, duration: '100ms' }, { target: high, duration: '900ms' });
}
export const options = baseOptions({
  burst: { executor: 'ramping-arrival-rate', startRate: low, timeUnit: '1s', exec: 'run', ...vus(high), stages },
});
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export const handleSummary = makeSummary('burst',
  'Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).',
  `24 cycles of ${low} req/s (4 s) / ${high} req/s (1 s), 120 s total`);
