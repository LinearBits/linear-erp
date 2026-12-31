import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, Chip, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatDate, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from './ErpFormError';
import { LoadFailed } from './HubParts';
import {
  InvoiceRefundForm,
  ONLINE_PAYMENT_ATTEMPTS_RESOURCE,
  OnlineRefundJobs,
  UnfinishedRefund,
  type UnfinishedCardRefund,
} from './OnlineRefundJobs';
import { ErpSection } from './PageKit';

export { OnlineRefundJobs };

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

const ATTEMPTS = ONLINE_PAYMENT_ATTEMPTS_RESOURCE;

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
  const checkingRef = useRef(false);
  const [refundingId, setRefundingId] = useState('');
  const [retry] = useState(createRetryKey);
  const [error, setError] = useState<string | null>(null);
  const checked = async (id: string) => {
    if (checkingRef.current) return;
    checkingRef.current = true;
    setBusy(id);
    setError(null);
    try {
      await callErpFunction('markOnlinePaymentReviewed', { id });
      invalidateErpResources(ATTEMPTS);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'That did not work. Try again.');
    } finally {
      checkingRef.current = false;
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
