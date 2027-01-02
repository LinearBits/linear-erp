import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  InboxIcon,
  LayoutListIcon,
  ListFilterIcon,
  PanelRightIcon,
  Rows3Icon,
  UserCheckIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatDateTime, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { approvedRecord } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as StripLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, NoMatches } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpStack, ErpSwitch, ErpToolbar, SplitView, ViewToggle } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { Segments } from '@erp/components/Segments';
import { usePageKeys } from '@erp/components/pageKeys';
import { invalidationPrefixesForApprovalType, mayDecideApproval } from '../lib/approvals';
import { recordPath, requestLabel } from '../lib/approvalChain';
import {
  filterRequests,
  inboxEmptyReason,
  inboxSummary,
  isOverdue,
  kindCounts,
  kindMix,
  toRequests,
  type InboxBox,
  type InboxRequest,
  type RequestOrder,
} from '../lib/approvalInbox';
import { InboxFilters } from '../components/InboxFilters';
import { InboxEmpty } from '../components/InboxEmpty';
import { InboxKpis } from '../components/InboxKpis';
import { InboxOverview } from '../components/InboxOverview';
import { RefreshFailed } from '../components/PanelParts';
import { RequestCard } from '../components/RequestCard';
import { StandInNotice } from '../components/StandInNotice';
import { StandInSheet } from '../components/StandInSheet';
import { WaitingRuleChanges } from '../components/WaitingRuleChanges';
import { useInboxReads, useStandIns, WAITING_SIZE } from '../components/useInboxReads';

const APPROVALS_LIST = erpModulePath('operations', 'approvals');

const BOX_PARAMS = ['decided', 'mine'] as const;
const BOXES: readonly { value: InboxBox; label: string }[] = [
  { value: 'waiting', label: 'Waiting' },
  { value: 'decided', label: 'Decided' },
  { value: 'mine', label: 'Sent by me' },
];

const CARD_VIEWS = ['review', 'detailed', 'compact'] as const;
const CARD_VIEW_OPTIONS = [
  { value: 'review', label: 'Review', icon: PanelRightIcon },
  { value: 'detailed', label: 'Detailed cards', icon: LayoutListIcon },
  { value: 'compact', label: 'Compact cards', icon: Rows3Icon },
] as const;

function InboxLayout({
  review,
  box,
  inspector,
  children,
}: {
  review: boolean;
  box: InboxBox;
  inspector: ReactNode;
  children: ReactNode;
}) {
  if (!review)
    return (
      <SplitView
        inspectorTitle="Inbox overview"
        width="18rem"
        inspector={inspector}
        inspectorResetKeys={[box]}
      >
        {children}
      </SplitView>
    );
  return (
    <>
      {children}
      <details>
        <summary className={cn(chromeText.sm, 'py-2 font-medium text-ink2')}>
          Inbox overview
        </summary>
        {inspector}
      </details>
    </>
  );
}

/**
 * `/erp/operations/inbox`: approval requests as cards, each with its chain's
 * progress (stages, approvals so far, time limit, escalation). Approve or
 * reject in place (`decideApprovalRequest`); a chain moves on to its next
 * stage by itself. "Sent by me" lists the viewer's own requests
 * (`getMyApprovalRequests`), which needs no right to read everyone's.
 * Keys: j/k move, a approves, r rejects, o opens the record.
 */
export default function ApprovalsInboxPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const canView = can('approvalworkflow:view');
  const canApprove = can('approvalworkflow:approve');
  const [boxParam, setBoxParam] = useQueryParam<'' | (typeof BOX_PARAMS)[number]>('box', '', {
    allowed: BOX_PARAMS,
  });
  const box: InboxBox = canView ? boxParam || 'waiting' : 'mine';
  const canDecide = canApprove && box === 'waiting';
  const [type, setType] = useQueryParam('type', '');
  const [query, setQuery] = useState('');
  const [scope, setScope] = useState('');
  const [order, setOrder] = useState<RequestOrder>('');
  const [rejection, setRejection] = useState<{ id: string; reason: string } | null>(null);
  const startReject = (id: string) =>
    setRejection((previous) => (previous?.id === id ? previous : { id, reason: '' }));
  const [deciding, setDeciding] = useState<string | null>(null);
  const submitting = useRef(false);
  const busy = deciding !== null;
  const [cardView, setCardView] = useViewMode(CARD_VIEWS, 'review', 'cards');
  const [overdueOnly, setOverdueOnly] = useScreenPref<boolean>('overdueOnly', false);
  const overdueFilter = overdueOnly && box === 'waiting';
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 60_000);
    return () => window.clearInterval(timer);
  }, []);

  const showBox = (next: InboxBox) => {
    setBoxParam(next === 'waiting' ? null : next, { push: true, resets: ['type'] });
    setQuery('');
    setScope('');
    setOrder('');
  };
  const clearFilters = () => {
    setType(null);
    setQuery('');
    setScope('');
    if (overdueFilter) setOverdueOnly(false);
  };

  const { waiting, decided, mine } = useInboxReads(canView, box);
  const availableToDecide = canDecide && !waiting.loading && !waiting.lastError && !waiting.error;
  const stands = useStandIns(canApprove);
  const [standInParam, setStandInParam] = useQueryParam('stand-in', '');

  const waitingAll = useMemo(() => toRequests(waiting.data?.items, now, true), [waiting.data, now]);
  // Requests the viewer sent (or whose stage they approved) wait for someone else.
  const viewer = useErpViewer();
  const notTheirs = useMemo(
    () =>
      new Set(
        (waiting.data?.items ?? [])
          .filter((row) => !mayDecideApproval(row, { ...viewer, now }))
          .map((row) => String(row.id)),
      ),
    [waiting.data, viewer, now],
  );
  const source = box === 'waiting' ? waiting : box === 'decided' ? decided : mine;
  const list = useMemo(() => {
    if (box === 'waiting') return overdueFilter ? waitingAll.filter(isOverdue) : waitingAll;
    if (box === 'decided') return toRequests(decided.data?.items, now, true);
    return toRequests(mine.data, now, false);
  }, [box, overdueFilter, waitingAll, decided.data, mine.data, now]);
  const activeScope =
    box === 'waiting'
      ? scope === 'escalated' || (scope === 'stand-in' && canDecide)
        ? scope
        : ''
      : ['approved', 'rejected', 'cancelled', ...(box === 'mine' ? ['pending'] : [])].includes(
            scope,
          )
        ? scope
        : '';
  const activeOrder = box === 'waiting' || order === 'oldest' ? order : '';
  const shown = useMemo(
    () =>
      filterRequests(
        type ? list.filter((r) => r.type === type) : list,
        query,
        activeScope,
        activeOrder,
      ),
    [list, type, query, activeScope, activeOrder],
  );
  const resultsRef = useRef<HTMLDivElement>(null);
  const kpisRef = useRef<HTMLDListElement>(null);
  const rescueAfterDecision = useFocusRescue(resultsRef, {
    fallback: () => resultsRef.current?.querySelector<HTMLElement>('li[aria-current="true"]'),
  });
  const kinds = useMemo(() => kindCounts(list), [list]);
  const summary = useMemo(() => inboxSummary(waitingAll), [waitingAll]);
  const mix = useMemo(() => kindMix(kindCounts(waitingAll)), [waitingAll]);

  const view = JSON.stringify([box, type, overdueFilter, query, activeScope, activeOrder]);
  const [cursorAt, setCursorAt] = useState({ view, index: 0 });
  const cursor = cursorAt.view === view ? cursorAt.index : 0;
  const activeIndex = Math.min(cursor, Math.max(0, shown.length - 1));
  const active: InboxRequest | undefined = shown[activeIndex];

  const decide = async (
    request: InboxRequest,
    decision: 'approved' | 'rejected',
    reason?: string,
  ) => {
    if (
      submitting.current ||
      !availableToDecide ||
      request.status !== 'pending' ||
      notTheirs.has(request.id)
    )
      return;
    submitting.current = true;
    setDeciding(request.id);
    try {
      await callErpFunction('decideApprovalRequest', {
        approval_id: request.id,
        decision,
        ...(reason ? { reason } : {}),
      });
      for (const prefix of invalidationPrefixesForApprovalType(request.type)) {
        invalidateErpResources(prefix);
      }
      setRejection((previous) => (previous?.id === request.id ? null : previous));
      rescueAfterDecision();
      toast.push(
        decision === 'approved'
          ? `${requestLabel(request.type)} approved`
          : `${requestLabel(request.type)} rejected`,
        'success',
      );
    } catch (err) {
      const message = err instanceof Error && err.message ? err.message : 'Could not decide.';
      toast.push(message.charAt(0).toUpperCase() + message.slice(1), 'error');
    } finally {
      submitting.current = false;
      setDeciding(null);
    }
  };

  const last = shown.length - 1;
  const move = (step: number) =>
    setCursorAt({ view, index: Math.max(0, Math.min(last, Math.min(cursor, last) + step)) });
  const decidable =
    active &&
    !busy &&
    availableToDecide &&
    active.status === 'pending' &&
    !notTheirs.has(active.id) &&
    rejection?.id !== active.id;
  const activeLink = active && !busy ? recordPath(active.type, active.recordId) : null;
  usePageKeys({
    ...(shown.length > 0
      ? {
          j: { run: () => move(1), label: 'Next request' },
          ArrowDown: () => move(1),
          k: { run: () => move(-1), label: 'Previous request' },
          ArrowUp: () => move(-1),
        }
      : {}),
    ...(decidable
      ? {
          a: { run: () => void decide(active, 'approved'), label: 'Approve the request' },
          r: { run: () => startReject(active.id), label: 'Reject the request' },
        }
      : {}),
    ...(activeLink
      ? { o: { run: () => void navigate(activeLink), label: 'Open the record' } }
      : {}),
  });

  const review = cardView === 'review';
  const compact = cardView === 'compact';
  const card = (request: InboxRequest, i: number) => (
    <RequestCard
      key={request.id}
      request={request}
      now={now}
      active={i === activeIndex}
      compact={compact}
      review={review}
      canDecide={availableToDecide && !notTheirs.has(request.id)}
      forSomebodyElse={canDecide && notTheirs.has(request.id)}
      decidesFor={stands.data?.people.find((p) => p.id === request.decidesFor)?.name}
      rejecting={rejection?.id === request.id}
      reason={rejection?.id === request.id ? rejection.reason : ''}
      setReason={(reason) => setRejection({ id: request.id, reason })}
      busy={busy}
      deciding={deciding === request.id}
      onFocus={() => setCursorAt({ view, index: i })}
      onApprove={() => void decide(request, 'approved')}
      onReject={(reason) => void decide(request, 'rejected', reason)}
      onStartReject={() => startReject(request.id)}
      onCancelReject={() => setRejection(null)}
    />
  );
  const reads = canView && box !== 'waiting' ? [source, waiting] : [source];
  const reloadAll = () => {
    setNow(new Date());
    for (const read of reads) read.reload();
  };

  return (
    <ErpPage
      size="large"
      icon={InboxIcon}
      eyebrow="Operations"
      title="Approvals inbox"
      description="Requests waiting for a decision, where each stands in its chain. j / k to move, a to approve, r to reject, o to open the record."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'approval.route',
              title: 'Approval routing rule',
            }}
          >
            Routing rule flow
          </LogicFlowButton>
          <RefreshButton
            loading={reads.some((read) => read.loading)}
            onClick={reloadAll}
            updatedAt={reads.map((read) => read.updatedAt ?? null)}
          />
          <RecordAutomationBar entity={approvedRecord(type) ?? 'ApprovalWorkflow'} />
          {canApprove && (
            <Btn
              variant="quiet"
              icon={<UserCheckIcon className="size-3.5" />}
              onClick={() => setStandInParam('open')}
            >
              Stand-ins
            </Btn>
          )}
          {canView && (
            <ButtonLink
              to={`${APPROVALS_LIST}?view=table${type ? `&f.entity_type=${encodeURIComponent(type)}&status=all` : ''}`}
              variant="quiet"
              icon={<ListFilterIcon className="size-3.5" />}
            >
              As a list
            </ButtonLink>
          )}
        </>
      }
    >
      <ErpStack>
        <StandInNotice
          list={stands.data}
          userId={viewer.userId ?? ''}
          onOpen={() => setStandInParam('open')}
        />
        <WaitingRuleChanges />
        {canView &&
          (waiting.data ? (
            <>
              <InboxKpis ref={kpisRef} total={waiting.data.total} summary={summary} />
              <RefreshFailed
                what="the waiting requests"
                error={box !== 'waiting' ? waiting.lastError : null}
                onRetry={waiting.reload}
                landing={kpisRef}
              />
            </>
          ) : !waiting.error ? (
            <KpiStripSkeleton count={4} />
          ) : box !== 'waiting' ? (
            <StripLoadFailed
              what="the waiting requests"
              error={waiting.error}
              onRetry={waiting.reload}
            />
          ) : null)}

        <InboxLayout
          review={review}
          box={box}
          inspector={
            <InboxOverview mix={box === 'waiting' ? mix : null} canDecide={availableToDecide} />
          }
        >
          <ErpStack tight>
            <ErpToolbar
              label="Requests"
              sticky
              start={
                <>
                  <Segments
                    label="Box"
                    value={box}
                    onChange={showBox}
                    options={BOXES.filter((b) => canView || b.value === 'mine').map((b) => ({
                      ...b,
                      ...(b.value === 'waiting' && waiting.data
                        ? { count: waiting.data.total, tone: 'warn' as const }
                        : {}),
                    }))}
                  />
                  {kinds.length > 1 && (
                    <Segments
                      label="Kind of request"
                      value={type}
                      onChange={(value) => setType(value)}
                      options={[
                        { value: '', label: 'All', count: list.length },
                        ...kinds.map(([value, count]) => ({
                          value,
                          label: requestLabel(value),
                          count,
                        })),
                      ]}
                    />
                  )}
                </>
              }
              end={
                <>
                  {box === 'waiting' && (
                    <ErpSwitch
                      checked={overdueOnly}
                      onChange={setOverdueOnly}
                      label="Only overdue"
                    />
                  )}
                  <ViewToggle
                    label="Card layout"
                    options={CARD_VIEW_OPTIONS}
                    value={cardView}
                    onChange={setCardView}
                  />
                </>
              }
            />

            {source.data && list.length > 0 && (
              <InboxFilters
                box={box}
                canDecide={canDecide}
                scope={activeScope}
                setScope={setScope}
                order={activeOrder}
                setOrder={setOrder}
                query={query}
                setQuery={setQuery}
                shown={shown.length}
                listed={list.length}
              />
            )}
            <div ref={resultsRef} tabIndex={-1} className="rounded-[var(--radius)]">
              {source.lastError && source.data ? (
                <StripLoadFailed
                  quiet
                  what="the requests"
                  error={source.lastError}
                  onRetry={source.reload}
                  className="mb-[var(--erp-gap,0.5rem)]"
                />
              ) : null}
              <PanelBoundary what="the requests" resetKeys={[view]}>
                {source.error && !source.data ? (
                  <LoadFailed
                    title="The requests could not load"
                    error={source.error}
                    onRetry={source.reload}
                  />
                ) : !source.data ? (
                  <ErpStack tight role="status" aria-label="Loading requests">
                    {[0, 1, 2].map((i) => (
                      <Skeleton key={i} className={cn('w-full', compact ? 'h-16' : 'h-24')} />
                    ))}
                  </ErpStack>
                ) : shown.length === 0 && list.length > 0 && (query.trim() || activeScope) ? (
                  <NoMatches
                    title="No matching requests"
                    hint="Try a different search or filter."
                    onClear={clearFilters}
                  />
                ) : shown.length === 0 ? (
                  <InboxEmpty
                    reason={inboxEmptyReason({
                      kindPicked: type !== '',
                      listed: list.length,
                      overdueOnly: overdueFilter,
                      waiting: waitingAll.length,
                    })}
                    box={box}
                    type={type}
                    canView={canView}
                    onClear={clearFilters}
                    onBox={showBox}
                  />
                ) : review ? (
                  <ReviewQueue
                    label="Approval requests"
                    items={shown}
                    itemKey={(request) => request.id}
                    activeIndex={activeIndex}
                    onSelect={(index) => setCursorAt({ view, index })}
                    summary={(request) => ({
                      title: request.reference || requestLabel(request.type),
                      subtitle: [
                        request.reference && requestLabel(request.type),
                        formatDateTime(request.createdAt),
                      ]
                        .filter(Boolean)
                        .join(' · '),
                      meta: isOverdue(request)
                        ? 'Overdue'
                        : request.status === 'pending'
                          ? 'Waiting'
                          : request.status,
                      tone:
                        isOverdue(request) || request.status === 'rejected'
                          ? 'bad'
                          : request.status === 'approved'
                            ? 'good'
                            : request.status === 'pending'
                              ? 'warn'
                              : 'neutral',
                    })}
                  >
                    {(request, index) => (
                      <ul className="m-0 list-none p-0">{card(request, index)}</ul>
                    )}
                  </ReviewQueue>
                ) : (
                  <ErpStack as="ul" tight aria-label="Approval requests">
                    {shown.map(card)}
                  </ErpStack>
                )}
              </PanelBoundary>
            </div>
            {box === 'waiting' && waiting.data && waiting.data.total > WAITING_SIZE && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {`${showingOf(WAITING_SIZE, waiting.data.total, 'request')}, newest first. `}
                <Link
                  className="text-[var(--eh-ink)] underline"
                  to={`${APPROVALS_LIST}?view=table`}
                >
                  See them all as a list
                </Link>
              </p>
            )}
          </ErpStack>
        </InboxLayout>
      </ErpStack>
      {canApprove && (
        <StandInSheet
          open={standInParam !== ''}
          onClose={() => setStandInParam(null)}
          stands={stands}
          userId={viewer.userId ?? ''}
        />
      )}
    </ErpPage>
  );
}
