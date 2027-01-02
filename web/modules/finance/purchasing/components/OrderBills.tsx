import { useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { PendingApprovalLink } from '@erp/components/PendingApprovalLink';
import { erpModulePath } from '@erp/erpPaths';
import { loadPendingApprovals } from '@erp/hooks/usePendingApprovals';
import { pendingApprovalOf } from '@erp/kit/actionRules';
import { collectPages } from '@erp/kit/collectPages';
import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { withPendingApproval } from '@erp/kit/pendingApprovals';
import { createRetryKey } from '@erp/kit/retryKey';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { errorText } from '../lib/format';
import { refreshPurchasing } from '../lib/refresh';
import { LIST_ROW, PanelFailed, PanelLink, PanelSkeleton } from './parts';

const BILLED_STAGES = new Set(['partially_received', 'received', 'closed']);
const BILLS = erpModulePath('finance', 'bills');
const RETURN = erpModulePath('inventory', 'return-to-supplier');
const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';

type BillResult = { readonly bills?: readonly { status?: string }[]; readonly total?: number };

/** Whether an order at this status has receipts whose bills can be issued together. */
export const orderCanBeBilled = (status: string) => BILLED_STAGES.has(status);

/**
 * The bills drafted for each of an order's receipts, and a form that issues
 * the drafts together as the supplier's one invoice for the order.
 */
export function OrderBills({
  orderId,
  currency,
  canIssue,
  canReturn,
}: {
  readonly orderId: string;
  readonly currency: string | undefined;
  readonly canIssue: boolean;
  readonly canReturn: boolean;
}) {
  const enabled = useErpBootstrap().data?.enabledModules;
  const receivingOn = !enabled || enabled.size === 0 || enabled.has('receiving');
  const financeOn = !enabled || enabled.size === 0 || enabled.has('finance');
  const bills = useErpResource(
    receivingOn && financeOn ? `entity:PurchaseOrder:bills:${orderId}` : null,
    async (signal) => {
      const receipts = await collectPages(
        (page, size) =>
          listEntities('GoodsReceipt', {
            page,
            size,
            sort: 'created_at',
            filter: { purchase_order_id: orderId, status: 'received' },
            fields: ['id', 'receipt_number'],
            signal,
          }),
        { maxPages: Infinity },
      );
      const ids = receipts.items.map((r) => `bill-${String(r.id)}`);
      const rows = ids.length
        ? (
            await collectPages(
              (page, size) =>
                listEntities('Invoice', {
                  page,
                  size,
                  filter: { id: { $in: ids } },
                  fields: ['id', 'invoice_number', 'status', 'total', 'supplier_invoice_ref'],
                  signal,
                }),
              { maxPages: Infinity },
            )
          ).items
        : [];
      // A draft bill its approval chain holds stays a draft until the approvers decide it.
      const draftIds = rows
        .filter((row) => str(row['status']) === 'draft')
        .map((row) => String(row.id));
      const approvals = draftIds.length
        ? await loadPendingApprovals('supplier_bill', draftIds, signal)
        : undefined;
      const byId = new Map(
        rows.map((row) => [String(row.id), withPendingApproval(row, approvals)]),
      );
      return receipts.items
        .map((receipt) => ({ receipt, bill: byId.get(`bill-${String(receipt.id)}`) }))
        .filter((pair): pair is { receipt: ErpRecord; bill: ErpRecord } => Boolean(pair.bill));
    },
  );
  const pairs = bills.data ?? [];
  const drafts = pairs.filter(({ bill }) => str(bill['status']) === 'draft');
  // billPurchaseOrder issues every draft together, and the server refuses while any waits.
  const waiting = drafts.filter(({ bill }) => pendingApprovalOf(bill) !== null).length;
  const draftTotal =
    Math.round(drafts.reduce((s, { bill }) => s + num(bill['total']), 0) * 1e4) / 1e4;

  return (
    <ErpSection title="Supplier bills" count={bills.data ? pairs.length : undefined}>
      {bills.data ? (
        pairs.length ? (
          <ul className="m-0 list-none divide-y divide-edge p-0">
            {pairs.map(({ receipt, bill }) => (
              <li key={String(bill.id)} className={cn(LIST_ROW, chromeText.sm)}>
                <span className="min-w-0 flex-1 truncate">
                  {str(receipt['receipt_number']) || 'Receipt'}
                  {str(bill['status']) !== 'draft' && str(bill['invoice_number']) && (
                    <span className="text-ink3"> · {str(bill['invoice_number'])}</span>
                  )}
                  {str(bill['supplier_invoice_ref']) && (
                    <span className="text-ink3">
                      {' '}
                      · invoice {str(bill['supplier_invoice_ref'])}
                    </span>
                  )}
                </span>
                {pendingApprovalOf(bill) ? (
                  <PendingApprovalLink record={bill} size="xs" />
                ) : (
                  <span className="text-ink3">{billStatus(str(bill['status']))}</span>
                )}
                <span className="erp-num">{formatMoney(num(bill['total']), currency)}</span>
                {canReturn && (
                  <PanelLink to={`${RETURN}?receipt=${encodeURIComponent(String(receipt.id))}`}>
                    Return goods
                  </PanelLink>
                )}
              </li>
            ))}
          </ul>
        ) : (
          <p className={cn(chromeText.sm, PAD, 'm-0 text-ink3')}>
            No goods have been received on this order yet, so there is nothing to bill.
          </p>
        )
      ) : bills.error ? (
        <PanelFailed what="the order's bills" error={bills.error} onRetry={bills.reload} />
      ) : (
        <PanelSkeleton className="h-16" />
      )}
      {bills.data && waiting > 0 && (
        <p className={cn(chromeText.sm, PAD, 'm-0 border-t border-edge text-ink3')}>
          {waiting === drafts.length
            ? `${waiting === 1 ? 'The draft bill waits' : 'The draft bills wait'} for approval in Approvals; approving issues ${waiting === 1 ? 'it' : 'them'}.`
            : `${countOf(waiting, 'draft bill')} ${waiting === 1 ? 'waits' : 'wait'} for approval in Approvals. The other drafts can be issued together once ${waiting === 1 ? 'it is' : 'they are'} decided.`}
        </p>
      )}
      {bills.data && drafts.length > 0 && waiting === 0 && canIssue && (
        <IssueForm
          key={`${drafts.length}:${draftTotal}`}
          orderId={orderId}
          currency={currency}
          drafts={drafts.length}
          draftTotal={draftTotal}
          onDone={bills.reload}
        />
      )}
      {bills.data && drafts.length > 0 && waiting === 0 && !canIssue && (
        <p className={cn(chromeText.sm, PAD, 'm-0 border-t border-edge text-ink3')}>
          Accounts payable issues these draft bills under{' '}
          <PanelLink to={BILLS}>Supplier bills</PanelLink>.
        </p>
      )}
    </ErpSection>
  );
}

function billStatus(status: string): string {
  if (status === 'draft') return 'Draft';
  if (status === 'paid') return 'Paid';
  if (status === 'partially_paid') return 'Part paid';
  if (status === 'cancelled' || status === 'voided') return 'Cancelled';
  return 'Issued';
}

function IssueForm({
  orderId,
  currency,
  drafts,
  draftTotal,
  onDone,
}: {
  readonly orderId: string;
  readonly currency: string | undefined;
  readonly drafts: number;
  readonly draftTotal: number;
  readonly onDone: () => void;
}) {
  const toast = useToast();
  const submittingRef = useRef(false);
  const retry = useRef(createRetryKey());
  const [ref, setRef] = useState('');
  const [date, setDate] = useState(localIsoDay());
  const [due, setDue] = useState('');
  const [total, setTotal] = useState(String(draftTotal));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || submittingRef.current) return;
    const amount = Number(total);
    if (!ref.trim()) return setError("Enter the supplier's invoice number.");
    if (date && due && due < date) {
      return setError('Due date cannot be earlier than the invoice date.');
    }
    if (!Number.isFinite(amount) || !(amount > 0))
      return setError("Enter the total on the supplier's invoice.");
    const payload = {
      purchase_order_id: orderId,
      supplier_invoice_ref: ref.trim(),
      invoice_date: date || undefined,
      due_at: due || undefined,
      total: amount,
    };
    submittingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      const result = await callErpFunction<BillResult>('billPurchaseOrder', payload, undefined, {
        idempotencyKey: retry.current.keyFor(JSON.stringify(payload)),
      });
      retry.current.settle();
      const waiting = (result.bills ?? []).some((b) => b.status === 'draft');
      toast.push(
        waiting
          ? 'Bills sent for approval; they are issued once approved'
          : `Supplier invoice ${ref.trim()} recorded`,
        'success',
      );
      refreshPurchasing();
      onDone();
    } catch (cause) {
      retry.current.settle(cause);
      setError(errorText(cause, 'The bills were not issued.'));
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className={cn(PAD, 'grid gap-3 border-t border-edge')}>
      <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
        {drafts === 1 ? 'One draft bill' : `${drafts} draft bills`} for{' '}
        {formatMoney(draftTotal, currency)}. Got one invoice from the supplier for them? Record it
        to issue them together.
      </p>
      <div className="grid gap-3 sm:grid-cols-4">
        <Field label="Supplier invoice number">
          <TextInput
            placeholder="INV-20418"
            name="supplier_invoice_ref"
            value={ref}
            disabled={busy}
            onChange={(e) => setRef(e.target.value)}
          />
        </Field>
        <Field label="Invoice date">
          <TextInput
            type="date"
            name="invoice_date"
            value={date}
            disabled={busy}
            onChange={(e) => setDate(e.target.value)}
          />
        </Field>
        <Field label="Due date">
          <TextInput
            type="date"
            name="due_at"
            min={date || undefined}
            value={due}
            disabled={busy}
            onChange={(e) => setDue(e.target.value)}
          />
        </Field>
        <Field label={currency ? `Invoice total (${currency})` : 'Invoice total'}>
          <TextInput
            name="total"
            inputMode="decimal"
            value={total}
            disabled={busy}
            onChange={(e) => setTotal(e.target.value)}
          />
        </Field>
      </div>
      {error && <ErpFormError>{error}</ErpFormError>}
      <div>
        <Btn type="submit" variant="primary" disabled={busy}>
          {busy ? 'Issuing…' : 'Issue the bills'}
        </Btn>
      </div>
    </form>
  );
}
