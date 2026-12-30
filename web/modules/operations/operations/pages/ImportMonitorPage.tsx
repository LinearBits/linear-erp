import { useEffect, useMemo } from 'react';
import {
  ActivityIcon,
  CheckCircle2Icon,
  FileWarningIcon,
  HistoryIcon,
  ListChecksIcon,
  UploadIcon,
  XCircleIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDate, formatPercent, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile } from '@erp/components/charts/StatParts';
import { useListCursor } from '@erp/components/pageKeys';
import { sortRowsBy } from '@erp/kit/sort';
import {
  ACTIVE_IMPORT,
  FINISHED_IMPORT,
  IMPORT_SORT,
  IMPORT_SORTS,
  IMPORT_STATUS_FIELD,
  canStillUndo,
  monitorStats,
  recordNumber,
  recordText,
} from '../lib/importMonitor';
import { ImportLogSheet } from '../components/ImportLogSheet';
import { ImportStatus, RefreshFailed } from '../components/PanelParts';
import { RunningImports } from '../components/RunningImports';

const POLL_MS = 4000;
const RECENT = 25;
const FIELDS = [
  'id',
  'file_name',
  'entity_label',
  'status',
  'total_records',
  'processed_records',
  'successful_records',
  'failed_records',
  'progress_percentage',
  'current_batch',
  'total_batches',
  'entity',
  'undo_until',
  'undone_records',
  'import_date',
  'started_at',
  'completed_at',
  'updated_at',
  'imported_by',
] as const;

const IMPORT_WIZARD = erpModulePath('operations', 'import-wizard');

interface Tile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: 'good' | 'warn' | 'bad' | undefined;
}

/**
 * `/erp/operations/import-monitor` (linear-erp `ImportMonitor`): imports that
 * are running, with live progress, and the latest finished ones with what
 * went in and the rows left out. Opening one (`?import=`) says what happened to
 * each row, and is where it is stopped, continued or undone. The finished
 * table's sort lives in the URL (`?sort=-out`). Keys: n starts an import, j / k
 * move through the finished ones, Enter opens one.
 */
export default function ImportMonitorPage() {
  const [openId, setOpenId] = useQueryParam('import', '');
  const [query, setQuery] = useQueryText('q');
  const [outcome, setOutcome] = useQueryParam<string>('outcome', '', {
    allowed: ['', ...FINISHED_IMPORT, 'undoable'],
  });
  const [leftOutOnly, setLeftOutOnly] = useScreenPref<boolean>('leftOutOnly', false);
  const [sort, setSort] = useQueryParam<string>('sort', '-when', { allowed: IMPORT_SORTS });

  const active = useErpResource('entity:ImportHistory:monitor:active', (signal) =>
    listEntities('ImportHistory', {
      size: 50,
      sort: '-import_date',
      filter: { status: { $in: [...ACTIVE_IMPORT] } },
      fields: FIELDS,
      signal,
    }),
  );
  const finished = useErpResource('entity:ImportHistory:monitor:finished', (signal) =>
    listEntities('ImportHistory', {
      size: RECENT,
      sort: '-import_date',
      filter: { status: { $in: [...FINISHED_IMPORT] } },
      fields: FIELDS,
      signal,
    }),
  );

  const running = useMemo(() => active.data?.items ?? [], [active.data]);
  const done = useMemo(() => finished.data?.items ?? [], [finished.data]);
  const stats = useMemo(() => monitorStats(running, done), [running, done]);
  const term = query.trim().toLowerCase();
  const shownDone = useMemo(() => {
    const matches = done.filter((record) => {
      if (leftOutOnly && recordNumber(record, 'failed_records') === 0) return false;
      if (outcome === 'undoable' && !canStillUndo(record)) return false;
      if (outcome && outcome !== 'undoable' && recordText(record, 'status') !== outcome)
        return false;
      return (
        !term ||
        ['file_name', 'entity_label', 'entity'].some((key) =>
          recordText(record, key).toLowerCase().includes(term),
        )
      );
    });
    return sortRowsBy(matches, sort, IMPORT_SORT);
  }, [done, leftOutOnly, sort, term, outcome]);
  const clearFilters = () => {
    setQuery('');
    setOutcome('');
    setLeftOutOnly(false);
  };
  const openRecord = (record: ErpRecord) => setOpenId(String(record.id ?? ''), { push: true });
  const { activeKey } = useListCursor(shownDone, (r) => String(r.id), { onOpen: openRecord });
  const reload = () => {
    active.reload();
    finished.reload();
  };

  // Poll while something runs, so progress moves without a refresh.
  const hasRunning = running.length > 0;
  useEffect(() => {
    if (!hasRunning) return undefined;
    const timer = window.setInterval(() => {
      invalidateErpResources('entity:ImportHistory:monitor:');
    }, POLL_MS);
    return () => window.clearInterval(timer);
  }, [hasRunning]);

  const loadingFirst = (active.loading && !active.data) || (finished.loading && !finished.data);
  const figuresFailed = !loadingFirst && (!active.data || !finished.data);
  const firstVisit = active.data?.total === 0 && finished.data?.total === 0;

  const tiles: readonly Tile[] = [
    {
      label: 'Running now',
      value: formatCount(stats.running),
      hint: 'Queued or in progress',
      icon: ActivityIcon,
    },
    {
      label: 'Rows imported',
      value: formatCount(stats.imported),
      hint: `In the latest ${countOf(done.length, 'import')}`,
      icon: CheckCircle2Icon,
      tone: 'good',
    },
    {
      label: 'Success rate',
      value: stats.successRate === null ? '—' : formatPercent(stats.successRate * 100, 0),
      hint: `${countOf(stats.failedRows, 'row')} left out`,
      icon: FileWarningIcon,
      tone: stats.successRate !== null && stats.successRate < 0.9 ? 'warn' : undefined,
    },
    {
      label: 'Failed imports',
      value: formatCount(stats.failedImports),
      hint: `In the latest ${countOf(done.length, 'import')}`,
      icon: XCircleIcon,
      tone: stats.failedImports > 0 ? 'bad' : undefined,
    },
  ];

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'file',
      header: 'File',
      render: (r) => (
        <span className="flex min-w-[10rem] flex-col">
          <span className="truncate font-medium text-ink">
            {recordText(r, 'file_name') || 'Import'}
          </span>
          <span className={cn(chromeText.xs, 'text-ink3')}>{recordText(r, 'entity_label')}</span>
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <ImportStatus record={r} />,
    },
    {
      key: 'in',
      header: 'Imported',
      align: 'right',
      sortable: true,
      render: (r) => (
        <span className="erp-num">{formatCount(recordNumber(r, 'successful_records'))}</span>
      ),
    },
    {
      key: 'out',
      header: 'Left out',
      align: 'right',
      sortable: true,
      render: (r) => {
        const failed = recordNumber(r, 'failed_records');
        return failed > 0 ? (
          <button
            tabIndex={0}
            type="button"
            onClick={() => openRecord(r)}
            className={cn(focusRing, 'erp-num font-medium text-warn underline')}
            aria-label={`See the ${countOf(failed, 'row')} left out of ${recordText(r, 'file_name') || 'this import'}`}
          >
            {formatCount(failed)}
          </button>
        ) : (
          <span className="erp-num text-ink3">0</span>
        );
      },
    },
    {
      key: 'when',
      header: 'When',
      sortable: true,
      render: (r) =>
        r['import_date'] ? (
          <Timestamp value={r['import_date']} />
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'undo',
      header: 'Undo until',
      render: (r) =>
        canStillUndo(r) ? (
          <span className="whitespace-nowrap">{formatDate(r['undo_until'])}</span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={ListChecksIcon}
      eyebrow="Operations"
      title="Import monitor"
      description="Imports running now, with their progress, and what the latest ones brought in."
      actions={
        <>
          <RefreshButton
            loading={active.loading || finished.loading}
            onClick={reload}
            updatedAt={[active.updatedAt, finished.updatedAt]}
          />
          <NewButton label="Import data" to={IMPORT_WIZARD} />
        </>
      }
    >
      <ErpStack>
        {loadingFirst ? (
          <KpiStripSkeleton count={tiles.length} />
        ) : figuresFailed ? null : (
          <KpiRow label="Imports at a glance">
            {tiles.map((t) => (
              <StatTile
                key={t.label}
                label={t.label}
                value={t.value}
                hint={t.hint}
                icon={t.icon}
                tone={t.tone}
              />
            ))}
          </KpiRow>
        )}

        <ErpSection
          id="running"
          title="Running"
          icon={ActivityIcon}
          count={active.data ? running.length : undefined}
          description="Progress refreshes by itself while an import runs."
          landmark
        >
          <RefreshFailed
            what="the latest progress"
            error={active.data ? active.lastError : null}
            onRetry={active.reload}
            className="m-[var(--erp-panel-pad,0.75rem)]"
          />
          <RunningImports
            running={running}
            loading={active.loading && !active.data}
            error={active.data ? null : active.error}
            onRetry={active.reload}
            onOpen={openRecord}
          />
        </ErpSection>

        <ErpSection
          id="finished"
          title="Latest finished"
          icon={HistoryIcon}
          count={finished.data ? shownDone.length : undefined}
          description={
            finished.data
              ? `${showingOf(done.length, finished.data.total, 'import')} that finished, with the rows each brought in.`
              : `The latest ${RECENT} imports that finished, with the rows each brought in.`
          }
          actions={
            <>
              <SearchField
                label="Search finished imports"
                placeholder="File or record type"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-52 max-w-full"
                slashFocus
              />
              <select
                aria-label="Import outcome"
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                value={outcome}
                onChange={(event) => setOutcome(event.target.value)}
              >
                <option value="">All outcomes</option>
                <option value="undoable">Can be undone</option>
                {IMPORT_STATUS_FIELD.options
                  .filter(({ value }) => FINISHED_IMPORT.some((status) => status === value))
                  .map(({ value, label }) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
              </select>
              <ErpSwitch
                checked={leftOutOnly}
                onChange={setLeftOutOnly}
                label="Only with rows left out"
              />
              <ReportCsvButton
                title="Finished imports"
                label="Download imports"
                csvOnly
                disabled={!shownDone.length || finished.loading || Boolean(finished.lastError)}
                header={[
                  'File',
                  'Record type',
                  'Status',
                  'Imported',
                  'Left out',
                  'Undone',
                  'Imported at',
                  'Undo until',
                ]}
                rows={() =>
                  shownDone.map((record) => [
                    recordText(record, 'file_name'),
                    recordText(record, 'entity_label'),
                    recordText(record, 'status'),
                    recordNumber(record, 'successful_records'),
                    recordNumber(record, 'failed_records'),
                    recordNumber(record, 'undone_records'),
                    recordText(record, 'import_date'),
                    canStillUndo(record) ? recordText(record, 'undo_until') : '',
                  ])
                }
              />
            </>
          }
          landmark
          resetKeys={[leftOutOnly, sort, term, outcome]}
        >
          <RefreshFailed
            what="the latest finished imports"
            error={finished.data ? finished.lastError : null}
            onRetry={finished.reload}
            className="m-[var(--erp-panel-pad,0.75rem)]"
          />
          {finished.error && !finished.data ? (
            <LoadFailed
              title="The finished imports could not load"
              error={finished.error}
              onRetry={finished.reload}
              bare
            />
          ) : firstVisit ? (
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              <EmptyStatePresentational
                icon={UploadIcon}
                title="Import your first file"
                description="Bring records in from a CSV file, then follow here what went in and what was left out."
              >
                <NewButton label="Import data" to={IMPORT_WIZARD} shortcut={false} />
              </EmptyStatePresentational>
            </div>
          ) : (
            <DataTable
              label="Latest finished imports"
              columns={columns}
              rows={shownDone}
              rowKey={(r) => String(r.id)}
              loading={finished.loading && !finished.data}
              sort={sort}
              onSort={(next) => setSort(next ?? null)}
              onRowActivate={openRecord}
              activeKey={activeKey}
              empty={
                done.length > 0 && (leftOutOnly || term || outcome)
                  ? {
                      icon: <HistoryIcon />,
                      title: 'No matching imports',
                      hint: 'Try another file name, record type or outcome.',
                      action: (
                        <Btn variant="quiet" onClick={clearFilters}>
                          Show every import
                        </Btn>
                      ),
                    }
                  : {
                      icon: <UploadIcon />,
                      title: 'No import has finished yet',
                      hint: 'Each import shows here once it ends.',
                    }
              }
            />
          )}
        </ErpSection>
      </ErpStack>

      <ImportLogSheet id={openId} onClose={() => setOpenId(null)} />
    </ErpPage>
  );
}
