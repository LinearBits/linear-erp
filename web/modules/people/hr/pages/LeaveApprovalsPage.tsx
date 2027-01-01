import { useEffect, useMemo, useState } from 'react';
import {
  CalendarCheckIcon,
  CalendarDaysIcon,
  KanbanSquareIcon,
  PanelRightIcon,
} from 'lucide-react';
import { INPUT_CLS, cn, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatList } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpBoard, type ErpBoardColumn } from '@erp/components/ErpBoard';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import {
  loadBalancesOf,
  loadLeaveByStatus,
  loadLeaveOverlapping,
  loadReviewDetails,
} from '../lib/data';
import { useLeaveTypeNames, usePatchParams, useStaff } from '../hooks/hooks';
import { useEmployeeNames } from '../hooks/useEmployeeNames';
import {
  awayAlongside,
  exceedsBalance,
  peakAway,
  pendingSummary,
  START_WINDOWS,
  startWindow,
  startWindowParam,
  type ReviewDetails,
  type StartWindow,
} from '../lib/leaveApprovals';
import { errorText } from '../lib/errors';
import type { LeaveRow } from '../lib/people';
import { ApprovalTiles } from '../components/approvals/ApprovalTiles';
import { LeaveCard, type DecisionColumn as Column } from '../components/approvals/LeaveCard';
import { ReasonSheet } from '../components/ReasonSheet';

type When = 'all' | StartWindow;
interface BoardItem {
  readonly row: LeaveRow;
  readonly column: Column;
}

const DECIDED_DAYS = 14;
const WHEN_LABELS: Readonly<Record<StartWindow, string>> = {
  started: 'Already started',
  week: 'Next 7 days',
  month: 'Within a month',
  later: 'Later',
};

/**
 * `/erp/hr/approvals`: leave waiting for a decision as a queue or a board. Each card
 * shows what the request leaves of the balance (`getLeaveReviewDetails`) and
 * who else is away then. Dragging a card, its "Move to" menu, or its buttons
 * decide it: directly through the leave functions, or through its approval
 * request when it waits on an approval chain.
 */
export default function LeaveApprovalsPage() {
  const can = useErpCan();
  const toast = useToast();
  const today = localIsoDay();
  const [params, patch] = usePatchParams();
  const [showDetails, setShowDetails] = useScreenPref<boolean>('cardDetails', true);
  const [view, setView] = useViewMode(['review', 'board'] as const, 'review', 'approvalLayout');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [search, setSearch] = useQueryText('q');
  const [mine, setMine] = useState(false);
  const [attention, setAttention] = useState('');
  const when: When = startWindowParam(params.get('when'));
  const [rejecting, setRejecting] = useState<LeaveRow | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  // Decisions made since the lists were read, kept until the next read lands.
  const [decided, setDecided] = useState<ReadonlyMap<string, Column>>(new Map());

  const staff = useStaff();
  const types = useLeaveTypeNames();
  const pending = useReviewResource('entity:LeaveRequest:hr-approvals-pending', (signal) =>
    loadLeaveByStatus(['pending'], null, signal),
  );
  const since = addDays(today, -DECIDED_DAYS);
  const recent = useReviewResource(`entity:LeaveRequest:hr-approvals-decided:${since}`, (signal) =>
    loadLeaveByStatus(['approved', 'rejected'], since, signal),
  );
  useEffect(() => {
    if (!pending.data) return;
    setDecided((current) => {
      if (!current.size) return current;
      const livePending = new Set(pending.data!.rows.map((row) => row.id));
      const settledRecent = new Set((recent.data?.rows ?? []).map((row) => row.id));
      const next = new Map(
        [...current].filter(([id]) => livePending.has(id) && !settledRecent.has(id)),
      );
      return next.size === current.size ? current : next;
    });
  }, [pending.data, recent.data]);
  const pendingRows = useMemo(() => {
    const settled = new Set(recent.data?.rows.map((row) => row.id));
    return (pending.data?.rows ?? []).filter((row) => !settled.has(row.id));
  }, [pending.data, recent.data]);
  const ids = useMemo(() => pendingRows.map((r) => r.id).sort(), [pendingRows]);
  const reviews = useReviewResource(
    ids.length ? `hr:leave-review:${ids.join(',')}` : null,
    (signal) => loadReviewDetails(ids, signal),
  );
  const range = useMemo(() => {
    if (!pendingRows.length) return null;
    return {
      from: pendingRows.reduce((min, r) => (r.start < min ? r.start : min), pendingRows[0]!.start),
      to: pendingRows.reduce((max, r) => (r.end > max ? r.end : max), pendingRows[0]!.end),
    };
  }, [pendingRows]);
  const away = useReviewResource(
    range ? `entity:LeaveRequest:hr-approvals-away:${range.from}:${range.to}` : null,
    (signal) => loadLeaveOverlapping(range!.from, range!.to, ['approved'], signal),
  );
  // Requests the viewer cannot see balances for (not theirs to decide) fall back to the stored
  // balance of the year the leave starts in, which is the year it is taken from.
  const year = Number(today.slice(0, 4));
  const fallback = useMemo(() => {
    const rows = pendingRows.filter((r) => !reviews.data?.get(r.id)?.years.length);
    return {
      ids: [...new Set(rows.map((r) => r.employeeId))].sort(),
      years: [...new Set(rows.map((r) => Number(r.start.slice(0, 4))))].sort(),
    };
  }, [pendingRows, reviews.data]);
  const balances = useReviewResource(
    reviews.data && fallback.ids.length
      ? `entity:LeaveBalance:hr-approvals:${fallback.years.join(',')}:${fallback.ids.join(',')}`
      : null,
    (signal) => loadBalancesOf(fallback.ids, fallback.years, signal),
  );

  const people = useMemo(() => staff.data?.rows ?? [], [staff.data]);
  const employeeIds = useMemo(
    () =>
      [...pendingRows, ...(recent.data?.rows ?? []), ...(away.data?.rows ?? [])].map(
        (r) => r.employeeId,
      ),
    [pendingRows, recent.data, away.data],
  );
  const { nameOf } = useEmployeeNames(people, employeeIds, staff.data !== undefined);
  const typeOf = (id: string) => types.data?.get(id) ?? 'Leave';
  const awayRows = useMemo(() => away.data?.rows ?? [], [away.data]);

  const decisionOf = (row: LeaveRow): ReviewDetails['decision'] =>
    reviews.data?.get(row.id)?.decision ?? 'none';
  const canDecide = (row: LeaveRow) => {
    const decision = decisionOf(row);
    if (decision === 'direct') return can('leave_requests:approve');
    if (decision === 'workflow')
      return Boolean(reviews.data?.get(row.id)?.approvalId) && can('approval_workflows:approve');
    return false;
  };
  const waitingRows = pendingRows.filter((row) => !decided.has(row.id));
  const waiting = waitingRows.length;
  const summary = pendingSummary(waitingRows, reviews.data, today);
  const windowCounts = summary.windows;
  const matches = matchTerms(search);
  const extraFilters = Boolean(search.trim() || mine || attention);
  const clearFilters = () => {
    setSearch('');
    setMine(false);
    setAttention('');
    patch({ when: null, q: null }, { push: true });
  };
  const base: BoardItem[] = [
    ...pendingRows
      .map((row) => ({ row, column: decided.get(row.id) ?? ('pending' as const) }))
      .sort((a, b) => Number(canDecide(b.row)) - Number(canDecide(a.row))),
    ...(recent.data?.rows ?? []).map((row) => ({
      row,
      column: row.status === 'approved' ? ('approved' as const) : ('rejected' as const),
    })),
  ];
  const items = base.filter(({ row, column }) => {
    if (!matches(nameOf(row.employeeId), typeOf(row.typeId))) return false;
    if (column !== 'pending') return !mine && !attention;
    if (when !== 'all' && startWindow(row.start, today) !== when) return false;
    if (mine && !canDecide(row)) return false;
    if (attention === 'balance') return exceedsBalance(reviews.data?.get(row.id));
    if (attention === 'overlaps') return awayAlongside(row, awayRows).size > 0;
    return true;
  });
  const waitingHidden =
    (when !== 'all' || extraFilters) &&
    waiting > 0 &&
    !items.some((item) => item.column === 'pending');

  const settle = (row: LeaveRow, column: Column | null, workflow: boolean) => {
    if (column) {
      setDecided((current) => new Map(current).set(row.id, column));
    }
    invalidateErpResources('entity:LeaveRequest:');
    invalidateErpResources('entity:LeaveBalance:');
    invalidateErpResources('hr:leave-review:');
    if (workflow) {
      invalidateErpResources('entity:ApprovalWorkflow:');
      invalidateErpResources('operations:inbox');
      invalidateErpResources('operations:hub');
    }
  };

  const decide = async (row: LeaveRow, column: 'approved' | 'rejected', reason = '') => {
    if (busy || !canDecide(row) || !waitingRows.some((item) => item.id === row.id)) return;
    const details = reviews.data?.get(row.id);
    const isWorkflow = details?.decision === 'workflow';
    setBusy(row.id);
    try {
      let closed = true;
      if (isWorkflow) {
        const result = await callErpFunction<{ readonly status?: unknown } | undefined>(
          'decideApprovalRequest',
          {
            approval_id: details.approvalId,
            decision: column,
            ...(reason ? { reason } : {}),
          },
        );
        const status =
          result && typeof result === 'object' && typeof result.status === 'string'
            ? result.status.toLowerCase()
            : '';
        closed = status === '' || status === column;
      } else if (column === 'approved') {
        await callErpFunction('approveLeaveRequest', { id: row.id });
      } else {
        await callErpFunction('rejectLeaveRequest', { id: row.id, reason });
      }
      settle(row, closed ? column : null, isWorkflow);
      setRejecting(null);
      toast.push(
        closed
          ? `${nameOf(row.employeeId)}’s ${typeOf(row.typeId).toLowerCase()} ${column === 'approved' ? 'approved' : 'rejected'}`
          : `Approval recorded for ${nameOf(row.employeeId)}’s ${typeOf(row.typeId).toLowerCase()} — waiting for the next stage`,
        'success',
      );
    } catch (err) {
      toast.push(errorText(err, 'That decision did not save.'), 'error');
    } finally {
      setBusy(null);
    }
  };

  const move = async (item: BoardItem, to: string) => {
    if (to === 'approved') await decide(item.row, 'approved');
    else if (to === 'rejected') setRejecting(item.row);
  };

  const columns: ErpBoardColumn[] = [
    {
      id: 'pending',
      title: 'Waiting',
      tone: 'warn',
      meta: when === 'all' ? 'Soonest start first' : WHEN_LABELS[when],
      empty: waitingHidden ? (
        <NoMatches
          bare
          title={
            extraFilters ? 'No waiting leave matches these filters' : 'No waiting leave starts then'
          }
          hint={
            extraFilters
              ? `There are ${countOf(waiting, 'waiting request')} in all.`
              : `Other start dates hold ${countOf(waiting, 'waiting request')}.`
          }
          clearLabel="Show all waiting"
          onClear={clearFilters}
        />
      ) : undefined,
    },
    { id: 'approved', title: 'Approved', tone: 'good', meta: `Last ${DECIDED_DAYS} days` },
    { id: 'rejected', title: 'Rejected', tone: 'bad', meta: `Last ${DECIDED_DAYS} days` },
  ];

  const loading = pending.loading || recent.loading || staff.loading;
  const reload = () => {
    pending.reload();
    recent.reload();
    reviews.reload();
    away.reload();
    staff.reload();
    balances.reload();
    setDecided(new Map());
  };

  const card = ({ row, column }: BoardItem) => {
    const others = column === 'pending' ? awayAlongside(row, awayRows) : new Set<string>();
    const startYear = Number(row.start.slice(0, 4));
    return (
      <LeaveCard
        row={row}
        column={column}
        name={nameOf(row.employeeId)}
        type={typeOf(row.typeId)}
        reason={pending.data?.reasons.get(row.id) ?? recent.data?.reasons.get(row.id)}
        details={reviews.data?.get(row.id)}
        away={others.size}
        awayNames={formatList([...others].map(nameOf))}
        peak={others.size ? peakAway(row, awayRows) : 0}
        fallbackLeft={balances.data?.get(`${row.employeeId}|${row.typeId}|${startYear}`)?.left}
        year={startYear}
        showYear={startYear !== year}
        decidable={column === 'pending' && canDecide(row)}
        busy={busy !== null}
        showDetails={showDetails}
        onApprove={() => void decide(row, 'approved')}
        onReject={() => setRejecting(row)}
      />
    );
  };

  return (
    <ErpPage
      size="large"
      icon={CalendarCheckIcon}
      eyebrow="HR"
      title="Leave approvals"
      description="Leave waiting for a decision, with what each request leaves of the balance and who else is away then. Drag a card, or use its buttons, to decide."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'hr.leave.policy',
              title: 'Leave policy',
            }}
          >
            Leave policy flow
          </LogicFlowButton>
          <RecordAutomationBar entity="LeaveRequest" />
          <RefreshButton
            loading={loading}
            onClick={reload}
            updatedAt={[pending.updatedAt, recent.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {pending.error && !pending.data ? (
          <LoadFailed
            title="Could not load leave requests."
            error={pending.error}
            onRetry={pending.reload}
          />
        ) : (
          <ApprovalTiles
            waiting={
              pending.data
                ? Math.max(0, pending.data.total - pending.data.rows.length + waiting)
                : undefined
            }
            windowCounts={windowCounts}
            short={reviews.data ? summary.short : undefined}
            chained={reviews.data ? summary.chained : undefined}
            decided={recent.data?.total}
            decidedDays={DECIDED_DAYS}
            busy={loading}
          />
        )}
        {pending.data && pending.lastError && (
          <InlineLoadFailed
            quiet
            what="the waiting requests"
            error={pending.lastError}
            onRetry={pending.reload}
          />
        )}
        {reviews.error && (
          <InlineLoadFailed
            quiet={reviews.data !== undefined}
            what="balances and decision rights"
            error={reviews.error}
            onRetry={reviews.reload}
          />
        )}
        {recent.error && !recent.data && (
          <InlineLoadFailed
            what={`the decisions of the last ${DECIDED_DAYS} days`}
            error={recent.error}
            onRetry={recent.reload}
          />
        )}

        <ErpToolbar
          label="Approval controls"
          sticky
          start={
            <Segments<When>
              label="When the leave starts"
              value={when}
              onChange={(value) => patch({ when: value === 'all' ? null : value }, { push: true })}
              options={[
                { value: 'all', label: 'All', count: waiting },
                ...START_WINDOWS.map((w) => ({
                  value: w,
                  label: WHEN_LABELS[w],
                  count: windowCounts[w],
                  ...(w === 'started' && windowCounts.started ? { tone: 'bad' as const } : {}),
                })),
              ]}
            />
          }
          end={
            <>
              <ErpSwitch label="Details on cards" checked={showDetails} onChange={setShowDetails} />
              <ViewToggle
                label="Approvals layout"
                options={[
                  { value: 'review', label: 'Review', icon: PanelRightIcon },
                  { value: 'board', label: 'Board', icon: KanbanSquareIcon },
                ]}
                value={view}
                onChange={setView}
              />
              <ButtonLink
                to={erpModulePath('hr', 'leave-calendar')}
                icon={<CalendarDaysIcon className="size-3.5" />}
              >
                Leave calendar
              </ButtonLink>
            </>
          }
        />
        <ErpToolbar
          label="Find leave requests"
          start={
            <>
              <SearchField
                label="Search leave requests"
                placeholder="Employee or leave type"
                value={search}
                onChange={setSearch}
                onClear={() => setSearch('')}
                slashFocus
                className="w-56 max-w-full"
              />
              <ErpSwitch label="My decisions only" checked={mine} onChange={setMine} />
              <select
                aria-label="Requests needing attention"
                className={cn(INPUT_CLS, 'erp-select w-52 max-w-full')}
                value={attention}
                onChange={(event) => setAttention(event.target.value)}
              >
                <option value="">All requests</option>
                <option value="balance">Over available balance</option>
                <option value="overlaps">Others away at the same time</option>
              </select>
            </>
          }
        />

        <PanelBoundary what="the leave requests">
          {view === 'review' && items.length > 0 ? (
            <>
              {waitingHidden && columns[0]?.empty}
              <ReviewQueue
                label="Leave requests"
                items={items}
                itemKey={(item) => item.row.id}
                activeIndex={Math.max(
                  0,
                  items.findIndex((item) => item.row.id === selectedId),
                )}
                onSelect={(index) => setSelectedId(items[index]?.row.id ?? null)}
                summary={({ row, column }) => ({
                  title: nameOf(row.employeeId),
                  subtitle: `${typeOf(row.typeId)} · ${dayRangeLabel(row.start, row.end)}`,
                  meta: columns.find((option) => option.id === column)?.title ?? column,
                  tone: columns.find((option) => option.id === column)?.tone,
                })}
              >
                {card}
              </ReviewQueue>
            </>
          ) : (
            <ErpBoard
              label="Leave requests by decision"
              columns={columns}
              items={items}
              itemKey={(item) => item.row.id}
              columnOf={(item) => item.column}
              renderCard={card}
              loading={loading && !pending.data}
              canMove={(item, to) =>
                item.column === 'pending' &&
                to !== 'pending' &&
                canDecide(item.row) &&
                busy === null
              }
              onMove={move}
              emptyColumn="Nothing here"
              headingLevel={2}
            />
          )}
        </PanelBoundary>
      </ErpStack>

      <ReasonSheet
        open={rejecting !== null}
        title="Reject leave"
        subtitle={
          rejecting
            ? `${nameOf(rejecting.employeeId)} · ${typeOf(rejecting.typeId)} · ${dayRangeLabel(rejecting.start, rejecting.end)}`
            : undefined
        }
        label="Reason (the employee sees this)"
        confirmLabel="Reject leave"
        busy={busy !== null}
        onConfirm={(reason) => {
          if (rejecting) void decide(rejecting, 'rejected', reason);
        }}
        onClose={() => setRejecting(null)}
      />
    </ErpPage>
  );
}
