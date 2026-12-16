// Default request used by single-endpoint scenarios: /api/slow (50 ms service
// time holding one of DEMO_WORKERS slots → nominal capacity CAPACITY_RPS).
import { get } from './common.js';

export function slowRequest() {
  get('/api/slow', '/api/slow');
}
