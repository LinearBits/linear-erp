import { useState } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { formatChange, formatQuantity } from '@erp/kit/format';
import { text } from '../lib/documents';
import {
  nextBreakQty,
  nextKey,
  priceFor,
  type ItemDraft,
  type ItemsError,
} from '../lib/priceListItems';

export interface CatalogProduct {
  readonly name: string;
  readonly sku: string;
  readonly price: number;
}

/** `aria-invalid` and the error's id for a control the refused save points at. */
function flagged(on: boolean, errorId: string) {
  return on ? { 'aria-invalid': true, 'aria-describedby': errorId } : {};
}

/** One product on a price list: its list price, minimum quantity, and quantity breaks. */
export function PriceListItemRow({
  row,
  known,
  money,
  quantity,
  onAddVariant,
  mayEdit,
  invalid,
  errorId,
  onEdit,
  onRemove,
}: {
  readonly row: ItemDraft;
  readonly known: CatalogProduct | undefined;
  readonly money: (value: number) => string;
  readonly quantity: number;
  readonly onAddVariant: ((id: string, name: string, sku: string) => void) | undefined;
  readonly mayEdit: boolean;
  /** The refused save's error when it is about this row. */
  readonly invalid: ItemsError | null;
  /** The id of the message that explains `invalid`. */
  readonly errorId: string;
  readonly onEdit: (patch: Partial<ItemDraft>) => void;
  readonly onRemove: () => void;
}) {
  const [showVariants, setShowVariants] = useState(false);
  const catalog = row.variantId ? 0 : (known?.price ?? 0);
  const preview = priceFor(row, quantity);
  const price = Number(row.price);
  const change = catalog > 0 && price > 0 ? ((price - catalog) / catalog) * 100 : null;
  const product = known?.name || row.productName || 'Product';
  const name = row.variantId ? `${product} · ${row.variantName || row.variantId}` : product;
  const editTier = (key: string, patch: { minQty?: string; price?: string }) =>
    onEdit({ tiers: row.tiers.map((t) => (t.key === key ? { ...t, ...patch } : t)) });

  return (
    <li
      data-item={row.key}
      className={cn(
        'flex flex-col gap-2 px-[var(--erp-panel-pad,0.75rem)] py-2',
        invalid !== null && 'bg-badbg',
      )}
    >
      <div className="grid items-end gap-2 sm:grid-cols-[minmax(0,2fr)_7rem_6rem_auto]">
        <div className="min-w-0">
          <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{name || 'Product'}</p>
          <p className={cn(chromeText.xs, 'truncate text-ink3 tabular-nums')}>
            {[
              row.variantId ? row.sku : known?.sku || row.sku,
              catalog > 0 ? `catalog ${money(catalog)}` : '',
              change !== null ? formatChange(change) : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </p>
          {quantity > 0 && Number.isFinite(quantity) && (
            <p className={cn(chromeText.sm, 'text-ink tabular-nums')}>
              At {formatQuantity(quantity)} ·{' '}
              {preview === null ? 'No price at this quantity' : `${money(preview)} per unit`}
            </p>
          )}
        </div>
        <Field label="List price" dense>
          <TextInput
            inputMode="decimal"
            className="text-end tabular-nums"
            {...flagged(invalid?.field === 'price', errorId)}
            value={row.price}
            disabled={!mayEdit}
            onChange={(e) => onEdit({ price: e.target.value })}
          />
        </Field>
        <Field label="Min. qty" dense>
          <TextInput
            inputMode="decimal"
            className="text-end tabular-nums"
            {...flagged(invalid?.field === 'minQty', errorId)}
            value={row.minQty}
            placeholder="Any"
            disabled={!mayEdit}
            onChange={(e) => onEdit({ minQty: e.target.value })}
          />
        </Field>
        {mayEdit && (
          <div className="flex gap-1" data-print="hide">
            {onAddVariant && (
              <Btn
                size="xs"
                variant="ghost"
                aria-expanded={showVariants}
                onClick={() => setShowVariants(!showVariants)}
              >
                {showVariants ? 'Cancel' : 'Add variant price'}
              </Btn>
            )}
            <Btn
              size="xs"
              variant="ghost"
              icon={<PlusIcon className="size-3" />}
              aria-label={`Add a quantity break to ${name || 'this product'}`}
              onClick={() =>
                onEdit({
                  tiers: [
                    ...row.tiers,
                    {
                      key: nextKey('t'),
                      minQty: String(nextBreakQty(row.tiers, row.minQty)),
                      price: row.price,
                    },
                  ],
                })
              }
            >
              Break
            </Btn>
            <Btn
              size="xs"
              variant="quiet"
              aria-label={`Remove ${name || 'product'}`}
              title={`Remove ${name || 'product'}`}
              icon={<Trash2Icon className="size-3" />}
              onClick={onRemove}
            />
          </div>
        )}
      </div>
      {showVariants && onAddVariant && (
        <VariantPricePicker
          row={row}
          onAdd={(id, name, sku) => {
            onAddVariant(id, name, sku);
            setShowVariants(false);
          }}
        />
      )}
      {row.tiers.length > 0 && (
        <ul aria-label="Quantity breaks" className="flex flex-wrap gap-2 ps-0 sm:ps-4">
          {row.tiers.map((tier) => {
            const flag = flagged(invalid?.field === 'tier' && invalid.tier === tier.key, errorId);
            return (
              <li
                key={tier.key}
                className="flex items-end gap-1 rounded border border-edge bg-panel2 px-2 py-1"
              >
                <Field label="From qty" dense>
                  <TextInput
                    inputMode="numeric"
                    className="w-16 text-end tabular-nums"
                    {...flag}
                    value={tier.minQty}
                    disabled={!mayEdit}
                    onChange={(e) => editTier(tier.key, { minQty: e.target.value })}
                  />
                </Field>
                <Field label="Price" dense>
                  <TextInput
                    inputMode="decimal"
                    className="w-20 text-end tabular-nums"
                    {...flag}
                    value={tier.price}
                    disabled={!mayEdit}
                    onChange={(e) => editTier(tier.key, { price: e.target.value })}
                  />
                </Field>
                {mayEdit && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    data-print="hide"
                    aria-label="Remove this break"
                    title="Remove this break"
                    icon={<Trash2Icon className="size-3" />}
                    onClick={() => onEdit({ tiers: row.tiers.filter((t) => t.key !== tier.key) })}
                  />
                )}
              </li>
            );
          })}
          <li className={cn(chromeText.xs, 'self-center text-ink3 tabular-nums')}>
            {[
              ...new Set([
                Math.max(1, Number(row.minQty) || 0),
                ...row.tiers.map((t) => Number(t.minQty)).filter((q) => q > 1),
              ]),
            ]
              .sort((a, b) => a - b)
              .flatMap((q) => {
                const price = priceFor(row, q);
                return price === null ? [] : [`${formatQuantity(q)}+ at ${money(price)}`];
              })
              .join(' · ')}
          </li>
        </ul>
      )}
    </li>
  );
}

function VariantPricePicker({
  row,
  onAdd,
}: {
  readonly row: ItemDraft;
  readonly onAdd: (id: string, name: string, sku: string) => void;
}) {
  const [id, setId] = useState('');
  const variant = useErpResource(id ? `entity:ProductVariant:${id}` : null, (signal) =>
    getEntity('ProductVariant', id, signal),
  );
  const item = variant.data;
  const valid =
    item &&
    item['id'] === id &&
    item['product_id'] === row.productId &&
    item['is_active'] !== false;
  return (
    <div data-print="hide" className="flex flex-wrap items-end gap-2">
      <RefPicker
        entity="ProductVariant"
        name={`variant-${row.key}`}
        label="Product variant"
        value={id}
        filter={{ product_id: row.productId, is_active: true }}
        allowCreate={false}
        onChange={setId}
      />
      <Btn
        size="sm"
        disabled={!valid}
        loading={variant.loading}
        onClick={() => {
          if (valid) onAdd(id, text(item['name']), text(item['sku']));
        }}
      >
        Copy prices to variant
      </Btn>
      {variant.error && <span role="alert">Could not read that variant. Choose it again.</span>}
      {item && !valid && <span role="alert">Choose an active variant of this product.</span>}
    </div>
  );
}
