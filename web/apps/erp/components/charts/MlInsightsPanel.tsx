import { SparklesIcon } from 'lucide-react';
import { Link, useInRouterContext } from 'react-router-dom';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';

export interface MlTaskSummary {
  readonly task: string;
  readonly row_count: number;
  readonly avg_score?: number | null;
  readonly max_score?: number | null;
  readonly latest_value?: number | null;
  readonly latest_at?: string | null;
}

const LABELS: Readonly<Record<string, string>> = {
  'anomaly.ap_anomaly': 'AP bill anomalies',
  'churn.customer_churn': 'Customer churn risk',
  'forecast.demand': 'Demand forecast',
  'forecast.cashflow': 'Cashflow forecast',
  'hr.attrition': 'Attrition risk',
};

function labelForTask(task: string): string {
  return LABELS[task] ?? task.replaceAll('.', ' · ').replaceAll('_', ' ');
}

function AssistantLink() {
  const inRouter = useInRouterContext();
  const cls = cn(chromeText.xs, 'font-medium text-[var(--eh-ink,var(--ink))] hover:underline');
  return inRouter ? (
    <Link to="/erp/overview/assistant" className={cls}>
      Ask Assistant
    </Link>
  ) : (
    <a href="/erp/overview/assistant" className={cls}>
      Ask Assistant
    </a>
  );
}

/**
 * Compact optional card surfacing scored predictions from `erp.ml_predictions`
 * (`GET /api/v1/ai/predictions/summary`). Renders nothing when the workspace
 * has no matching predictions so screens stay calm and uncluttered.
 */
export function MlInsightsPanel({
  taskPrefixes,
  title = 'ML insights',
  className,
}: {
  readonly taskPrefixes?: readonly string[] | undefined;
  readonly title?: string | undefined;
  readonly className?: string | undefined;
}) {
  const query = useErpResource<readonly MlTaskSummary[]>(
    'ai:predictions:summary',
    async (signal) => {
      const data = unwrapData<{ tasks?: MlTaskSummary[] }>(
        await erpRequest('/api/v1/ai/predictions/summary', { signal }),
      );
      return Array.isArray(data?.tasks) ? data.tasks : [];
    },
  );

  const tasks = (query.data ?? []).filter((item) =>
    !taskPrefixes || taskPrefixes.length === 0
      ? true
      : taskPrefixes.some((prefix) => item.task.startsWith(prefix)),
  );

  if (query.loading || query.error || tasks.length === 0) return null;

  return (
    <section
      aria-label={title}
      className={cn(
        'flex flex-col gap-2 rounded-[var(--radius-lg)] border border-edge bg-panel p-3.5',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5">
          <SparklesIcon aria-hidden="true" className="size-4 text-[var(--eh-ink,var(--ink))]" />
          <h3 className="m-0 text-sm font-semibold text-ink">{title}</h3>
          <Chip tone="muted" icon={null}>
            {tasks.length} active
          </Chip>
        </div>
        <AssistantLink />
      </div>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {tasks.slice(0, 6).map((item) => {
          const maxScore = typeof item.max_score === 'number' ? item.max_score : null;
          const pct =
            maxScore !== null ? Math.round(Math.max(0, Math.min(1, maxScore)) * 100) : null;
          const tone =
            pct !== null && pct >= 80 ? 'bad' : pct !== null && pct >= 55 ? 'warn' : 'muted';
          return (
            <div
              key={item.task}
              className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/50 p-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <span className={cn(chromeText.xs, 'truncate font-medium text-ink')}>
                  {labelForTask(item.task)}
                </span>
                {pct !== null && (
                  <Chip tone={tone} icon={null}>
                    peak {pct}%
                  </Chip>
                )}
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className={cn(chromeText.tight, 'text-ink3 tabular-nums')}>
                  {item.row_count} scored record{item.row_count === 1 ? '' : 's'}
                </span>
                {typeof item.avg_score === 'number' && (
                  <span className={cn(chromeText.tight, 'text-ink2 tabular-nums')}>
                    avg {Math.round(item.avg_score * 100)}%
                  </span>
                )}
              </div>
              {pct !== null && (
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-panel">
                  <div
                    className={cn(
                      'h-full rounded-full transition-[width] motion-reduce:transition-none',
                      tone === 'bad'
                        ? 'bg-bad'
                        : tone === 'warn'
                          ? 'bg-warn'
                          : 'bg-[var(--eh-ink,var(--ink))]',
                    )}
                    style={{ width: `${pct}%` }}
                  />
                </div>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
