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
import { localDayOf, localIsoDay } from '@erp/kit/days';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatDate, formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CardLink, CELL, TextLink } from '../components/links';
import { refreshStock } from '../lib/fields';

interface ReturnResult {
  readonly receipt_number?: string;
  readonly value?: number;
  readonly bill_id?: string;
  readonly credit_note_id?: string;
  readonly purchase_order_status?: string;
  readonly already_returned?: boolean;
}

type Entry = { readonly quantity: string; readonly serials: readonly string[] };
type PastReturn = ReturnType<typeof pastReturns>[number];
type HeldLine = ReturnType<typeof heldLines>[number];

const COLUMNS = ['Item', 'Received', 'Already returned', 'Still held', 'Send back'];

const round4 = (n: number) => Math.round(n * 10_000) / 10_000;

const objects = (value: unknown): ErpRecord[] =>
  Array.isArray(value)
    ? value.filter((v): v is ErpRecord => Boolean(v) && typeof v === 'object')
    : [];

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.map((v) => String(v).trim()).filter(Boolean) : [];

function pastReturns(receipt: ErpRecord) {
  const payload = receipt['raw_payload'];
  const raw = payload && typeof payload === 'object' ? (payload as ErpRecord) : {};
  return objects(raw['supplier_returns']).map((r) => ({
    id: str(r['id']),
    date: str(r['date']),
    value: num(r['value']),
    replace: r['replace'] === true,
    reason: str(r['reason']),
    billId: str(r['bill_id']),
    creditNoteId: str(r['credit_note_id']),
    lines: objects(r['lines']).map((l) => ({
      line: num(l['line']),
      quantity: num(l['quantity']),
      serials: strings(l['serial_numbers']),
    })),
  }));
}

function heldLines(receipt: ErpRecord, past: readonly PastReturn[]) {
  return objects(receipt['items']).map((item, index) => {
    const received = num(item['quantity']);
    const returned = num(item['returned_quantity']);
    const serials = strings(item['serial_numbers']);
    const gone = new Set(
      past.flatMap((r) => r.lines.filter((l) => l.line === index).flatMap((l) => l.serials)),
    );
    return {
      index,
      poLineId: str(item['po_line_id']),
      productId: str(item['product_id']),
      variantId: str(item['variant_id']),
      name: str(item['product_name']),
      received,
      returned,
      held: round4(Math.max(0, received - returned)),
      unitCost: num(item['unit_cost']),
      tracked: serials.length > 0,
      serials: serials.filter((s) => !gone.has(s)),
    };
  });
}

const EMPTY: Entry = { quantity: '', serials: [] };

function SerialPicks({
  serials,
  picked,
  onToggle,
}: {
  readonly serials: readonly string[];
  readonly picked: readonly string[];
  readonly onToggle: (serial: string, on: boolean) => void;
}) {
  return (
    <fieldset className="mt-1.5">
      <legend className={cn(chromeText.xs, 'text-ink3')}>
        {`Serials going back (${picked.length} picked)`}
      </legend>
      <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
        {serials.map((serial) => (
          <label
            key={serial}
            className={cn(chromeText.sm, 'flex items-center gap-1.5 font-mono text-ink2')}
          >
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={picked.includes(serial)}
              onChange={(e) => onToggle(serial, e.target.checked)}
            />
            {serial}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

/**
 * `/erp/inventory/return-to-supplier?receipt=<id>`: goods of a posted receipt
 * sent back to the supplier (receiving `returnToSupplier`). The stock leaves,
 * the receipt's draft bill shrinks or a draft credit note is raised, and the
 * order can be told to expect the goods again.
 */
export default function ReturnToSupplierPage() {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCompany()?.currency;
  const [receiptId] = useQueryParam('receipt', '');
  const today = localIsoDay();
  const [returnId, setReturnId] = useState(() => crypto.randomUUID());
  const [entries, setEntries] = useState<ReadonlyMap<number, Entry>>(new Map());
  const [date, setDate] = useState(today);
  const [reason, setReason] = useState('');
  const [replace, setReplace] = useState(false);
  const [problems, setProblems] = useState<ReadonlyMap<number, string>>(new Map());
  const [error, setError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<ReturnResult | null>(null);
  const formRef = useRef<HTMLElement>(null);
  const idBase = useId();

  const receipt = useErpResource(
    receiptId ? `entity:GoodsReceipt:return:${receiptId}` : null,
    (signal) => getEntity('GoodsReceipt', receiptId, signal),
  );
  const current = receipt.data;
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

  const entryOf = (line: HeldLine) => entries.get(line.index) ?? EMPTY;
  const quantityOf = (line: HeldLine) => {
    const entry = entryOf(line);
    return line.tracked ? entry.serials.length : Number(entry.quantity.trim() || 0);
  };
  const setEntry = (line: HeldLine, patch: Partial<Entry>) => {
    setEntries((prev) => new Map(prev).set(line.index, { ...entryOf(line), ...patch }));
    if (problems.has(line.index))
      setProblems((prev) => new Map([...prev].filter(([i]) => i !== line.index)));
  };
  const toggleSerial = (line: HeldLine, serial: string, on: boolean) => {
    const chosen = entryOf(line).serials.filter((s) => s !== serial);
    setEntry(line, { serials: on ? [...chosen, serial] : chosen });
  };

  const open = lines.filter((l) => l.held > 0);
  const value = open.reduce((sum, l) => {
    const qty = quantityOf(l);
    return Number.isFinite(qty) && qty > 0 ? sum + qty * l.unitCost : sum;
  }, 0);
  const minDay = localDayOf(current?.['receipt_date'] || current?.['received_at']) ?? undefined;
  const orderId = str(current?.['purchase_order_id']);
  const posted = str(current?.['status']) === 'received';

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || !current) return;
    const found = new Map<number, string>();
    const picked: Record<string, unknown>[] = [];
    for (const line of open) {
      const qty = quantityOf(line);
      if (!Number.isFinite(qty) || qty < 0)
        found.set(line.index, 'Enter a quantity of zero or more.');
      else if (qty === 0) continue;
      else if (round4(qty) !== qty) found.set(line.index, 'Use at most four decimal places.');
      else if (qty > line.held)
        found.set(line.index, `Only ${formatQuantity(line.held)} is still held from this line.`);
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
    if (date > today || (minDay && date && date < minDay)) {
      setError(
        date > today
          ? 'The return date cannot be in the future.'
          : 'Goods cannot go back before the day they were received.',
      );
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const done = await callErpFunction<ReturnResult>('returnToSupplier', {
        receipt_id: String(current.id ?? receiptId),
        return_id: returnId,
        ...(date && date !== today ? { returned_date: date } : {}),
        ...(orderId && replace ? { replace: true } : {}),
        ...(reason.trim() ? { reason: reason.trim() } : {}),
        lines: picked,
      });
      refreshStock();
      for (const prefix of ['entity:GoodsReceipt', 'entity:PurchaseOrder'])
        invalidateErpResources(prefix);
      toast.push(
        done?.already_returned ? 'This return was already posted' : 'Goods sent back',
        done?.already_returned ? 'info' : 'success',
      );
      setResult(done ?? {});
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The goods were not sent back.');
    } finally {
      setSaving(false);
    }
  };

  const again = () => {
    setResult(null);
    setReturnId(crypto.randomUUID());
    setEntries(new Map());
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
      <ErpStack as="form" ref={formRef} onSubmit={(e) => void submit(e)}>
        {error && <ErpFormError>{error}</ErpFormError>}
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
                        {problem && (
                          <p id={problemId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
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

        <ErpToolbar
          label="Return value"
          end={
            <>
              <span className={cn(chromeText.sm, 'self-center text-ink2')}>
                Estimated value{' '}
                <span className="erp-num font-semibold text-ink">
                  {formatMoney(value, currency)}
                </span>
              </span>
              <Btn variant="primary" type="submit" loading={saving}>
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
        {past.length > 0 && (
          <ErpSection title="Earlier returns" count={past.length} padded collapsible={false}>
            <ul className="divide-y divide-edge" aria-label="Earlier returns">
              {[...past].reverse().map((r) => (
                <li key={r.id} className={cn(chromeText.sm, 'flex flex-wrap gap-x-3 py-1.5')}>
                  <span className="text-ink">{formatDate(r.date)}</span>
                  <span className="erp-num font-medium text-ink">
                    {formatMoney(r.value, currency)}
                  </span>
                  <span className="text-ink2">
                    {r.lines
                      .map((l) => {
                        const of = lines[l.line];
                        return `${formatQuantity(l.quantity)} × ${of ? labelOf(of) : 'Item'}`;
                      })
                      .join(', ')}
                  </span>
                  {r.replace && (
                    <Chip tone="accent" icon={null}>
                      Replacement expected
                    </Chip>
                  )}
                  {[
                    r.creditNoteId
                      ? 'Credit note raised'
                      : r.billId
                        ? 'Taken off the draft bill'
                        : '',
                    r.reason,
                  ]
                    .filter(Boolean)
                    .map((note) => (
                      <span key={note} className="text-ink3">
                        {note}
                      </span>
                    ))}
                </li>
              ))}
            </ul>
          </ErpSection>
        )}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
