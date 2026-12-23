import { useState, type FormEvent } from 'react';
import { WarehouseIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { changedLevels, levelDrafts, levelOf, type LevelDraft } from '../lib/warehouseLevels';
import { PanelError, PanelSkeleton, useProductVariants } from './ProductDetailParts';

const CELL = 'px-[var(--erp-cell-x,0.75rem)] py-1';
const HEAD = cn(chromeText.xs, CELL, 'font-medium text-ink3');
/** What `saveWarehouseLevels` takes in one go. */
const MAX_WAREHOUSES = 200;

/**
 * When each warehouse is low on this product, how much it wants at most, and
 * the shelf it keeps it on. A warehouse left blank follows the product's own
 * reorder level, which counts the stock of every warehouse together.
 */
export function WarehouseLevelsPanel({ product }: { readonly product: ErpRecord }) {
  const id = String(product.id);
  const [variantId, setVariantId] = useState('');
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const variants = useProductVariants(id);
  const data = useErpResource(`entity:ProductWarehouseSetting:product:${id}`, async (signal) => {
    const [warehouses, rows] = await Promise.all([
      listEntities('Warehouse', {
        size: MAX_WAREHOUSES,
        sort: 'name',
        filter: { is_active: true },
        fields: ['id', 'name', 'archived'],
        signal,
      }),
      listEntities('ProductWarehouseSetting', { size: 200, filter: { product_id: id }, signal }),
    ]);
    const all = [...rows.items];
    for (let page = 2, more = rows.hasMore; more; page += 1) {
      const next = await listEntities('ProductWarehouseSetting', {
        page,
        size: 200,
        filter: { product_id: id },
        signal,
      });
      all.push(...next.items);
      more = next.hasMore && next.items.length > 0;
    }
    return {
      warehouses: warehouses.items
        .filter((row) => row['archived'] !== true)
        .map((row) => ({ id: String(row.id), name: str(row['name']) || 'Warehouse' })),
      rows: all,
    };
  });
  const variantRows = variants.data?.items ?? [];
  const level = num(product['reorder_level']);
  const saved = levelDrafts(data.data?.rows ?? [], variantId);
  return (
    <ErpSection
      title="Levels in each warehouse"
      icon={WarehouseIcon}
      className="lg:col-span-3"
      description={
        level > 0
          ? `Left blank, a warehouse follows the product: reorder at ${formatQuantity(level)} over all of them.`
          : 'Left blank, a warehouse follows the reorder level of the product.'
      }
      actions={
        variantRows.length > 0 ? (
          <select
            aria-label="Levels of"
            className={cn(INPUT_CLS, 'erp-select w-auto max-w-48')}
            value={variantId}
            onChange={(e) => {
              const next = e.target.value;
              guard(() => setVariantId(next));
            }}
          >
            <option value="">Every variant</option>
            {variantRows.map((row) => (
              <option key={String(row.id)} value={String(row.id)}>
                {pickRecordLabel(row)}
              </option>
            ))}
          </select>
        ) : undefined
      }
    >
      {data.error && !data.data ? (
        <PanelError what="the warehouse levels" error={data.error} onRetry={data.reload} />
      ) : !data.data ? (
        <PanelSkeleton />
      ) : data.data.warehouses.length === 0 ? (
        <EmptyState icon={<WarehouseIcon />} title="No active warehouse yet" />
      ) : (
        <LevelsForm
          key={`${variantId}:${JSON.stringify([...saved])}`}
          productId={id}
          variantId={variantId}
          warehouses={data.data.warehouses}
          saved={saved}
          inherited={levelDrafts(variantId ? data.data.rows : [], '')}
          onDirty={setDirty}
        />
      )}
      {prompt}
    </ErpSection>
  );
}

function LevelsForm({
  productId,
  variantId,
  warehouses,
  saved,
  inherited,
  onDirty,
}: {
  readonly productId: string;
  readonly variantId: string;
  readonly warehouses: readonly { readonly id: string; readonly name: string }[];
  readonly saved: ReadonlyMap<string, LevelDraft>;
  /** What a variant left blank follows: the product's own levels. */
  readonly inherited: ReadonlyMap<string, LevelDraft>;
  readonly onDirty: (dirty: boolean) => void;
}) {
  const toast = useToast();
  const canEdit = useErpCan()('stocklevel:edit');
  const [typed, setTyped] = useState(saved);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const change = changedLevels(warehouses, saved, typed);
  const changed = 'error' in change || change.levels.length > 0;
  const update = (warehouseId: string, patch: Partial<LevelDraft>) => {
    const next = new Map(typed).set(warehouseId, { ...levelOf(typed, warehouseId), ...patch });
    setTyped(next);
    setError('');
    const result = changedLevels(warehouses, saved, next);
    onDirty('error' in result || result.levels.length > 0);
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    if ('error' in change) {
      setError(change.error);
      return;
    }
    if (change.levels.length === 0) return;
    setSaving(true);
    try {
      await callErpFunction('saveWarehouseLevels', {
        product_id: productId,
        ...(variantId ? { product_variant_id: variantId } : {}),
        levels: change.levels,
      });
      onDirty(false);
      invalidateErpResources('entity:ProductWarehouseSetting:');
      invalidateErpResources('entity:StockLevel:');
      toast.push('Levels saved', 'success');
    } catch (cause) {
      setError(
        cause instanceof Error && cause.message ? cause.message : 'The levels were not saved.',
      );
    } finally {
      setSaving(false);
    }
  };
  return (
    <form onSubmit={(event) => void save(event)} aria-label="Levels in each warehouse">
      <div className="overflow-x-auto">
        <table className="w-full border-collapse">
          <caption className="sr-only">When each warehouse is low, and where it keeps it</caption>
          <thead>
            <tr className="border-b border-edge">
              <th scope="col" className={cn(HEAD, 'text-start')}>
                Warehouse
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Reorder at
              </th>
              <th scope="col" className={cn(HEAD, 'erp-num')}>
                Fill up to
              </th>
              <th scope="col" className={cn(HEAD, 'text-start')}>
                Shelf or bin
              </th>
            </tr>
          </thead>
          <tbody>
            {warehouses.map(({ id, name }) => {
              const draft = levelOf(typed, id);
              const usual = levelOf(inherited, id);
              const number = (field: 'reorder' | 'max', label: string) => (
                <td className={cn(CELL, 'text-end')}>
                  <TextInput
                    type="number"
                    min={0}
                    step="any"
                    inputMode="decimal"
                    aria-label={`${name}: ${label}`}
                    className="w-24 text-end tabular-nums"
                    value={draft[field]}
                    placeholder={field === 'max' && draft.reorder.trim() ? '' : usual[field]}
                    disabled={!canEdit || saving}
                    onChange={(e) => update(id, { [field]: e.target.value })}
                  />
                </td>
              );
              return (
                <tr key={id} className="border-b border-edge last:border-b-0">
                  <th
                    scope="row"
                    className={cn(chromeText.sm, CELL, 'text-start font-normal text-ink')}
                  >
                    {name}
                  </th>
                  {number('reorder', 'reorder at')}
                  {number('max', 'fill up to')}
                  <td className={CELL}>
                    <TextInput
                      aria-label={`${name}: shelf or bin`}
                      className="w-32"
                      maxLength={40}
                      value={draft.bin}
                      placeholder={usual.bin}
                      disabled={!canEdit || saving}
                      onChange={(e) => update(id, { bin: e.target.value })}
                    />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {error && (
        <div className="px-[var(--erp-panel-pad,0.75rem)] py-2">
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      {canEdit && changed && (
        <div className="flex border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2">
          <Btn type="submit" size="sm" variant="primary" loading={saving}>
            {saving ? 'Saving…' : 'Save levels'}
          </Btn>
        </div>
      )}
    </form>
  );
}
