// Sustained overload: 2× nominal capacity.
import { baseOptions, dur, makeSummary, resetBackend, rps, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const R = rps(2.0);
export const options = baseOptions({
  overload: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(90), exec: 'run', ...vus(R) },
});
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export const handleSummary = makeSummary('overload', 'Sustained overload at 2× nominal capacity on /api/slow.',
  `constant ${R} req/s for ${dur(90)}`);
