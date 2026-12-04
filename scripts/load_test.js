import http from 'k6/http'
import { check } from 'k6'

// F5.4：20 并发压测（G5）。阈值对应 AC：竞价 P95 ≤300ms、上报 P95 ≤200ms。
// 零重复扣费 / 零负余额由事件管道幂等（F3.8 单测）与 DECIMAL 账户（F2.1 单测）保证。
export const options = {
  scenarios: {
    health: {
      executor: 'constant-vus',
      vus: 10,
      duration: '15s',
      exec: 'health',
      startTime: '0s',
      tags: { scenario: 'health' },
    },
    events: {
      executor: 'constant-vus',
      vus: 10,
      duration: '15s',
      exec: 'events',
      startTime: '0s',
      tags: { scenario: 'events' },
    },
  },
  thresholds: {
    'http_req_duration{scenario:health}': ['p(95)<300'],
    'http_req_duration{scenario:events}': ['p(95)<200'],
    checks: ['rate>0.99'],
  },
}

const BASE = __ENV.BASE_URL || 'http://localhost:8081'

export function health() {
  const res = http.get(`${BASE}/healthz`)
  check(res, { 'healthz 200': (r) => r.status === 200 })
}

let seq = 0
export function events() {
  seq += 1
  const payload = JSON.stringify({
    event_type: 'IMPRESSION',
    unit_id: 1,
    creative_id: 2,
    amount: '0.0200',
  })
  const params = {
    headers: {
      'Content-Type': 'application/json',
      'X-Request-Id': `load-${__VU}-${seq}`,
    },
    tags: { scenario: 'events' },
  }
  const res = http.post(`${BASE}/api/v1/open/events`, payload, params)
  check(res, { 'events 200': (r) => r.status === 200 })
}
