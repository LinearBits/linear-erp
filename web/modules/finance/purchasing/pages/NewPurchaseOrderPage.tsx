import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardList, Plus, Trash2 } from 'lucide-react';
import type { EntityRecord } from '@linearbits/sdk';
import { Btn, cn, Field, INPUT_CLS, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { collectPages } from '@erp/kit/collectPages';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { createPurchaseDraft } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { PAYMENT_TERMS } from '../lib/options';
import { refreshPurchasing } from '../lib/refresh';

const newLine = () => ({
  key: crypto.randomUUID(),
  product: '',
  variant: '',
  quantity: '1',
  price: '',
});
type DraftLine = ReturnType<typeof newLine>;

function PurchaseLine({
  line,
  variants,
  currency,
  update,
  remove,
}: {
  readonly line: DraftLine;
  readonly variants: readonly EntityRecord[];
  readonly currency: string;
  readonly update: (patch: Partial<DraftLine>) => void;
  readonly remove: (() => void) | undefined;
}) {
  const activeVariants = variants.filter((v) => v['is_active'] !== false && !v['archived']);
  return (
    <div className="grid items-end gap-2 border-b border-line py-3 last:border-0 sm:grid-cols-[minmax(10rem,2fr)_minmax(6rem,1fr)_minmax(7rem,1fr)_auto]">
      <div className="grid gap-2">
        <Field label="Product" required>
          <RefPicker
            name="product"
            label="Product"
            entity="Product"
            required
            value={line.product}
            onChange={(product) => update({ product, variant: '', price: '' })}
          />
        </Field>
        {variants.length > 0 && (
          <Field label="Variant" required>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              required
              value={line.variant}
              onChange={(e) => update({ variant: e.target.value })}
            >
              <option value="" disabled>
                {activeVariants.length ? 'Choose a variant' : 'No active variants'}
              </option>
              {activeVariants.map((v) => (
                <option key={v.id} value={v.id}>
                  {String(v['name'] || v['sku'] || v.id)}
                </option>
              ))}
            </select>
          </Field>
        )}
      </div>
      <Field label="Quantity" required>
        <TextInput
          type="number"
          inputMode="decimal"
          required
          min="0.0001"
          step="0.0001"
          value={line.quantity}
          onChange={(e) => update({ quantity: e.target.value })}
        />
      </Field>
      <Field label={currency ? `Unit price (${currency})` : 'Unit price'} required>
        <TextInput
          type="number"
          inputMode="decimal"
          required
          min="0"
          step="0.0001"
          value={line.price}
          onChange={(e) => update({ price: e.target.value })}
        />
      </Field>
      <Btn
        type="button"
        size="sm"
        variant="quiet"
        aria-label="Remove line"
        disabled={!remove}
        onClick={remove}
        icon={<Trash2 className="size-4" />}
      />
    </div>
  );
}

export default function NewPurchaseOrderPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const base = useErpCurrency();
  const [id] = useState(() => crypto.randomUUID());
  const [supplier, setSupplier] = useState('');
  const [lines, setLines] = useState(() => [newLine()]);
  const [expected, setExpected] = useState('');
  /** null follows the supplier's own terms. */
  const [terms, setTerms] = useState<string | null>(null);
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const vendor = useErpResource(supplier ? `entity:Vendor:purchase:${supplier}` : null, (signal) =>
    getEntity('Vendor', supplier, signal),
  );
  const currency = String(vendor.data?.['currency'] || base || '');
  const supplierTerms = String(vendor.data?.['payment_terms'] ?? '');
  const termsValue =
    terms ?? (PAYMENT_TERMS.some((t) => t.value === supplierTerms) ? supplierTerms : '');
  const productIds = [...new Set(lines.map((line) => line.product).filter(Boolean))].sort();
  const variants = useErpResource(
    productIds.length ? `entity:ProductVariant:purchase:${JSON.stringify(productIds)}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('ProductVariant', {
            page,
            size,
            sort: 'name',
            fields: ['id', 'product_id', 'name', 'sku', 'is_active', 'archived'],
            filter: { product_id: { $in: productIds } },
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const byProduct = (id: string) =>
    variants.data?.items.filter((v) => v['product_id'] === id) ?? [];
  const ready = Boolean(
    vendor.data &&
    currency &&
    variants.data &&
    lines.every((line) => line.product && (byProduct(line.product).length === 0 || line.variant)),
  );
  useUnsavedChanges(
    Boolean(
      supplier ||
      expected ||
      notes.trim() ||
      lines.some((line) => line.product || line.price || line.quantity !== '1'),
    ),
  );
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || !ready) return;
    setBusy(true);
    setError('');
    try {
      const order = await createPurchaseDraft(id, {
        supplier_id: supplier,
        currency,
        ...(expected ? { expected_at: expected } : {}),
        ...(termsValue ? { payment_terms: termsValue } : {}),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
        items: lines.map((line) => ({
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          quantity: Number(line.quantity),
          unit_price: Number(line.price),
        })),
      });
      refreshPurchasing();
      toast.push(`Draft ${String(order['order_number'])} created`, 'success');
      navigate(
        `${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(String(order.id))}`,
      );
    } catch (cause) {
      setError(errorText(cause, 'The purchase order could not be saved.'));
    } finally {
      setBusy(false);
    }
  }
  return (
    <ErpPage icon={ClipboardList} eyebrow="Purchasing" title="New purchase order">
      <form onSubmit={(event) => void submit(event)}>
        <fieldset disabled={busy} className="min-w-0">
          <ErpStack>
            <ErpSection title="Supplier" padded>
              <Field label="Supplier" required>
                <RefPicker
                  name="supplier"
                  label="Supplier"
                  entity="Vendor"
                  required
                  value={supplier}
                  onChange={(next) => {
                    setSupplier(next);
                    setLines((current) => current.map((line) => ({ ...line, price: '' })));
                  }}
                />
              </Field>
              {vendor.error && (
                <div role="alert">
                  {vendor.error}{' '}
                  <Btn type="button" size="xs" onClick={vendor.reload}>
                    Retry supplier
                  </Btn>
                </div>
              )}
            </ErpSection>
            <ErpSection
              title="Order lines"
              padded
              actions={
                <Btn
                  type="button"
                  size="sm"
                  icon={<Plus className="size-4" />}
                  onClick={() => setLines((current) => [...current, newLine()])}
                >
                  Add line
                </Btn>
              }
            >
              {lines.map((line) => (
                <PurchaseLine
                  key={line.key}
                  line={line}
                  variants={byProduct(line.product)}
                  currency={currency}
                  update={(patch) =>
                    setLines((current) =>
                      current.map((row) => (row.key === line.key ? { ...row, ...patch } : row)),
                    )
                  }
                  remove={
                    lines.length > 1
                      ? () => setLines((current) => current.filter((row) => row.key !== line.key))
                      : undefined
                  }
                />
              ))}
            </ErpSection>
            <ErpSection title="Order details" padded>
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Expected delivery">
                  <TextInput
                    name="expected_at"
                    type="date"
                    value={expected}
                    onChange={(event) => setExpected(event.target.value)}
                  />
                </Field>
                <Field label="Payment terms">
                  <select
                    name="payment_terms"
                    className={INPUT_CLS}
                    value={termsValue}
                    onChange={(event) => setTerms(event.target.value)}
                  >
                    <option value="">The supplier’s terms</option>
                    {PAYMENT_TERMS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </Field>
              </div>
              <Field label="Notes for the supplier">
                <TextArea
                  name="notes"
                  rows={3}
                  value={notes}
                  onChange={(event) => setNotes(event.target.value)}
                />
              </Field>
            </ErpSection>
            {productIds.length > 0 &&
              !variants.data &&
              (variants.error ? (
                <div role="alert">
                  {variants.error}{' '}
                  <Btn type="button" onClick={variants.reload}>
                    Retry variants
                  </Btn>
                </div>
              ) : (
                <p role="status">Checking product variants…</p>
              ))}
            {error && <p role="alert">{error}</p>}
            <div>
              <Btn type="submit" variant="primary" disabled={busy || !ready}>
                {busy ? 'Saving…' : 'Save draft purchase order'}
              </Btn>
            </div>
          </ErpStack>
        </fieldset>
      </form>
    </ErpPage>
  );
}
