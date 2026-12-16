// Gateway overhead: constant, comfortably sub-capacity load on a cheap endpoint.
// Run once against the backend directly and once through the gateway; the
// latency difference is the gateway's added latency at this rate.
import { baseOptions, dur, get, makeSummary, resetBackend, vus } from '../lib/common.js';

const R = Number(__ENV.OVERHEAD_RPS || 500);
export const options = baseOptions({
  overhead: { executor: 'constant-arrival-rate', rate: R, timeUnit: '1s', duration: dur(60), exec: 'run', ...vus(R) },
});
export function setup() { resetBackend(); }
export function run() { get('/api/light', '/api/light'); }
export const handleSummary = makeSummary('overhead', `Overhead: constant ${R} req/s on /api/light (2 ms service time), well below capacity.`,
  `constant ${R} req/s for ${dur(60)}`);
