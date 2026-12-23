import { useEffect, useState } from 'react';
import { RefreshCwIcon } from 'lucide-react';
import { Btn, Chip, cn, focusRing, Sheet, TextInput, useToast } from '@linearbits/sdk/ui';
import { PlatformReadNotice, PlatformResults } from './PlatformResults';
import { usePlatformRead } from './usePlatformRead';
import {
  fetchObservabilityInsights,
  fetchPlatformLogLevel,
  fetchPlatformSystemHealth,
  updatePlatformLogLevel,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { ErpPanel, Segments, StatTile } from './ui';

const LOG_LEVELS = ['debug', 'info', 'warn', 'error'] as const;
const TELEMETRY = [
  ['performance', 'Query performance'],
  ['queries', 'Query insights'],
  ['suggestions', 'Index suggestions'],
] as const;

type Worker = NonNullable<Awaited<ReturnType<typeof fetchPlatformSystemHealth>>['jobs']>[number];
type Filter = 'all' | 'attention';

function serviceTone(status?: string) {
  if (!status) return 'neutral';
  if (/^(healthy|ok|up|running|connected)$/i.test(status)) return 'good';
  if (/^(down|failed|unhealthy|error|panicked|offline|disconnected)$/i.test(status)) return 'bad';
  if (/^(degraded|warn|warning|slow)$/i.test(status)) return 'warn';
  return 'neutral';
}

function needsAttention(job: Worker) {
  return !!(
    job.panicked ||
    job.lastError ||
    [job.health, job.status].some((value) => {
      const tone = serviceTone(value);
      return tone === 'bad' || tone === 'warn';
    })
  );
}

function displayTime(value?: string) {
  if (!value) return '—';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function WorkerStatus({ job }: { job: Worker }) {
  const tone = job.panicked ? 'bad' : serviceTone(job.status);
  return (
    <Chip tone={tone === 'neutral' ? 'muted' : tone}>
      {job.panicked ? 'panicked' : job.status || 'Unknown'}
    </Chip>
  );
}

export function PlatformHealthTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [filter, setFilter] = useState('');
  const [mode, setMode] = useState<Filter>('all');
  const [worker, setWorker] = useState<string | null>(null);
  const [updating, setUpdating] = useState<string | null>(null);
  const health = usePlatformRead('platform:system-health', fetchPlatformSystemHealth);
  const logLevel = usePlatformRead('platform:log-level', fetchPlatformLogLevel);
  const observability = usePlatformRead('platform:observability', fetchObservabilityInsights);
  const all = health.data?.jobs;
  const attention = all?.filter(needsAttention);
  const search = filter.trim().toLowerCase();
  const jobs = ((mode === 'attention' ? attention : all) ?? []).filter((job) =>
    [job.name, job.status, job.health, job.lastError].some((value) =>
      value?.toLowerCase().includes(search),
    ),
  );
  const selected = all?.find((job) => job.name === worker);
  useEffect(() => {
    if (worker && !selected) setWorker(null);
  }, [worker, selected]);
  const unavailable = health.loading && !health.error ? '…' : 'Unavailable';
  const activeFilter = mode !== 'all' || !!search;

  const handleLogLevel = async (lvl: string) => {
    if (
      !canManage ||
      updating ||
      !logLevel.data ||
      logLevel.loading ||
      logLevel.data.level?.toLowerCase() === lvl
    )
      return;
    setUpdating(lvl);
    try {
      await updatePlatformLogLevel(lvl);
      toast.push(`Log level set to ${lvl}`, 'success');
      invalidateErpResources('platform:log-level');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Failed to update log level', 'error');
    } finally {
      setUpdating(null);
    }
  };

  return (
    <div className="min-w-0 space-y-4">
      <dl className="erp-platform-figures" aria-label="Service health">
        <StatTile
          label="System"
          value={health.data?.status || unavailable}
          tone={serviceTone(health.data?.status)}
        />
        <StatTile
          label="Database"
          value={health.data?.database || unavailable}
          tone={serviceTone(health.data?.database)}
        />
        <StatTile
          label="Redis"
          value={health.data?.redis || unavailable}
          tone={serviceTone(health.data?.redis)}
        />
        <StatTile
          label="Background Workers"
          value={all ? String(all.length) : '—'}
          hint={attention?.length ? `Needs attention · ${attention.length}` : undefined}
          tone={attention?.length ? 'warn' : 'neutral'}
        />
      </dl>
      <ErpPanel
        title="Background Jobs & Workers"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments<Filter>
              label="Worker status"
              value={mode}
              onChange={setMode}
              options={[
                { value: 'all', label: 'All' },
                { value: 'attention', label: 'Needs attention' },
              ]}
            />
            <TextInput
              type="search"
              aria-label="Filter jobs"
              placeholder="Filter jobs…"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              className="max-w-52"
            />
            <Btn
              size="xs"
              variant="quiet"
              icon={<RefreshCwIcon className="size-3" />}
              loading={health.loading || logLevel.loading || observability.loading}
              onClick={() => {
                health.reload();
                logLevel.reload();
                observability.reload();
              }}
            >
              Refresh
            </Btn>
          </div>
        }
      >
        <PlatformResults
          key={JSON.stringify([mode, filter])}
          read={health}
          rows={jobs}
          label="background jobs"
          onClear={
            activeFilter
              ? () => {
                  setMode('all');
                  setFilter('');
                }
              : undefined
          }
          empty={activeFilter ? 'No workers match this filter' : 'No background jobs reported'}
        >
          {(visible) => (
            <div className="overflow-x-auto">
              <table
                aria-label="Background jobs"
                className="erp-directory erp-directory--jobs w-full text-left text-xs"
              >
                <thead className="border-b border-edge bg-panel2 text-ink3">
                  <tr>
                    {['Worker', 'Status', 'Health', 'Last run', 'Last error'].map((name) => (
                      <th scope="col" key={name} className="px-3 py-2">
                        {name}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {visible.map((job) => (
                    <tr
                      key={job.name}
                      onClick={() => setWorker(job.name)}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-2">
                        <div className="flex items-center gap-1.5">
                          <button
                            tabIndex={0}
                            type="button"
                            className={cn(focusRing, 'erp-directory-trigger')}
                            aria-label={`Inspect worker ${job.name}`}
                            aria-haspopup="dialog"
                          >
                            {job.name}
                          </button>
                          {job.critical && <Chip tone="warn">Critical</Chip>}
                        </div>
                      </td>
                      <td className="px-3 py-2">
                        <WorkerStatus job={job} />
                      </td>
                      <td className="px-3 py-2 text-ink2">{job.health || '—'}</td>
                      <td className="px-3 py-2 text-ink3">{displayTime(job.lastRun)}</td>
                      <td className="px-3 py-2 text-bad">
                        <span className="line-clamp-2">{job.lastError || '—'}</span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </PlatformResults>
      </ErpPanel>
      <Sheet
        open={!!selected}
        onClose={() => setWorker(null)}
        title={selected?.name || 'Worker'}
        subtitle="Background worker"
      >
        {selected && (
          <div className="erp-platform-details space-y-4">
            <dl className="erp-platform-fields">
              <div>
                <dt>Status</dt>
                <dd>
                  <WorkerStatus job={selected} />
                </dd>
              </div>
              <div>
                <dt>Health</dt>
                <dd>{selected.health || 'Unavailable'}</dd>
              </div>
              <div>
                <dt>Started</dt>
                <dd>{displayTime(selected.startedAt)}</dd>
              </div>
              <div>
                <dt>Last run</dt>
                <dd>{displayTime(selected.lastRun)}</dd>
              </div>
              <div>
                <dt>Critical</dt>
                <dd>{selected.critical === undefined ? '—' : selected.critical ? 'Yes' : 'No'}</dd>
              </div>
            </dl>
            <div>
              <h3 className="text-sm font-medium text-ink">Last error</h3>
              <pre
                tabIndex={0}
                className="mt-2 max-h-[45dvh] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-xs whitespace-pre-wrap text-ink"
              >
                {selected.lastError || 'No error reported'}
              </pre>
            </div>
            <Btn variant="quiet" size="sm" loading={health.loading} onClick={health.reload}>
              Refresh worker
            </Btn>
          </div>
        )}
      </Sheet>
      <div className="grid gap-4 lg:grid-cols-2">
        <ErpPanel title="Runtime Log Level">
          <PlatformReadNotice read={logLevel} label="runtime log level" />
          {logLevel.data && (
            <div
              role="group"
              aria-label="Log level"
              className="flex flex-wrap items-center gap-2 p-4"
            >
              {LOG_LEVELS.map((lvl) => {
                const active = logLevel.data?.level?.toLowerCase() === lvl;
                return (
                  <Btn
                    key={lvl}
                    size="sm"
                    variant={active ? 'primary' : 'ghost'}
                    loading={updating === lvl}
                    aria-pressed={active}
                    {...manageControl(canManage, !!updating || logLevel.loading || active)}
                    onClick={() => void handleLogLevel(lvl)}
                  >
                    {lvl.toUpperCase()}
                  </Btn>
                );
              })}
            </div>
          )}
        </ErpPanel>
        <ErpPanel title="Database Query & Index Telemetry">
          <PlatformReadNotice read={observability} label="telemetry" />
          {observability.data && (
            <div className="divide-y divide-edge">
              {TELEMETRY.map(([key, label]) => {
                const data = observability.data?.[key];
                return (
                  <details key={key} className="p-3">
                    <summary className="cursor-pointer text-sm font-medium text-ink">
                      {label}
                      <span className="ml-2 text-xs font-normal text-ink3">
                        {data == null ? 'Unavailable' : Array.isArray(data) ? data.length : ''}
                      </span>
                    </summary>
                    {data == null ? (
                      <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-ink2">
                        This telemetry source could not be read.
                        <Btn
                          size="xs"
                          variant="quiet"
                          loading={observability.loading}
                          onClick={observability.reload}
                        >
                          Retry telemetry
                        </Btn>
                      </div>
                    ) : Array.isArray(data) && !data.length ? (
                      <p className="mt-2 text-xs text-ink2">No entries reported</p>
                    ) : (
                      <pre
                        tabIndex={0}
                        aria-label={label}
                        className="mt-2 max-h-80 overflow-auto font-mono text-xs whitespace-pre-wrap text-ink2"
                      >
                        {JSON.stringify(data, null, 2)}
                      </pre>
                    )}
                  </details>
                );
              })}
            </div>
          )}
        </ErpPanel>
      </div>
    </div>
  );
}
