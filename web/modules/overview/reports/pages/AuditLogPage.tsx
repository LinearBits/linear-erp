import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  DownloadIcon,
  ScrollTextIcon,
  SearchIcon,
} from 'lucide-react';
import { announce, Btn, chromeText, cn, LiveButton } from '@linearbits/sdk/ui';
import { csvFileName, toCsv } from '@erp/kit/csv';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import {
  KpiRow,
  LoadFailed as LoadFailedPanel,
  noMatchesEmpty,
  SearchField,
} from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { useFocusRescue } from '@erp/components/focusRescue';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { TimelineChart, type TimelineBucket } from '@erp/components/studio/charts/TimelineChart';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import {
  AUDIT_PAGE_SIZE,
  loadAuditCounts,
  loadAuditExport,
  loadAuditPage,
  type AuditQuery,
} from '../lib/data';
import {
  AUDIT_CSV_HEADER,
  AUDIT_PERIODS,
  AUDIT_VIEWS,
  auditCsvRows,
  auditText as text,
  DEFAULT_AUDIT_PERIOD,
  isAuditPeriod,
  isAuditView,
  recordTypeLabel,
  type AuditPeriod,
  type AuditView,
} from '../lib/auditLog';
import { auditColumns } from '../components/AuditParts';
import { Notice } from '../components/ReportParts';
import { useQueryPatch, type QueryPatch } from '../hooks/useReportParams';
import { useWideScreen } from '../hooks/useWideScreen';
import { EntryInspector, EntrySheet } from './AuditEntrySheet';

const COUNTED_VIEWS: ReadonlySet<AuditView> = new Set(['all', 'update', 'failed', 'serious']);

function isCountedView(view: AuditView): view is 'all' | 'update' | 'failed' | 'serious' {
  return COUNTED_VIEWS.has(view);
}

const NOTHING_RECORDED = 'Nothing recorded in this period';

const rowKeyOf = (row: ErpRecord, index: number) => text(row['id']) || String(index);

/**
 * `/erp/reports/audit-log`: who did what to which record, with every change's
 * before and after. `?record=` opens an entry: beside the log on wide screens
 * (the inspector can be hidden), in a sheet on narrow ones. `j`/`k` move a
 * cursor over the entries and Enter opens one.
 */
export default function AuditLogPage() {
  const [params, update] = useQueryPatch();
  const rawView = params.get('view');
  const view: AuditView = isAuditView(rawView) ? rawView : 'all';
  const rawPeriod = params.get('period');
  const period: AuditPeriod = isAuditPeriod(rawPeriod) ? rawPeriod : DEFAULT_AUDIT_PERIOD;
  const q = params.get('q') ?? '';
  const page = Math.max(1, Number.parseInt(params.get('page') ?? '1', 10) || 1);
  const openId = params.get('record');
  const [draft, setDraft] = useState(q);
  const [draftOf, setDraftOf] = useState(q);
  if (draftOf !== q) {
    setDraftOf(q);
    setDraft(q);
  }
  const [exportNote, setExportNote] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);
  const [exactTimes, setExactTimes] = useScreenPref<boolean>('exactTimes', false);
  const [inspectorOpen, setInspectorOpen] = useScreenPref<boolean>('inspector', true);
  const [live, setLive] = useState(false);
  const showKpis = useErpPrefsSlice((p) => p.showKpis);
  const wide = useWideScreen();
  const user = text(params.get('user'));
  const entity = text(params.get('entity'));
  const item = entity ? text(params.get('item')) : '';
  const filters = { user, entity, item, q };
  const query: AuditQuery = { view, period, page, ...filters };
  const scopeKey = JSON.stringify([user, entity, item]);

  const list = useErpResource(
    `reports:audit:list:${view}:${period}:${page}:${scopeKey}:${q}`,
    (signal) => loadAuditPage(query, new Date(), signal),
  );
  const counts = useErpResource(`reports:audit:counts:${period}:${scopeKey}:${q}`, (signal) =>
    loadAuditCounts(period, new Date(), signal, filters),
  );

  /** A new filter starts again from the newest page. */
  const refilter: QueryPatch = (patch, how) => update({ ...patch, page: null }, how);
  const openEntry = (row: ErpRecord) => {
    const id = text(row['id']);
    if (id) update({ record: id });
  };
  const clearSearch = () => refilter({ q: null, view: null, user: null, entity: null, item: null });

  const columns = auditColumns(exactTimes, new Date());

  const filterKey = `${view}:${period}:${scopeKey}:${q}`;
  const total = list.data?.total ?? 0;
  const items = list.data?.items ?? [];
  const [seenTotal, setSeenTotal] = useState({ of: filterKey, total: 0 });
  if (list.data && (seenTotal.of !== filterKey || seenTotal.total !== total)) {
    setSeenTotal({ of: filterKey, total });
  }
  const pagedTotal = list.data ? total : seenTotal.of === filterKey ? seenTotal.total : 0;
  const firstRow = pagedTotal === 0 ? 0 : (page - 1) * AUDIT_PAGE_SIZE + 1;
  const lastRow = Math.min(
    pagedTotal,
    (page - 1) * AUDIT_PAGE_SIZE + (list.data ? items.length : AUDIT_PAGE_SIZE),
  );
  const hasNext = page * AUDIT_PAGE_SIZE < pagedTotal;
  useEffect(() => {
    if (!list.data || list.loading) return;
    const lastPage = Math.max(1, Math.ceil(total / AUDIT_PAGE_SIZE));
    if (page > lastPage) update({ page: lastPage === 1 ? null : String(lastPage) });
  }, [list.data, list.loading, page, total, update]);
  const pagerRef = useRef<HTMLElement>(null);
  const armPager = useFocusRescue(pagerRef);
  const turnPage = (next: number) => {
    update({ page: next <= 1 ? null : String(next) }, { push: true });
    armPager();
  };
  const narrowed = Boolean(q || user || entity) || view !== 'all';
  const periodLabel = AUDIT_PERIODS.find((p) => p.value === period)?.label ?? '';
  const viewLabel = view === 'all' ? '' : (AUDIT_VIEWS.find((v) => v.value === view)?.label ?? '');
  const scope = [
    periodLabel,
    viewLabel,
    q && `“${q}”`,
    user && `User ${user}`,
    entity && recordTypeLabel(entity),
    item,
  ]
    .filter(Boolean)
    .join(' · ');
  const noMatches = noMatchesEmpty({
    query: q,
    onClear: clearSearch,
    title: q ? undefined : 'No entries match',
    hint: 'Clear the filters or pick another view.',
  });
  const cursor = useListCursor(items, rowKeyOf, { onOpen: openEntry });

  const spokenFor = useRef(filterKey);
  const outcome = !list.data
    ? null
    : total > 0
      ? countOf(total, 'entry', 'entries')
      : narrowed
        ? noMatches.title
        : NOTHING_RECORDED;
  useEffect(() => {
    if (outcome === null || spokenFor.current === filterKey) return;
    spokenFor.current = filterKey;
    announce(outcome);
  }, [outcome, filterKey]);

  const viewOptions: SegmentOption<AuditView>[] = AUDIT_VIEWS.map((v) => ({
    value: v.value,
    label: v.label,
    count: counts.data && isCountedView(v.value) ? counts.data[v.value] : undefined,
    tone: 'tone' in v ? v.tone : undefined,
  }));

  const onSearch = (event: FormEvent) => {
    event.preventDefault();
    refilter({ q: draft.trim() || null });
  };

  const exportCsv = async () => {
    setExporting(true);
    setExportNote(null);
    try {
      const data = await loadAuditExport(query, new Date());
      downloadBlob(
        csvFileName('Audit log'),
        new Blob([toCsv([...AUDIT_CSV_HEADER], auditCsvRows(data.items))], {
          type: 'text/csv;charset=utf-8',
        }),
      );
      setExportNote(
        data.truncated
          ? `Downloaded the newest ${formatCount(data.items.length)} of ${countOf(data.total, 'entry', 'entries')}. Narrow the period or filters for the rest.`
          : `Downloaded ${countOf(data.items.length, 'entry', 'entries')}.`,
      );
    } catch (err) {
      setExportNote(err instanceof Error && err.message ? err.message : 'The download failed.');
    } finally {
      setExporting(false);
    }
  };

  const reload = () => {
    list.reload();
    counts.reload();
  };
  const rawItems = list.data?.items;
  const timelineBuckets = useMemo<TimelineBucket[]>(() => {
    const stamped: { ms: number; kind: 'ok' | 'warn' | 'err' }[] = [];
    for (const row of rawItems ?? []) {
      const raw = text(row['created_at'] ?? row['timestamp']);
      if (!raw) continue;
      const ms = new Date(raw).getTime();
      if (!Number.isFinite(ms)) continue;
      const action = text(row['action']).toLowerCase();
      const status = text(row['status']).toLowerCase();
      const severity = text(row['severity']).toLowerCase();
      const kind =
        status === 'failed' || status === 'error' || severity === 'critical'
          ? 'err'
          : action.includes('update') || action.includes('delete') || severity === 'high'
            ? 'warn'
            : 'ok';
      stamped.push({ ms, kind });
    }
    if (stamped.length === 0) return [];
    const min = Math.min(...stamped.map((s) => s.ms));
    const max = Math.max(...stamped.map((s) => s.ms));
    const span = Math.max(max - min, 60_000);
    const n = Math.max(4, Math.min(24, stamped.length));
    const out = Array.from({ length: n }, (_, i) => ({
      timestamp: min + (span / n) * i,
      success: 0,
      warning: 0,
      error: 0,
    }));
    for (const s of stamped) {
      const idx = Math.min(n - 1, Math.floor(((s.ms - min) / span) * n));
      if (s.kind === 'err') out[idx]!.error += 1;
      else if (s.kind === 'warn') out[idx]!.warning += 1;
      else out[idx]!.success += 1;
    }
    return out;
  }, [rawItems]);
  const listFailed = Boolean(list.error && !list.data);

  const main = (
    <ErpStack tight>
      <ErpToolbar
        label="Audit filters"
        print="params"
        sticky
        stickyFrom="lg"
        start={
          <>
            <Segments
              label="Period"
              options={AUDIT_PERIODS}
              value={period}
              onChange={(next) => refilter({ period: next === DEFAULT_AUDIT_PERIOD ? null : next })}
            />
            <Segments
              label="Show"
              options={viewOptions}
              value={view}
              onChange={(next) => refilter({ view: next === 'all' ? null : next }, { push: true })}
            />
            <form
              role="search"
              onSubmit={onSearch}
              className="flex min-w-0 flex-1 basis-56 items-center gap-1.5"
            >
              <SearchField
                className="flex-1"
                label="Search the audit log"
                placeholder="Search user, action, record…"
                slashFocus
                value={draft}
                onChange={setDraft}
                onClear={() => {
                  setDraft('');
                  if (q) refilter({ q: null });
                }}
              />
              <Btn
                type="submit"
                variant="ghost"
                icon={<SearchIcon className="size-3.5" />}
                aria-label="Search"
              >
                <span className="sr-only sm:not-sr-only">Search</span>
              </Btn>
            </form>
          </>
        }
        end={<ErpSwitch checked={exactTimes} onChange={setExactTimes} label="Exact times" />}
      />

      {(user || entity) && (
        <ErpToolbar
          label="Related activity"
          print="params"
          start={
            <>
              {user && (
                <Btn variant="quiet" onClick={() => refilter({ user: null })}>
                  Remove user filter
                </Btn>
              )}
              {entity && (
                <Btn variant="quiet" onClick={() => refilter({ entity: null, item: null })}>
                  Remove record type filter
                </Btn>
              )}
              {item && (
                <Btn variant="quiet" onClick={() => refilter({ item: null })}>
                  Show all {recordTypeLabel(entity).toLowerCase()} activity
                </Btn>
              )}
            </>
          }
        />
      )}
      {exportNote && <Notice data-print="hide">{exportNote}</Notice>}

      {list.data && list.lastError && (
        <LoadFailed quiet what="the audit log" error={list.lastError} onRetry={list.reload} />
      )}
      {listFailed ? (
        <LoadFailedPanel title="The audit log could not load" error={list.error} onRetry={reload} />
      ) : (
        <ErpSection
          title="Entries"
          description={scope}
          count={list.data ? total : undefined}
          collapsible={false}
          landmark
          resetKeys={[filterKey, page]}
        >
          {timelineBuckets.length > 0 && (
            <div className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2.5">
              <TimelineChart data={timelineBuckets} ariaLabel="Audit entry activity timeline" />
            </div>
          )}
          <DataTable
            label="Audit entries"
            columns={columns}
            rows={items}
            rowKey={rowKeyOf}
            loading={list.loading}
            failed={Boolean(list.error)}
            activeKey={cursor.activeKey ?? openId}
            onRowActivate={openEntry}
            empty={
              narrowed
                ? noMatches
                : {
                    icon: <ScrollTextIcon />,
                    title: NOTHING_RECORDED,
                    hint: 'Creates, changes and sign-ins show up here as they happen. Pick a longer period to look further back.',
                  }
            }
          />
          {pagedTotal > 0 && (
            <nav
              ref={pagerRef}
              aria-label="Pages"
              data-print="hide"
              className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2"
            >
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {formatCount(firstRow)}–{formatCount(lastRow)} of {formatCount(pagedTotal)}
              </span>
              <span className="flex gap-1">
                <Btn
                  variant="ghost"
                  icon={<ChevronLeftIcon className="size-3.5 rtl:-scale-x-100" />}
                  disabled={page <= 1}
                  onClick={() => turnPage(page - 1)}
                >
                  Newer
                </Btn>
                <Btn variant="ghost" disabled={!hasNext} onClick={() => turnPage(page + 1)}>
                  Older
                  <ChevronRightIcon aria-hidden="true" className="ms-1 size-3.5 rtl:-scale-x-100" />
                </Btn>
              </span>
            </nav>
          )}
        </ErpSection>
      )}
    </ErpStack>
  );

  return (
    <ErpPage
      size="full"
      icon={ScrollTextIcon}
      eyebrow="Reports"
      title="Audit log"
      description="Every create, change, deletion and sign-in: who did it, to which record, and each field before and after."
      actions={
        <>
          <Btn
            variant="quiet"
            icon={<DownloadIcon className="size-3.5" />}
            onClick={() => void exportCsv()}
            loading={exporting}
            disabled={pagedTotal === 0}
            aria-label="Download the audit log as CSV"
          >
            CSV
          </Btn>
          <LiveButton
            live={live}
            label={live ? 'Live (15s)' : 'Live'}
            intervalMs={15_000}
            refreshOnStart={false}
            onToggle={setLive}
            onRefresh={reload}
          />
          <RefreshButton loading={list.loading} onClick={reload} updatedAt={list.updatedAt} />
        </>
      }
    >
      <ErpStack>
        {counts.data ? (
          <KpiRow label="Audit totals">
            <StatTile label="Entries" value={formatCount(counts.data.all)} hint={periodLabel} />
            <StatTile
              label="Changes"
              value={formatCount(counts.data.update)}
              hint="Records edited"
            />
            <StatTile
              label="Failed"
              value={formatCount(counts.data.failed)}
              hint="Refused or errored"
              tone={counts.data.failed > 0 ? 'bad' : 'neutral'}
            />
            <StatTile
              label="High severity"
              value={formatCount(counts.data.serious)}
              hint="High or critical"
              tone={counts.data.serious > 0 ? 'warn' : 'neutral'}
            />
          </KpiRow>
        ) : counts.error ? (
          showKpis &&
          !listFailed && (
            <LoadFailed
              quiet
              what="the audit totals"
              error={counts.error}
              onRetry={counts.reload}
            />
          )
        ) : (
          <KpiStripSkeleton count={4} />
        )}

        {wide ? (
          <SplitView
            inspectorTitle="Audit entry"
            inspector={<EntryInspector id={openId} />}
            inspectorResetKeys={[openId]}
            open={inspectorOpen || openId !== null}
            onOpenChange={(next) => {
              setInspectorOpen(next);
              if (!next) update({ record: null });
            }}
          >
            {main}
          </SplitView>
        ) : (
          main
        )}
      </ErpStack>
      <EntrySheet id={wide ? null : openId} onClose={() => update({ record: null })} />
    </ErpPage>
  );
}
