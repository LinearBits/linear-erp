import { useEffect, useState } from 'react';
import { RefreshCwIcon } from 'lucide-react';
import { Btn, Chip, Sheet, TextInput, useToast } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { humanize } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { formatRelativeTimestamp } from '@erp/components/TimestampInfo';
import { runPlatformJob, type PlatformBackup } from './api/platformOpsApi';
import { PlatformMetricsPanel } from './PlatformMetricsPanel';
import { PlatformOperationsPanel } from './PlatformOperationsPanel';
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
import { DirectoryTrigger, ErpPanel, Segments, StatTile } from './ui';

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
  return formatDateTime(value) || value;
}

function nextRun(job: Worker) {
  return job.onHold ? 'On hold until somebody starts it' : displayTime(job.nextRun);
}

const RUN_RESULTS: Readonly<Record<string, string>> = {
  ok: 'Finished',
  failed: 'Failed',
  running: 'Running now',
  interrupted: 'Stopped by a restart, will run again',
};

function runResult(job: Worker) {
  const result = RUN_RESULTS[job.lastResult ?? ''] ?? '—';
  return job.lastResult === 'failed' && (job.attempts ?? 0) > 1
    ? `${result} after ${job.attempts} tries`
    : result;
}

function WorkerStatus({ job }: { job: Worker }) {
  const tone = job.panicked ? 'bad' : serviceTone(job.status);
  return (
    <Chip tone={tone === 'neutral' ? 'muted' : tone}>
      {job.panicked ? 'Crashed' : humanize(job.status || 'Unknown')}
    </Chip>
  );
}

function BackupTile({ backup }: { backup: PlatformBackup }) {
  const { lastGoodAt, lastError, late, location, readBack } = backup;
  const checked = readBack ? 'Read back after it was made' : 'Not restored to check it';
  const hint = lastError
    ? `The last try failed: ${lastError}`
    : lastGoodAt
      ? [checked, location].filter(Boolean).join(' · ')
      : 'No backup has reported to this server, so its age is not known';
  return (
    <StatTile
      label="Newest good backup"
      value={lastGoodAt ? formatRelativeTimestamp(new Date(lastGoodAt)) : 'Unknown'}
      hint={hint}
      tone={late ? 'bad' : lastGoodAt && !lastError ? 'good' : 'warn'}
    />
  );
}

export function PlatformHealthTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [filter, setFilter] = useState('');
  const [mode, setMode] = useState<Filter>('all');
  const [worker, setWorker] = useState<string | null>(null);
  const [updating, setUpdating] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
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
      toast.push(`Log level is now ${lvl}`, 'success');
      invalidateErpResources('platform:log-level');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not change the log level', 'error');
    } finally {
      setUpdating(null);
    }
  };

  const handleRun = async (job: Worker) => {
    if (!canManage || starting) return;
    setStarting(true);
    try {
      await runPlatformJob(job.name);
      toast.push(`${job.name} started. Refresh to see how it ended.`, 'success');
      invalidateErpResources('platform:system-health');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not start the job', 'error');
    } finally {
      setStarting(false);
    }
  };

  const jobColumns: readonly DataTableColumn<Worker>[] = [
    {
      key: 'worker',
      header: 'Worker',
      wrap: true,
      render: (job) => (
        <div className="flex items-center gap-1.5">
          <DirectoryTrigger label={`Inspect worker ${job.name}`} onOpen={() => setWorker(job.name)}>
            {job.name}
          </DirectoryTrigger>
          {job.critical && <Chip tone="warn">Critical</Chip>}
        </div>
      ),
    },
    { key: 'status', header: 'Status', render: (job) => <WorkerStatus job={job} /> },
    { key: 'health', header: 'Health', render: (job) => humanize(job.health || '—') },
    { key: 'last_run', header: 'Last run', render: (job) => displayTime(job.lastRun) },
    { key: 'next_run', header: 'Next run', render: nextRun },
    {
      key: 'last_error',
      header: 'Last error',
      wrap: true,
      render: (job) => (
        <span className={job.lastError ? 'line-clamp-2 text-bad' : undefined}>
          {job.lastError || '—'}
        </span>
      ),
    },
  ];

  return (
    <div className="min-w-0 space-y-4">
      <dl className="erp-platform-figures" aria-label="Service health">
        <StatTile
          label="System"
          value={humanize(health.data?.status || unavailable)}
          tone={serviceTone(health.data?.status)}
        />
        <StatTile
          label="Database"
          value={humanize(health.data?.database || unavailable)}
          tone={serviceTone(health.data?.database)}
        />
        <StatTile
          label="Redis"
          value={humanize(health.data?.redis || unavailable)}
          tone={serviceTone(health.data?.redis)}
        />
        <StatTile
          label="Background workers"
          value={all ? String(all.length) : '—'}
          hint={attention?.length ? `Needs attention · ${attention.length}` : undefined}
          tone={attention?.length ? 'warn' : 'neutral'}
        />
        {health.data?.operations?.backup && <BackupTile backup={health.data.operations.backup} />}
      </dl>
      {health.data?.operations && <PlatformOperationsPanel operations={health.data.operations} />}
      <PlatformMetricsPanel />
      <ErpPanel
        title="Background jobs"
        actions={
          <div className="flex flex-wrap items-center justify-end gap-2">
            <div className="shrink-0">
              <Segments<Filter>
                label="Worker status"
                value={mode}
                onChange={setMode}
                options={[
                  { value: 'all', label: 'All' },
                  { value: 'attention', label: 'Needs attention' },
                ]}
              />
            </div>
            <TextInput
              type="search"
              aria-label="Filter jobs"
              placeholder="Filter jobs…"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              className="w-44 max-w-full sm:w-52"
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
                invalidateErpResources('platform:metrics-summary');
              }}
            >
              Refresh
            </Btn>
          </div>
        }
      >
        <PlatformResults
          resetKey={JSON.stringify([mode, filter])}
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
            <div className="erp-directory erp-directory--jobs">
              <DataTable
                label="Background jobs"
                columns={jobColumns}
                rows={visible}
                rowKey={(job) => job.name}
                empty={{ title: 'No background jobs reported' }}
                onRowActivate={(job) => setWorker(job.name)}
              />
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
                <dd>{humanize(selected.health || 'Unavailable')}</dd>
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
                <dt>Last result</dt>
                <dd>{runResult(selected)}</dd>
              </div>
              <div>
                <dt>Last success</dt>
                <dd>{displayTime(selected.lastSuccess)}</dd>
              </div>
              <div>
                <dt>Next run</dt>
                <dd>{nextRun(selected)}</dd>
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
                className="mt-2 max-h-[45dvh] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-[12px] whitespace-pre-wrap text-ink"
              >
                {selected.lastError || 'No error reported'}
              </pre>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {selected.canRun && (
                <Btn
                  size="sm"
                  loading={starting}
                  {...manageControl(canManage, starting || selected.lastResult === 'running')}
                  onClick={() => void handleRun(selected)}
                >
                  Run now
                </Btn>
              )}
              <Btn variant="quiet" size="sm" loading={health.loading} onClick={health.reload}>
                Refresh worker
              </Btn>
            </div>
          </div>
        )}
      </Sheet>
      <div className="grid gap-4 lg:grid-cols-2">
        <ErpPanel title="Log level">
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
                    {humanize(lvl)}
                  </Btn>
                );
              })}
            </div>
          )}
        </ErpPanel>
        <ErpPanel title="Database queries and indexes">
          <PlatformReadNotice read={observability} label="telemetry" />
          {observability.data && (
            <div className="divide-y divide-edge">
              {TELEMETRY.map(([key, label]) => {
                const data = observability.data?.[key];
                return (
                  <details key={key} className="p-3">
                    <summary className="cursor-pointer text-sm font-medium text-ink">
                      {label}
                      <span className="ms-2 text-[12px] font-normal text-ink3">
                        {data == null ? 'Unavailable' : Array.isArray(data) ? data.length : ''}
                      </span>
                    </summary>
                    {data == null ? (
                      <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-[12px] text-ink2">
                        {key === 'performance'
                          ? 'Query statistics (pg_stat_statements) are not enabled on this database.'
                          : 'This telemetry source could not be read.'}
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
                      <p className="mt-2 text-[12px] text-ink2">No entries reported</p>
                    ) : (
                      <pre
                        tabIndex={0}
                        aria-label={label}
                        className="mt-2 max-h-80 overflow-auto font-mono text-[12px] whitespace-pre-wrap text-ink2"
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
