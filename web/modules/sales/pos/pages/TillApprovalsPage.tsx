import { useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2, Clock, ShieldCheck, XCircle } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  RADIUS_SHELL,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useAuth } from '@/platform/session/authContext';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpGrid, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Monogram } from '@erp/components/CommerceBlocks';
import { focusLanding } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { decisionPayload, timeLeft, tillRequestFrom, type TillRequest } from '../lib/approval';
import { errorText } from '../lib/errors';
import { useHeldError } from '../lib/usePos';

const REFRESH_MS = 5000;
const REQUESTS_KEY = 'entity:ApprovalWorkflow:pos-till-approvals';

/** How long the oldest request has waited: "under a minute", "3 minutes". */
function waitedFor(submittedAt: number | null, now: number): string {
  const mins = submittedAt === null ? 0 : Math.floor((now - submittedAt) / 60_000);
  return mins < 1 ? 'under a minute' : countOf(mins, 'minute');
}

function RequestCard({
  request,
  now,
  money,
  mayDecide,
  approverName,
  onDecided,
}: {
  readonly request: TillRequest;
  readonly now: number;
  readonly money: (n: number) => string;
  readonly mayDecide: boolean;
  readonly approverName: string;
  readonly onDecided: () => void;
}) {
  const toast = useToast();
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState<'approve' | 'reject' | null>(null);
  const [error, setError] = useState<string | null>(null);

  const decide = async (decision: 'approve' | 'reject') => {
    setBusy(decision);
    setError(null);
    try {
      await callErpFunction(
        'decidePosRemoteApproval',
        decisionPayload(request, decision, approverName, reason),
      );
      toast.push(
        decision === 'approve' ? 'Approved: the till finishes it now' : 'Turned down',
        'success',
      );
      onDecided();
    } catch (err) {
      setError(errorText(err, 'The decision was not saved.'));
    } finally {
      setBusy(null);
    }
  };

  return (
    <li
      className={cn(
        RADIUS_SHELL,
        'erp-card flex flex-col gap-2 border border-edge bg-panel p-3',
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
      <p className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3 tabular-nums')}>
        <Clock aria-hidden="true" className="size-3" />
        {request.stale ? (
          'Expired: the cashier can ask again'
        ) : request.submittedAt !== null ? (
          <>
            <Timestamp value={request.submittedAt} show="relative" />
            {` · ${timeLeft(request.submittedAt, now)} left`}
          </>
        ) : null}
      </p>
      {error && (
        <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {error}
        </p>
      )}
      {mayDecide && !request.stale && (
        <>
          {rejecting && (
            <Field label="Why not? The cashier sees this." dense>
              <TextInput
                value={reason}
                maxLength={200}
                autoFocus
                onChange={(e) => setReason(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && busy === null) {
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
                  onClick={() => setRejecting(false)}
                >
                  Back
                </Btn>
                <Btn
                  size="sm"
                  variant="danger"
                  icon={<XCircle className="size-3.5" />}
                  loading={busy === 'reject'}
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
                  onClick={() => setRejecting(true)}
                >
                  Turn down…
                </Btn>
                <Btn
                  size="sm"
                  variant="good"
                  icon={<CheckCircle2 className="size-3.5" />}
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
 * Till approvals: what cashiers asked a manager for from the till (a discount
 * over their limit, a refund, cash back on a card sale, a void), live. An
 * approval goes to that cashier's till alone, for exactly the amount shown;
 * a request nobody answers runs out after 10 minutes.
 */
export default function TillApprovalsPage() {
  const can = useErpCan();
  const auth = useAuth();
  const currency = useErpCurrency();
  const money = (n: number) => formatMoney(n, currency);
  const [now, setNow] = useState(() => Date.now());
  const requests = useErpResource(REQUESTS_KEY, (signal) =>
    listEntities('ApprovalWorkflow', {
      page: 1,
      size: 50,
      sort: '-created_at',
      filter: { entity_type: 'POSApproval', status: 'pending' },
      fields: ['id', 'status', 'raw_payload', 'created_at'],
      signal,
    }),
  );
  const { reload } = requests;
  const requestsError = useHeldError(requests);
  useEffect(() => {
    const timer = window.setInterval(() => {
      setNow(Date.now());
      if (document.visibilityState === 'visible') reload();
    }, REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [reload]);

  const list = useMemo(
    () =>
      (requests.data?.items ?? [])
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
  const shown = showExpired ? list : waiting;
  const expired = list.length - waiting.length;
  const mayDecide = can('pos:approve');
  const approverName = auth.profile?.display_name ?? '';
  const status = useRef<HTMLParagraphElement>(null);
  /** The decided card leaves the list; focus goes to the waiting count, which says what is left. */
  const decided = () => {
    if (status.current) focusLanding(status.current);
    reload();
  };

  return (
    <ErpPage
      icon={ShieldCheck}
      eyebrow="Point of sale"
      title="Till approvals"
      description="What cashiers asked a manager for at the till. Approving sends it to that till alone, for exactly the amount shown."
      actions={
        <RefreshButton loading={requests.loading} onClick={reload} updatedAt={requests.updatedAt} />
      }
    >
      <ErpStack>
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
              {requestsError && requests.data ? (
                <span className="block text-warn">
                  {`Could not check for new requests (${requestsError}). Trying again every few seconds.`}
                </span>
              ) : null}
            </p>
          }
          end={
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
        ) : shown.length === 0 ? (
          <EmptyState
            icon={
              <span className="erp-chip erp-chip--solid size-11">
                <ShieldCheck aria-hidden="true" className="size-5" />
              </span>
            }
            title="No till is waiting on a manager"
            hint="When a cashier asks for a discount over their limit or a refund, it shows up here."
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
        ) : (
          <ErpGrid as="ul" min="20rem" label="Till requests">
            {shown.map((request) => (
              <RequestCard
                key={request.id}
                request={request}
                now={now}
                money={money}
                mayDecide={mayDecide}
                approverName={approverName}
                onDecided={decided}
              />
            ))}
          </ErpGrid>
        )}
      </ErpStack>
    </ErpPage>
  );
}
