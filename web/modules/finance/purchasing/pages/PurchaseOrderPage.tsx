import { useState, type FormEvent, type ReactNode } from 'react';
import { ClipboardList, ListChecks, Plus, Trash2 } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { collectPages } from '@erp/kit/collectPages';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { RecordAutomationsButton } from '@erp/components/EntityAutomations';
import {
  deleteEntity,
  fetchEntitiesById,
  getEntity,
  listEntities,
  updateEntity,
} from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { OrderBills, orderCanBeBilled } from '../components/OrderBills';
import { BackLink, PanelFailed, PanelLink, PanelSkeleton } from '../components/parts';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { orderDeliveryAddress } from '../lib/deliveryAddress';
import { errorText, mediumDay } from '../lib/format';
import { chipTone, optionOf, PAYMENT_TERMS } from '../lib/options';
import { orderStatus } from '../lib/procurement';
import { draftOf, isChanged, parseDraft, type LineDraft } from '../lib/lineDraft';
import { refreshPurchasing } from '../lib/refresh';

const LINE_FIELDS = [
  ...['id', 'product_id', 'product_variant_id', 'description', 'quantity', 'received_quantity'],
  ...['unit_price', 'discount_amount', 'line_total', 'created_at'],
];
/** The server takes line changes only while an order is a draft or was rejected. */
const REWORKABLE = new Set(['draft', 'rejected']);
const FIGURES = ['Quantity', 'Received', 'Unit price', 'Discount', 'Line total'];
const CELL = 'px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');
const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';
const ORDERS = erpModulePath('purchasing', 'orders');

function fixedReason(status: string): string {
  if (status === 'submitted')
    return 'Lines are fixed once an order is submitted; have it rejected to rework it.';
  if (status === 'cancelled') return 'This order was cancelled; its lines stay as they were.';
  return 'Lines are fixed once an order is approved.';
}

function Missing({ title, hint }: { readonly title: string; readonly hint: string }) {
  return (
    <EmptyState
      icon={<ClipboardList />}
      title={title}
      hint={hint}
      action={<PanelLink to={ORDERS}>Purchase orders</PanelLink>}
    />
  );
}

/** `/erp/purchasing/order?id=…`: one purchase order with its lines, editable while it is reworked. */
export default function PurchaseOrderPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (id) return <OrderScreen key={id} id={id} />;
  return (
    <ErpPage icon={ClipboardList} eyebrow="Purchasing" title="Purchase order">
      <Missing title="No purchase order chosen" hint="Open one from the purchase orders list." />
    </ErpPage>
  );
}

function OrderScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const companyCurrency = useErpCurrency();
  const [pending, setPending] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [added, setAdded] = useState(0);

  // Both keys start with `entity:PurchaseOrder`, so `refreshPurchasing` re-reads them.
  const order = useErpResource(`entity:PurchaseOrder:record:${id}`, (signal) =>
    getEntity('PurchaseOrder', id, signal),
  );
  const lines = useErpResource(`entity:PurchaseOrderItem:record:${id}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('PurchaseOrderItem', {
          page,
          size,
          sort: 'created_at',
          filter: { purchase_order_id: id },
          fields: LINE_FIELDS,
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const po = order.data;
  const supplierId = str(po?.['supplier_id']);
  const supplier = useErpResource(
    supplierId ? `entity:Vendor:po-record:${supplierId}` : null,
    async (signal) => {
      const [row] = await fetchEntitiesById('Vendor', [supplierId], signal, labelFields('Vendor'));
      return row ? pickRecordLabel(row) : '';
    },
  );
  const rows = lines.data?.items ?? [];
  const productIds = [...new Set(rows.map((l) => str(l['product_id'])).filter(Boolean))].sort();
  const variantIds = [
    ...new Set(rows.map((l) => str(l['product_variant_id'])).filter(Boolean)),
  ].sort();
  const names = useErpResource(
    productIds.length
      ? `entity:Product:po-record:${productIds.join(',')}|${variantIds.join(',')}`
      : null,
    async (signal) => {
      const [products, variants] = await Promise.all([
        fetchEntitiesById('Product', productIds, signal, labelFields('Product')),
        variantIds.length
          ? fetchEntitiesById('ProductVariant', variantIds, signal, labelFields('ProductVariant'))
          : [],
      ]);
      return new Map(
        [...products, ...variants].map((row) => [String(row.id), pickRecordLabel(row)]),
      );
    },
  );

  if (!po) {
    return (
      <ErpPage icon={ClipboardList} eyebrow="Purchasing" title="Purchase order">
        {order.errorStatus === 404 ? (
          <Missing
            title="This purchase order was not found"
            hint="It may have been deleted, or belong to another company."
          />
        ) : order.error ? (
          <LoadFailed
            title="Could not load this purchase order."
            error={order.error}
            onRetry={order.reload}
          />
        ) : (
          <Skeleton ariaLabel="Loading the purchase order" className="h-64" />
        )}
      </ErpPage>
    );
  }

  const status = str(po['status']) || 'draft';
  const shownStatus = orderStatus(status);
  const reworkable = REWORKABLE.has(status);
  const editable = reworkable && can('purchaseorder:edit');
  const busy = pending !== null || order.loading || lines.loading;
  const currency = str(po['currency']) || companyCurrency;
  const money = (value: unknown) => formatMoney(num(value), currency);
  const terms = str(po['payment_terms']);
  const notes = str(po['notes']);
  const rejection = status === 'rejected' ? str(po['rejection_reason']) : '';

  /** Runs one line change; the server re-derives the totals, so the order is read again. */
  async function write(key: string, run: () => Promise<unknown>, done: string) {
    setPending(key);
    setError(null);
    try {
      await run();
      refreshPurchasing();
      toast.push(done, 'success');
      if (key === 'add') setAdded((n) => n + 1);
    } catch (cause) {
      setError(errorText(cause, 'The change to the order was not saved.'));
      order.reload();
      lines.reload();
    } finally {
      setPending(null);
    }
  }
  const saveLine = (lineId: string, values: Record<string, unknown>) =>
    void write(
      `save:${lineId}`,
      () => updateEntity('PurchaseOrderItem', lineId, values),
      'Line saved',
    );
  const removeLine = (lineId: string) =>
    void write(`remove:${lineId}`, () => deleteEntity('PurchaseOrderItem', lineId), 'Line removed');
  const addLine = (lineId: string, values: Record<string, unknown>) => {
    const line = { ...values, purchase_order_id: id };
    void write('add', () => createRecordOnce('PurchaseOrderItem', lineId, line), 'Line added');
  };

  return (
    <ErpPage
      icon={ClipboardList}
      eyebrow="Purchasing · Purchase order"
      title={str(po['order_number']) || 'Purchase order'}
      actions={
        <>
          <RecordAutomationsButton
            entity="PurchaseOrder"
            recordId={id}
            recordLabel={str(po['order_number']) || 'Purchase order'}
            record={po}
          />
          <ButtonLink
            variant="quiet"
            to={`${ORDERS}?record=${encodeURIComponent(id)}`}
            icon={<ListChecks className="size-3.5" />}
          >
            Order actions
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
        <BackLink to={ORDERS}>Purchase orders</BackLink>
        <ErpSection title="Order" padded>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(12rem,1fr)]">
            <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1')}>
              <Term label="Supplier">
                {supplierId ? (
                  <PanelLink to={erpModulePath('purchasing', `suppliers/${supplierId}`)}>
                    {supplier.data || 'Supplier'}
                  </PanelLink>
                ) : (
                  '—'
                )}
              </Term>
              <Term label="Status">
                <Chip tone={chipTone(shownStatus.tone)} icon={null}>
                  {shownStatus.label}
                </Chip>
              </Term>
              {rejection && <Term label="Rejected because">{rejection}</Term>}
              <Term label="Issued">{mediumDay(po['issued_at'])}</Term>
              <Term label="Expected">{mediumDay(po['expected_at'])}</Term>
              <Term label="Currency">{currency || '—'}</Term>
              <Term label="Payment terms">
                {optionOf(PAYMENT_TERMS, terms)?.label ?? (terms || '—')}
              </Term>
              <Term label="Deliver to">{orderDeliveryAddress(po) || 'Your company address'}</Term>
              {notes && (
                <Term label="Notes">
                  <span className="whitespace-pre-line">{notes}</span>
                </Term>
              )}
            </dl>
            <dl
              aria-label="Totals"
              className={cn(chromeText.sm, 'm-0 grid h-fit grid-cols-[1fr_auto] gap-x-4 gap-y-1')}
            >
              <Term label="Discount">{money(po['discount_total'])}</Term>
              <Term label="Subtotal">{money(po['subtotal'])}</Term>
              <Term label="Tax">{money(po['tax_total'])}</Term>
              <Term label="Total">
                <strong>{money(po['total'])}</strong>
              </Term>
            </dl>
          </div>
        </ErpSection>
        <ErpSection title="Lines" count={lines.data ? rows.length : undefined}>
          {!editable && (
            <p className={cn(chromeText.sm, PAD, 'm-0 border-b border-edge text-ink3')}>
              {reworkable
                ? 'Your role can view this order but not change its lines.'
                : fixedReason(status)}
            </p>
          )}
          {lines.data ? (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse">
                <caption className="sr-only">Order lines</caption>
                <thead>
                  <tr className="border-b border-edge bg-panel2">
                    {['Product', 'Description', ...FIGURES].map((label) => (
                      <th
                        key={label}
                        scope="col"
                        className={cn(HEAD, FIGURES.includes(label) ? 'erp-num' : 'text-start')}
                      >
                        {label}
                      </th>
                    ))}
                    {editable && (
                      <th scope="col" className={CELL}>
                        <span className="sr-only">Changes</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((line) => (
                    <LineRow
                      key={String(line.id)}
                      line={line}
                      names={names.data}
                      currency={currency}
                      editable={editable}
                      busy={busy}
                      saving={pending === `save:${String(line.id)}`}
                      onSave={(values) => saveLine(String(line.id), values)}
                      onRemove={rows.length > 1 ? () => removeLine(String(line.id)) : undefined}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          ) : lines.error ? (
            <PanelFailed what="the order's lines" error={lines.error} onRetry={lines.reload} />
          ) : (
            <PanelSkeleton className="h-24" />
          )}
          {error && (
            <div className={PAD}>
              <ErpFormError>{error}</ErpFormError>
            </div>
          )}
          {editable && lines.data && (
            <AddLine
              key={added}
              currency={currency}
              busy={busy}
              adding={pending === 'add'}
              onAdd={addLine}
            />
          )}
        </ErpSection>
        {orderCanBeBilled(status) && (
          <OrderBills
            orderId={id}
            currency={currency}
            canIssue={can('invoice:edit')}
            canReturn={can('purchaseorder:receive')}
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}

function Term({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <>
      <dt className="text-ink3">{label}</dt>
      <dd className="m-0 min-w-0 text-ink">{children}</dd>
    </>
  );
}

function LineRow({
  line,
  names,
  currency,
  editable,
  busy,
  saving,
  onSave,
  onRemove,
}: {
  readonly line: ErpRecord;
  readonly names: ReadonlyMap<string, string> | undefined;
  readonly currency: string | undefined;
  readonly editable: boolean;
  readonly busy: boolean;
  readonly saving: boolean;
  readonly onSave: (values: Record<string, unknown>) => void;
  /** Absent on an order's only line: an order keeps at least one. */
  readonly onRemove: (() => void) | undefined;
}) {
  const [draft, setDraft] = useState<LineDraft | null>(null);
  const [seen, setSeen] = useState(line);
  if (seen !== line) {
    // A fresh read of the line ends an edit it now matches (a saved one).
    setSeen(line);
    if (draft && !isChanged(line, draft)) setDraft(null);
  }
  const description = str(line['description']);
  const name = names?.get(str(line['product_id'])) || description || 'Product';
  const variantId = str(line['product_variant_id']);
  const variant = variantId ? (names?.get(variantId) ?? '') : '';
  const label = variant ? `${name} · ${variant}` : name;
  const d = draft ?? draftOf(line);
  const changed = draft !== null && isChanged(line, draft);
  const next = parseDraft(d);
  const lineTotal =
    changed && next
      ? Math.max(next.quantity * next.unit_price - next.discount_amount, 0)
      : num(line['line_total']);
  const figure = (value: string) => (
    <td className={cn(chromeText.sm, CELL, 'erp-num text-ink')}>{value}</td>
  );
  const amount = (key: keyof LineDraft, what: string) => (
    <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
      <input
        type="number"
        min={0}
        step="any"
        inputMode="decimal"
        aria-label={`${what} ${label}`}
        className={cn(INPUT_CLS, 'w-24 text-end tabular-nums')}
        value={d[key]}
        disabled={busy}
        onChange={(e) => setDraft({ ...d, [key]: e.target.value })}
      />
    </td>
  );
  return (
    <tr className="border-b border-edge last:border-b-0">
      <th scope="row" className={cn(CELL, 'text-start font-normal')}>
        <span className={cn(chromeText.sm, 'block text-ink')}>{name}</span>
        {variant && <span className={cn(chromeText.xs, 'block text-ink3')}>{variant}</span>}
      </th>
      <td className={cn(chromeText.sm, CELL, 'text-ink2')}>
        {description && description !== name ? description : '—'}
      </td>
      {editable ? amount('quantity', 'Quantity of') : figure(formatQuantity(num(line['quantity'])))}
      {figure(formatQuantity(num(line['received_quantity'])))}
      {editable
        ? amount('price', 'Unit price of')
        : figure(formatMoney(num(line['unit_price']), currency))}
      {editable
        ? amount('discount', 'Discount on')
        : figure(formatMoney(num(line['discount_amount']), currency))}
      {figure(formatMoney(lineTotal, currency))}
      {editable && (
        <td className={cn(CELL, 'whitespace-nowrap text-end')}>
          <span className="inline-flex items-center gap-1">
            {changed && (
              <Btn
                type="button"
                size="xs"
                variant="primary"
                disabled={busy || !next}
                onClick={() => next && onSave(next)}
              >
                {saving ? 'Saving…' : 'Save'}
              </Btn>
            )}
            {onRemove && (
              <Btn
                type="button"
                size="xs"
                variant="quiet"
                aria-label={`Remove ${label}`}
                disabled={busy}
                onClick={onRemove}
                icon={<Trash2 className="size-4" />}
              />
            )}
          </span>
        </td>
      )}
    </tr>
  );
}

/** The form for a new line; the page remounts it once the line is added. */
function AddLine({
  currency,
  busy,
  adding,
  onAdd,
}: {
  readonly currency: string | undefined;
  readonly busy: boolean;
  readonly adding: boolean;
  readonly onAdd: (lineId: string, values: Record<string, unknown>) => void;
}) {
  const [lineId] = useState(() => crypto.randomUUID());
  const [product, setProduct] = useState('');
  const [variant, setVariant] = useState('');
  const [quantity, setQuantity] = useState('1');
  const [price, setPrice] = useState('');
  const variants = useErpResource(
    product ? `entity:ProductVariant:po-line:${product}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('ProductVariant', {
            page,
            size,
            sort: 'name',
            fields: ['id', 'product_id', 'name', 'sku', 'is_active', 'archived'],
            filter: { product_id: product },
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const options = variants.data?.items ?? [];
  const active = options.filter((v) => v['is_active'] !== false && !v['archived']);
  const priced = Number(quantity) > 0 && price.trim() !== '' && Number(price) >= 0;
  const ready = Boolean(product && variants.data && (options.length === 0 || variant) && priced);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy || !ready) return;
    onAdd(lineId, {
      product_id: product,
      ...(variant ? { product_variant_id: variant } : {}),
      quantity: Number(quantity),
      unit_price: Number(price),
    });
  };
  const amount = (label: string, value: string, set: (next: string) => void, min: string) => (
    <Field label={label} required>
      <TextInput
        type="number"
        inputMode="decimal"
        required
        min={min}
        step="0.0001"
        value={value}
        onChange={(e) => set(e.target.value)}
      />
    </Field>
  );
  return (
    <form
      aria-label="Add a line"
      onSubmit={submit}
      className="grid items-end gap-2 border-t border-edge p-[var(--erp-panel-pad,0.75rem)] sm:grid-cols-[minmax(10rem,2fr)_minmax(6rem,1fr)_minmax(7rem,1fr)_auto]"
    >
      <div className="grid gap-2">
        <Field label="Product" required>
          <RefPicker
            name="product"
            label="Product"
            entity="Product"
            required
            value={product}
            onChange={(next) => {
              setProduct(next);
              setVariant('');
            }}
          />
        </Field>
        {options.length > 0 && (
          <Field label="Variant" required>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              required
              value={variant}
              onChange={(e) => setVariant(e.target.value)}
            >
              <option value="" disabled>
                {active.length ? 'Choose a variant' : 'No active variants'}
              </option>
              {active.map((v) => (
                <option key={v.id} value={v.id}>
                  {String(v['name'] || v['sku'] || v.id)}
                </option>
              ))}
            </select>
          </Field>
        )}
        {product && variants.error && !variants.data && (
          <PanelFailed
            what="the product's variants"
            error={variants.error}
            onRetry={variants.reload}
          />
        )}
      </div>
      {amount('Quantity', quantity, setQuantity, '0.0001')}
      {amount(currency ? `Unit price (${currency})` : 'Unit price', price, setPrice, '0')}
      <Btn type="submit" size="sm" icon={<Plus className="size-4" />} disabled={busy || !ready}>
        {adding ? 'Adding…' : 'Add line'}
      </Btn>
    </form>
  );
}
