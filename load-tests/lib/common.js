// Shared configuration, request helpers, metrics and summary output for all
// FlowShield k6 scenarios. All load is generated with open arrival-rate models
// (constant-/ramping-arrival-rate), so offered load does not fall when the
// system under test slows down. This avoids coordinated omission.

import http from 'k6/http';
import { Counter, Trend } from 'k6/metrics';

const env = (k, d) => (__ENV[k] !== undefined && __ENV[k] !== '' ? __ENV[k] : d);

export const cfg = {
  baseUrl: env('BASE_URL', 'http://demo-backend:8000'),   // system under test (backend or gateway)
  adminUrl: env('ADMIN_URL', 'http://demo-backend:8000'), // demo backend fault-injection API
  adminToken: env('ADMIN_TOKEN', ''),
  capacity: Number(env('CAPACITY_RPS', 320)), // nominal capacity of /api/slow
  sloMs: Number(env('SLO_MS', 500)),
  timeout: env('REQUEST_TIMEOUT', '2s'),
  scale: Number(env('DURATION_SCALE', 1)),
  maxVUs: Number(env('MAX_VUS', 3000)),
  resultsDir: env('RESULTS_DIR', '/results'),
};

const timeoutSeconds = parseFloat(cfg.timeout) * (cfg.timeout.endsWith('ms') ? 0.001 : 1);

// Duration helpers: every scenario duration is multiplied by DURATION_SCALE.
export const secs = (s) => Math.max(1, Math.round(s * cfg.scale));
export const dur = (s) => `${secs(s)}s`;
export const rps = (mult) => Math.max(1, Math.round(cfg.capacity * mult));

// Enough VUs that the generator never runs out while every request waits up
// to the client timeout: peak rate × (timeout + margin). Fully pre-allocated
// so that VU allocation during the run cannot cause dropped iterations.
export function vus(peakRps) {
  const n = Math.ceil(peakRps * (timeoutSeconds + 0.5));
  return { preAllocatedVUs: Math.min(n, cfg.maxVUs), maxVUs: Math.min(n, cfg.maxVUs) };
}

// ---- metrics -----------------------------------------------------------------
// A response is a "success" when its status is expected for that endpoint.
// "Goodput" = successes that completed within the SLO.
const m = {
  requests: new Counter('fs_requests'),
  success: new Counter('fs_success'),
  goodput: new Counter('fs_goodput'),
  sloViolations: new Counter('fs_success_slo_violation'),
  failed: new Counter('fs_failed'),
  timeouts: new Counter('fs_timeouts'),
  netErrors: new Counter('fs_network_errors'),
  s5xx: new Counter('fs_status_5xx'),
  s4xx: new Counter('fs_status_4xx_unexpected'),
  // Responses produced by FlowShield itself, identified by its response headers.
  gwRejected: new Counter('fs_gateway_rejected'),       // X-FlowShield-Reject-Reason (429/503/413/...)
  gwUpstreamErr: new Counter('fs_gateway_upstream_error'), // X-FlowShield-Error (502/504)
  latSuccess: new Trend('fs_latency_success', true),
  latFailed: new Trend('fs_latency_failed', true),
};

const TIMEOUT_CODE = 1050; // k6 error code for request timeout

function record(res, expected) {
  const ok = expected.includes(res.status);
  const d = res.timings.duration;
  m.requests.add(1);
  if (ok) {
    m.success.add(1);
    m.latSuccess.add(d);
    if (d <= cfg.sloMs) m.goodput.add(1); else m.sloViolations.add(1);
    return;
  }
  m.failed.add(1);
  m.latFailed.add(d);
  if (res.headers['X-Flowshield-Reject-Reason']) m.gwRejected.add(1, { reason: res.headers['X-Flowshield-Reject-Reason'] });
  else if (res.headers['X-Flowshield-Error']) m.gwUpstreamErr.add(1);
  if (res.error_code === TIMEOUT_CODE) m.timeouts.add(1);
  else if (res.status === 0) m.netErrors.add(1);
  else if (res.status >= 500) m.s5xx.add(1);
  else m.s4xx.add(1);
}

const callbacks = {};
function cb(expected) {
  const key = expected.join(',');
  if (!callbacks[key]) callbacks[key] = http.expectedStatuses(...expected);
  return callbacks[key];
}

export function get(path, name, expected = [200], headers = {}) {
  const res = http.get(cfg.baseUrl + path, {
    timeout: cfg.timeout, tags: { name }, responseCallback: cb(expected), headers,
  });
  record(res, expected);
  return res;
}

export function post(path, body, name, expected, headers = {}) {
  const res = http.post(cfg.baseUrl + path, JSON.stringify(body), {
    timeout: cfg.timeout, tags: { name }, responseCallback: cb(expected),
    headers: Object.assign({ 'Content-Type': 'application/json' }, headers),
  });
  record(res, expected);
  return res;
}

// ---- development-only fault control ------------------------------------------
function admin(method, path, body) {
  const res = http.request(method, cfg.adminUrl + path, body ? JSON.stringify(body) : null, {
    headers: { 'Content-Type': 'application/json', 'X-Admin-Token': cfg.adminToken },
    tags: { name: 'admin' }, timeout: '10s',
  });
  if (res.status !== 200) throw new Error(`admin ${method} ${path} failed: ${res.status} ${res.body}`);
  return res;
}
export const setFaults = (spec) => admin('PUT', '/admin/faults', spec);
export const clearFaults = () => admin('DELETE', '/admin/faults');
export const resetBackend = () => admin('POST', '/admin/reset');

// A k6 scenario that applies faults at fixed points in time (scaled).
// `steps`: [{at: seconds, faults: {...} | null}]
export function faultTimeline(steps) {
  const out = {};
  steps.forEach((s, i) => {
    out[`fault_control_${i}`] = {
      executor: 'shared-iterations', vus: 1, iterations: 1, startTime: s.at === 0 ? '0s' : dur(s.at),
      exec: 'applyFault', env: { FAULT_STEP: JSON.stringify(s.faults) }, maxDuration: '30s',
    };
  });
  return out;
}
export function applyFault() {
  const spec = JSON.parse(__ENV.FAULT_STEP);
  if (spec === null) clearFaults(); else setFaults(spec);
}

// ---- options and summary -----------------------------------------------------
export function baseOptions(scenarios) {
  return {
    scenarios,
    discardResponseBodies: true,
    summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max', 'count'],
    systemTags: ['status', 'error_code', 'expected_response', 'name', 'scenario', 'method'],
    // Never abort on failures: overload runs are *expected* to fail requests.
    thresholds: {},
  };
}

function val(data, metric, field, d = 0) {
  const mm = data.metrics[metric];
  return mm && mm.values[field] !== undefined ? mm.values[field] : d;
}

export function makeSummary(name, description, schedule) {
  return function handleSummary(data) {
    const durS = data.state.testRunDurationMs / 1000;
    const offered = val(data, 'iterations', 'count') + val(data, 'dropped_iterations', 'count');
    const r = (x) => (x / durS).toFixed(1);
    const ms = (metric, f) => val(data, metric, f, NaN).toFixed(1);
    const reqs = val(data, 'fs_requests', 'count');
    const lines = [
      `## Scenario: ${name}`,
      '',
      description,
      '',
      `Schedule: ${schedule}`,
      `Target: ${cfg.baseUrl}`,
      `Config: capacity_rps=${cfg.capacity} slo_ms=${cfg.sloMs} timeout=${cfg.timeout} duration_scale=${cfg.scale}`,
      '',
      '| Metric | Count | Rate (/s, whole run) |',
      '|---|---:|---:|',
      `| Offered iterations (completed + dropped) | ${offered} | ${r(offered)} |`,
      `| Requests sent | ${reqs} | ${r(reqs)} |`,
      `| Dropped iterations (generator could not start) | ${val(data, 'dropped_iterations', 'count')} | ${r(val(data, 'dropped_iterations', 'count'))} |`,
      `| Successful | ${val(data, 'fs_success', 'count')} | ${r(val(data, 'fs_success', 'count'))} |`,
      `| **Goodput** (successful ≤ ${cfg.sloMs} ms) | ${val(data, 'fs_goodput', 'count')} | ${r(val(data, 'fs_goodput', 'count'))} |`,
      `| Successful but > SLO | ${val(data, 'fs_success_slo_violation', 'count')} | ${r(val(data, 'fs_success_slo_violation', 'count'))} |`,
      `| Failed (all) | ${val(data, 'fs_failed', 'count')} | ${r(val(data, 'fs_failed', 'count'))} |`,
      `| ↳ timeouts | ${val(data, 'fs_timeouts', 'count')} | ${r(val(data, 'fs_timeouts', 'count'))} |`,
      `| ↳ 5xx | ${val(data, 'fs_status_5xx', 'count')} | ${r(val(data, 'fs_status_5xx', 'count'))} |`,
      `| ↳ unexpected 4xx | ${val(data, 'fs_status_4xx_unexpected', 'count')} | ${r(val(data, 'fs_status_4xx_unexpected', 'count'))} |`,
      `| ↳ other network errors | ${val(data, 'fs_network_errors', 'count')} | ${r(val(data, 'fs_network_errors', 'count'))} |`,
      `| Of the failures: rejected by FlowShield | ${val(data, 'fs_gateway_rejected', 'count')} | ${r(val(data, 'fs_gateway_rejected', 'count'))} |`,
      `| Of the failures: FlowShield upstream errors (502/504) | ${val(data, 'fs_gateway_upstream_error', 'count')} | ${r(val(data, 'fs_gateway_upstream_error', 'count'))} |`,
      '',
      '| Latency (ms, client-side) | p50 | p95 | p99 | max |',
      '|---|---:|---:|---:|---:|',
      `| All requests | ${ms('http_req_duration', 'med')} | ${ms('http_req_duration', 'p(95)')} | ${ms('http_req_duration', 'p(99)')} | ${ms('http_req_duration', 'max')} |`,
      `| Successful | ${ms('fs_latency_success', 'med')} | ${ms('fs_latency_success', 'p(95)')} | ${ms('fs_latency_success', 'p(99)')} | ${ms('fs_latency_success', 'max')} |`,
      `| Failed | ${ms('fs_latency_failed', 'med')} | ${ms('fs_latency_failed', 'p(95)')} | ${ms('fs_latency_failed', 'p(99)')} | ${ms('fs_latency_failed', 'max')} |`,
      '',
      `Run duration: ${durS.toFixed(1)} s · peak VUs: ${val(data, 'vus_max', 'value')}`,
      '',
    ];
    const meta = { scenario: name, description, schedule, cfg: Object.assign({}, cfg, { adminToken: undefined }),
      gateway_rejected: val(data, 'fs_gateway_rejected', 'count'),
      gateway_upstream_error: val(data, 'fs_gateway_upstream_error', 'count') };
    return {
      stdout: lines.join('\n') + '\n',
      [`${cfg.resultsDir}/summary.json`]: JSON.stringify(data, null, 1),
      [`${cfg.resultsDir}/scenario.json`]: JSON.stringify(meta, null, 1),
      [`${cfg.resultsDir}/k6-summary.md`]: lines.join('\n') + '\n',
    };
  };
}
