// Mixed workload: weighted mix of all endpoint types, ramping 0.3× → 2×.
import { baseOptions, dur, get, makeSummary, post, resetBackend, rps, vus } from '../lib/common.js';

const MIX = [
  [0.40, () => get('/api/light', '/api/light')],
  [0.20, () => get('/api/slow', '/api/slow')],
  [0.10, () => get('/api/cpu', '/api/cpu')],
  [0.10, () => get('/api/db', '/api/db')],
  [0.08, () => get('/api/external', '/api/external')],
  [0.05, () => get('/api/contention', '/api/contention')],
  [0.05, () => post('/api/bookings', { event_id: 1 + Math.floor(Math.random() * 100), quantity: 1 },
                    '/api/bookings', [201, 200, 409])], // 409 sold_out is a valid business answer
  [0.02, () => get(`/api/bookings/events/${1 + Math.floor(Math.random() * 100)}`, '/api/bookings/events/{id}')],
];

const start = rps(0.3), peak = rps(2.0);
export const options = baseOptions({
  mixed: {
    executor: 'ramping-arrival-rate', startRate: start, timeUnit: '1s', exec: 'run', ...vus(peak),
    stages: [{ target: start, duration: dur(20) }, { target: peak, duration: dur(120) }, { target: peak, duration: dur(20) }],
  },
});
export function setup() { resetBackend(); }
export function run() {
  let x = Math.random();
  for (const [w, fn] of MIX) {
    if (x < w) { fn(); return; }
    x -= w;
  }
  MIX[0][1]();
}
export const handleSummary = makeSummary('mixed',
  'Mixed workload (40% light, 20% slow, 10% cpu, 10% db, 8% external, 5% contention, 5% booking writes, 2% booking reads).',
  `${start} req/s for ${dur(20)}, ramp to ${peak} req/s over ${dur(120)}, hold ${dur(20)}`);
