import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { BoxesIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { isBundle } from '../lib/product';
import {
  blankPart,
  partDrafts,
  partProblem,
  readProductParts,
  readProductSupply,
  supplyText,
  type PartDraft,
  type PartProblem,
  type ProductPart,
  type ProductPartList,
  type ProductParts,
} from '../lib/productParts';
import { TextLink } from '../components/links';
import { PanelError, PanelSkeleton } from './ProductDetailParts';
import { ProductPartRow } from './ProductPartRow';

const listOf = (parts: ProductParts, variantId: string) =>
  parts.lists.find((list) => list.variant_id === variantId);

function sizesOf(productIds: readonly string[], signal: AbortSignal) {
  return listEntities('ProductVariant', {
    size: 200,
    sort: 'name',
    filter: { product_id: { $in: productIds }, is_active: true },
    fields: ['id', 'name', 'sku', 'product_id'],
    signal,
  }).then((page) => page.items);
}

function PartsForm({
  product,
  list,
  variantId,
  sizeName,
  currency,
  onDirtyChange,
  onSaved,
}: {
  readonly product: ErpRecord;
  readonly list: ProductPartList | undefined;
  /** The size whose own parts these are, or empty for the product's. */
  readonly variantId: string;
  readonly sizeName: string;
  readonly currency: string | undefined;
  readonly onDirtyChange: (dirty: boolean) => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const canEdit = useErpCan()('product:edit');
  const bundle = isBundle(product);
  const [start] = useState(() => partDrafts(list));
  const [parts, setParts] = useState(start);
  const [problem, setProblem] = useState<PartProblem | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const lastItem = useRef<HTMLInputElement>(null);
  const dirty = parts !== start;
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);

  const ids = useMemo(
    () => [...new Set(parts.map((part) => part.productId).filter(Boolean))].sort(),
    [parts],
  );
  const sizes = useErpResource(
    ids.length ? `product-part-sizes:${ids.join(',')}` : null,
    (signal) => sizesOf(ids, signal),
  );
  const sizesFor = (productId: string) =>
    sizes.data?.filter((size) => size['product_id'] === productId);
  const saved = (part: PartDraft): ProductPart | undefined =>
    list?.components.find(
      (c) => c.product_id === part.productId && c.variant_id === part.variantId,
    );

  const change = (key: string, patch: Partial<PartDraft>) => {
    setParts((current) => current.map((part) => (part.key === key ? { ...part, ...patch } : part)));
    if (problem?.key === key) setProblem(null);
  };
  const add = () => {
    setParts((current) => [...current, blankPart()]);
    window.requestAnimationFrame(() => lastItem.current?.focus());
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    const found = partProblem(parts, (productId) => (sizesFor(productId)?.length ?? 0) > 0);
    setProblem(found);
    setError(null);
    if (found) return;
    setSaving(true);
    try {
      await callErpFunction('setProductComponents', {
        product_id: String(product.id),
        ...(variantId ? { variant_id: variantId } : {}),
        components: parts.map((part) => ({
          product_id: part.productId,
          ...(part.variantId ? { variant_id: part.variantId } : {}),
          quantity: Number(part.quantity),
        })),
      });
      toast.push('Parts saved', 'success');
      onSaved();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The parts were not saved.');
      setSaving(false);
    }
  };

  const cost = list?.unit_cost;
  const price = num(product['price']);
  return (
    <form onSubmit={(event) => void save(event)}>
      <ErpStack tight>
        {error && <ErpFormError>{error}</ErpFormError>}
        {parts.length === 0 ? (
          <EmptyState
            icon={<BoxesIcon />}
            title={sizeName ? `${sizeName} uses the product’s parts` : 'No parts yet'}
            hint={
              sizeName
                ? 'Add parts here only if this size is made of something else.'
                : bundle
                  ? 'Add what goes into one. It cannot be sold until it has parts.'
                  : 'Add what one is made of if your shop makes it from other stock.'
            }
          />
        ) : (
          <fieldset disabled={saving} className="m-0 border-0 p-0">
            <ul className="divide-y divide-edge" aria-label="Parts">
              {parts.map((part, index) => (
                <ProductPartRow
                  key={part.key}
                  part={part}
                  index={index}
                  sizes={sizesFor(part.productId)}
                  saved={saved(part)}
                  currency={currency}
                  problem={problem?.key === part.key ? problem : null}
                  disabled={saving || !canEdit}
                  itemRef={index === parts.length - 1 ? lastItem : undefined}
                  onChange={(patch) => change(part.key, patch)}
                  onRemove={
                    canEdit
                      ? () => setParts((current) => current.filter((p) => p.key !== part.key))
                      : undefined
                  }
                />
              ))}
            </ul>
          </fieldset>
        )}
        {cost !== undefined && !dirty && parts.length > 0 && (
          <p className={cn(chromeText.sm, 'erp-num text-ink2')}>
            {`The parts of one cost ${formatMoney(cost, currency)}`}
            {bundle && price > 0 && `; it sells at ${formatMoney(price, currency)}`}
          </p>
        )}
        {canEdit && (
          <div className="flex flex-wrap gap-2">
            <Btn
              type="button"
              variant="ghost"
              icon={<PlusIcon className="size-3.5" />}
              disabled={saving}
              onClick={add}
            >
              Add part
            </Btn>
            <Btn type="submit" variant="primary" loading={saving} disabled={!dirty}>
              Save parts
            </Btn>
          </div>
        )}
      </ErpStack>
    </form>
  );
}

function SupplyPanel({
  product,
  version,
}: {
  readonly product: ErpRecord;
  readonly version: string;
}) {
  const id = String(product.id);
  const bundle = isBundle(product);
  const supply = useErpResource(`product-parts:${id}:supply:${version}`, (signal) =>
    readProductSupply(id, signal),
  );
  const rows = supply.data?.filter((row) => !row.variant_id) ?? [];
  const shown = rows.length > 0 ? rows : (supply.data ?? []);
  return (
    <ErpPanel title={bundle ? 'Can be sold now' : 'Can be made now'}>
      {supply.error ? (
        <PanelError what="the stock of the parts" error={supply.error} onRetry={supply.reload} />
      ) : !supply.data ? (
        <PanelSkeleton />
      ) : shown.length === 0 ? (
        <EmptyState
          title="None"
          hint={version ? 'No warehouse has any of the parts.' : 'Save its parts first.'}
        />
      ) : (
        <ul className="divide-y divide-edge" aria-label="By warehouse">
          {shown.map((row) => (
            <li key={`${row.variant_id}:${row.warehouse_id}`} className="px-3 py-2">
              <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                {row.warehouse_name || 'Warehouse'}
              </span>
              <span className={cn(chromeText.xs, 'block text-ink3')}>
                {supplyText(row, bundle)}
              </span>
              {!bundle && row.available > 0 && (
                <TextLink
                  to={`${erpModulePath('inventory', 'make')}?warehouse=${encodeURIComponent(row.warehouse_id)}&q=${encodeURIComponent(str(product['name']))}`}
                >
                  Make some
                </TextLink>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpPanel>
  );
}

function PartOfPanel({ parts }: { readonly parts: ProductParts }) {
  if (parts.part_of.length === 0) return null;
  return (
    <ErpPanel title="Goes into" count={parts.part_of.length}>
      <ul className="divide-y divide-edge" aria-label="Products this is a part of">
        {parts.part_of.map((use) => (
          <li key={use.product_id} className={cn(chromeText.sm, 'px-3 py-2')}>
            <TextLink to={`${erpModulePath('catalog', `products/${use.product_id}`)}?tab=parts`}>
              {use.name}
            </TextLink>
          </li>
        ))}
      </ul>
    </ErpPanel>
  );
}

/**
 * What the product is made of. A bundle takes these parts from stock each time
 * it is sold; a stocked product takes them when it is made ahead (Inventory,
 * Make items).
 */
export function ProductPartsTab({
  product,
  currency,
  showStock,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
  readonly showStock: boolean;
}) {
  const id = String(product.id);
  const bundle = isBundle(product);
  const [variantId, setVariantId] = useState('');
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const parts = useErpResource(`product-parts:${id}:list`, (signal) =>
    readProductParts(id, signal),
  );
  const sizes = useErpResource(`product-part-sizes:${id}`, (signal) => sizesOf([id], signal));

  if (parts.error && !parts.data) {
    return <PanelError what="its parts" error={parts.error} onRetry={parts.reload} />;
  }
  if (!parts.data) return <PanelSkeleton className="h-40" />;
  const size = sizes.data?.find((row) => row.id === variantId);
  const list = listOf(parts.data, variantId);
  const version = parts.data.lists
    .flatMap((l) =>
      l.components.map(
        (c) => `${l.variant_id}/${c.product_id}/${c.variant_id}=${formatQuantity(c.quantity)}`,
      ),
    )
    .join(',');
  return (
    <ErpColumns cols={3}>
      <ErpSection
        title="Made of"
        landmark
        padded
        collapsible={false}
        className="lg:col-span-2"
        description={
          bundle
            ? 'Sold as one thing. These leave stock each time one is sold.'
            : 'These leave stock when you make some under Inventory, Make items.'
        }
      >
        <ErpStack tight>
          {prompt}
          {sizes.data && sizes.data.length > 0 && (
            <Field label="Parts for" dense>
              <select
                className={cn(INPUT_CLS, 'erp-select max-w-xs')}
                value={variantId}
                onChange={(event) => {
                  const next = event.target.value;
                  guard(() => setVariantId(next));
                }}
              >
                <option value="">Every size and color</option>
                {sizes.data.map((row) => (
                  <option key={String(row.id)} value={String(row.id)}>
                    {`${pickRecordLabel(row)}${listOf(parts.data!, String(row.id)) ? ' (its own)' : ''}`}
                  </option>
                ))}
              </select>
            </Field>
          )}
          <PartsForm
            key={`${variantId}:${version}`}
            product={product}
            list={list}
            variantId={variantId}
            sizeName={size ? str(size['name']) || 'This size' : ''}
            currency={currency}
            onDirtyChange={setDirty}
            onSaved={() => {
              invalidateErpResources('product-parts:');
            }}
          />
        </ErpStack>
      </ErpSection>
      <ErpStack>
        {showStock && <SupplyPanel product={product} version={version} />}
        <PartOfPanel parts={parts.data} />
      </ErpStack>
    </ErpColumns>
  );
}
