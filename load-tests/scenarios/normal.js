// Normal traffic: 50 % of nominal capacity, constant arrival rate.
import { baseOptions, dur, makeSummary, resetBackend, rps, vus } from '../lib/common.js';
import { slowRequest } from '../lib/slow.js';

const R = rps(0.5);
export const options = baseOptions({
  normal: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(60), exec: 'run', ...vus(R) },
});
export function setup() { resetBackend(); }
export function run() { slowRequest(); }
export const handleSummary = makeSummary('normal', 'Normal traffic at 0.5× nominal capacity on /api/slow.',
  `constant ${R} req/s for ${dur(60)}`);
