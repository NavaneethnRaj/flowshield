// Gradually increasing traffic: 0.25× → 2× nominal capacity.
import { baseOptions, dur, makeSummary, resetBackend, rps, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const start = rps(0.25), peak = rps(2.0);
export const options = baseOptions({
  ramp: {
    executor: 'ramping-arrival-rate', startRate: start, timeUnit: '1s', exec: 'run', ...vus(peak),
    stages: [{ target: peak, duration: dur(120) }, { target: peak, duration: dur(15) }],
  },
});
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export const handleSummary = makeSummary('ramp', 'Gradually increasing traffic from 0.25× to 2× nominal capacity on /api/slow.',
  `ramp ${start}→${peak} req/s over ${dur(120)}, hold ${dur(15)}`);
