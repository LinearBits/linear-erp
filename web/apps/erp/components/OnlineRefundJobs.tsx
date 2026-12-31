import { useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { currencyMinorUnits, formatDate, formatMoney } from '@erp/kit/format';
import { type RetryKey } from '@erp/kit/retryKey';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from './ErpFormError';
import { LoadFailed } from './HubParts';
import { ErpSection } from './PageKit';

export const ONLINE_PAYMENT_ATTEMPTS_RESOURCE = 'fn:getOnlinePaymentAttempts';
export const ONLINE_REFUND_JOBS_RESOURCE = 'fn:getOnlineRefundJobs';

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

/** Everything a card refund changes: the payments, the credit it used and the balances. */
function invalidateAfterCardRefund() {
  invalidateErpResources(
    ONLINE_PAYMENT_ATTEMPTS_RESOURCE,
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

export function InvoiceRefundForm({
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
  const [maxAmount] = useState(left);
  const [amount, setAmount] = useState(String(maxAmount));
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const submittingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submittingRef.current) return;
    const trimmed = amount.trim();
    const digits = currencyMinorUnits(currency);
    const pattern =
      digits === 0 ? /^\d+$/ : new RegExp(`^\\d+(?:\\.\\d{1,${digits}})?$`);
    if (!pattern.test(trimmed)) {
      setError(
        digits === 0
          ? `Enter a whole ${currency} amount.`
          : `Enter an amount with at most ${digits} decimal places.`,
      );
      return;
    }
    const numeric = Number(trimmed);
    if (!Number.isFinite(numeric) || numeric <= 0 || numeric > maxAmount) {
      setError(`Enter an amount up to ${formatMoney(maxAmount, currency)}.`);
      return;
    }
    if (!reason.trim()) {
      setError('Enter why this payment is being refunded.');
      return;
    }
    submittingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      await sendCardRefund(retry, invoiceId, numeric, reason.trim());
      toast.push('Card refund sent and recorded', 'success');
      onDone();
    } catch (err) {
      setError(refundError(err));
    } finally {
      submittingRef.current = false;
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
export function UnfinishedRefund({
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
  const finishingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const finish = async () => {
    if (finishingRef.current) return;
    finishingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      await sendCardRefund(retry, invoiceId, refund.amount, `Finish ${refund.payment_number}`);
      toast.push('Card refund sent and recorded', 'success');
    } catch (err) {
      setError(refundError(err));
    } finally {
      finishingRef.current = false;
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

/** Queued card refunds triggered by POS returns of prepaid online orders. */
export function OnlineRefundJobs({ className }: { readonly className?: string }) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState('');
  const retryingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const read = useErpResource(can('payment:view') ? ONLINE_REFUND_JOBS_RESOURCE : null, (signal) =>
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
    if (retryingRef.current) return;
    retryingRef.current = true;
    setBusy(id);
    setError(null);
    try {
      await callErpFunction('retryOnlineRefundJob', { id });
      invalidateErpResources(ONLINE_REFUND_JOBS_RESOURCE, ONLINE_PAYMENT_ATTEMPTS_RESOURCE);
      toast.push('Card refund completed', 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Retry failed.');
      read.reload();
    } finally {
      retryingRef.current = false;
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
