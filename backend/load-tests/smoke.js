import http from 'k6/http';
import { check, sleep } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8081';

export const options = {
  vus: 50,
  duration: '30s',
  thresholds: {
    http_req_duration: ['p(95)<500'],
    http_req_failed: ['rate<0.01'],
  },
};

export default function () {
  const loginRes = http.post(
    `${BASE_URL}/api/v1/public/auth/login`,
    JSON.stringify({
      email: 'load-test@example.com',
      password: 'load-test',
      tenant_workspace: 'noor',
    }),
    { headers: { 'Content-Type': 'application/json' }, tags: { name: 'auth_login' } },
  );
  check(loginRes, {
    'login status 2xx or 401': (r) => (r.status >= 200 && r.status < 300) || r.status === 401,
  });

  const token = loginRes.json('data.access_token') || loginRes.json('access_token') || '';
  const authHeaders = token
    ? { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' }
    : { 'Content-Type': 'application/json' };

  const saleRes = http.post(
    `${BASE_URL}/api/v1/functions/processSaleTransaction`,
    JSON.stringify({ items: [], payments: [] }),
    { headers: authHeaders, tags: { name: 'pos_sale' } },
  );
  check(saleRes, {
    'sale status not 5xx': (r) => r.status < 500,
  });

  const stockRes = http.patch(
    `${BASE_URL}/api/v1/entities/inventory_stock/adj-test`,
    JSON.stringify({ quantity_delta: 0 }),
    { headers: authHeaders, tags: { name: 'inventory_stock' } },
  );
  check(stockRes, {
    'stock status not 5xx': (r) => r.status < 500,
  });

  sleep(0.1);
}
