import { useMemo, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Inbox, LayoutList, ListFilter, Rows3 } from 'lucide-react';
import { chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as StripLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpStack, ErpSwitch, ErpToolbar, SplitView, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { usePageKeys } from '@erp/components/pageKeys';
import { mayDecideApproval } from '../approvals';
import { recordPath, requestLabel } from '../lib/approvalChain';
import {
  inboxEmptyReason,
  inboxSummary,
  isOverdue,
  kindCounts,
  kindMix,
  toRequests,
  type InboxBox,
  type InboxRequest,
} from '../lib/approvalInbox';
import { InboxEmpty } from '../ui/InboxEmpty';
import { InboxKpis } from '../ui/InboxKpis';
import { InboxOverview } from '../ui/InboxOverview';
import { RefreshFailed } from '../ui/PanelParts';
import { RequestCard } from '../ui/RequestCard';
import { useInboxReads, WAITING_SIZE } from '../ui/useInboxReads';

const APPROVALS_LIST = erpModulePath('operations', 'approvals');

const BOX_PARAMS = ['decided', 'mine'] as const;
const BOXES: readonly { value: InboxBox; label: string }[] = [
  { value: 'waiting', label: 'Waiting' },
  { value: 'decided', label: 'Decided' },
  { value: 'mine', label: 'Sent by me' },
];

type CardView = 'detailed' | 'compact';
const CARD_VIEWS = ['detailed', 'compact'] as const;
const CARD_VIEW_OPTIONS = [
  { value: 'detailed', label: 'Detailed cards', icon: LayoutList },
  { value: 'compact', label: 'Compact cards', icon: Rows3 },
] as const;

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
  const canDecide = canApprove && box !== 'mine';
  const [type, setType] = useQueryParam('type', '');
  const [rejecting, setRejecting] = useState<string | null>(null);
  const [deciding, setDeciding] = useState<string | null>(null);
  const busy = deciding !== null;
  const [cardView, setCardView] = useViewMode<CardView>(CARD_VIEWS, 'detailed', 'cards');
  const [overdueOnly, setOverdueOnly] = useScreenPref<boolean>('overdueOnly', false);
  const overdueFilter = overdueOnly && box === 'waiting';
  const now = useMemo(() => new Date(), []);

  const showBox = (next: InboxBox) => {
    setBoxParam(next === 'waiting' ? null : next, { push: true });
    setType(null);
  };
  const clearFilters = () => {
    setType(null);
    if (overdueFilter) setOverdueOnly(false);
  };

  const { waiting, decided, mine } = useInboxReads(canView, box);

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
  const shown = useMemo(() => (type ? list.filter((r) => r.type === type) : list), [list, type]);
  const resultsRef = useRef<HTMLDivElement>(null);
  const kpisRef = useRef<HTMLDListElement>(null);
  const rescueAfterDecision = useFocusRescue(resultsRef, {
    fallback: () => resultsRef.current?.querySelector<HTMLElement>('li[aria-current="true"]'),
  });
  const kinds = useMemo(() => kindCounts(list), [list]);
  const summary = useMemo(() => inboxSummary(waitingAll), [waitingAll]);
  const mix = useMemo(() => kindMix(kindCounts(waitingAll)), [waitingAll]);

  const view = `${box}|${type}|${overdueFilter}`;
  const [cursorAt, setCursorAt] = useState({ view, index: 0 });
  const cursor = cursorAt.view === view ? cursorAt.index : 0;
  const activeIndex = Math.min(cursor, Math.max(0, shown.length - 1));
  const active: InboxRequest | undefined = shown[activeIndex];

  const decide = async (
    request: InboxRequest,
    decision: 'approved' | 'rejected',
    reason?: string,
  ) => {
    setDeciding(request.id);
    try {
      await callErpFunction('decideApprovalRequest', {
        approval_id: request.id,
        decision,
        ...(reason ? { reason } : {}),
      });
      invalidateErpResources('operations:inbox');
      invalidateErpResources('operations:hub');
      invalidateErpResources('entity:ApprovalWorkflow');
      setRejecting(null);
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
      setDeciding(null);
    }
  };

  const last = shown.length - 1;
  const move = (step: number) =>
    setCursorAt({ view, index: Math.max(0, Math.min(last, Math.min(cursor, last) + step)) });
  const decidable =
    active && !busy && canDecide && active.status === 'pending' && !notTheirs.has(active.id);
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
          r: { run: () => setRejecting(active.id), label: 'Reject the request' },
        }
      : {}),
    ...(activeLink
      ? { o: { run: () => void navigate(activeLink), label: 'Open the record' } }
      : {}),
  });

  const compact = cardView === 'compact';
  const reads = canView && box !== 'waiting' ? [source, waiting] : [source];
  const reloadAll = () => {
    for (const read of reads) read.reload();
  };

  return (
    <ErpPage
      icon={Inbox}
      eyebrow="Operations"
      title="Approvals inbox"
      description="Requests waiting for a decision, where each stands in its chain. j / k to move, a to approve, r to reject, o to open the record."
      actions={
        <>
          <RefreshButton
            loading={reads.some((read) => read.loading)}
            onClick={reloadAll}
            updatedAt={reads.map((read) => read.updatedAt ?? null)}
          />
          <ButtonLink
            to={`${APPROVALS_LIST}${type ? `?f.entity_type=${encodeURIComponent(type)}&status=all` : ''}`}
            variant="quiet"
            icon={<ListFilter className="size-3.5" />}
          >
            As a list
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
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

        <SplitView
          inspectorTitle="Inbox overview"
          width="18rem"
          inspector={<InboxOverview mix={box === 'waiting' ? mix : null} canDecide={canDecide} />}
          inspectorResetKeys={[box]}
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
              <PanelBoundary what="the requests" resetKeys={[box, type, overdueFilter]}>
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
                ) : (
                  <ErpStack as="ul" tight aria-label="Approval requests">
                    {shown.map((request, i) => (
                      <RequestCard
                        key={request.id}
                        request={request}
                        now={now}
                        active={i === activeIndex}
                        compact={compact}
                        canDecide={canDecide && !notTheirs.has(request.id)}
                        rejecting={rejecting === request.id}
                        busy={busy}
                        deciding={deciding === request.id}
                        onFocus={() => setCursorAt({ view, index: i })}
                        onApprove={() => void decide(request, 'approved')}
                        onReject={(reason) => void decide(request, 'rejected', reason)}
                        onStartReject={() => setRejecting(request.id)}
                        onCancelReject={() => setRejecting(null)}
                      />
                    ))}
                  </ErpStack>
                )}
              </PanelBoundary>
            </div>
            {box === 'waiting' && waiting.data && waiting.data.total > WAITING_SIZE && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {`${showingOf(WAITING_SIZE, waiting.data.total, 'request')}, newest first. `}
                <Link className="text-[var(--eh-ink)] underline" to={APPROVALS_LIST}>
                  See them all as a list
                </Link>
              </p>
            )}
          </ErpStack>
        </SplitView>
      </ErpStack>
    </ErpPage>
  );
}
