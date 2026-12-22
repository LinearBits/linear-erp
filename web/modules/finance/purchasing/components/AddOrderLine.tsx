import { useState, type FormEvent } from 'react';
import { PlusIcon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ListPriceNote } from './ListPriceNote';
import { PanelFailed } from './parts';
import { useSupplierPrices } from './useSupplierPrices';

/** The form for a new line; the page remounts it once the line is added. */
export function AddOrderLine({
  supplier,
  currency,
  busy,
  adding,
  onAdd,
}: {
  readonly supplier: string;
  readonly currency: string | undefined;
  readonly busy: boolean;
  readonly adding: boolean;
  readonly onAdd: (lineId: string, values: Record<string, unknown>) => void;
}) {
  const [lineId] = useState(() => crypto.randomUUID());
  const [product, setProduct] = useState('');
  const [variant, setVariant] = useState('');
  const [quantity, setQuantity] = useState('1');
  /** null follows the supplier's price list. */
  const [typed, setTyped] = useState<string | null>(null);
  const prices = useSupplierPrices(supplier, currency, [{ product, variant, quantity }]);
  const listed = prices.priceAt(0);
  const price = typed ?? (listed ? String(listed.unit_price) : '');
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
  const priced =
    Number(quantity) > 0 &&
    price.trim() !== '' &&
    Number(price) >= 0 &&
    (typed !== null || !prices.pending);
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
              setTyped(null);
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
      {amount(currency ? `Unit price (${currency})` : 'Unit price', price, setTyped, '0')}
      {listed && (
        <div className="sm:order-last sm:col-span-full">
          <ListPriceNote listed={listed} typed={typed} onUse={() => setTyped(null)} />
        </div>
      )}
      <Btn type="submit" size="sm" icon={<PlusIcon className="size-4" />} disabled={busy || !ready}>
        {adding ? 'Adding…' : 'Add line'}
      </Btn>
    </form>
  );
}
