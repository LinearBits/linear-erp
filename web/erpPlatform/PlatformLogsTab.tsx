import { useEffect, useMemo, useState } from 'react';
import { RefreshCwIcon, TerminalIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  LiveButton,
  NoSearchResults,
  Sheet,
  TextInput,
} from '@linearbits/sdk/ui';
import { CollapsibleDetailSection } from '@erp/components/studio/data/CollapsibleDetailSection';
import { ChartHighlightActions } from '@erp/components/studio/charts/ChartHighlightActions';
import { TimelineChart, type TimelineBucket } from '@erp/components/studio/charts/TimelineChart';
import { fetchPlatformAuditLogs } from './api/platformApi';
import { usePlatformRead } from './usePlatformRead';
import { PlatformReadNotice } from './PlatformResults';
import { ErpPanel, Segments } from './ui';

type WindowOption = '15m' | '1h' | '24h' | 'all';
const LIMIT = 200;
type Cursor = { before: string; before_id: string };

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
    const kind =
      action.includes('delete') || action.includes('fail') || action.includes('error')
        ? 'err'
        : action.includes('revoke') || action.includes('disable') || action.includes('warn')
          ? 'warn'
          : 'ok';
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
  const [windowOpt, setWindowOpt] = useState<WindowOption>('24h');
  const [query, setQuery] = useState('');
  const [live, setLive] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [cursors, setCursors] = useState<readonly Cursor[]>([]);
  const [selectedRange, setSelectedRange] = useState<readonly [number, number] | null>(null);
  const cursor = cursors.at(-1);
  const logs = usePlatformRead(
    `platform:logs-console:${windowOpt}${cursor ? ':' + JSON.stringify(cursor) : ''}`,
    (signal) =>
      fetchPlatformAuditLogs({ limit: LIMIT, since: sinceIso(windowOpt), ...cursor }, signal),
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

  const baseFiltered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (logs.data ?? []).filter((row) => {
      if (tenantId && row.tenant_id !== tenantId) return false;
      if (!q) return true;
      return [
        row.action,
        row.entity_name,
        row.entity_id,
        row.actor_email,
        row.tenant_id,
        row.user_id,
      ].some((v) =>
        String(v ?? '')
          .toLowerCase()
          .includes(q),
      );
    });
  }, [logs.data, query, tenantId]);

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
    <div className="space-y-4">
      <ErpPanel
        title="Live Platform Logs Console"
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
            <TextInput
              type="search"
              aria-label="Filter log events"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter action, entity, actor…"
              className="h-8 w-52"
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
                start={new Date(selectedRange[0]).toLocaleTimeString()}
                end={new Date(selectedRange[1] + bucketWidthMs).toLocaleTimeString()}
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
          query.trim() || selectedRange ? (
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
          <div
            className="max-h-[34rem] overflow-auto"
            tabIndex={0}
            role="region"
            aria-label="Platform logs stream"
          >
            <table
              aria-label="Platform events"
              className="erp-directory erp-directory--logs w-full text-left font-mono text-xs"
            >
              <thead className="sticky top-0 border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  <th scope="col" className="px-3 py-2">
                    Timestamp
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Action
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Entity
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Actor
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Tenant
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {filtered.map((row) => {
                  const action = String(row.action ?? 'event');
                  const tone =
                    action.includes('delete') || action.includes('fail')
                      ? 'bad'
                      : action.includes('create') || action.includes('approve')
                        ? 'good'
                        : 'default';
                  return (
                    <tr
                      key={row.id}
                      onClick={() => setSelectedId(row.id)}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-1.5 whitespace-nowrap text-ink3">
                        {row.created_at ? new Date(row.created_at).toLocaleString() : '—'}
                      </td>
                      <td className="px-3 py-1.5">
                        <button
                          tabIndex={0}
                          type="button"
                          className={cn(focusRing, 'erp-directory-trigger')}
                          aria-label={`Inspect ${action} ${row.id}`}
                          aria-haspopup="dialog"
                        >
                          <Chip tone={tone}>{action}</Chip>
                        </button>
                      </td>
                      <td className="px-3 py-1.5 text-ink">
                        {row.entity_name || '—'}
                        {row.entity_id ? `:${row.entity_id.slice(0, 8)}` : ''}
                      </td>
                      <td className="px-3 py-1.5 text-ink2">
                        {row.actor_email || row.user_id || 'system'}
                      </td>
                      <td className="px-3 py-1.5 text-ink3">{row.tenant_id || 'platform'}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
        {(logs.data || cursor) && (
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2">
            {logs.data && (
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {filtered.length} of {logs.data.length} loaded events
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
        subtitle={selected?.created_at ? new Date(selected.created_at).toLocaleString() : undefined}
      >
        {selected && (
          <div className="erp-platform-details space-y-3">
            <CollapsibleDetailSection title="Event metadata" defaultOpen>
              <dl className="erp-platform-fields px-4 pt-1">
                <div>
                  <dt>Actor</dt>
                  <dd>{selected.actor_email || selected.user_id || 'system'}</dd>
                </div>
                <div>
                  <dt>Tenant</dt>
                  <dd>{selected.tenant_id || 'platform'}</dd>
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
