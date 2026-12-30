import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { CheckCircle2Icon, PackageCheckIcon, Undo2Icon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isIsoDay, localDayOf, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { formatDate, formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CardLink, CELL, TextLink } from '../components/links';
import { PastReturnsSection, SerialPicks } from '../components/SupplierReturnParts';
import { refreshStock } from '../lib/fields';
import {
  EMPTY_RETURN_ENTRY,
  heldLines,
  pastReturns,
  roundReturnQty,
  type HeldLine,
  type ReturnEntry,
  type ReturnToSupplierResult,
} from '../lib/supplierReturn';

const COLUMNS = ['Item', 'Received', 'Already returned', 'Still held', 'Send back'];

/**
 * `/erp/inventory/return-to-supplier?receipt=<id>`: goods of a posted receipt
 * sent back to the supplier (receiving `returnToSupplier`). The stock leaves,
 * the receipt's draft bill shrinks or a draft credit note is raised, and the
 * order can be told to expect the goods again.
 */
export default function ReturnToSupplierPage() {
  const [receiptId] = useQueryParam('receipt', '');
  return <SupplierReturn key={receiptId} receiptId={receiptId} />;
}

function SupplierReturn({ receiptId }: { readonly receiptId: string }) {
  const toast = useToast();
  const can = useErpCan();
  const companyCurrency = useErpCompany()?.currency;
  const today = localIsoDay();
  const [returnId, setReturnId] = useState(() => crypto.randomUUID());
  const [entries, setEntries] = useState<ReadonlyMap<number, ReturnEntry>>(new Map());
  const [date, setDate] = useState(today);
  const [reason, setReason] = useState('');
  const [replace, setReplace] = useState(false);
  const [problems, setProblems] = useState<ReadonlyMap<number, string>>(new Map());
  const [error, setError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const [result, setResult] = useState<ReturnToSupplierResult | null>(null);
  const formRef = useRef<HTMLElement>(null);
  const idBase = useId();

  const receipt = useReviewResource(
    receiptId ? `entity:GoodsReceipt:return:${receiptId}` : null,
    (signal) => getEntity('GoodsReceipt', receiptId, signal),
  );
  const current = receipt.data;
  const currency = str(current?.['currency']) || companyCurrency;
  const stale = receipt.lastError ?? receipt.error;
  const ready = !receipt.loading && !stale && can('purchaseorder:receive');
  const past = current ? pastReturns(current) : [];
  const lines = current ? heldLines(current, past) : [];
  const unnamed = [...new Set(lines.filter((l) => !l.name && l.productId).map((l) => l.productId))];
  const names = useErpResource(
    unnamed.length ? `entity:Product:return-labels:${unnamed.sort().join(',')}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Product', unnamed, signal, labelFields('Product'));
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );
  const labelOf = (line: HeldLine) => line.name || names.data?.get(line.productId) || 'Item';

  const dirty = !result && (entries.size > 0 || reason.trim() !== '' || replace || date !== today);
  const { prompt } = useUnsavedChanges(dirty);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const entryOf = (line: HeldLine) => entries.get(line.index) ?? EMPTY_RETURN_ENTRY;
  const quantityOf = (line: HeldLine) => {
    const entry = entryOf(line);
    return line.tracked ? entry.serials.length : Number(entry.quantity.trim() || 0);
  };
  const setEntry = (line: HeldLine, patch: Partial<ReturnEntry>) => {
    setEntries((prev) => new Map(prev).set(line.index, { ...entryOf(line), ...patch }));
    if (problems.has(line.index))
      setProblems((prev) => new Map([...prev].filter(([i]) => i !== line.index)));
  };
  const toggleSerial = (line: HeldLine, serial: string, on: boolean) => {
    const chosen = entryOf(line).serials.filter((s) => s !== serial);
    setEntry(line, { serials: on ? [...chosen, serial] : chosen });
  };

  const open = lines.filter((l) => l.held > 0);
  const unavailable = [...entries].some(
    ([index, entry]) =>
      (entry.serials.length > 0 || Number(entry.quantity) > 0) &&
      !open.some((line) => line.index === index),
  );
  const selected = open.filter((line) => quantityOf(line) > 0);
  const clearSelection = () => {
    setEntries(new Map());
    setProblems(new Map());
    setError(null);
  };
  const value = open.reduce((sum, l) => {
    const qty = quantityOf(l);
    return Number.isFinite(qty) && qty > 0 ? sum + qty * l.unitCost : sum;
  }, 0);
  const minDay = localDayOf(current?.['receipt_date'] || current?.['received_at']) ?? undefined;
  const orderId = str(current?.['purchase_order_id']);
  const posted = str(current?.['status']) === 'received';

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || submitting.current || !current || !ready || !posted || result || unavailable)
      return;
    const found = new Map<number, string>();
    const picked: Record<string, unknown>[] = [];
    for (const line of open) {
      const qty = quantityOf(line);
      if (!Number.isFinite(qty) || qty < 0)
        found.set(line.index, 'Enter a quantity of zero or more.');
      else if (qty === 0) continue;
      else if (roundReturnQty(qty) !== qty)
        found.set(line.index, 'Use at most four decimal places.');
      else if (qty > line.held)
        found.set(line.index, `Only ${formatQuantity(line.held)} is still held from this line.`);
      else if (
        line.tracked &&
        entryOf(line).serials.some((serial) => !line.serials.includes(serial))
      )
        found.set(line.index, 'A selected serial number is no longer available. Review this line.');
      else
        picked.push({
          line: line.index,
          ...(line.poLineId
            ? { po_line_id: line.poLineId }
            : {
                product_id: line.productId,
                ...(line.variantId ? { variant_id: line.variantId } : {}),
              }),
          quantity: qty,
          ...(line.tracked ? { serial_numbers: entryOf(line).serials } : {}),
        });
    }
    setProblems(found);
    if (found.size > 0) {
      setError(null);
      setFailedTries((n) => n + 1);
      return;
    }
    if (picked.length === 0) {
      setError('Enter how much of at least one line goes back.');
      return;
    }
    if (!isIsoDay(date)) {
      setError('Choose the day the goods went back.');
      return;
    }
    if (date > today || (minDay && date < minDay)) {
      setError(
        date > today
          ? 'The return date cannot be in the future.'
          : 'Goods cannot go back before the day they were received.',
      );
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    try {
      const done = await callErpFunction<ReturnToSupplierResult>('returnToSupplier', {
        receipt_id: String(current.id ?? receiptId),
        return_id: returnId,
        ...(date && date !== today ? { returned_date: date } : {}),
        ...(orderId && replace ? { replace: true } : {}),
        ...(reason.trim() ? { reason: reason.trim() } : {}),
        lines: picked,
      });
      refreshStock();
      for (const prefix of ['entity:GoodsReceipt', 'entity:PurchaseOrder', 'entity:Invoice:'])
        invalidateErpResources(prefix);
      toast.push(
        done?.already_returned ? 'This return was already posted' : 'Goods sent back',
        done?.already_returned ? 'info' : 'success',
      );
      setResult(done ?? {});
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The goods were not sent back.');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const again = () => {
    setResult(null);
    setReturnId(crypto.randomUUID());
    clearSelection();
    setReason('');
    setReplace(false);
    setDate(today);
  };

  const billLink = (surface: 'bills' | 'supplier-credits', id: string, label: string) =>
    can('invoice:view') ? (
      <CardLink to={`${erpModulePath('finance', surface)}?record=${encodeURIComponent(id)}`}>
        {label}
      </CardLink>
    ) : null;

  let body;
  if (!receiptId) {
    body = (
      <EmptyState
        icon={<Undo2Icon />}
        title="Choose a goods receipt to return from"
        hint="Open a posted goods receipt and choose Return to supplier."
        action={
          <TextLink size="sm" to={erpModulePath('inventory', 'receipts')}>
            Goods receipts
          </TextLink>
        }
      />
    );
  } else if (receipt.error && !current) {
    body = (
      <LoadFailed
        title="Could not load the receipt"
        error={receipt.error}
        onRetry={receipt.reload}
      />
    );
  } else if (!current) {
    body = <Skeleton className="h-48" ariaLabel="Loading the receipt" />;
  } else if (result) {
    const status = result.purchase_order_status;
    body = (
      <ErpSection title="Sent back" padded collapsible={false}>
        <ErpStack tight>
          <p
            role="status"
            className={cn(chromeText.sm, 'flex items-center gap-2 text-good outline-none')}
          >
            <CheckCircle2Icon aria-hidden="true" className="size-4" />
            {`${formatMoney(num(result.value), currency)} of goods from ${result.receipt_number || str(current['receipt_number']) || 'this receipt'} went back to the supplier.`}
          </p>
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {result.credit_note_id
              ? 'The bill was already issued, so a draft credit note was raised. It lowers what you owe once it is issued, under Finance → Supplier credit notes.'
              : result.bill_id
                ? 'They were taken off the receipt’s draft bill.'
                : 'No supplier bill needed changing.'}
            {status &&
              ` The order is now ${status === 'received' ? 'fully received' : status.replace(/_/g, ' ')}.`}
          </p>
          <div className="flex flex-wrap gap-[var(--erp-gap,0.5rem)]">
            {result.credit_note_id &&
              billLink('supplier-credits', result.credit_note_id, 'Open the credit note')}
            {!result.credit_note_id &&
              result.bill_id &&
              billLink('bills', result.bill_id, 'Open the bill')}
            <CardLink to={erpModulePath('inventory', 'receipts')}>Goods receipts</CardLink>
            {open.length > 0 && (
              <Btn variant="quiet" onClick={again}>
                Return more from this receipt
              </Btn>
            )}
          </div>
        </ErpStack>
      </ErpSection>
    );
  } else if (!posted || open.length === 0) {
    body = (
      <EmptyState
        icon={<PackageCheckIcon />}
        title={
          posted
            ? 'Everything on this receipt has gone back'
            : 'Only posted receipts can be returned'
        }
        hint={
          posted
            ? 'No line still holds goods to return.'
            : 'This receipt is not posted yet. Goods can go back once they are received.'
        }
      />
    );
  } else {
    body = (
      <ErpStack as="form" ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
        {error && <ErpFormError>{error}</ErpFormError>}
        {unavailable && (
          <ErpFormError>
            A selected line is no longer available. Clear the selection and review the remaining
            goods.
          </ErpFormError>
        )}
        {stale && (
          <LoadFailed
            title="Could not refresh the receipt"
            error={stale}
            onRetry={receipt.reload}
          />
        )}
        <fieldset disabled={saving} className="m-0 min-w-0 border-0 p-0">
          <ErpStack>
            <ErpSection title="What goes back" count={open.length} collapsible={false}>
              <div className="overflow-x-auto">
                <table className="w-full text-start">
                  <thead>
                    <tr className={cn(chromeText.xs, 'text-ink3')}>
                      {COLUMNS.map((c, i) => (
                        <th
                          key={c}
                          scope="col"
                          className={cn(CELL, 'font-medium', i ? 'text-end' : 'text-start')}
                        >
                          {c}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-edge">
                    {open.map((line) => {
                      const label = labelOf(line);
                      const entry = entryOf(line);
                      const problem = problems.get(line.index);
                      const problemId = `${idBase}-${line.index}-problem`;
                      return (
                        <tr key={line.index} className="align-top">
                          <td className={CELL}>
                            <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                              {label}
                            </span>
                            {line.unitCost > 0 && (
                              <span className={cn(chromeText.xs, 'text-ink3')}>
                                {`${formatMoney(line.unitCost, currency)} each`}
                              </span>
                            )}
                            {line.tracked && (
                              <SerialPicks
                                serials={line.serials}
                                picked={entry.serials}
                                onToggle={(serial, on) => toggleSerial(line, serial, on)}
                              />
                            )}
                            <Btn
                              type="button"
                              size="xs"
                              variant="quiet"
                              aria-label={`Use all held for ${label}, line ${line.index + 1}`}
                              disabled={
                                !ready || (line.tracked && line.serials.length !== line.held)
                              }
                              onClick={() =>
                                setEntry(
                                  line,
                                  line.tracked
                                    ? { serials: line.serials }
                                    : { quantity: String(line.held) },
                                )
                              }
                            >
                              Use all held
                            </Btn>
                            {problem && (
                              <p
                                id={problemId}
                                role="alert"
                                className={cn(chromeText.xs, 'text-bad')}
                              >
                                {problem}
                              </p>
                            )}
                          </td>
                          {[line.received, line.returned, line.held].map((n, i) => (
                            <td
                              key={i}
                              className={cn(
                                CELL,
                                chromeText.sm,
                                'erp-num text-end',
                                i === 2 && 'font-medium',
                              )}
                            >
                              {formatQuantity(n)}
                            </td>
                          ))}
                          <td className={cn(CELL, 'text-end')}>
                            {line.tracked ? (
                              <span className={cn(chromeText.sm, 'erp-num text-ink2')}>
                                {formatQuantity(entry.serials.length)}
                              </span>
                            ) : (
                              <TextInput
                                type="number"
                                min={0}
                                max={line.held}
                                step="any"
                                inputMode="decimal"
                                aria-label={`${label}: quantity to send back`}
                                aria-invalid={problem ? true : undefined}
                                aria-describedby={problem ? problemId : undefined}
                                className="ms-auto w-24 text-end"
                                value={entry.quantity}
                                onChange={(e) => setEntry(line, { quantity: e.target.value })}
                              />
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </ErpSection>

            <ErpSection title="Details" padded collapsible={false}>
              <ErpStack tight>
                <ErpGrid min="12rem" fit>
                  <Field label="Returned on" hint="Leave as today unless they left earlier.">
                    <TextInput
                      type="date"
                      value={date}
                      min={minDay}
                      max={today}
                      onChange={(e) => setDate(e.target.value)}
                    />
                  </Field>
                  <Field label="Reason">
                    <TextArea
                      rows={2}
                      value={reason}
                      placeholder="Damaged, wrong item, not ordered…"
                      onChange={(e) => setReason(e.target.value)}
                    />
                  </Field>
                </ErpGrid>
                {orderId && (
                  <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink2')}>
                    <input
                      type="checkbox"
                      className="size-4 accent-[var(--accent)]"
                      checked={replace}
                      onChange={(e) => setReplace(e.target.checked)}
                    />
                    The supplier will send them again
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      (the order expects them again)
                    </span>
                  </label>
                )}
              </ErpStack>
            </ErpSection>
          </ErpStack>
        </fieldset>
        <ErpToolbar
          label="Return value"
          start={
            <Btn
              type="button"
              variant="quiet"
              disabled={saving || !entries.size}
              onClick={clearSelection}
            >
              Clear selection
            </Btn>
          }
          end={
            <>
              <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
                {selected.length} of {open.length} lines selected
              </span>
              <span className={cn(chromeText.sm, 'self-center text-ink2')}>
                Estimated value{' '}
                <span className="erp-num font-semibold text-ink">
                  {formatMoney(value, currency)}
                </span>
              </span>
              <Btn
                variant="primary"
                type="submit"
                loading={saving}
                disabled={!ready || saving || unavailable}
              >
                {saving ? 'Sending back…' : 'Send back to supplier'}
              </Btn>
            </>
          }
        />
      </ErpStack>
    );
  }

  const facts = current
    ? [
        str(current['supplier_name']),
        str(current['po_number']) && `Order ${str(current['po_number'])}`,
        str(current['warehouse_name']),
        minDay ? formatDate(minDay) : '',
      ].filter(Boolean)
    : [];

  return (
    <ErpPage
      size="default"
      icon={Undo2Icon}
      eyebrow="Inventory"
      title="Return to supplier"
      description="Send received goods back to the supplier. The stock leaves, and the receipt’s draft bill is reduced or a draft credit note is raised."
    >
      <ErpStack className="max-w-4xl">
        {current && (
          <p className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}>
            <Chip tone={posted ? 'good' : 'default'} icon={null}>
              {posted ? 'Posted' : 'Not posted'}
            </Chip>
            <span className="font-medium text-ink">
              {str(current['receipt_number']) || 'Receipt'}
            </span>
            {facts.map((fact, i) => (
              <span key={i}>{fact}</span>
            ))}
          </p>
        )}
        {body}
        <PastReturnsSection past={past} lines={lines} currency={currency} labelOf={labelOf} />
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
