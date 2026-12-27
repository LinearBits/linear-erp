import { useId, useState, type FormEvent } from 'react';
import { BoxesIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  fixedPacks,
  newPack,
  packChange,
  packDrafts,
  packsChanged,
  type PackDraft,
} from '../lib/packs';
import { variantPrice } from '../lib/product';
import { PanelError, PanelSkeleton } from './ProductDetailParts';

const PAD = 'px-[var(--erp-panel-pad,0.75rem)] py-2';

/**
 * The packs a product comes in: a case of 12 with its own barcode and price.
 * Stock stays in the product's own unit; a pack is a way to buy, count and
 * sell it. A product with variants can give one of them packs of its own.
 */
export function ProductPacksPanel({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  const id = String(product.id);
  const [variantId, setVariantId] = useState('');
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const rows = useErpResource(`entity:Product:packs:${id}`, async (signal) => {
    const [products, variants] = await Promise.all([
      listEntities('Product', {
        size: 1,
        filter: { id },
        fields: ['id', 'packaging', 'updated_at'],
        signal,
      }),
      listEntities('ProductVariant', {
        size: 200,
        sort: 'name',
        filter: { product_id: id },
        fields: [
          'id',
          'name',
          'sku',
          'price',
          'price_extra',
          'pricing_mode',
          'packaging',
          'additional_packages',
          'updated_at',
        ],
        signal,
      }),
    ]);
    return { product: products.items[0] ?? null, variants: variants.items };
  });
  const variants = rows.data?.variants ?? [];
  const variant = variants.find((row) => String(row.id) === variantId) ?? null;
  const owner = variant ?? rows.data?.product ?? null;
  return (
    <ErpSection
      title="Packs"
      icon={BoxesIcon}
      description="Cases, boxes or pallets it is bought, counted and sold in. Stock stays in single units."
      actions={
        variants.length > 0 ? (
          <select
            aria-label="Packs of"
            className={cn(INPUT_CLS, 'erp-select w-auto max-w-48')}
            value={variantId}
            onChange={(e) => {
              const next = e.target.value;
              guard(() => setVariantId(next));
            }}
          >
            <option value="">Every variant</option>
            {variants.map((row) => (
              <option key={String(row.id)} value={String(row.id)}>
                {pickRecordLabel(row)}
              </option>
            ))}
          </select>
        ) : undefined
      }
    >
      {rows.error && !rows.data ? (
        <PanelError what="the packs" error={rows.error} onRetry={rows.reload} />
      ) : !rows.data ? (
        <PanelSkeleton />
      ) : owner ? (
        <PacksForm
          key={`${String(owner.id)}:${str(owner['updated_at'])}`}
          row={owner}
          variant={variant !== null}
          unit={str(product['unit_of_measure']) || 'unit'}
          price={variant ? variantPrice(product, variant) : num(product['price'])}
          currency={currency}
          onDirty={setDirty}
          onSaved={rows.reload}
        />
      ) : (
        <EmptyState title="This product was not found" />
      )}
      {prompt}
    </ErpSection>
  );
}

function PacksForm({
  row,
  variant,
  unit,
  price,
  currency,
  onDirty,
  onSaved,
}: {
  readonly row: ErpRecord;
  readonly variant: boolean;
  readonly unit: string;
  readonly price: number;
  readonly currency: string | undefined;
  readonly onDirty: (dirty: boolean) => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const canEdit = useErpCan()('product:edit');
  const typesId = useId();
  const [packs, setPacks] = useState<readonly PackDraft[]>(() => packDrafts(row, variant));
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const fixed = fixedPacks(row, variant);
  const types = useErpResource(canEdit ? 'entity:Package:names' : null, (signal) =>
    listEntities('Package', {
      size: 100,
      sort: 'name',
      fields: ['id', 'name', 'units_per_package'],
      signal,
    }),
  );
  const change = (next: readonly PackDraft[]) => {
    setPacks(next);
    setError('');
    onDirty(packsChanged(row, variant, next));
  };
  const update = (key: string, patch: Partial<PackDraft>) =>
    change(packs.map((pack) => (pack.key === key ? { ...pack, ...patch } : pack)));
  const rename = (pack: PackDraft, name: string) => {
    const type = types.data?.items.find(
      (t) => str(t['name']).toLowerCase() === name.trim().toLowerCase(),
    );
    const holds = num(type?.['units_per_package']);
    update(pack.key, { name, ...(!pack.units && holds > 0 ? { units: String(holds) } : {}) });
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    const built = packChange(row, variant, packs);
    if ('error' in built) {
      setError(built.error);
      return;
    }
    setSaving(true);
    try {
      await updateEntity(
        variant ? 'ProductVariant' : 'Product',
        String(row.id),
        built.values,
        str(row['updated_at']) || undefined,
      );
      onDirty(false);
      invalidateErpResources(variant ? 'entity:ProductVariant:' : 'entity:Product:');
      invalidateErpResources('entity:Product:units:');
      onSaved();
      toast.push('Packs saved', 'success');
    } catch (cause) {
      setError(
        cause instanceof Error && cause.message ? cause.message : 'The packs were not saved.',
      );
    } finally {
      setSaving(false);
    }
  };
  if (!canEdit && packs.length === 0 && fixed.length === 0)
    return <EmptyState icon={<BoxesIcon />} title="Sold in single units only" />;
  return (
    <form onSubmit={(event) => void save(event)} aria-label="Packs">
      {fixed.length > 0 && (
        <p className={cn(chromeText.sm, PAD, 'm-0 border-b border-edge text-ink2')}>
          {`Also comes in ${fixed.map((pack) => `${pack.name} of ${formatQuantity(pack.units)}`).join(', ')}.`}
        </p>
      )}
      {packs.length === 0 ? (
        <EmptyState
          icon={<BoxesIcon />}
          title={variant ? 'No packs of its own' : 'No packs yet'}
          hint={
            variant
              ? 'It comes in the same packs as every variant.'
              : 'Add a case of 12 to buy it, count it and scan it by the case.'
          }
        />
      ) : (
        <ul className="m-0 list-none divide-y divide-edge p-0" aria-label="Packs">
          {packs.map((pack, index) => {
            const units = Number(pack.units);
            const usual = units > 0 && price > 0 ? units * price : 0;
            return (
              <li
                key={pack.key}
                className={cn(
                  PAD,
                  'grid grid-cols-2 items-end gap-2 sm:grid-cols-[1.4fr_1fr_1fr_1.4fr_auto]',
                )}
              >
                <Field label="Pack" dense required>
                  <TextInput
                    value={pack.name}
                    list={typesId}
                    placeholder="Case"
                    disabled={!canEdit}
                    onChange={(e) => rename(pack, e.target.value)}
                  />
                </Field>
                <Field label={`Holds (${unit})`} dense required>
                  <TextInput
                    type="number"
                    min={0}
                    step="any"
                    inputMode="decimal"
                    value={pack.units}
                    disabled={!canEdit}
                    onChange={(e) => update(pack.key, { units: e.target.value })}
                  />
                </Field>
                <Field label={currency ? `Price (${currency})` : 'Price'} dense>
                  <TextInput
                    type="number"
                    min={0}
                    step="any"
                    inputMode="decimal"
                    value={pack.price}
                    placeholder={usual ? formatMoney(usual, currency) : ''}
                    disabled={!canEdit}
                    onChange={(e) => update(pack.key, { price: e.target.value })}
                  />
                </Field>
                <Field label="Barcode" dense>
                  <TextInput
                    placeholder="5012345678900"
                    value={pack.barcode}
                    disabled={!canEdit}
                    onChange={(e) => update(pack.key, { barcode: e.target.value })}
                  />
                </Field>
                {canEdit && (
                  <Btn
                    type="button"
                    variant="quiet"
                    size="sm"
                    aria-label={`Remove ${pack.name || `pack ${index + 1}`}`}
                    icon={<Trash2Icon className="size-3.5" />}
                    onClick={() => change(packs.filter((p) => p.key !== pack.key))}
                  />
                )}
              </li>
            );
          })}
        </ul>
      )}
      {error && (
        <div className={PAD}>
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      {canEdit && (
        <div className={cn(PAD, 'flex flex-wrap items-center gap-2 border-t border-edge')}>
          <datalist id={typesId}>
            {(types.data?.items ?? []).map((type) => (
              <option key={String(type.id)} value={str(type['name'])} />
            ))}
          </datalist>
          <Btn
            type="button"
            size="sm"
            icon={<PlusIcon className="size-3.5" />}
            onClick={() => change([...packs, newPack()])}
          >
            Add a pack
          </Btn>
          {packsChanged(row, variant, packs) && (
            <Btn type="submit" size="sm" variant="primary" loading={saving}>
              {saving ? 'Saving…' : 'Save packs'}
            </Btn>
          )}
          <span className={cn(chromeText.xs, 'min-w-0 flex-1 text-ink3')}>
            Without a price, a pack sells at the price of what it holds.
          </span>
        </div>
      )}
    </form>
  );
}
