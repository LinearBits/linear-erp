import { useState, type FormEvent } from 'react';
import { Activity, RefreshCw } from 'lucide-react';
import {
  Btn,
  Chip,
  EmptyState,
  Field,
  Notice,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  fetchObservabilityInsights,
  fetchPlatformLogLevel,
  fetchPlatformSystemHealth,
  updatePlatformLogLevel,
} from './api/platformApi';
import { invalidateErpResources, useErpResource } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { ErpPanel, StatTile } from './ui';

const LOG_LEVELS = ['debug', 'info', 'warn', 'error'] as const;
const TELEMETRY = [
  ['performance', 'Query performance'],
  ['queries', 'Query insights'],
  ['suggestions', 'Index suggestions'],
] as const;

export function PlatformHealthTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [filter, setFilter] = useState('');
  const health = useErpResource('platform:system-health', fetchPlatformSystemHealth, {
    unscoped: true,
  });
  const logLevel = useErpResource('platform:log-level', fetchPlatformLogLevel, {
    unscoped: true,
  });
  const observability = useErpResource('platform:observability', fetchObservabilityInsights, {
    unscoped: true,
  });

  const jobs = (health.data?.jobs ?? []).filter((j) =>
    !filter.trim() ? true : j.name.toLowerCase().includes(filter.trim().toLowerCase()),
  );

  const handleLogLevel = async (e: FormEvent, lvl: string) => {
    e.preventDefault();
    try {
      await updatePlatformLogLevel(lvl);
      toast.push(`Log level set to ${lvl}`, 'success');
      invalidateErpResources('platform:log-level');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Failed to update log level', 'error');
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-3">
        <StatTile
          label="ERP Database"
          value={String(health.data?.database ?? (health.loading ? '…' : 'ok'))}
          tone={health.data?.database === 'unhealthy' ? 'bad' : 'good'}
        />
        <StatTile
          label="Redis Cache"
          value={String(health.data?.redis ?? (health.loading ? '…' : 'in-memory'))}
        />
        <StatTile label="Background Workers" value={String((health.data?.jobs ?? []).length)} />
      </div>

      <ErpPanel
        title="Background Jobs & Workers"
        actions={
          <div className="flex items-center gap-2">
            <Field label="" dense>
              <TextInput
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder="Filter jobs…"
                className="h-8 w-44"
              />
            </Field>
            <Btn
              size="xs"
              variant="ghost"
              icon={<RefreshCw className="size-3" />}
              onClick={() => invalidateErpResources('platform:system-health')}
            >
              Refresh
            </Btn>
          </div>
        }
      >
        {health.error && (
          <Notice
            className="m-3"
            badge="Error"
            badgeTone="warning"
            title="Could not load system health"
            description={health.error}
          />
        )}
        {health.loading && !health.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : jobs.length === 0 ? (
          <EmptyState icon={<Activity />} title="No background jobs reported" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  <th className="px-3 py-2">Worker</th>
                  <th className="px-3 py-2">Status</th>
                  <th className="px-3 py-2">Health</th>
                  <th className="px-3 py-2">Last Run</th>
                  <th className="px-3 py-2">Last Error</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {jobs.map((job) => (
                  <tr key={job.name} className="hover:bg-panel2/60">
                    <td className="px-3 py-2 font-mono font-medium text-ink">
                      {job.name}
                      {job.critical && (
                        <Chip tone="accent" className="ml-2">
                          critical
                        </Chip>
                      )}
                    </td>
                    <td className="px-3 py-2">
                      <Chip
                        tone={job.panicked ? 'bad' : job.status === 'running' ? 'good' : 'muted'}
                      >
                        {job.panicked ? 'panicked' : job.status}
                      </Chip>
                    </td>
                    <td className="px-3 py-2 text-ink2">{job.health || 'ok'}</td>
                    <td className="px-3 py-2 text-ink3">
                      {job.lastRun ? new Date(job.lastRun).toLocaleString() : '—'}
                    </td>
                    <td className="px-3 py-2 text-bad">{job.lastError || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>

      <div className="grid gap-4 lg:grid-cols-2">
        <ErpPanel title="Runtime Log Level">
          <div className="flex flex-wrap items-center gap-2 p-4">
            {LOG_LEVELS.map((lvl) => (
              <Btn
                key={lvl}
                size="sm"
                variant={logLevel.data?.level?.toLowerCase() === lvl ? 'primary' : 'ghost'}
                icon={<Activity className="size-3.5" />}
                aria-pressed={logLevel.data?.level?.toLowerCase() === lvl}
                {...manageControl(canManage)}
                onClick={(e) => void handleLogLevel(e, lvl)}
              >
                {lvl.toUpperCase()}
              </Btn>
            ))}
          </div>
        </ErpPanel>
        <ErpPanel title="Database Query & Index Telemetry">
          <div className="space-y-3 p-3">
            {observability.loading && !observability.data ? (
              <Skeleton className="h-16 w-full" />
            ) : (
              TELEMETRY.map(([key, label]) => {
                const data = observability.data?.[key];
                return (
                  <details key={key} className="rounded-[var(--radius)] border border-edge p-3">
                    <summary className="cursor-pointer text-sm font-medium text-ink">
                      {label}
                      {data == null && (
                        <span className="ml-2 font-normal text-ink3">{' Unavailable'}</span>
                      )}
                    </summary>
                    {data == null ? (
                      <p className="mt-2 text-sm text-ink2">
                        This telemetry source could not be read.
                      </p>
                    ) : (
                      <pre className="mt-2 max-h-80 overflow-auto font-mono text-xs text-ink2">
                        {JSON.stringify(data, null, 2)}
                      </pre>
                    )}
                  </details>
                );
              })
            )}
          </div>
        </ErpPanel>
      </div>
    </div>
  );
}
