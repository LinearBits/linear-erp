// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformMetricsSummary } from './api/platformApi';

const summary: PlatformMetricsSummary = {
  collected_at: '2026-12-29T03:00:00Z',
  http_requests_total: 1000,
  http_5xx_total: 2,
  http_4xx_total: 18,
  http_in_flight: 3,
  http_p95_ms: 85,
  http_p99_ms: 190,
  top_slow_routes: [
    { method: 'GET', path: '/api/v1/reports', count: 40, avg_ms: 120, p95_ms: 210, errors_5xx: 1 },
  ],
  db_queries_total: 4200,
  db_query_errors_total: 0,
  db_p95_ms: 24,
  audit_submitted: 500,
  audit_dropped: 0,
  audit_written: 500,
  audit_failed: 0,
  audit_queue_depth: 1,
  audit_queue_capacity: 1000,
  job_failures_total: 1,
  workflow_failures_total: 0,
  webhook_failures_total: 2,
  domain_events_total: 320,
  ws_clients: 12,
  event_bus_backpressure: 0,
  redis_ready: true,
  business_sales_total: 140,
  business_returns_total: 4,
  business_payments_received_total: 120,
  goroutines: 48,
  resident_memory_bytes: 128 * 1024 * 1024,
};

vi.mock('./usePlatformRead', () => ({
  usePlatformRead: () => ({
    data: summary,
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));

import { PlatformMetricsPanel } from './PlatformMetricsPanel';

afterEach(cleanup);

describe('PlatformMetricsPanel', () => {
  it('renders SLO metrics, failure breakdown chart, and top slow routes', () => {
    render(<PlatformMetricsPanel />);
    expect(screen.getByText('Metrics & SLO')).toBeTruthy();
    expect(screen.getByText('85 ms')).toBeTruthy();
    expect(screen.getByText('0.20%')).toBeTruthy();
    expect(screen.getByText('24 ms')).toBeTruthy();
    expect(screen.getByText('/api/v1/reports')).toBeTruthy();
    expect(screen.getByText('48 goroutines')).toBeTruthy();
  });
});
