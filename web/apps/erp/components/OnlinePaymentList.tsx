import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  focusRing,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatDate, formatMoney } from '@erp/kit/format';
import { createRetryKey, type RetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from './ErpFormError';
import { LoadFailed } from './HubParts';
import { ErpSection } from './PageKit';

/** One try of a customer to pay a record online (`getOnlinePaymentAttempts`). */
export interface OnlinePaymentAttempt {
  readonly id: string;
  /** What was paid for: `invoice`, or `order` for a restaurant's online order. */
  readonly purpose?: string;
  readonly reference_id: string;
  readonly amount: string | number;
  readonly currency: string;
  readonly status:
    | 'created'
    | 'processing'
    | 'paid'
    | 'expired'
    | 'failed'
    | 'refunded'
    | 'needs_review';
  readonly paid_at?: string;
  /** Given back at the provider so far. */
  readonly refunded: string | number;
  /** Provider processing fee captured at settlement time. */
  readonly fee?: string | number;
  readonly fee_currency?: string;
  /** The payment in the books, when there is one. */
  readonly payment_id?: string;
  readonly review_reason?: string;
  readonly review_note?: string;
  readonly reviewed_at?: string;
  readonly created_at: string;
  /** The payment on the provider's own pages. */
  readonly provider_url?: string;
}

export interface OnlineRefundJob {
  readonly id: string;
  readonly purpose: string;
  readonly reference_id: string;
  readonly sale_id?: string;
  readonly return_id?: string;
  readonly amount: string | number;
  readonly currency: string;
  readonly status: 'pending' | 'running' | 'done' | 'failed' | 'cancelled';
  readonly provider_refund_id?: string;
  readonly problem?: string;
  readonly attempts: number;
  readonly created_at: string;
  /** When a failed refund is tried again by itself; absent when it waits for a person. */
  readonly next_try_at?: string;
}

const REFUND_JOB_STATUS: Partial<Record<OnlineRefundJob['status'], string>> = {
  running: 'Being sent',
  failed: 'Retry needed',
};

/** A card refund that was started and is not sent, or not in the books, yet. */
export interface UnfinishedCardRefund {
  readonly payment_id: string;
  readonly payment_number: string;
  readonly amount: number;
  readonly currency: string;
}

const ATTEMPTS = 'fn:getOnlinePaymentAttempts';
const REFUND_JOBS = 'fn:getOnlineRefundJobs';

const STATUS: Readonly<
  Record<
    OnlinePaymentAttempt['status'],
    { readonly label: string; readonly tone: 'good' | 'warn' | 'bad' | 'muted' }
  >
> = {
  created: { label: 'Not paid yet', tone: 'muted' },
  processing: { label: 'On its way', tone: 'warn' },
  paid: { label: 'Paid', tone: 'good' },
  expired: { label: 'Closed, not paid', tone: 'muted' },
  failed: { label: 'Did not go through', tone: 'bad' },
  refunded: { label: 'Given back', tone: 'warn' },
  needs_review: { label: 'Not in the books', tone: 'bad' },
};

const waiting = (attempt: OnlinePaymentAttempt) =>
  Boolean(attempt.review_reason) && !attempt.reviewed_at;

const refundableAmount = (attempt: OnlinePaymentAttempt) => {
  if (attempt.purpose === 'order') return 0;
  if (attempt.status !== 'paid' && attempt.status !== 'needs_review') return 0;
  const total = Number(attempt.amount) || 0;
  const refunded = Number(attempt.refunded) || 0;
  return Math.max(0, Number((total - refunded).toFixed(6)));
};

const linkLook = cn(chromeText.xs, focusRing, 'rounded font-medium text-ink hover:underline');

/** Everything a card refund changes: the payments, the credit it used and the balances. */
function invalidateAfterCardRefund() {
  invalidateErpResources(
    ATTEMPTS,
    'entity:Payment:',
    'entity:Invoice:',
    'entity:Customer:',
    'finance:refundable-credit:',
    'finance:open-items:',
    'customers:statement:',
  );
}

/**
 * Sends a card refund. The key follows the invoice and the amount, so sending
 * the same refund again after an unknown answer finishes it.
 */
async function sendCardRefund(retry: RetryKey, invoiceId: string, amount: number, reason: string) {
  try {
    await callErpFunction('refundOnlineInvoicePayment', {
      invoice_id: invoiceId,
      amount,
      reason,
      idempotency_key: retry.keyFor(`${invoiceId}:${amount}`),
    });
    retry.settle();
  } catch (err) {
    retry.settle(err);
    throw err;
  } finally {
    invalidateAfterCardRefund();
  }
}

const refundError = (err: unknown) =>
  err instanceof Error && err.message ? err.message : 'The refund did not go through.';

function InvoiceRefundForm({
  invoiceId,
  retry,
  maxAmount: left,
  currency,
  onCancel,
  onDone,
}: {
  readonly invoiceId: string;
  readonly retry: RetryKey;
  readonly maxAmount: number;
  readonly currency: string;
  readonly onCancel: () => void;
  readonly onDone: () => void;
}) {
  const toast = useToast();
  // What was left when the form opened: a refund whose answer was lost may be
  // off the list by the time it is sent again.
  const [maxAmount] = useState(left);
  const [amount, setAmount] = useState(String(maxAmount));
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const numeric = Number(amount);
    if (!Number.isFinite(numeric) || numeric <= 0 || numeric > maxAmount) {
      setError(`Enter an amount up to ${formatMoney(maxAmount, currency)}.`);
      return;
    }
    if (!reason.trim()) {
      setError('Enter why this payment is being refunded.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await sendCardRefund(retry, invoiceId, numeric, reason.trim());
      toast.push('Card refund sent and recorded', 'success');
      onDone();
    } catch (err) {
      setError(refundError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(e) => void submit(e)}
      className="mt-1 flex flex-col gap-2 rounded-lg border border-edge bg-panel2/50 p-2.5"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap items-end gap-2">
        <Field label={`Amount (${currency})`} className="w-36">
          <TextInput
            value={amount}
            inputMode="decimal"
            autoComplete="off"
            disabled={busy}
            onChange={(e) => setAmount(e.target.value)}
          />
        </Field>
        <Field label="Reason" className="min-w-44 flex-1">
          <TextInput
            value={reason}
            maxLength={200}
            autoComplete="off"
            disabled={busy}
            placeholder="e.g. Overpayment or returned goods"
            onChange={(e) => setReason(e.target.value)}
          />
        </Field>
      </div>
      <div className="flex justify-end gap-2">
        <Btn size="xs" variant="ghost" disabled={busy} onClick={onCancel}>
          Cancel
        </Btn>
        <Btn size="xs" variant="danger" type="submit" loading={busy} disabled={busy}>
          Send card refund
        </Btn>
      </div>
    </form>
  );
}

/** A card refund that stopped half way, with the button that finishes it. */
function UnfinishedRefund({
  invoiceId,
  refund,
  retry,
}: {
  readonly invoiceId: string;
  readonly refund: UnfinishedCardRefund;
  readonly retry: RetryKey;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const finish = async () => {
    setBusy(true);
    setError(null);
    try {
      await sendCardRefund(retry, invoiceId, refund.amount, `Finish ${refund.payment_number}`);
      toast.push('Card refund sent and recorded', 'success');
    } catch (err) {
      setError(refundError(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex flex-col gap-2">
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className={cn(chromeText.xs, 'm-0 text-warn')}>
          {`Card refund ${refund.payment_number} of ${formatMoney(refund.amount, refund.currency)} is not finished. Finish it, or cancel it in Payments if the payment service shows no refund.`}
        </p>
        {can('payment:edit') && (
          <Btn size="xs" loading={busy} disabled={busy} onClick={() => void finish()}>
            Finish refund
          </Btn>
        )}
      </div>
    </div>
  );
}

function Attempts({
  attempts,
  unfinished,
  toInvoice,
}: {
  readonly attempts: readonly OnlinePaymentAttempt[];
  /** A card refund of the invoice that has to be finished before another starts. */
  readonly unfinished?: UnfinishedCardRefund | null | undefined;
  /** Each row leads to its invoice. */
  readonly toInvoice: boolean;
}) {
  const can = useErpCan();
  const [busy, setBusy] = useState('');
  const [refundingId, setRefundingId] = useState('');
  const [retry] = useState(createRetryKey);
  const [error, setError] = useState<string | null>(null);
  const checked = async (id: string) => {
    setBusy(id);
    setError(null);
    try {
      await callErpFunction('markOnlinePaymentReviewed', { id });
      invalidateErpResources(ATTEMPTS);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'That did not work. Try again.');
    } finally {
      setBusy('');
    }
  };
  return (
    <>
      {error && <ErpFormError>{error}</ErpFormError>}
      {unfinished && refundingId === '' && attempts[0] && (
        <UnfinishedRefund invoiceId={attempts[0].reference_id} refund={unfinished} retry={retry} />
      )}
      <ul aria-label="Online payments" className="m-0 flex list-none flex-col gap-3 p-0">
        {attempts.map((attempt) => {
          const status = STATUS[attempt.status] ?? STATUS.created;
          const refunded = Number(attempt.refunded) || 0;
          const fee = Number(attempt.fee) || 0;
          const left = refundableAmount(attempt);
          return (
            <li key={attempt.id} className="flex min-w-0 flex-col gap-1">
              <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
                <Chip tone={status.tone} icon={null}>
                  {status.label}
                </Chip>
                <span className={cn(chromeText.sm, 'erp-num text-ink')}>
                  {formatMoney(Number(attempt.amount) || 0, attempt.currency)}
                </span>
              </div>
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                {attempt.paid_at
                  ? `Paid ${formatDate(attempt.paid_at)}`
                  : `Started ${formatDate(attempt.created_at)}`}
                {refunded > 0 && ` · ${formatMoney(refunded, attempt.currency)} given back`}
                {fee > 0 && ` · fee ${formatMoney(fee, attempt.fee_currency || attempt.currency)}`}
              </p>
              {attempt.review_note && (
                <p
                  className={cn(
                    chromeText.xs,
                    'm-0 [overflow-wrap:anywhere]',
                    waiting(attempt) ? 'text-warn' : 'text-ink3',
                  )}
                >
                  {attempt.review_note}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                {toInvoice && attempt.purpose === 'order' && (
                  <Link className={linkLook} to={erpModulePath('pos', 'sell')}>
                    See the online orders at the till
                  </Link>
                )}
                {toInvoice && attempt.purpose !== 'order' && can('invoices:view') && (
                  <Link
                    className={linkLook}
                    to={`${erpModulePath('sales', 'invoice')}?id=${encodeURIComponent(attempt.reference_id)}`}
                  >
                    Open the invoice
                  </Link>
                )}
                {attempt.payment_id && (
                  <Link
                    className={linkLook}
                    to={`${erpModulePath('finance', 'payments')}?record=${encodeURIComponent(attempt.payment_id)}`}
                  >
                    Open the payment
                  </Link>
                )}
                {attempt.provider_url && (
                  <a
                    className={linkLook}
                    href={attempt.provider_url}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    See it at the payment service
                  </a>
                )}
                {left > 0 && !unfinished && can('payment:edit') && refundingId !== attempt.id && (
                  <Btn
                    variant="ghost"
                    size="xs"
                    disabled={busy !== ''}
                    onClick={() => setRefundingId(attempt.id)}
                  >
                    Refund to card
                  </Btn>
                )}
                {waiting(attempt) && can('payment:edit') && (
                  <Btn
                    variant="ghost"
                    size="xs"
                    loading={busy === attempt.id}
                    disabled={busy !== ''}
                    onClick={() => void checked(attempt.id)}
                  >
                    Mark as checked
                  </Btn>
                )}
              </div>
              {refundingId === attempt.id && (
                <InvoiceRefundForm
                  invoiceId={attempt.reference_id}
                  retry={retry}
                  maxAmount={left}
                  currency={attempt.currency}
                  onCancel={() => setRefundingId('')}
                  onDone={() => setRefundingId('')}
                />
              )}
            </li>
          );
        })}
      </ul>
    </>
  );
}

const load = (payload: Record<string, unknown>) => (signal: AbortSignal) =>
  callErpFunction<{
    readonly payments: readonly OnlinePaymentAttempt[] | null;
    readonly unfinished_refund?: UnfinishedCardRefund | null;
  }>('getOnlinePaymentAttempts', payload, signal);

/** On an invoice: what its customer paid or tried to pay online. Nothing when they never did. */
export function InvoiceOnlinePayments({ id }: { readonly id: string }) {
  const can = useErpCan();
  const read = useErpResource(
    can('payment:view') ? `${ATTEMPTS}:invoice:${id}` : null,
    load({ invoice_id: id }),
  );
  const attempts = read.data?.payments ?? [];
  if (attempts.length === 0 && !read.error) return null;
  return (
    <ErpSection title="Paid online" level={3} flush padded bodyClassName="flex flex-col gap-2">
      {attempts.length > 0 ? (
        <Attempts attempts={attempts} unfinished={read.data?.unfinished_refund} toInvoice={false} />
      ) : (
        <LoadFailed
          quiet
          title="Its online payments could not be loaded."
          error={read.error}
          onRetry={read.reload}
        />
      )}
    </ErpSection>
  );
}

/** Money customers paid online that somebody has to look at. */
export function OnlinePaymentsToCheck({ className }: { readonly className?: string }) {
  const read = useErpResource(`${ATTEMPTS}:to-check`, load({ needs_review: true }));
  const attempts = read.data?.payments ?? [];
  return (
    <ErpSection
      title="Payments to check"
      description="Money a customer paid online that did not land on the invoice or the online order as usual, or that was given back. Each one says what happened."
      className={className}
      padded
      bodyClassName="flex flex-col gap-2"
    >
      {read.data ? (
        attempts.length > 0 ? (
          <Attempts attempts={attempts} toInvoice />
        ) : (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>Nothing to check.</p>
        )
      ) : read.error ? (
        <LoadFailed
          quiet
          title="The payments to check could not be loaded."
          error={read.error}
          onRetry={read.reload}
        />
      ) : (
        <Skeleton ariaLabel="Loading the payments to check" className="h-16" />
      )}
    </ErpSection>
  );
}

/** Queued card refunds triggered by POS returns of prepaid online orders. */
export function OnlineRefundJobs({ className }: { readonly className?: string }) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState('');
  const [error, setError] = useState<string | null>(null);
  const read = useErpResource(can('payment:view') ? REFUND_JOBS : null, (signal) =>
    callErpFunction<{ readonly jobs: readonly OnlineRefundJob[] | null }>(
      'getOnlineRefundJobs',
      {},
      signal,
    ),
  );
  const jobs = (read.data?.jobs ?? []).filter(
    (job) => job.status !== 'done' && job.status !== 'cancelled',
  );
  if (!read.error && read.data && jobs.length === 0) return null;

  const retry = async (id: string) => {
    setBusy(id);
    setError(null);
    try {
      await callErpFunction('retryOnlineRefundJob', { id });
      invalidateErpResources(REFUND_JOBS, ATTEMPTS);
      toast.push('Card refund completed', 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Retry failed.');
      read.reload();
    } finally {
      setBusy('');
    }
  };

  return (
    <ErpSection
      title="Card refunds in queue"
      description="Refunds queued from returns of prepaid online orders. Failed refunds can be retried once resolved with your payment provider."
      className={className}
      padded
      bodyClassName="flex flex-col gap-2"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {read.error ? (
        <LoadFailed
          quiet
          title="Could not load queued card refunds."
          error={read.error}
          onRetry={read.reload}
        />
      ) : !read.data ? (
        <Skeleton ariaLabel="Loading queued card refunds" className="h-12" />
      ) : (
        <ul aria-label="Card refunds in queue" className="m-0 flex list-none flex-col gap-2 p-0">
          {jobs.map((job) => (
            <li
              key={job.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-edge/70 p-2.5"
            >
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <Chip tone={job.status === 'failed' ? 'bad' : 'warn'} icon={null}>
                    {REFUND_JOB_STATUS[job.status] ?? 'Pending'}
                  </Chip>
                  <span className={cn(chromeText.sm, 'erp-num text-ink')}>
                    {formatMoney(Number(job.amount) || 0, job.currency)}
                  </span>
                </div>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  Queued {formatDate(job.created_at)} · {job.attempts} attempt
                  {job.attempts === 1 ? '' : 's'}
                </p>
                {job.problem && <p className={cn(chromeText.xs, 'm-0 text-bad')}>{job.problem}</p>}
                {job.status === 'failed' && !job.next_try_at && (
                  <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                    It is no longer tried by itself. Press Retry refund once the problem is solved.
                  </p>
                )}
              </div>
              {job.status !== 'running' && can('payment:edit') && (
                <Btn
                  size="xs"
                  loading={busy === job.id}
                  disabled={busy !== ''}
                  onClick={() => void retry(job.id)}
                >
                  Retry refund
                </Btn>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
