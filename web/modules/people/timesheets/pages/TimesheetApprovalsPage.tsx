import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  CheckCheckIcon,
  ClipboardCheckIcon,
  InboxIcon,
  PanelRightIcon,
  Table2Icon,
} from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { dayRangeLabel } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import {
  ENTRY_FIELDS,
  hoursBySheet,
  inWeek,
  matchesSheet,
  oldestWaitDays,
  QUEUE_SORTS,
  SHEET_FIELDS,
  sortQueue,
  sumHours,
  timesheetLink,
  toQueuedSheet,
  weekGroups,
  type QueuedSheet,
  type QueueSort,
} from '../lib/approvals';
import { ApprovalDecisionSheet } from './ApprovalDecisionSheet';
import { ApprovalKpis } from './ApprovalKpis';
import { ApprovalQueueTable } from './ApprovalQueueTable';
import { LoggedEntries } from './LoggedEntries';
import { useApprovalDecisions } from './useApprovalDecisions';

const ENTRY_PAGES = 10;
const WEEKS_SHOWN = 6;
const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];
const ALL_WEEKS = 'all';

/**
 * `/erp/timesheets/approvals`: submitted timesheets, week by week, with their
 * hours, approved or sent back one by one or a whole week at once. A
 * timesheet on an approval chain waits for the chain's approvers instead.
 */
export default function TimesheetApprovalsPage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const canDecide = can('timesheets:approve');
  const [query, setQuery] = useQueryText('q');
  const [sort, setSort] = useQueryParam<QueueSort>('sort', '-period', { allowed: QUEUE_SORTS });
  const [weekParam, setWeekParam] = useQueryParam<string>('week', ALL_WEEKS, { keepEmpty: true });
  const [hideChained, setHideChained] = useScreenPref<boolean>('hide-chained', false);
  const [layout, setLayout] = useViewMode(['review', 'table'] as const, 'review', 'approvalLayout');

  const sheets = useReviewResource('entity:Timesheet:timesheets-approvals', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Timesheet', {
          page,
          size,
          sort: '-created_at',
          fields: SHEET_FIELDS,
          filter: { status: 'submitted' },
          signal,
        }),
      { maxPages: 3 },
    ),
  );
  // Entries cannot be filtered by timesheet on the server, so the newest are summed here.
  const entries = useReviewResource('entity:TimesheetEntry:timesheets-approvals', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('TimesheetEntry', {
          page,
          size,
          sort: '-created_at',
          fields: ENTRY_FIELDS,
          filter: { status: 'active' },
          signal,
        }),
      { maxPages: ENTRY_PAGES },
    ),
  );
  const chained = useReviewResource(
    'entity:Timesheet:timesheets-approvals-chained',
    async (signal) => {
      const result = await callErpFunction<{ readonly ids?: readonly string[] } | null>(
        'getPendingTimesheetApprovalIds',
        {},
        signal,
      );
      return new Set(result?.ids ?? []) as ReadonlySet<string>;
    },
  );

  const queue = useMemo(
    () =>
      (sheets.data?.items ?? [])
        .map(toQueuedSheet)
        .filter((s): s is QueuedSheet => s !== null)
        .sort(
          (a, b) =>
            (b.start ?? '').localeCompare(a.start ?? '') ||
            a.submittedAt.localeCompare(b.submittedAt),
        ),
    [sheets.data],
  );
  const hours = useMemo(() => hoursBySheet(entries.data?.items ?? []), [entries.data]);
  const hoursKnown = entries.data !== undefined;
  const allWeeks = useMemo(() => weekGroups(queue), [queue]);
  const weeks = allWeeks.slice(0, WEEKS_SHOWN);
  const week =
    weekParam !== ALL_WEEKS && weeks.some((w) => w.week === weekParam) ? weekParam : null;
  const names = useRefLabels(EMPLOYEE_REF, sheets.data?.items ?? []);
  const nameOf = useCallback(
    (id: string) => (id ? (names.get(id) ?? 'Employee') : 'No employee'),
    [names],
  );
  const decisions = useApprovalDecisions(nameOf);
  const { busy, working } = decisions;
  const chainedIds = chained.data;
  const onChain = (sheet: QueuedSheet) => chainedIds?.has(sheet.id) === true;
  const shown = useMemo(
    () =>
      queue.filter(
        (s) =>
          inWeek(s, week) &&
          !(hideChained && chainedIds?.has(s.id)) &&
          matchesSheet(s, names.get(s.employeeId) ?? '', query),
      ),
    [queue, week, hideChained, chainedIds, names, query],
  );
  const rows = useMemo(
    () => sortQueue(shown, sort, nameOf, hoursKnown ? hours : null),
    [shown, sort, nameOf, hoursKnown, hours],
  );
  const actionable = canDecide && chainedIds ? shown.filter((s) => !onChain(s)) : [];
  const hoursShown = sumHours(shown, hours);
  const chainCount = useMemo(
    () => (chainedIds ? queue.filter((s) => chainedIds.has(s.id)).length : 0),
    [queue, chainedIds],
  );
  const waitDays = useMemo(() => oldestWaitDays(queue, new Date()), [queue]);
  const openSheet = (sheet: QueuedSheet) => void navigate(timesheetLink(sheet.id));
  const cursor = useListCursor(rows, (s) => s.id, { onOpen: openSheet });
  const { activeKey, setActiveKey } = cursor;
  useEffect(() => {
    if (layout === 'review' && !activeKey && rows[0]) setActiveKey(rows[0].id);
  }, [layout, activeKey, rows, setActiveKey]);

  const queueRef = useRef<HTMLElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const armFocus = useFocusRescue(queueRef, { fallback: searchRef });

  const setWeek = (value: string) =>
    setWeekParam(value === ALL_WEEKS ? null : value, { push: true });
  const clearFilters = () => {
    setWeekParam(null);
    setQuery('');
    setHideChained(false);
  };

  const loading = sheets.loading || entries.loading || chained.loading;
  const reload = () => {
    sheets.reload();
    entries.reload();
    chained.reload();
  };
  const refreshError =
    [sheets, entries, chained].find((read) => read.error && read.data !== undefined)?.error ?? null;

  return (
    <ErpPage
      size="large"
      icon={ClipboardCheckIcon}
      eyebrow="Timesheets"
      title="Approvals"
      description="Submitted timesheets week by week, with their hours. Approved hours pay hourly staff in the next payroll run."
      actions={
        <>
          {actionable.length > 0 && (
            <Btn
              variant="primary"
              icon={<CheckCheckIcon className="size-3.5" />}
              disabled={busy || working !== null}
              onClick={() => {
                armFocus(() => queueRef.current?.querySelector<HTMLElement>('[data-row-key]'));
                decisions.approveAll(actionable);
              }}
            >
              {`Approve all shown (${formatCount(actionable.length)})`}
            </Btn>
          )}
          <RefreshButton
            loading={loading}
            onClick={reload}
            updatedAt={[sheets.updatedAt, entries.updatedAt, chained.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Timesheets quick actions"
          actions={
            [
              {
                id: 'weekly',
                label: 'Weekly grid',
                icon: Table2Icon,
                to: '/erp/timesheets/weekly',
              },
              {
                id: 'all',
                label: 'All timesheets',
                icon: InboxIcon,
                to: '/erp/timesheets/timesheets',
              },
              {
                id: 'entries',
                label: 'Entries',
                icon: ClipboardCheckIcon,
                to: '/erp/timesheets/entries',
              },
              { id: 'payroll', label: 'Run payroll', icon: CheckCheckIcon, to: '/erp/payroll/run' },
            ] satisfies StudioQuickAction[]
          }
        />
        {sheets.error && !sheets.data ? (
          <LoadFailed
            title="Timesheets could not load"
            error={sheets.error}
            onRetry={sheets.reload}
          />
        ) : (
          <>
            <ApprovalKpis
              busy={loading && sheets.data !== undefined}
              figures={
                sheets.data && (entries.data || entries.error)
                  ? {
                      waiting: queue.length,
                      weeks: allWeeks.length,
                      weekChosen: week !== null,
                      hoursShown: hoursKnown ? hoursShown : null,
                      shown: shown.length,
                      waitDays,
                      onChains: chained.data ? chainCount : chained.error ? null : undefined,
                    }
                  : null
              }
            />
            {refreshError && (
              <InlineLoadFailed
                quiet
                what="the latest figures"
                error={refreshError}
                onRetry={reload}
              />
            )}
            {(entries.data?.truncated || sheets.data?.truncated) && (
              <p role="status" className={cn(chromeText.xs, 'm-0 text-warn')}>
                {entries.data?.truncated
                  ? `Hours are summed from the newest ${countOf(entries.data.items.length, 'entry', 'entries')}; an older timesheet may show fewer hours than it holds.`
                  : `${showingOf(queue.length, sheets.data?.total ?? queue.length, 'submitted timesheet')}, newest first.`}
              </p>
            )}
            {entries.error && !entries.data && (
              <InlineLoadFailed what="the hours" error={entries.error} onRetry={entries.reload} />
            )}
            {chained.error && !chained.data && (
              <InlineLoadFailed
                what="the approval chains"
                error={`The server refuses a direct decision on a timesheet that waits on one. ${chained.error}`}
                onRetry={chained.reload}
              />
            )}

            <ErpStack tight ref={queueRef}>
              <ErpToolbar
                label="Approval queue filters"
                sticky
                start={
                  <>
                    <SearchField
                      inputRef={searchRef}
                      value={query}
                      onChange={setQuery}
                      label="Search employee or timesheet"
                      slashFocus
                      className="w-full max-w-xs"
                    />
                    {weeks.length > 1 && (
                      <Segments
                        label="Week the period starts"
                        value={week ?? 'all'}
                        onChange={setWeek}
                        options={[
                          { value: 'all', label: 'All weeks', count: queue.length },
                          ...weeks.map((w) => ({
                            value: w.week,
                            label: w.week
                              ? `Week of ${dayRangeLabel(w.week, w.week)}`
                              : 'No period',
                            count: w.count,
                          })),
                        ]}
                      />
                    )}
                  </>
                }
                end={
                  <>
                    {(chainCount > 0 || hideChained) && (
                      <ErpSwitch
                        checked={hideChained}
                        onChange={setHideChained}
                        label="Hide approval-chain timesheets"
                        hint={`${formatCount(chainCount)} decided by chain approvers`}
                        className="items-center"
                      />
                    )}
                    <ViewToggle
                      label="Timesheet layout"
                      value={layout}
                      onChange={(value) => {
                        if (value === 'table') setActiveKey(null);
                        setLayout(value);
                      }}
                      options={[
                        { value: 'review', label: 'Review', icon: PanelRightIcon },
                        { value: 'table', label: 'Table', icon: Table2Icon },
                      ]}
                    />
                  </>
                }
              />

              <ErpSection
                id="submitted-timesheets"
                title="Submitted timesheets"
                icon={InboxIcon}
                count={sheets.data ? shown.length : undefined}
                resetKeys={[week, query, hideChained, sort]}
                description={
                  !canDecide && queue.length > 0
                    ? 'Your role can see the queue but not approve timesheets.'
                    : undefined
                }
                collapsible={false}
                landmark
              >
                <ApprovalQueueTable
                  rows={rows}
                  queueSize={queue.length}
                  hours={hoursKnown ? hours : null}
                  nameOf={nameOf}
                  onChain={onChain}
                  canDecide={canDecide && chainedIds !== undefined}
                  working={working}
                  busy={busy}
                  onApprove={(sheet) => void decisions.approve(sheet)}
                  onSendBack={decisions.sendBack}
                  loading={sheets.loading && !sheets.data}
                  failed={sheets.error !== null}
                  sort={sort}
                  onSort={(next) => setSort(QUEUE_SORTS.find((key) => key === next) ?? null)}
                  onOpen={openSheet}
                  activeKey={activeKey}
                  review={
                    layout === 'review'
                      ? {
                          select: setActiveKey,
                          entries: (sheet) =>
                            entries.data ? (
                              <LoggedEntries
                                sheetChosen
                                locked
                                loading={false}
                                error={null}
                                onRetry={entries.reload}
                                records={entries.data.items.filter(
                                  (row) => row['timesheet_id'] === sheet.id,
                                )}
                              />
                            ) : null,
                        }
                      : undefined
                  }
                  query={query}
                  onClearFilters={clearFilters}
                />
              </ErpSection>
            </ErpStack>
          </>
        )}
      </ErpStack>

      <ApprovalDecisionSheet
        pending={decisions.pending}
        reason={decisions.reason}
        onReasonChange={decisions.setReason}
        busy={busy}
        error={decisions.error}
        hours={hoursKnown ? hours : null}
        nameOf={nameOf}
        onCancel={decisions.cancel}
        onConfirm={() => void decisions.confirm()}
      />
    </ErpPage>
  );
}
