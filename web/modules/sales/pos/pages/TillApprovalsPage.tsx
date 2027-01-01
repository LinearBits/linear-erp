import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2Icon,
  ClockIcon,
  LayoutGridIcon,
  PanelRightIcon,
  ShieldCheckIcon,
  XCircleIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  RADIUS_SHELL,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useAuth } from '@/platform/session/authContext';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpGrid, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Monogram } from '@erp/components/CommerceBlocks';
import { focusLanding } from '@erp/components/focusRescue';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import {
  approvalRefusal,
  decisionPayload,
  REMOTE_TTL_MS,
  timeLeft,
  tillRequestFrom,
  type TillRequest,
} from '../lib/approval';
import { useHeldError } from '../lib/usePos';
import { loadPages } from '../lib/loadPages';

const REFRESH_MS = 5000;
const URGENT_MS = 2 * 60_000;
const REQUESTS_KEY = 'entity:ApprovalWorkflow:pos-till-approvals';

/** How long the oldest request has waited: "under a minute", "3 minutes". */
function waitedFor(submittedAt: number | null, now: number): string {
  const mins = submittedAt === null ? 0 : Math.floor((now - submittedAt) / 60_000);
  return mins < 1 ? 'under a minute' : countOf(mins, 'minute');
}

interface DecisionDraft {
  readonly rejecting: boolean;
  readonly reason: string;
  readonly busy: 'approve' | 'reject' | null;
  readonly error: string | null;
  readonly saved: boolean;
}

const initialDraft: DecisionDraft = {
  rejecting: false,
  reason: '',
  busy: null,
  error: null,
  saved: false,
};

function RequestCard({
  request,
  draft,
  updateDraft,
  review,
  now,
  money,
  mayDecide,
  ownRequest,
  approverName,
  onDecided,
}: {
  readonly request: TillRequest;
  readonly draft: DecisionDraft;
  readonly updateDraft: (patch: Partial<DecisionDraft>) => void;
  readonly review: boolean;
  readonly now: number;
  readonly money: (n: number) => string;
  readonly mayDecide: boolean;
  readonly ownRequest: boolean;
  readonly approverName: string;
  readonly onDecided: () => void;
}) {
  const toast = useToast();
  const { rejecting, reason, busy, error, saved } = draft;
  const needsReason = request.action === 'cash_out';
  const missingReason = needsReason && !reason.trim();

  const decide = async (decision: 'approve' | 'reject') => {
    if (busy || saved || request.stale || ownRequest || !mayDecide || request.submittedAt === null)
      return;
    if (decision === 'reject' && missingReason) return;
    if (timeLeft(request.submittedAt, Date.now()) === '0:00') {
      updateDraft({ error: 'This request expired. The cashier can ask again.' });
      return;
    }
    updateDraft({ busy: decision, error: null });
    try {
      await callErpFunction(
        'decidePosRemoteApproval',
        decisionPayload(request, decision, approverName, reason),
      );
      toast.push(
        decision === 'approve' ? 'Approved: the till finishes it now' : 'Turned down',
        'success',
      );
      updateDraft({ saved: true });
      onDecided();
    } catch (err) {
      updateDraft({ error: approvalRefusal(err, 'The decision was not saved.') });
    } finally {
      updateDraft({ busy: null });
    }
  };

  return (
    <li
      className={cn(
        'flex flex-col gap-2',
        !review && RADIUS_SHELL,
        !review && 'erp-card border border-edge bg-panel p-3',
        request.stale && 'opacity-60',
      )}
    >
      <div className="flex items-start gap-2.5">
        <Monogram name={request.cashier || request.register || request.title} size="md" />
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.sm, 'font-semibold text-ink')}>{request.title}</p>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[request.cashier || 'A cashier', request.register].filter(Boolean).join(' · ')}
          </p>
        </div>
        {request.shownAmount !== null && (
          <p className={cn(chromeText.title, 'erp-num font-semibold text-[var(--eh-ink)]')}>
            {money(request.shownAmount)}
          </p>
        )}
      </div>
      {request.reason && (
        <p className={cn(chromeText.sm, 'rounded bg-panel2 px-2 py-1 text-ink2')}>
          “{request.reason}”
        </p>
      )}
      {request.discountPct !== null && (
        <p className={cn(chromeText.sm, 'text-ink2')}>
          Discount {formatPercent(request.discountPct, 2)}
        </p>
      )}
      {request.rule && (
        <p className={cn(chromeText.xs, 'text-ink2')}>Your rule asks for this: {request.rule}</p>
      )}
      <p className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3 tabular-nums')}>
        <ClockIcon aria-hidden="true" className="size-3" />
        {saved ? (
          'Decision saved. Checking for updates…'
        ) : request.submittedAt === null ? (
          'Request time unavailable. Ask the cashier to send it again.'
        ) : request.stale ? (
          'Expired: the cashier can ask again'
        ) : (
          <>
            <Timestamp value={request.submittedAt} show="relative" />
            {` · ${timeLeft(request.submittedAt, now)} left`}
          </>
        )}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      {ownRequest && !saved && !request.stale && (
        <p className={cn(chromeText.sm, 'text-ink2')}>Another manager must decide your request.</p>
      )}
      {mayDecide && !ownRequest && !request.stale && !saved && (
        <>
          {rejecting && (
            <Field label="Why not? The cashier sees this." dense required={needsReason}>
              <TextInput
                placeholder={
                  needsReason
                    ? 'Explain why cash cannot leave this drawer.'
                    : 'Explain your decision.'
                }
                value={reason}
                disabled={busy !== null}
                maxLength={200}
                autoFocus
                onChange={(e) => updateDraft({ reason: e.target.value, error: null })}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing && busy === null) {
                    e.preventDefault();
                    void decide('reject');
                  }
                }}
              />
            </Field>
          )}
          <div className="flex flex-wrap justify-end gap-1.5">
            {rejecting ? (
              <>
                <Btn
                  size="sm"
                  variant="quiet"
                  disabled={busy !== null}
                  onClick={() => updateDraft({ rejecting: false, reason: '' })}
                >
                  Back
                </Btn>
                <Btn
                  size="sm"
                  variant="danger"
                  icon={<XCircleIcon className="size-3.5" />}
                  loading={busy === 'reject'}
                  disabled={missingReason}
                  onClick={() => void decide('reject')}
                >
                  {busy === 'reject' ? 'Turning down…' : 'Turn down'}
                </Btn>
              </>
            ) : (
              <>
                <Btn
                  size="sm"
                  variant="ghost"
                  disabled={busy !== null}
                  onClick={() => updateDraft({ rejecting: true })}
                >
                  Turn down…
                </Btn>
                <Btn
                  size="sm"
                  variant="good"
                  icon={<CheckCircle2Icon className="size-3.5" />}
                  loading={busy === 'approve'}
                  onClick={() => void decide('approve')}
                >
                  {busy === 'approve' ? 'Approving…' : 'Approve'}
                </Btn>
              </>
            )}
          </div>
        </>
      )}
    </li>
  );
}

/**
 * Till approvals: what cashiers asked a manager for from the till (a discount,
 * a refund, cash back on a card sale, a void), live. An
 * approval goes to that cashier's till alone, for exactly the amount shown;
 * a request nobody answers runs out after 10 minutes.
 */
export default function TillApprovalsPage() {
  const can = useErpCan();
  const auth = useAuth();
  const currency = useErpCurrency();
  const money = (n: number) => formatMoney(n, currency);
  const [now, setNow] = useState(() => Date.now());
  const requests = useReviewResource(REQUESTS_KEY, async (signal) => {
    const result = await loadPages(
      'ApprovalWorkflow',
      {
        sort: '-created_at',
        filter: { entity_type: 'POSApproval', status: 'pending' },
        fields: ['id', 'status', 'raw_payload', 'created_at'],
      },
      signal,
    );
    return { items: result.rows, total: result.total, capped: result.capped };
  });
  const { reload } = requests;
  const requestsError = useHeldError(requests);
  useEffect(() => {
    const timer = window.setInterval(() => {
      setNow(Date.now());
      if (document.visibilityState === 'visible' && !requests.loading) reload();
    }, REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [reload, requests.loading]);

  const list = useMemo(
    () =>
      [...new Map((requests.data?.items ?? []).map((row) => [row.id, row])).values()]
        .flatMap((row) => {
          const request = tillRequestFrom(row, now);
          return request ? [request] : [];
        })
        .sort(
          (a, b) =>
            Number(a.stale) - Number(b.stale) || (a.submittedAt ?? 0) - (b.submittedAt ?? 0),
        ),
    [requests.data, now],
  );
  const waiting = list.filter((r) => !r.stale);
  const [showExpired, setShowExpired] = useScreenPref<boolean>('show-expired', true);
  const [query, setQuery] = useQueryText('q');
  const [action, setAction] = useQueryParam('action', '');
  const [priority, setPriority] = useQueryParam<string>('priority', '', {
    allowed: ['', 'newest', 'amount'],
  });
  const [urgent, setUrgent] = useQueryParam('urgent', '');
  const urgentOnly = urgent === '1';
  const expiring = (request: TillRequest) =>
    !request.stale &&
    request.submittedAt !== null &&
    now - request.submittedAt >= REMOTE_TTL_MS - URGENT_MS;
  const urgentCount = waiting.filter(expiring).length;
  const term = query.trim().toLowerCase();
  const actions = new Map(list.map((request) => [request.action, request.title]));
  const shown = (showExpired ? list : waiting).filter(
    (request) =>
      (!action || request.action === action) &&
      (!urgentOnly || expiring(request)) &&
      (!term ||
        [request.cashier, request.register, request.title, request.reason, request.rule].some(
          (value) => value.toLowerCase().includes(term),
        )),
  );
  if (priority) {
    shown.sort(
      (a, b) =>
        Number(a.stale) - Number(b.stale) ||
        (priority === 'newest'
          ? (b.submittedAt ?? 0) - (a.submittedAt ?? 0)
          : (b.shownAmount ?? -1) - (a.shownAmount ?? -1)),
    );
  }
  const clearFilters = () => {
    setQuery('');
    setAction(null, { resets: ['priority', 'urgent'] });
  };
  const [layout, setLayout] = useViewMode(['review', 'cards'] as const, 'review', 'approvalLayout');
  // A notification links to its request; the list's first otherwise.
  const [selected, setSelected] = useQueryParam('record', '');
  const selectedId = shown.find((request) => request.id === selected)?.id ?? shown[0]?.id ?? null;
  const [drafts, setDrafts] = useState<ReadonlyMap<string, DecisionDraft>>(new Map());
  useEffect(() => {
    setDrafts((current) => {
      if (!current.size) return current;
      const live = new Set(list.map((request) => request.id));
      const retained = new Map([...current].filter(([id]) => live.has(id)));
      return current.size === retained.size ? current : retained;
    });
  }, [list]);
  const expired = list.length - waiting.length;
  const mayDecide = can('pos:approve');
  const approverName = auth.profile?.display_name ?? '';
  const status = useRef<HTMLParagraphElement>(null);
  /** The decided card leaves the list; focus goes to the waiting count, which says what is left. */
  const decided = () => {
    invalidateErpResources('entity:ApprovalWorkflow:');
    if (status.current) focusLanding(status.current);
    reload();
  };
  const card = (request: TillRequest) => (
    <RequestCard
      key={request.id}
      request={request}
      draft={drafts.get(request.id) ?? initialDraft}
      updateDraft={(patch) =>
        setDrafts((current) =>
          new Map(current).set(request.id, {
            ...(current.get(request.id) ?? initialDraft),
            ...patch,
          }),
        )
      }
      review={layout === 'review'}
      now={now}
      money={money}
      mayDecide={mayDecide}
      ownRequest={Boolean(auth.userId && request.requesterId === auth.userId)}
      approverName={approverName}
      onDecided={decided}
    />
  );

  return (
    <ErpPage
      size="large"
      icon={ShieldCheckIcon}
      eyebrow="Point of sale"
      title="Till approvals"
      description="What cashiers asked a manager for at the till. Approving sends it to that till alone, for exactly the amount shown."
      actions={
        <>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pos.overring.policy', title: 'POS overring policy' }}
          >
            Overring policy
          </LogicFlowButton>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'sales.discount_approval',
              title: 'Discount approval policy',
            }}
          >
            Discount rule
          </LogicFlowButton>
          <RecordAutomationBar entity="Sale" />
          <RefreshButton
            loading={requests.loading}
            onClick={reload}
            updatedAt={requests.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Till request options"
          sticky
          start={
            <p
              ref={status}
              tabIndex={-1}
              className={cn(chromeText.sm, 'text-ink2 outline-none')}
              aria-live="polite"
            >
              {requests.data
                ? waiting.length === 0
                  ? 'Nothing waiting. New requests appear here within a few seconds.'
                  : `${formatCount(waiting.length)} waiting · the oldest for ${waitedFor(waiting[0]?.submittedAt ?? null, now)}`
                : ''}
              {!mayDecide && requests.data && waiting.length > 0
                ? ' · Your role can see these but not decide them.'
                : ''}
              {requests.data &&
                (requests.data.capped || requests.data.total > requests.data.items.length) && (
                  <span className="block text-warn">{`Only the newest ${countOf(requests.data.items.length, 'request')} are shown.`}</span>
                )}
              {requestsError && requests.data ? (
                <span className="block text-warn">
                  {`Could not check for new requests (${requestsError}). Trying again every few seconds.`}
                </span>
              ) : null}
            </p>
          }
          end={
            <>
              <SearchField
                label="Search requests"
                placeholder="Cashier, till or reason"
                value={query}
                onChange={setQuery}
                className="w-48 max-w-full"
                slashFocus
              />
              <select
                aria-label="Request type"
                value={action}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => setAction(event.target.value)}
              >
                <option value="">All types</option>
                {[...actions].map(([key, title]) => (
                  <option key={key} value={key}>
                    {title}
                  </option>
                ))}
              </select>
              <select
                aria-label="Request priority"
                value={priority}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => setPriority(event.target.value)}
              >
                <option value="">Oldest first</option>
                <option value="newest">Newest first</option>
                <option value="amount">Highest amount first</option>
              </select>
              <ErpSwitch
                checked={urgentOnly}
                onChange={(on) => setUrgent(on ? '1' : null)}
                label="Expiring in 2 minutes"
                hint={urgentCount ? countOf(urgentCount, 'request') : undefined}
                className="items-center"
              />
              <ErpSwitch
                checked={showExpired}
                onChange={setShowExpired}
                label="Show expired requests"
                hint={
                  expired > 0
                    ? `${formatCount(expired)} expired, ${showExpired ? 'dimmed at the end' : 'hidden'}`
                    : undefined
                }
                className="items-center"
              />
              <ViewToggle
                label="Till approvals layout"
                options={[
                  { value: 'review', label: 'Review', icon: PanelRightIcon },
                  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
                ]}
                value={layout}
                onChange={setLayout}
              />
            </>
          }
        />
        {requestsError && !requests.data ? (
          <LoadFailed
            title="Could not load till requests."
            error={requestsError}
            onRetry={reload}
          />
        ) : !requests.data ? (
          <ErpGrid as="ul" min="20rem" label="Loading till requests" aria-busy="true">
            {[0, 1, 2].map((n) => (
              <li key={n}>
                <Skeleton className="h-32 w-full" />
              </li>
            ))}
          </ErpGrid>
        ) : shown.length === 0 && (term || action || urgentOnly) ? (
          <NoMatches query={query} onClear={clearFilters} />
        ) : shown.length === 0 ? (
          <EmptyState
            icon={
              <span className="erp-chip erp-chip--solid size-11">
                <ShieldCheckIcon aria-hidden="true" className="size-5" />
              </span>
            }
            title="No till is waiting on a manager"
            hint="When a cashier asks for a discount, a refund or a void, it shows up here."
            action={
              expired > 0 && !showExpired ? (
                <Btn size="xs" variant="quiet" onClick={() => setShowExpired(true)}>
                  Show expired requests
                </Btn>
              ) : (
                <Btn size="xs" variant="quiet" onClick={reload}>
                  Check now
                </Btn>
              )
            }
          />
        ) : layout === 'review' ? (
          <ReviewQueue
            label="Till requests"
            items={shown}
            itemKey={(request) => request.id}
            activeIndex={shown.findIndex((request) => request.id === selectedId)}
            onSelect={(index) => setSelected(shown[index]?.id ?? null)}
            summary={(request) => ({
              title: request.cashier || request.register || 'Cashier',
              subtitle: [request.register, request.title].filter(Boolean).join(' · '),
              meta: request.stale
                ? 'Expired'
                : request.shownAmount === null
                  ? ''
                  : money(request.shownAmount),
              tone: request.stale ? 'neutral' : 'warn',
            })}
          >
            {(request) => <ul className="m-0 list-none p-0">{card(request)}</ul>}
          </ReviewQueue>
        ) : (
          <ErpGrid as="ul" min="20rem" label="Till requests">
            {shown.map(card)}
          </ErpGrid>
        )}
      </ErpStack>
    </ErpPage>
  );
}
