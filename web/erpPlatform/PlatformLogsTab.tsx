import { useEffect, useMemo, useState } from 'react';
import { RefreshCwIcon, TerminalIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  LiveButton,
  NoSearchResults,
  Select,
  Sheet,
  TextInput,
} from '@linearbits/sdk/ui';
import { DataTable } from '@erp/components/DataTable';
import { formatDateTime, formatTime } from '@erp/kit/format';
import { CollapsibleDetailSection } from '@erp/components/studio/data/CollapsibleDetailSection';
import { ChartHighlightActions } from '@erp/components/studio/charts/ChartHighlightActions';
import { TimelineChart, type TimelineBucket } from '@erp/components/studio/charts/TimelineChart';
import { useAccountSession } from '@/platform/session/useAccountSession';
import { PlatformLogViews } from './PlatformLogViews';
import {
  DEFAULT_VIEW,
  logSource,
  matchesLogField,
  SEARCH_FIELDS,
  type LogField,
  type LogSource,
  type LogView,
  type WindowOption,
} from './platformLogFilters';
import { fetchPlatformAuditLogs } from './api/platformApi';
import { auditColumns } from './auditColumns';
import { usePlatformRead } from './usePlatformRead';
import { PlatformReadNotice } from './PlatformResults';
import { ErpPanel, Segments } from './ui';

const LIMIT = 200;
type Cursor = { before: string; before_id: string };

function logTone(action: string) {
  if (/delete|fail|error/.test(action)) return 'bad';
  if (/revoke|disable|warn|denied|suspend/.test(action)) return 'warn';
  return /create|approve/.test(action) ? 'good' : 'default';
}

function sinceIso(win: WindowOption): string | undefined {
  const now = Date.now();
  if (win === '15m') return new Date(now - 15 * 60_000).toISOString();
  if (win === '1h') return new Date(now - 60 * 60_000).toISOString();
  if (win === '24h') return new Date(now - 24 * 60 * 60_000).toISOString();
  return undefined;
}

function bucketPlatformLogs(
  rows: readonly {
    readonly created_at?: string | undefined;
    readonly action?: string | undefined;
  }[],
  bucketCount = 24,
): TimelineBucket[] {
  const stamped: { ms: number; kind: 'ok' | 'warn' | 'err' }[] = [];
  for (const row of rows) {
    if (!row.created_at) continue;
    const ms = new Date(row.created_at).getTime();
    if (!Number.isFinite(ms)) continue;
    const action = String(row.action ?? '').toLowerCase();
    const tone = logTone(action);
    const kind = tone === 'bad' ? 'err' : tone === 'warn' ? 'warn' : 'ok';
    stamped.push({ ms, kind });
  }
  if (stamped.length === 0) return [];
  const min = Math.min(...stamped.map((s) => s.ms));
  const max = Math.max(...stamped.map((s) => s.ms));
  const span = Math.max(max - min, 60_000);
  const count = Math.max(4, Math.min(bucketCount, stamped.length));
  const buckets = Array.from({ length: count }, (_, i) => ({
    timestamp: min + (span / count) * i,
    success: 0,
    warning: 0,
    error: 0,
  }));
  for (const entry of stamped) {
    const idx = Math.min(count - 1, Math.floor(((entry.ms - min) / span) * count));
    const slot = buckets[idx]!;
    if (entry.kind === 'err') slot.error += 1;
    else if (entry.kind === 'warn') slot.warning += 1;
    else slot.success += 1;
  }
  return buckets;
}

export function PlatformLogsTab({ tenantId }: { tenantId?: string | undefined } = {}) {
  const { accountId } = useAccountSession();
  return (
    <LogWorkspace
      key={JSON.stringify([accountId, tenantId])}
      tenantId={tenantId}
      accountId={accountId}
    />
  );
}

function LogWorkspace({
  tenantId,
  accountId,
}: {
  tenantId?: string | undefined;
  accountId: string | null;
}) {
  const [windowOpt, setWindowOpt] = useState<WindowOption>(DEFAULT_VIEW.window);
  const [source, setSource] = useState<LogSource>(DEFAULT_VIEW.source);
  const [field, setField] = useState<LogField>(DEFAULT_VIEW.field);
  const [query, setQuery] = useState(DEFAULT_VIEW.query);
  const [live, setLive] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [cursors, setCursors] = useState<readonly Cursor[]>([]);
  const [selectedRange, setSelectedRange] = useState<readonly [number, number] | null>(null);
  const cursor = cursors.at(-1);
  const logs = usePlatformRead(
    `platform:logs-console:${tenantId ?? ''}:${windowOpt}${cursor ? ':' + JSON.stringify(cursor) : ''}`,
    (signal) =>
      fetchPlatformAuditLogs(
        { tenantId, limit: LIMIT, since: sinceIso(windowOpt), ...cursor },
        signal,
      ),
  );
  const last = logs.data?.at(-1);
  const next =
    logs.data?.length === LIMIT && last?.id && last.created_at && last.id !== cursor?.before_id
      ? { before: last.created_at, before_id: last.id }
      : null;
  const selected = logs.data?.find(
    (row) => row.id === selectedId && (!tenantId || row.tenant_id === tenantId),
  );
  useEffect(() => {
    if (selectedId && !selected) setSelectedId(null);
  }, [selectedId, selected]);

  // `logs` is a new object every render; its `reload` is stable, so typing in
  // the filter does not keep restarting (and postponing) the poll.
  const reloadLogs = logs.reload;

  const scopedRows = useMemo(
    () => (logs.data ?? []).filter((row) => !tenantId || row.tenant_id === tenantId),
    [logs.data, tenantId],
  );
  const counts = useMemo(() => {
    const users = scopedRows.filter((row) => logSource(row) === 'user').length;
    return { all: scopedRows.length, user: users, system: scopedRows.length - users };
  }, [scopedRows]);
  const baseFiltered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return scopedRows.filter(
      (row) =>
        (source === 'all' || logSource(row) === source) && matchesLogField(row, field, needle),
    );
  }, [scopedRows, field, source, query]);

  function openView(view: LogView) {
    setWindowOpt(view.window);
    setField(view.field);
    setSource(view.source);
    setQuery(view.query);
    setSelectedRange(null);
    setCursors([]);
  }

  const timelineBuckets = useMemo(() => bucketPlatformLogs(baseFiltered), [baseFiltered]);
  const bucketWidthMs =
    timelineBuckets.length >= 2
      ? Math.max(1, timelineBuckets[1]!.timestamp - timelineBuckets[0]!.timestamp)
      : 60_000;

  const filtered = useMemo(() => {
    if (!selectedRange) return baseFiltered;
    const [start, end] = selectedRange;
    const lastBucketTs = timelineBuckets.at(-1)?.timestamp;
    const upperBound = end + bucketWidthMs;
    const inclusiveUpper = lastBucketTs !== undefined && end >= lastBucketTs;
    return baseFiltered.filter((row) => {
      if (!row.created_at) return false;
      const ms = new Date(row.created_at).getTime();
      if (!Number.isFinite(ms) || ms < start) return false;
      return inclusiveUpper ? ms <= upperBound : ms < upperBound;
    });
  }, [baseFiltered, selectedRange, timelineBuckets, bucketWidthMs]);

  return (
    <div className="grid min-w-0 items-start gap-3 lg:grid-cols-[minmax(10rem,13rem)_minmax(0,1fr)]">
      <PlatformLogViews
        tenantId={tenantId}
        accountId={accountId}
        view={{ window: windowOpt, source, field, query }}
        onOpen={openView}
        onSource={(value) => {
          setSource(value);
          setSelectedRange(null);
        }}
        counts={logs.data ? counts : null}
      />
      <ErpPanel
        title="Platform logs"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments<WindowOption>
              label="Log window"
              value={windowOpt}
              onChange={(nextWindow) => {
                setCursors([]);
                setSelectedRange(null);
                setWindowOpt(nextWindow);
              }}
              options={[
                { value: '15m', label: '15m' },
                { value: '1h', label: '1h' },
                { value: '24h', label: '24h' },
                { value: 'all', label: 'All' },
              ]}
            />
            <LiveButton
              live={live && !cursor}
              label={live ? 'Live (5s)' : 'Auto-tail'}
              intervalMs={5000}
              refreshOnStart={false}
              onRefresh={reloadLogs}
              onToggle={(nextLive) => {
                setCursors([]);
                setLive(nextLive);
              }}
            />
            <Btn
              size="xs"
              variant="ghost"
              icon={<RefreshCwIcon className="size-3" />}
              onClick={logs.reload}
              loading={logs.loading}
            >
              Refresh
            </Btn>
          </div>
        }
      >
        <div className="flex flex-wrap items-center gap-2 border-b border-edge px-3 py-2">
          <Select
            id="platform-logs-search-field"
            name="search-field"
            aria-label="Search field"
            className="h-8 w-auto"
            options={SEARCH_FIELDS}
            value={field}
            onChange={(event) => {
              setField(event.target.value as LogField);
              setSelectedRange(null);
            }}
          />
          <TextInput
            id="platform-logs-query"
            name="log-query"
            type="search"
            aria-label="Filter log events"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setSelectedRange(null);
            }}
            placeholder={field === 'any' ? 'Filter action, entity, actor…' : 'Search this field…'}
            className="h-8 min-w-0 flex-1 basis-36"
          />
        </div>
        <PlatformReadNotice read={logs} label="log events" />
        {timelineBuckets.length > 0 && (
          <div className="space-y-2 border-b border-edge px-3 py-2.5">
            <TimelineChart
              data={timelineBuckets}
              ariaLabel="Platform log volume timeline"
              onSelectRange={(startMs, endMs) => setSelectedRange([startMs, endMs])}
            />
            {selectedRange && (
              <ChartHighlightActions
                start={formatTime(selectedRange[0], { seconds: true })}
                end={formatTime(selectedRange[1] + bucketWidthMs, { seconds: true })}
                onClear={() => setSelectedRange(null)}
                actions={[
                  {
                    id: 'clear-range',
                    label: 'Show full window',
                    onSelect: ({ clear }) => clear(),
                  },
                ]}
              />
            )}
          </div>
        )}
        {!logs.data ? null : filtered.length === 0 ? (
          query.trim() || selectedRange || source !== 'all' ? (
            <div className="p-3">
              <NoSearchResults
                searchString={query}
                label="No matching log events"
                description={
                  !query.trim() && selectedRange
                    ? 'No log events fall inside the selected time range.'
                    : undefined
                }
                onResetFilter={() => {
                  setQuery('');
                  setField('any');
                  setSource('all');
                  setSelectedRange(null);
                }}
              />
            </div>
          ) : (
            <EmptyState
              icon={<TerminalIcon />}
              title={tenantId ? 'No matching log events' : 'No log events in this window'}
              hint={
                next
                  ? 'Check older events or adjust the filters.'
                  : 'Try another time window or adjust the filters.'
              }
            />
          )
        ) : (
          <div className="erp-directory erp-directory--logs">
            <DataTable
              label="Platform events"
              columns={auditColumns(({ id }) => setSelectedId(id), logTone)}
              rows={filtered}
              rowKey={(row) => row.id}
              empty={{ title: 'No log events in this window' }}
              onRowActivate={({ id }) => setSelectedId(id)}
            />
          </div>
        )}
        {(logs.data || cursor) && (
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2">
            {logs.data && (
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {filtered.length} of {scopedRows.length} loaded events
              </span>
            )}
            <div className="flex items-center gap-1">
              {cursor && (
                <Btn
                  variant="quiet"
                  size="sm"
                  onClick={() => setCursors((current) => current.slice(0, -1))}
                >
                  Newer events
                </Btn>
              )}
              {next && (
                <Btn
                  variant="quiet"
                  size="sm"
                  onClick={() => {
                    setLive(false);
                    setCursors((current) => [...current, next]);
                  }}
                >
                  Older events
                </Btn>
              )}
            </div>
          </footer>
        )}
      </ErpPanel>

      <Sheet
        open={!!selected}
        onClose={() => setSelectedId(null)}
        title={selected?.action || 'Log entry'}
        subtitle={formatDateTime(selected?.created_at, { seconds: true }) || undefined}
      >
        {selected && (
          <div className="erp-platform-details space-y-3">
            <CollapsibleDetailSection title="Event metadata" defaultOpen>
              <dl className="erp-platform-fields px-4 pt-1">
                <div>
                  <dt>Actor</dt>
                  <dd>{selected.actor_email || selected.user_id || 'System'}</dd>
                </div>
                <div>
                  <dt>Tenant</dt>
                  <dd>{selected.tenant_id || 'Platform'}</dd>
                </div>
                <div>
                  <dt>Entity</dt>
                  <dd>
                    {[selected.entity_name, selected.entity_id].filter(Boolean).join(' · ') || '—'}
                  </dd>
                </div>
                <div>
                  <dt>Event ID</dt>
                  <dd>{selected.id}</dd>
                </div>
              </dl>
            </CollapsibleDetailSection>
            {selected.action && (
              <Btn
                size="sm"
                variant="quiet"
                onClick={() => {
                  setField('action');
                  setSelectedRange(null);
                  setQuery(selected.action ?? '');
                  setSelectedId(null);
                }}
              >
                Filter by action
              </Btn>
            )}
            <CollapsibleDetailSection title="Raw JSON payload" defaultOpen>
              <pre
                tabIndex={0}
                aria-label="Event payload"
                className="mx-4 max-h-[50dvh] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-xs whitespace-pre-wrap text-ink"
              >
                {JSON.stringify(selected, null, 2)}
              </pre>
            </CollapsibleDetailSection>
          </div>
        )}
      </Sheet>
    </div>
  );
}
