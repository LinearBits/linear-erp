import { ActivityIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { StackedBarChart } from '@erp/components/charts/StackedBarChart';
import { fetchPlatformMetricsSummary } from './api/platformApi';
import { usePlatformRead } from './usePlatformRead';
import { PlatformReadNotice } from './PlatformResults';
import { ErpPanel, StatTile } from './ui';

function fmtMs(value: number | undefined): string {
  if (!Number.isFinite(value ?? NaN)) return '—';
  return `${Math.round(value ?? 0)} ms`;
}

function fmtBytes(bytes: number | undefined): string {
  if (!Number.isFinite(bytes ?? NaN) || (bytes ?? 0) <= 0) return '—';
  return `${Math.round((bytes ?? 0) / (1024 * 1024))} MB`;
}

/**
 * Live Metrics & SLO panel for `/admin/erp`, backed by the structured JSON
 * `getPlatformMetricsSummary` operator function (no raw `/metrics` bearer needed).
 */
export function PlatformMetricsPanel() {
  const metrics = usePlatformRead('platform:metrics-summary', fetchPlatformMetricsSummary);
  const m = metrics.data;
  const errRate =
    m && m.http_requests_total > 0 ? (m.http_5xx_total / m.http_requests_total) * 100 : 0;

  return (
    <ErpPanel
      title="Metrics & SLO"
      actions={
        m?.collected_at ? (
          <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}>
            <ActivityIcon aria-hidden="true" className="size-3.5" />
            Live snapshot
          </span>
        ) : undefined
      }
    >
      <PlatformReadNotice read={metrics} label="runtime metrics" />
      {m && (
        <div className="space-y-4 p-4">
          <dl className="erp-platform-figures" aria-label="SLO metrics">
            <StatTile
              label="HTTP p95 / p99"
              value={fmtMs(m.http_p95_ms)}
              hint={`p99 ${fmtMs(m.http_p99_ms)} · ${m.http_in_flight} in flight`}
              tone={m.http_p95_ms > 500 ? 'bad' : m.http_p95_ms > 200 ? 'warn' : 'good'}
            />
            <StatTile
              label="HTTP 5xx rate"
              value={`${errRate.toFixed(2)}%`}
              hint={`${m.http_5xx_total} of ${m.http_requests_total} requests`}
              tone={errRate >= 1 ? 'bad' : errRate > 0 ? 'warn' : 'good'}
            />
            <StatTile
              label="DB p95"
              value={fmtMs(m.db_p95_ms)}
              hint={`${m.db_query_errors_total} errors / ${m.db_queries_total} queries`}
              tone={m.db_p95_ms > 200 ? 'bad' : m.db_p95_ms > 80 ? 'warn' : 'good'}
            />
            <StatTile
              label="Audit queue"
              value={`${Math.round(m.audit_queue_depth)}/${Math.round(m.audit_queue_capacity)}`}
              hint={`${m.audit_dropped} dropped · ${m.audit_failed} failed`}
              tone={m.audit_dropped > 0 ? 'bad' : m.audit_failed > 0 ? 'warn' : 'good'}
            />
            <StatTile
              label="Runtime"
              value={`${Math.round(m.goroutines)} goroutines`}
              hint={`RSS ${fmtBytes(m.resident_memory_bytes)} · ${Math.round(m.ws_clients)} WS`}
              tone="neutral"
            />
          </dl>

          <div className="grid gap-4 lg:grid-cols-2">
            <div className="rounded-[var(--radius)] border border-edge bg-panel2/40 p-3">
              <StackedBarChart
                title="Failure & throughput signals"
                description="Aggregate counters across HTTP, jobs, workflows, webhooks, and business events."
                categories={['HTTP status', 'Async failures', 'Business events']}
                formatValue={(v) => v.toLocaleString()}
                series={[
                  {
                    id: 'primary',
                    label: '2xx/3xx · Sales · Jobs',
                    color: 'var(--good, #3ecf8e)',
                    values: [
                      Math.max(0, m.http_requests_total - m.http_4xx_total - m.http_5xx_total),
                      m.job_failures_total,
                      m.business_sales_total,
                    ],
                  },
                  {
                    id: 'secondary',
                    label: '4xx · Workflows · Payments',
                    color: 'var(--warn, #d97706)',
                    values: [
                      m.http_4xx_total,
                      m.workflow_failures_total,
                      m.business_payments_received_total,
                    ],
                  },
                  {
                    id: 'errors',
                    label: '5xx · Webhooks · Returns',
                    color: 'var(--bad, #dc2626)',
                    values: [m.http_5xx_total, m.webhook_failures_total, m.business_returns_total],
                  },
                ]}
              />
            </div>

            <div className="rounded-[var(--radius)] border border-edge bg-panel2/40 p-3">
              <h4 className={cn(chromeText.xs, 'm-0 mb-2 font-medium text-ink2')}>
                Top slow routes
              </h4>
              {!m.top_slow_routes || m.top_slow_routes.length === 0 ? (
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  No route latency samples recorded yet.
                </p>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full border-collapse text-left text-xs">
                    <thead>
                      <tr className="border-b border-edge text-ink3">
                        <th scope="col" className="py-1 pr-2 font-medium">
                          Route
                        </th>
                        <th scope="col" className="py-1 px-2 text-right font-medium">
                          p95
                        </th>
                        <th scope="col" className="py-1 px-2 text-right font-medium">
                          Count
                        </th>
                        <th scope="col" className="py-1 pl-2 text-right font-medium">
                          5xx
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-edge/60">
                      {m.top_slow_routes.slice(0, 8).map((r) => (
                        <tr key={`${r.method} ${r.path}`}>
                          <td className="py-1.5 pr-2 font-mono text-ink">
                            <span className="mr-1.5 text-ink3">{r.method}</span>
                            {r.path}
                          </td>
                          <td className="py-1.5 px-2 text-right tabular-nums text-ink">
                            {fmtMs(r.p95_ms)}
                          </td>
                          <td className="py-1.5 px-2 text-right tabular-nums text-ink2">
                            {r.count.toLocaleString()}
                          </td>
                          <td className="py-1.5 pl-2 text-right tabular-nums">
                            {r.errors_5xx > 0 ? (
                              <Chip tone="bad">{r.errors_5xx}</Chip>
                            ) : (
                              <span className="text-ink3">0</span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </ErpPanel>
  );
}
