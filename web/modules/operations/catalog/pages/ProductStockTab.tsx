import { useMemo, useRef } from 'react';
import { Link } from 'react-router-dom';
import { ListChecksIcon, PackageOpenIcon, SlidersHorizontalIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatQuantity } from '@erp/kit/format';
import { num, stockByWarehouse, str } from '@erp/kit/supplyStock';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPanel } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches } from '@erp/components/HubParts';
import { ErpColumns, ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { listedHealth, lowItem, lowItemLine } from '../lib/lowStock';
import { healthChipTone } from '../lib/product';
import { TextLink } from '../components/links';
import {
  PanelError,
  PanelSkeleton,
  useProductLevels,
  useProductLowStock,
  useProductVariants,
  useWarehouseNames,
} from './ProductDetailParts';
import { WarehouseLevelsPanel } from './WarehouseLevelsPanel';

const cellCls = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.375rem)]';

export function StockByWarehousePanel({ product }: { readonly product: ErpRecord }) {
  const id = String(product.id);
  const can = useErpCan();
  const unit = str(product['unit_of_measure']);
  const reorder = num(product['reorder_level']);
  const levels = useProductLevels(id, true);
  const lowStock = useProductLowStock(id, true);
  const lowest = lowItem(lowStock, () => true);
  const otherLow = (lowStock?.items?.length ?? 0) - 1;
  const rows = useMemo(
    () =>
      [...stockByWarehouse(levels.data?.items ?? []).entries()].sort(
        (a, b) => b[1].onHand - a[1].onHand,
      ),
    [levels.data],
  );
  const warehouses = useWarehouseNames(rows.map(([warehouseId]) => warehouseId));
  const peak = Math.max(1, ...rows.map(([, q]) => q.onHand));
  return (
    <ErpSection
      title="Stock by warehouse"
      count={levels.data ? rows.length : undefined}
      actions={
        <TextLink
          to={`${erpModulePath('inventory', 'matrix')}?q=${encodeURIComponent(str(product['sku']) || str(product['name']))}`}
        >
          Stock matrix
        </TextLink>
      }
    >
      {levels.data && levels.lastError && (
        <RefreshFailed
          quiet
          what="the latest stock"
          error={levels.lastError}
          onRetry={levels.reload}
        />
      )}
      {levels.error && !levels.data ? (
        <PanelError what="stock" error={levels.error} onRetry={levels.reload} />
      ) : !levels.data ? (
        <PanelSkeleton className="h-28" />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={<PackageOpenIcon />}
          title="No stock recorded yet"
          hint="Receive it on a purchase order or post opening stock with an adjustment."
          action={
            can('stocklevel:edit') ? (
              <ButtonLink
                to={erpModulePath('inventory', 'adjust')}
                icon={<SlidersHorizontalIcon aria-hidden="true" className="size-3.5" />}
              >
                Adjust stock
              </ButtonLink>
            ) : undefined
          }
        />
      ) : (
        <ul className="divide-y divide-edge" aria-label="Stock by warehouse">
          {rows.map(([warehouseId, q]) => {
            const name = warehouses.data?.get(warehouseId) ?? 'Warehouse';
            return (
              <li key={warehouseId} className="flex flex-col gap-1.5 px-3 py-2">
                <div className="flex items-baseline gap-2">
                  <span
                    className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium text-ink')}
                  >
                    {name}
                  </span>
                  <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                    {formatQuantity(q.onHand)}
                    {unit && <span className="font-normal text-ink3">{` ${unit}`}</span>}
                  </span>
                </div>
                <Meter
                  value={Math.max(0, q.onHand)}
                  max={peak}
                  tone={q.onHand <= 0 ? 'bad' : 'accent'}
                  height={4}
                  label={`${name}: ${formatQuantity(q.onHand)} on hand`}
                />
                <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
                  {`${formatQuantity(q.reserved)} reserved · ${formatQuantity(q.available)} available`}
                </span>
              </li>
            );
          })}
        </ul>
      )}
      {lowest && (
        <p className={cn(chromeText.xs, 'border-t border-edge px-3 py-2 text-warn')}>
          {`Low stock: ${lowItemLine(lowest)}${otherLow > 0 ? `, and ${countOf(otherLow, 'more item')} low` : ''}.`}
        </p>
      )}
      {reorder > 0 && levels.data && rows.length > 0 && (
        <p className={cn(chromeText.xs, 'border-t border-edge px-3 py-2 text-ink3')}>
          {`Reorder at ${formatQuantity(reorder)}${num(product['reorder_quantity']) > 0 ? `, ordering ${formatQuantity(num(product['reorder_quantity']))}` : ''}.`}
        </p>
      )}
    </ErpSection>
  );
}

/** Variant × warehouse on-hand for a product with variants. */
function VariantStockGrid({ product }: { readonly product: ErpRecord }) {
  const id = String(product.id);
  const levels = useProductLevels(id, true);
  const lowStock = useProductLowStock(id, true);
  const variants = useProductVariants(id);
  const [inStockOnly, setInStockOnly] = useScreenPref<boolean>('variantsInStockOnly', false);
  const inStockRef = useRef<HTMLButtonElement>(null);
  const grid = useMemo(() => {
    const rows = levels.data?.items ?? [];
    const warehouseIds = [...new Set(rows.map((r) => str(r['warehouse_id'])).filter(Boolean))];
    const cell = new Map<string, number>();
    for (const r of rows) {
      const key = `${str(r['product_variant_id'])}|${str(r['warehouse_id'])}`;
      cell.set(key, (cell.get(key) ?? 0) + num(r['quantity_on_hand']));
    }
    const lines = (variants.data?.items ?? []).map((v) => {
      const values = warehouseIds.map((w) => cell.get(`${String(v.id)}|${w}`) ?? 0);
      return { variant: v, values, sum: values.reduce((s, n) => s + n, 0) };
    });
    return { warehouseIds, lines };
  }, [levels.data, variants.data]);
  const warehouses = useWarehouseNames(grid.warehouseIds);
  const shown = useMemo(
    () => (inStockOnly ? grid.lines.filter((line) => line.sum > 0) : grid.lines),
    [grid.lines, inStockOnly],
  );
  const totals = useMemo(
    () => grid.warehouseIds.map((_, i) => shown.reduce((s, line) => s + (line.values[i] ?? 0), 0)),
    [grid.warehouseIds, shown],
  );
  if (variants.data && grid.lines.length === 0) return null;
  return (
    <ErpSection
      title="Variants in each warehouse"
      count={variants.data ? shown.length : undefined}
      className="lg:col-span-3"
      resetKeys={[inStockOnly]}
      actions={
        <ErpSwitch
          ref={inStockRef}
          label="Only variants in stock"
          checked={inStockOnly}
          onChange={setInStockOnly}
        />
      }
    >
      {levels.error || variants.error ? (
        <LoadFailed
          bare
          quiet={Boolean(levels.error)}
          title="Could not load variant stock."
          error={levels.error ?? variants.error}
          onRetry={() => {
            levels.reload();
            variants.reload();
          }}
        />
      ) : !levels.data || !variants.data ? (
        <PanelSkeleton />
      ) : grid.warehouseIds.length === 0 ? (
        <EmptyState title="No variant holds stock yet" />
      ) : shown.length === 0 ? (
        <NoMatches
          bare
          title="No variant is in stock"
          hint="Turn off “Only variants in stock” to see every variant."
          onClear={() => setInStockOnly(false)}
          clearLabel="Show every variant"
          focusAfterClear={inStockRef}
        />
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse">
            <caption className="sr-only">On hand of each variant in each warehouse</caption>
            <thead>
              <tr className="border-b border-edge">
                <th scope="col" className={cn(chromeText.xs, cellCls, 'text-start text-ink3')}>
                  Variant
                </th>
                {grid.warehouseIds.map((w) => (
                  <th
                    key={w}
                    scope="col"
                    className={cn(chromeText.xs, cellCls, 'erp-num font-medium text-ink3')}
                  >
                    {warehouses.data?.get(w) ?? 'Warehouse'}
                  </th>
                ))}
                <th scope="col" className={cn(chromeText.xs, cellCls, 'erp-num text-ink3')}>
                  Total
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map(({ variant, values, sum }) => {
                const health = listedHealth(
                  sum,
                  num(variant['reorder_level']) || num(product['reorder_level']),
                  lowItem(lowStock, (item) => item.variant_id === String(variant.id)),
                );
                return (
                  <tr key={String(variant.id)} className="border-b border-edge last:border-b-0">
                    <th
                      scope="row"
                      className={cn(chromeText.sm, cellCls, 'text-start font-normal text-ink')}
                    >
                      {str(variant['name']) || 'Variant'}
                    </th>
                    {values.map((n, i) => (
                      <td
                        key={grid.warehouseIds[i]}
                        className={cn(
                          chromeText.sm,
                          cellCls,
                          'erp-num',
                          n <= 0 ? 'text-ink3' : 'text-ink',
                        )}
                      >
                        {formatQuantity(n)}
                      </td>
                    ))}
                    <td className={cn(cellCls, 'erp-num')}>
                      <Chip tone={healthChipTone(health)} icon={null} mono>
                        {formatQuantity(sum)}
                      </Chip>
                    </td>
                  </tr>
                );
              })}
            </tbody>
            {shown.length > 1 && (
              <tfoot>
                <tr className="border-t border-edge2">
                  <th
                    scope="row"
                    className={cn(chromeText.sm, cellCls, 'text-start font-semibold text-ink')}
                  >
                    Total
                  </th>
                  {totals.map((n, i) => (
                    <td
                      key={grid.warehouseIds[i]}
                      className={cn(chromeText.sm, cellCls, 'erp-num font-semibold text-ink')}
                    >
                      {formatQuantity(n)}
                    </td>
                  ))}
                  <td className={cn(chromeText.sm, cellCls, 'erp-num font-semibold text-ink')}>
                    {formatQuantity(totals.reduce((s, n) => s + n, 0))}
                  </td>
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
    </ErpSection>
  );
}

interface StockWork {
  readonly to: string;
  readonly label: string;
  readonly hint: string;
}

function StockWorkPanel({ product }: { readonly product: ErpRecord }) {
  const can = useErpCan();
  const id = encodeURIComponent(String(product.id));
  const work: (StockWork | false)[] = [
    can('stocklevel:edit') && {
      to: erpModulePath('inventory', 'adjust'),
      label: 'Adjust stock',
      hint: 'Add or write off units by hand',
    },
    can('stockcount:create') && {
      to: erpModulePath('inventory', 'count'),
      label: 'Count a warehouse',
      hint: 'Enter what is on the shelf and post the differences',
    },
    can('stocktransfer:create') && {
      to: erpModulePath('inventory', 'new-transfer'),
      label: 'Move between warehouses',
      hint: 'Ship from one, receive in the other',
    },
    can('purchaseorder:create') && {
      to: erpModulePath('purchasing', 'reorder'),
      label: 'Reorder suggestions',
      hint: 'Draft purchase orders for what is running low',
    },
    product['track_batches'] === true &&
      can('batch:view') && {
        to: `${erpModulePath('inventory', 'batches')}?f.product_id=${id}`,
        label: 'Its batches',
        hint: 'Lots received, what is left and when they expire',
      },
    product['track_serial_numbers'] === true &&
      can('serialnumber:view') && {
        to: `${erpModulePath('inventory', 'serials')}?f.product_id=${id}`,
        label: 'Its serial numbers',
        hint: 'Every unit, where it is and its warranty',
      },
  ];
  const allowed = work.filter((x): x is StockWork => Boolean(x));
  return (
    <ErpPanel title="Stock work" count={allowed.length} className="lg:col-span-2">
      {allowed.length === 0 ? (
        <EmptyState
          icon={<ListChecksIcon />}
          title="No stock work open to your role"
          hint="Ask a workspace admin for inventory access to adjust, count or move stock."
        />
      ) : (
        <ul className="flex flex-col divide-y divide-edge" aria-label="Stock actions">
          {allowed.map((x) => (
            <li key={x.to}>
              <Link
                to={x.to}
                className={cn(
                  focusRing,
                  'flex min-h-11 flex-col justify-center px-3 py-2 hover:bg-panel2',
                )}
              >
                <span className={cn(chromeText.sm, 'font-medium text-ink')}>{x.label}</span>
                <span className={cn(chromeText.xs, 'text-ink3')}>{x.hint}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </ErpPanel>
  );
}

export function NoStock({ stocked }: { readonly stocked: boolean }) {
  return (
    <ErpPanel title="Stock" className="col-span-full">
      <EmptyState
        title={stocked ? 'Stock is not visible to your role' : 'This product keeps no stock'}
        hint={
          stocked
            ? 'Ask a workspace admin for stock access.'
            : 'Services and digital goods are sold without stock. A bundle takes its parts from stock.'
        }
      />
    </ErpPanel>
  );
}

/** The stock tab: where it is, the work to do on it, each variant's share, and each warehouse's levels. */
export function ProductStockTab({
  product,
  hasVariants,
}: {
  readonly product: ErpRecord;
  readonly hasVariants: boolean;
}) {
  const can = useErpCan();
  return (
    <ErpColumns cols={3}>
      <StockByWarehousePanel product={product} />
      <StockWorkPanel product={product} />
      {hasVariants && <VariantStockGrid product={product} />}
      {can('stocklevel:view') && (
        <WarehouseLevelsPanel key={String(product.id)} product={product} />
      )}
    </ErpColumns>
  );
}
