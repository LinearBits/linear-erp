import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Undo2Icon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { formatDate, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpToolbar } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import {
  paymentWords,
  SISTER_PAYMENT_CACHES,
  type SisterPayment,
  type SisterPayments,
} from '../lib/betweenCompanies';
import { journalPath, recordPath } from '../lib/links';
import { CELL, HEAD_CELL, NUM_HEAD, PanelSkeleton } from './ReportParts';

const LINK = cn(focusRing, 'rounded text-[var(--eh-ink)] hover:underline');

/** Takes a payment between companies back in both sets of books, for a reason. */
function TakeBackSheet({
  payment,
  onClose,
}: {
  readonly payment: SisterPayment;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const run = async () => {
    if (busy || !reason.trim()) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('voidSisterPayment', {
        payment_id: payment.id,
        reason: reason.trim(),
      });
      for (const prefix of SISTER_PAYMENT_CACHES) invalidateErpResources(prefix);
      toast.push(`${payment.number} taken back in both companies`, 'success');
      onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'It was not taken back. Try again.',
      );
      setBusy(false);
    }
  };
  return (
    <Sheet
      open
      onClose={onClose}
      dirty={reason.trim() !== ''}
      busy={busy}
      title={`Take ${payment.number} back`}
      subtitle={`${paymentWords(payment)}, ${formatMoney(payment.amount, payment.currency)}`}
      footer={
        <>
          <SheetCancel />
          <Btn variant="danger" loading={busy} disabled={!reason.trim()} onClick={() => void run()}>
            {busy ? 'Taking back…' : 'Take it back'}
          </Btn>
        </>
      }
    >
      {error && <ErpFormError className="mb-2">{error}</ErpFormError>}
      <Field
        label="Reason"
        required
        hint="Each company gets a journal that undoes its side. Both see the reason."
      >
        <TextArea
          placeholder="Paid from the wrong company account."
          rows={3}
          maxLength={500}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </Field>
    </Sheet>
  );
}

/** What this company and the others paid for each other, newest first. */
export function SisterPaymentsList() {
  const can = useErpCan();
  const [page, setPage] = useState(1);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [taking, setTaking] = useState<SisterPayment | null>(null);
  const read = useReviewResource<SisterPayments>(
    `fn:getSisterPayments:${page}`,
    (signal) => callErpFunction('getSisterPayments', { page }, signal),
    { keepPrevious: 'fn:getSisterPayments' },
  );
  const items = read.data?.items ?? [];
  const term = query.trim().toLowerCase();
  const visible = items.filter(
    (p) =>
      (!filter ||
        (filter === 'voided'
          ? p.status === 'voided'
          : p.status === 'posted' && p.paid === (filter === 'paid'))) &&
      (!term ||
        [p.number, p.reference, p.account, p.bill_number, paymentWords(p)].some((text) =>
          text?.toLowerCase().includes(term),
        )),
  );
  const canVoid =
    can('journalentry:edit') && !read.previous && !read.loading && !read.lastError && !read.error;
  const selected =
    canVoid &&
    taking &&
    items.find((p) => p.id === taking.id && p.known && p.status === 'posted' && p.can_void);
  return (
    <>
      {(read.error || read.lastError) && (
        <LoadFailed
          title={read.data ? 'Could not refresh the payments' : 'Could not load the payments'}
          error={read.error || read.lastError}
          onRetry={read.reload}
        />
      )}
      {items.length > 0 && (
        <ErpToolbar
          label="Payment filters"
          start={
            <>
              <SearchField
                label="Search payments on this page"
                placeholder="Company, payment or reference"
                value={query}
                onChange={setQuery}
              />
              <select
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                aria-label="Payment direction or status"
                value={filter}
                onChange={(event) => setFilter(event.target.value)}
              >
                <option value="">All payments</option>
                <option value="paid">Paid by us</option>
                <option value="received">Paid by others</option>
                <option value="voided">Taken back</option>
              </select>
              {(term || filter) && (
                <Btn
                  size="xs"
                  variant="quiet"
                  onClick={() => {
                    setQuery('');
                    setFilter('');
                  }}
                >
                  Clear payment filters
                </Btn>
              )}
            </>
          }
        />
      )}
      {!read.data ? (
        !read.error && <PanelSkeleton label="Loading the payments" lines={3} />
      ) : visible.length === 0 ? (
        <p role="status" className={cn(chromeText.sm, 'm-0 px-3 py-4 text-ink3')}>
          {items.length
            ? 'No matching payments on this page.'
            : page > 1
              ? 'No older payments.'
              : 'Nothing was paid between the companies yet.'}
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table aria-label="Payments between companies" className="w-full min-w-[42rem]">
            <thead>
              <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                <th scope="col" className={HEAD_CELL}>
                  Payment
                </th>
                <th scope="col" className={HEAD_CELL}>
                  Date
                </th>
                <th scope="col" className={HEAD_CELL}>
                  What
                </th>
                <th scope="col" className={HEAD_CELL}>
                  Booked on
                </th>
                <th scope="col" className={NUM_HEAD}>
                  Amount
                </th>
                <th scope="col" className={HEAD_CELL}>
                  <span className="sr-only">Action</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {visible.map((p) => (
                <tr
                  key={p.id}
                  className={cn(chromeText.sm, 'border-b border-edge align-top last:border-0')}
                >
                  <th scope="row" className={cn(CELL, 'text-start font-medium')}>
                    <Link to={journalPath(p.journal_id)} className={LINK}>
                      {p.number}
                    </Link>
                    {p.reference && (
                      <span
                        className={cn(chromeText.xs, 'block font-normal break-words text-ink3')}
                      >
                        {p.reference}
                      </span>
                    )}
                  </th>
                  <td className={cn(CELL, 'whitespace-nowrap')}>{formatDate(p.date)}</td>
                  <td className={cn(CELL, 'text-ink')}>
                    {paymentWords(p)}
                    {p.bill_id && (
                      <>
                        {' '}
                        <Link to={recordPath('finance', 'bills', p.bill_id)} className={LINK}>
                          {p.bill_number || 'the bill'}
                        </Link>
                      </>
                    )}
                    {p.notes && (
                      <span className={cn(chromeText.xs, 'block break-words text-ink3')}>
                        {p.notes}
                      </span>
                    )}
                    {p.status === 'voided' && (
                      <span
                        className={cn(chromeText.xs, 'mt-0.5 flex flex-wrap items-center gap-1.5')}
                      >
                        <Chip tone="muted">Taken back</Chip>
                        <span className="text-ink3">{p.void_reason}</span>
                      </span>
                    )}
                  </td>
                  <td className={cn(CELL, 'text-ink2')}>{p.account}</td>
                  <td
                    className={cn(
                      CELL,
                      'erp-num',
                      p.status === 'voided' ? 'text-ink3 line-through' : 'text-ink',
                    )}
                  >
                    {formatMoney(p.amount, p.currency)}
                  </td>
                  <td className={cn(CELL, 'text-end')}>
                    {canVoid && p.known && p.status === 'posted' && p.can_void && (
                      <Btn
                        size="xs"
                        variant="quiet"
                        icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
                        aria-label={`Take ${p.number} back`}
                        onClick={() => setTaking(p)}
                      >
                        Take back
                      </Btn>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(read.data?.more || page > 1) && (
        <div className="flex justify-end gap-2 border-t border-edge p-2">
          <span className={cn(chromeText.xs, 'me-auto self-center text-ink3')} role="status">
            {read.previous ? 'Loading payments…' : `Page ${page}`}
          </span>
          <Btn
            size="xs"
            variant="quiet"
            disabled={page === 1 || read.loading}
            onClick={() => setPage(page - 1)}
          >
            Newer
          </Btn>
          <Btn
            size="xs"
            variant="quiet"
            disabled={!read.data?.more || read.loading}
            onClick={() => setPage(page + 1)}
          >
            Older
          </Btn>
        </div>
      )}
      {selected && <TakeBackSheet payment={selected} onClose={() => setTaking(null)} />}
    </>
  );
}
