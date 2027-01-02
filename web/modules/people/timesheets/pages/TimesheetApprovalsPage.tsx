import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  CheckCheckIcon,
  ClipboardCheckIcon,
  InboxIcon,
  PanelRightIcon,
  Table2Icon,
} from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { COMPANY_ADMIN_ROLES, isViewersRecord, viewerHasRole } from '@erp/kit/actionRules';
import { dayRangeLabel } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import {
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
import { loadSheetEntries } from '../lib/sheetEntries';
import { ApprovalDecisionSheet } from './ApprovalDecisionSheet';
import { ApprovalKpis } from './ApprovalKpis';
import { ApprovalQueueTable } from './ApprovalQueueTable';
import { LoggedEntries } from './LoggedEntries';
import { useApprovalDecisions } from './useApprovalDecisions';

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
  const viewer = useErpViewer();
  const navigate = useNavigate();
  const canDecide = can('timesheets:approve');
  const [query, setQuery] = useQueryText('q');
  const [sort, setSort] = useQueryParam<QueueSort>('sort', '-period', { allowed: QUEUE_SORTS });
  const [weekParam, setWeekParam] = useQueryParam<string>('week', ALL_WEEKS, { keepEmpty: true });
  const [wait, setWait] = useQueryParam<string>('wait', '', { allowed: ['', '7', '14'] });
  const [workload, setWorkload] = useQueryParam<string>('hours', '', {
    allowed: ['', 'empty', 'over40'],
  });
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
  const sheetIds = sheets.data?.items.map((sheet) => String(sheet.id));
  const entries = useReviewResource(
    sheetIds ? `entity:TimesheetEntry:timesheets-approvals:${sheetIds.join()}` : null,
    (signal) => loadSheetEntries(sheetIds ?? [], signal),
  );
  const chained = useReviewResource(
    'entity:Timesheet:timesheets-approvals-chained',
    async (signal) => {
      const result = await callErpFunction<{ readonly ids?: readonly string[] } | null>(
        'getPendingTimesheetApprovalIds',
        {},
        signal,
      );
      if (!Array.isArray(result?.ids)) throw new Error('Approval-chain membership is unavailable.');
      return new Set(result.ids) as ReadonlySet<string>;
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
  const hoursKnown = entries.data !== undefined && !entries.data.truncated && !entries.previous;
  const allWeeks = useMemo(() => weekGroups(queue), [queue]);
  const weeks = allWeeks.slice(0, WEEKS_SHOWN);
  const week =
    weekParam !== ALL_WEEKS && allWeeks.some((w) => w.week === weekParam) ? weekParam : null;
  const names = useRefLabels(EMPLOYEE_REF, sheets.data?.items ?? []);
  const nameOf = useCallback(
    (id: string) => (id ? (names.get(id) ?? 'Employee') : 'No employee'),
    [names],
  );
  const decisions = useApprovalDecisions(nameOf);
  const { busy, working } = decisions;
  const chainedIds = chained.data;
  const loading = sheets.loading || entries.loading || chained.loading;
  const current =
    canDecide &&
    !loading &&
    hoursKnown &&
    chainedIds !== undefined &&
    [sheets, entries, chained].every((read) => !read.error && !read.lastError);
  const onChain = useCallback(
    (sheet: QueuedSheet) => chainedIds?.has(sheet.id) === true,
    [chainedIds],
  );
  const actionViewer = useMemo(() => ({ ...viewer, now: new Date() }), [viewer]);
  const canDecideSheet = useCallback(
    (sheet: QueuedSheet) =>
      current &&
      !onChain(sheet) &&
      (viewerHasRole(actionViewer, ['platform_admin', ...COMPANY_ADMIN_ROLES]) ||
        !isViewersRecord(
          { employee_id: sheet.employeeId, created_by_id: sheet.createdById },
          actionViewer,
          { users: ['created_by_id'], employees: ['employee_id'] },
        )),
    [actionViewer, current, onChain],
  );
  const shown = useMemo(() => {
    const now = new Date();
    return queue.filter(
      (s) =>
        inWeek(s, week) &&
        !(hideChained && chainedIds?.has(s.id)) &&
        (!wait || (oldestWaitDays([s], now) ?? -1) >= Number(wait)) &&
        (!workload ||
          (hoursKnown &&
            (workload === 'empty' ? !hours.get(s.id) : (hours.get(s.id) ?? 0) > 40))) &&
        matchesSheet(s, names.get(s.employeeId) ?? '', query),
    );
  }, [queue, week, hideChained, chainedIds, names, query, wait, workload, hoursKnown, hours]);
  const rows = useMemo(
    () => sortQueue(shown, sort, nameOf, hoursKnown ? hours : null),
    [shown, sort, nameOf, hoursKnown, hours],
  );
  const actionable = current ? shown.filter(canDecideSheet) : [];
  const pending = decisions.pending;
  const pendingSheets = pending?.kind === 'bulk' ? pending.sheets : pending ? [pending.sheet] : [];
  const canConfirm =
    current &&
    pendingSheets.every((sheet) =>
      actionable.some(
        (row) =>
          row.id === sheet.id &&
          row.submittedAt === sheet.submittedAt &&
          row.employeeId === sheet.employeeId &&
          row.start === sheet.start &&
          row.end === sheet.end,
      ),
    );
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
    setWeekParam(null, { resets: ['q', 'wait', 'hours'] });
    setQuery('');
    setHideChained(false);
  };

  const reload = () => {
    sheets.reload();
    entries.reload();
    chained.reload();
  };
  const refreshError =
    [sheets, entries, chained].find(
      (read) => read.data !== undefined && (read.lastError || read.error),
    )?.lastError ??
    [sheets, entries, chained].find((read) => read.data !== undefined && read.error)?.error ??
    null;

  return (
    <ErpPage
      size="large"
      icon={ClipboardCheckIcon}
      eyebrow="Timesheets"
      title="Approvals"
      description="Submitted timesheets week by week, with their hours. Approved hours pay hourly staff in the next payroll run."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'timesheets.overtime_policy',
              title: 'Overtime policy',
            }}
          >
            Overtime policy flow
          </LogicFlowButton>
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
          <RecordAutomationBar entity="Timesheet" />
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
                  ? `Only ${countOf(entries.data.items.length, 'entry', 'entries')} loaded. Refresh before making decisions.`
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
                    {allWeeks.length > WEEKS_SHOWN && (
                      <select
                        aria-label="Older weeks"
                        className={cn(INPUT_CLS, 'w-auto')}
                        value={weeks.some((w) => w.week === week) ? ALL_WEEKS : (week ?? ALL_WEEKS)}
                        onChange={(event) => setWeek(event.target.value)}
                      >
                        <option value={ALL_WEEKS}>Older weeks</option>
                        {allWeeks.slice(WEEKS_SHOWN).map((w) => (
                          <option key={w.week} value={w.week}>
                            {w.week ? dayRangeLabel(w.week, w.week) : 'No period'} ({w.count})
                          </option>
                        ))}
                      </select>
                    )}
                    <select
                      aria-label="Waiting time"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={wait}
                      onChange={(event) => setWait(event.target.value)}
                    >
                      <option value="">Any wait</option>
                      <option value="7">At least 7 days</option>
                      <option value="14">At least 14 days</option>
                    </select>
                    <select
                      aria-label="Hours worked"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={workload}
                      disabled={!hoursKnown}
                      onChange={(event) => setWorkload(event.target.value)}
                    >
                      <option value="">Any hours</option>
                      <option value="empty">No hours</option>
                      <option value="over40">More than 40 hours</option>
                    </select>
                    {(wait || workload) && (
                      <Btn variant="quiet" onClick={clearFilters}>
                        Clear filters
                      </Btn>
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
                  canDecide={current}
                  canDecideRow={canDecideSheet}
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
                            entries.data && !entries.previous ? (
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
        pending={pending}
        allowed={canConfirm}
        excluded={decisions.excluded}
        onExclude={decisions.toggleExclusion}
        reason={decisions.reason}
        onReasonChange={decisions.setReason}
        busy={busy}
        error={decisions.error}
        hours={hoursKnown ? hours : null}
        nameOf={nameOf}
        onCancel={decisions.cancel}
        onConfirm={() => {
          if (canConfirm) void decisions.confirm();
        }}
      />
    </ErpPage>
  );
}
