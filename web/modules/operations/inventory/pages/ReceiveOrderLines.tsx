import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { PackageCheckIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { packLabel, unitsIn, useItemUnits, type ItemUnit } from '@erp/kit/itemUnits';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { isIsoDay } from '@erp/kit/days';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { UnitSelect, UnitsNote } from '@erp/components/UnitSelect';
import { BinNote } from '@erp/components/BinNote';
import { useBins } from '@erp/hooks/useBins';
import { refreshStock } from '../lib/fields';
import {
  buildReceiveOrderPayload,
  companyReceiptDay,
  dueEntry,
  entryQuantity,
  openLines,
  receivingValue,
  type LineEntry,
  type OpenLine,
  type ReceiveField,
  type ReceiveProblem,
} from '../lib/receive';
import { TRACKING_UNKNOWN, useTracking } from '@erp/components/productTracking';
import { BatchInput, SerialEntry } from './tracking';

/** " (10 Case)" after a quantity that is a whole number of the packs ordered. */
function inPacks(quantity: number, pack: ItemUnit | null): string {
  const count = pack ? quantity / pack.units : 0;
  return pack && count > 0 && Number.isInteger(count) && unitsIn(count, pack.units) === quantity
    ? ` (${formatQuantity(count)} ${pack.name})`
    : '';
}

export interface ReceiveResult {
  readonly receipt_id?: string;
  readonly receipt_number?: string;
  readonly bill_id?: string;
  readonly purchase_order_status?: string;
  readonly total?: number;
  readonly already_received?: boolean;
  readonly warnings?: readonly string[];
}

/** The open lines of one purchase order, counted in and sent as one `receivePurchaseOrder`. */
export function OrderLines({
  order,
  onDone,
  onDirtyChange,
  onSavingChange,
  orderReady = true,
}: {
  readonly order: ErpRecord;
  readonly onDone: (result: ReceiveResult) => void;
  /** Whether anything was entered, so the page can ask before dropping it. */
  readonly onDirtyChange: (dirty: boolean) => void;
  readonly onSavingChange?: (saving: boolean) => void;
  readonly orderReady?: boolean;
}) {
  const toast = useToast();
  const orderId = String(order.id);
  const currency = str(order['currency']) || undefined;
  const today = companyReceiptDay(useErpCompany()?.timezone);
  const ordered = str(order['warehouse_id']);
  const [warehouseId, setWarehouseId] = useState(ordered);
  const [startDay] = useState(today);
  const [date, setDate] = useState(startDay);
  const [notes, setNotes] = useState('');
  const [entries, setEntries] = useState<ReadonlyMap<string, LineEntry>>(new Map());
  const [error, setError] = useState<string | null>(null);
  const [problem, setProblem] = useState<ReceiveProblem | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [saving, setSaving] = useState(false);
  const attempt = useRef(crypto.randomUUID());
  const sending = useRef(false);
  const formRef = useRef<HTMLElement>(null);
  const idBase = useId();
  const dirty =
    warehouseId !== ordered || Boolean(notes.trim()) || entries.size > 0 || date !== startDay;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange(false), [onDirtyChange]);
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const items = useReviewResource(`entity:PurchaseOrderItem:of:${orderId}`, async (signal) => {
    const rows: ErpRecord[] = [];
    for (let page = 1; ; page += 1) {
      const result = await listEntities('PurchaseOrderItem', {
        page,
        size: 200,
        sort: 'id',
        filter: { purchase_order_id: orderId },
        fields: [
          'id',
          'product_id',
          'product_variant_id',
          'description',
          'quantity',
          'received_quantity',
          'unit_price',
          'line_total',
          'tax_amount',
          'unit_of_measure',
          'units_per_pack',
          'pack_quantity',
        ],
        signal,
      });
      rows.push(...result.items);
      if (result.items.length === 0 && result.hasMore)
        throw new Error('The order lines are incomplete. Reload the order before receiving.');
      if (!result.hasMore) return rows;
    }
  });
  const lines = useMemo(() => openLines(items.data ?? [], order), [items.data, order]);
  const productIds = [...new Set(lines.map((l) => l.productId).filter(Boolean))].sort();
  const variantIds = [...new Set(lines.map((l) => l.variantId).filter(Boolean))].sort();
  const names = useErpResource(
    productIds.length
      ? `entity:Product:receiving-labels:${productIds.join(',')}:${variantIds.join(',')}`
      : null,
    async (signal) => {
      const [products, variants] = await Promise.all([
        fetchEntitiesById('Product', productIds, signal, labelFields('Product')),
        fetchEntitiesById('ProductVariant', variantIds, signal, labelFields('ProductVariant')),
      ]);
      return {
        products: new Map(products.map((r) => [String(r.id), pickRecordLabel(r)])),
        variants: new Map(variants.map((r) => [String(r.id), pickRecordLabel(r)])),
      };
    },
  );
  const { of: tracking, failed: trackingFailed } = useTracking(productIds, variantIds);
  const binOf = useBins(warehouseId, productIds);
  const itemUnits = useItemUnits(
    lines.map((line) => ({ product: line.productId, variant: line.variantId })),
  );
  /** What a line can be counted in: the pack it was ordered in first, at its size then. */
  const unitsOf = (line: OpenLine): readonly ItemUnit[] => {
    const others = itemUnits.unitsOf(line.productId, line.variantId);
    const pack = line.pack;
    if (!pack) return others;
    return [{ ...pack, pack: true }, ...others.filter((unit) => unit.name !== pack.name)];
  };
  const trackingOf = (line: OpenLine) =>
    tracking ? tracking(line.productId, line.variantId) : { serial: false, batch: false };
  const labelOf = (line: OpenLine) => {
    const product = line.description || names.data?.products.get(line.productId) || 'Item';
    const variant = names.data?.variants.get(line.variantId) || line.variantId;
    return variant && product !== variant ? `${product} · ${variant}` : product;
  };
  const entryOf = (line: OpenLine): LineEntry => entries.get(line.lineId) ?? dueEntry(line);
  const effective = new Map(lines.map((l) => [l.lineId, entryOf(l)]));
  const value = receivingValue(lines, effective, trackingOf);
  const open = lines.filter((l) => l.remaining > 0);
  const readError = items.lastError || items.error;
  const snapshot = JSON.stringify([ordered, currency, lines]);
  const [baseline, setBaseline] = useState(snapshot);
  const changed = snapshot !== baseline;
  if (!dirty && !saving && changed) setBaseline(snapshot);
  const ready = orderReady && !items.loading && !readError && !changed && Boolean(tracking);
  const counted = open.filter((line) => entryQuantity(entryOf(line), trackingOf(line)) > 0);
  const over = counted.filter(
    (line) => entryQuantity(entryOf(line), trackingOf(line)) > line.remaining,
  );
  const resetDraft = () => {
    setEntries(new Map());
    setWarehouseId(ordered);
    setBaseline(snapshot);
    setError(null);
    setProblem(null);
  };

  const setEntry = (line: OpenLine, patch: Partial<LineEntry>) => {
    setEntries((prev) => new Map(prev).set(line.lineId, { ...entryOf(line), ...patch }));
    if (problem?.line === line.lineId) setProblem(null);
  };
  const resetEntries = (next: ReadonlyMap<string, LineEntry>) => {
    setEntries(next);
    if (problem?.line) setProblem(null);
  };
  const problemAt = (field: ReceiveField, line?: string) =>
    problem?.field === field && problem.line === line ? problem.error : undefined;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || sending.current || !orderReady || items.loading || readError || changed) return;
    if (!tracking) {
      setError(
        trackingFailed
          ? TRACKING_UNKNOWN
          : 'Still checking which items track serial numbers or batches.',
      );
      return;
    }
    if (!isIsoDay(date) || date > today) {
      setError('Choose a valid receipt date on or before today.');
      return;
    }
    const built = buildReceiveOrderPayload({
      receiptId: attempt.current,
      orderId,
      warehouseId,
      date: date === today ? '' : date,
      notes,
      lines: open,
      entries: effective,
      trackingOf,
      labelOf,
    });
    if (!built.ok) {
      setProblem(built.field ? built : null);
      setError(built.field ? null : built.error);
      if (built.field) setFailedTries((n) => n + 1);
      return;
    }
    sending.current = true;
    setSaving(true);
    onSavingChange?.(true);
    setError(null);
    setProblem(null);
    try {
      const result = await callErpFunction<ReceiveResult>('receivePurchaseOrder', built.payload);
      attempt.current = crypto.randomUUID();
      refreshStock();
      for (const prefix of ['entity:PurchaseOrder', 'entity:GoodsReceipt:'])
        invalidateErpResources(prefix);
      if (result?.bill_id) invalidateErpResources('entity:Invoice:');
      toast.push(
        result?.already_received ? 'This delivery was already received' : 'Goods received',
        result?.already_received ? 'info' : 'success',
      );
      if (result?.warnings?.length) {
        toast.push(result.warnings[0]!, 'info');
      }
      onDone(result ?? {});
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The goods were not received.');
    } finally {
      sending.current = false;
      setSaving(false);
      onSavingChange?.(false);
    }
  };

  if (readError && !items.data) {
    return (
      <LoadFailed title="Could not load the order lines" error={readError} onRetry={items.reload} />
    );
  }
  if (!items.data) return <Skeleton className="h-48" ariaLabel="Loading the order lines" />;
  if (open.length === 0 && !readError) {
    return (
      <EmptyState
        icon={<PackageCheckIcon />}
        title="Everything on this order has arrived"
        hint="Every line is received in full."
      />
    );
  }

  return (
    <ErpStack as="form" ref={formRef} onSubmit={(e) => void submit(e)}>
      {error && <ErpFormError>{error}</ErpFormError>}
      {readError && (
        <LoadFailed
          title="Could not refresh the order lines"
          error={readError}
          onRetry={items.reload}
        />
      )}
      {changed && !saving && (
        <ErpFormError>
          The order changed while you were counting. Review its latest lines before receiving.
          <Btn type="button" variant="quiet" onClick={resetDraft}>
            Reset counts
          </Btn>
        </ErpFormError>
      )}
      {trackingFailed}
      {!tracking && !trackingFailed && <p role="status">Checking serial and batch requirements…</p>}
      <fieldset disabled={saving} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
        <ErpSection title="Into" padded collapsible={false}>
          <ErpGrid min="12rem" fit>
            <Field
              label="Warehouse"
              hint={
                ordered
                  ? 'The one this order is for. Change it if the goods went elsewhere.'
                  : 'Leave blank to use the company’s receiving warehouse.'
              }
            >
              <RefPicker
                entity="Warehouse"
                name="warehouse_id"
                value={warehouseId}
                onChange={setWarehouseId}
              />
            </Field>
            <Field label="Received on">
              <TextInput
                type="date"
                value={date}
                max={today}
                onChange={(e) => setDate(e.target.value)}
              />
            </Field>
            <Field label="Note">
              <TextInput
                value={notes}
                placeholder="Delivery note, driver…"
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
          </ErpGrid>
        </ErpSection>

        <ErpSection
          title="What arrived"
          count={open.length}
          collapsible={false}
          actions={
            <span className={cn(chromeText.xs, 'flex gap-2')}>
              <button
                tabIndex={0}
                type="button"
                className={cn(focusRing, 'text-[var(--eh-ink,var(--accent))] hover:underline')}
                onClick={() =>
                  resetEntries(
                    new Map(
                      open.map((line) => {
                        const current = entryOf(line);
                        return [
                          line.lineId,
                          {
                            ...dueEntry(line),
                            serials: current.serials,
                            batch: current.batch,
                            expiry: current.expiry,
                          },
                        ];
                      }),
                    ),
                  )
                }
              >
                All that is due
              </button>
              <button
                tabIndex={0}
                type="button"
                className={cn(focusRing, 'text-ink3 hover:text-ink hover:underline')}
                onClick={() =>
                  resetEntries(
                    new Map(
                      open.map((l) => [l.lineId, { ...entryOf(l), quantity: '0', serials: '' }]),
                    ),
                  )
                }
              >
                Clear
              </button>
            </span>
          }
        >
          <ul className="divide-y divide-edge" aria-label="Order lines due">
            {open.map((line) => {
              const tracked = trackingOf(line);
              const entry = entryOf(line);
              const remaining = line.remaining - entryQuantity(entry, tracked);
              const label = labelOf(line);
              const quantityProblem = problemAt('quantity', line.lineId);
              const quantityProblemId = `${idBase}-${line.lineId}-quantity`;
              return (
                <li
                  key={line.lineId}
                  className="flex flex-col gap-2 px-[var(--erp-panel-pad,0.75rem)] py-[var(--erp-cell-y,0.6rem)]"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                        {label}
                      </span>
                      <span className={cn(chromeText.xs, 'text-ink3')}>
                        {`Ordered ${formatQuantity(line.ordered)}${inPacks(line.ordered, line.pack)} · received ${formatQuantity(line.received)} · `}
                        <span className="font-medium text-ink2">{`${formatQuantity(line.remaining)} due${inPacks(line.remaining, line.pack)}`}</span>
                        {line.unitPrice > 0 &&
                          ` · ${
                            line.pack
                              ? `${formatMoney(line.unitPrice * line.pack.units, currency)} a ${packLabel(line.pack)}`
                              : `${formatMoney(line.unitPrice, currency)} each`
                          }`}
                      </span>
                      <BinNote bin={binOf(line.productId, line.variantId)} className="block" />
                      {Number.isFinite(remaining) && (
                        <span
                          className={cn(
                            chromeText.xs,
                            'block',
                            remaining < 0 ? 'text-warn' : 'text-ink3',
                          )}
                        >
                          {remaining < 0
                            ? `${formatQuantity(-remaining)} over the order`
                            : `${formatQuantity(remaining)} remaining after receipt`}
                        </span>
                      )}
                    </span>
                    {tracked.serial && (
                      <Chip tone="accent" icon={null}>
                        Serials
                      </Chip>
                    )}
                    {tracked.batch && (
                      <Chip tone="accent" icon={null}>
                        Batch
                      </Chip>
                    )}
                    {!tracked.serial && (
                      <label className="flex items-center gap-1.5">
                        <span className={cn(chromeText.xs, 'text-ink3')}>Received</span>
                        <TextInput
                          type="number"
                          min={0}
                          step="any"
                          inputMode="decimal"
                          aria-label={`${label}: quantity received`}
                          aria-invalid={quantityProblem ? true : undefined}
                          aria-describedby={quantityProblem ? quantityProblemId : undefined}
                          className="w-24 text-end"
                          value={entry.quantity}
                          onChange={(e) => setEntry(line, { quantity: e.target.value })}
                        />
                      </label>
                    )}
                    {!tracked.serial && (
                      <UnitSelect
                        label={`${label}: unit received`}
                        className="w-auto max-w-40"
                        value={entry.pack?.name ?? ''}
                        units={unitsOf(line)}
                        own={itemUnits.ownUnitOf(line.productId, line.variantId)}
                        onChange={(name) =>
                          setEntry(line, {
                            pack: unitsOf(line).find((unit) => unit.name === name) ?? null,
                          })
                        }
                      />
                    )}
                  </div>
                  {!tracked.serial && (
                    <UnitsNote
                      className="mt-0 text-end"
                      count={Number(entry.quantity)}
                      unit={entry.pack ?? null}
                      own={itemUnits.ownUnitOf(line.productId, line.variantId)}
                    />
                  )}
                  {quantityProblem && (
                    <p
                      id={quantityProblemId}
                      role="alert"
                      className={cn(chromeText.xs, 'text-bad')}
                    >
                      {quantityProblem}
                    </p>
                  )}
                  {tracked.serial && (
                    <div>
                      <SerialEntry
                        value={entry.serials}
                        error={problemAt('serials', line.lineId)}
                        onChange={(serials) => setEntry(line, { serials })}
                      />
                      <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                        {`${formatQuantity(entryQuantity(entry, tracked))} of ${formatQuantity(line.remaining)} due`}
                      </p>
                    </div>
                  )}
                  {tracked.batch && entryQuantity(entry, tracked) > 0 && (
                    <BatchInput
                      productId={line.productId}
                      incoming
                      value={entry.batch}
                      expiry={entry.expiry}
                      error={problemAt('batch', line.lineId)}
                      onChange={(batch) => setEntry(line, { batch })}
                      onExpiryChange={(expiry) => setEntry(line, { expiry })}
                    />
                  )}
                </li>
              );
            })}
          </ul>
        </ErpSection>
      </fieldset>

      <ErpToolbar
        label="Receipt value"
        end={
          <>
            <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
              {counted.length} of {open.length} lines selected
              {over.length > 0 && ` · ${over.length} over the order`}
            </span>
            <span className={cn(chromeText.sm, 'self-center text-ink2')}>
              Estimated value before tax{' '}
              <span className="erp-num font-semibold text-ink">{formatMoney(value, currency)}</span>
            </span>
            <Btn variant="primary" type="submit" loading={saving} disabled={!ready || saving}>
              {saving ? 'Receiving…' : 'Receive goods'}
            </Btn>
          </>
        }
      />
    </ErpStack>
  );
}
