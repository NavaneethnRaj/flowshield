// Sudden spike: 0.5× → 3× within 2 s, hold, drop back, observe recovery.
import { baseOptions, dur, makeSummary, resetBackend, rps, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const base = rps(0.5), peak = rps(3.0);
export const options = baseOptions({
  spike: {
    executor: 'ramping-arrival-rate', startRate: base, timeUnit: '1s', exec: 'run', ...vus(peak),
    stages: [
      { target: base, duration: dur(30) },
      { target: peak, duration: '2s' },
      { target: peak, duration: dur(30) },
      { target: base, duration: '2s' },
      { target: base, duration: dur(60) },
    ],
  },
});
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export const handleSummary = makeSummary('spike', 'Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.',
  `${base} req/s ${dur(30)} → ${peak} req/s (2 s ramp) for ${dur(30)} → ${base} req/s for ${dur(60)}`);
