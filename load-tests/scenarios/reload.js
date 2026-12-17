// Configuration reload under load (Phase 5): steady traffic well below
// capacity while the control plane publishes new versions and the gateway
// swaps its configuration. Every request must succeed: a reload must never
// drop, fail or reject a request. Run by scripts/control-plane-test.sh.
import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE_URL || 'http://gateway:8080';
const RATE = Number(__ENV.RELOAD_RPS || 100);
const DURATION = __ENV.RELOAD_DURATION || '45s';

export const options = {
  scenarios: {
    steady: { executor: 'constant-arrival-rate', rate: RATE, timeUnit: '1s', duration: DURATION,
              preAllocatedVUs: 20, maxVUs: 200 },
  },
  thresholds: {
    'checks': ['rate==1'],             // every response is a 200
    'http_req_failed': ['rate==0'],
  },
  summaryTrendStats: ['avg', 'p(50)', 'p(95)', 'p(99)', 'max'],
};

export default function () {
  const r = http.get(`${BASE}/api/light`, { timeout: '5s', tags: { name: '/api/light' } });
  check(r, { 'status 200': (x) => x.status === 200 });
}
