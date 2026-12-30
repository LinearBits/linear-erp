import { Link } from 'react-router-dom';
import { ChevronRightIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { CHIP_TONE } from '@erp/components/tones';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { HEALTH_LABEL, HEALTH_TONE, str } from '@erp/kit/supplyStock';
import { movementPath, type MatrixRow } from '../lib/matrix';
import { shortBy } from '../lib/lowStock';

function quantity(value: number, unit: string) {
  return unit ? `${formatQuantity(value)} ${unit}` : formatQuantity(value);
}

export function StockMatrixReview({
  rows,
  warehouses,
  activeId,
  onSelect,
  productPath,
  canSeeMovements,
  hiddenEmpty,
}: {
  rows: readonly MatrixRow[];
  warehouses: readonly ErpRecord[];
  activeId: string | null | undefined;
  onSelect: (id: string) => void;
  productPath: ((id: string) => string) | undefined;
  canSeeMovements: boolean;
  hiddenEmpty: boolean;
}) {
  const index = Math.max(
    0,
    rows.findIndex((row) => row.id === activeId),
  );
  return (
    <ReviewQueue
      label="Stock items"
      items={rows}
      activeIndex={index}
      itemKey={(row) => row.id}
      onSelect={(i) => {
        const row = rows[i];
        if (row) onSelect(row.id);
      }}
      summary={(row) => ({
        title: row.name,
        subtitle: [row.sku, row.complete ? HEALTH_LABEL[row.health] : 'Partial stock']
          .filter(Boolean)
          .join(' · '),
        tone: row.complete ? HEALTH_TONE[row.health] : 'warn',
        meta: !row.complete ? 'Unknown' : quantity(row.total, row.unit),
      })}
    >
      {(row) => (
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-base font-semibold text-ink">{row.name}</h2>
            <Chip tone={CHIP_TONE[row.complete ? HEALTH_TONE[row.health] : 'warn']} icon={null}>
              {row.complete ? HEALTH_LABEL[row.health] : 'Partial stock'}
            </Chip>
          </div>
          <dl className="flex flex-wrap gap-x-6 gap-y-2">
            <div>
              <dt className={cn(chromeText.xs, 'text-ink3')}>
                {row.complete ? 'Total on hand' : 'Incomplete records'}
              </dt>
              <dd className="font-semibold text-ink tabular-nums">
                {!row.complete ? 'Unknown' : quantity(row.total, row.unit)}
              </dd>
            </div>
            {row.reorderLevel > 0 && (
              <div>
                <dt className={cn(chromeText.xs, 'text-ink3')}>Reorder at</dt>
                <dd className="font-semibold text-ink tabular-nums">
                  {quantity(row.reorderLevel, row.unit)}
                </dd>
              </div>
            )}
          </dl>
          {row.complete && row.lowItem && <LowStockDetails row={row} />}
          {warehouses.length > 0 ? (
            <ul
              aria-label="Stock by location"
              className="divide-y divide-edge rounded-[var(--radius)] border border-edge"
            >
              {warehouses.map((warehouse) => {
                const id = String(warehouse.id);
                const name = str(warehouse['name']) || str(warehouse['code']) || 'Warehouse';
                const value = row.complete ? row.cells.get(id) : undefined;
                const item = (
                  <>
                    <span className="min-w-0 flex-1">{name}</span>
                    <span
                      className={cn(
                        'text-end tabular-nums',
                        value === undefined
                          ? 'text-ink3'
                          : value < 0
                            ? 'text-bad'
                            : 'font-medium text-ink',
                      )}
                    >
                      {value === undefined
                        ? row.complete
                          ? 'No stock record'
                          : 'Unknown'
                        : quantity(value, row.unit)}
                    </span>
                  </>
                );
                const itemClass = cn(
                  chromeText.sm,
                  'flex min-h-11 items-center gap-2 px-3 py-2 text-ink2',
                );
                return (
                  <li key={id}>
                    {canSeeMovements ? (
                      <Link
                        to={movementPath(row.id, id)}
                        className={cn(itemClass, focusRing, 'hover:bg-panel2')}
                      >
                        {item}
                        <span className="sr-only">Stock movements</span>
                        <ChevronRightIcon
                          aria-hidden="true"
                          className="size-3.5 shrink-0 text-ink3 rtl:-scale-x-100"
                        />
                      </Link>
                    ) : (
                      <div className={itemClass}>{item}</div>
                    )}
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className={cn(chromeText.sm, 'py-2 text-ink3')}>
              {hiddenEmpty
                ? 'All locations are hidden. Turn off Hide empty warehouses to see them.'
                : 'No active warehouses.'}
            </p>
          )}
          {productPath && (
            <Link
              to={productPath(row.id)}
              className={cn(
                chromeText.sm,
                focusRing,
                'self-start rounded border border-edge px-3 py-2 text-ink hover:bg-panel2',
              )}
            >
              Open product
            </Link>
          )}
        </div>
      )}
    </ReviewQueue>
  );
}

function LowStockDetails({ row }: { readonly row: MatrixRow }) {
  const low = row.lowItem;
  if (!low) return null;
  const scope = [
    low.variant_name || (low.variant_id ? 'Variant' : ''),
    low.warehouse_name || (low.warehouse_id ? 'Warehouse' : ''),
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <div className={cn(chromeText.sm, 'rounded border border-edge bg-panel2 p-3 text-ink2')}>
      <strong className="text-ink">{scope || 'Low stock'}</strong>
      <p className="m-0">
        {quantity(low.on_hand, row.unit)} on hand · Reorder at {quantity(low.threshold, row.unit)}
        {shortBy(low) > 0 && ` · Short by ${quantity(shortBy(low), row.unit)}`}
      </p>
      {low.suggested_quantity != null && (
        <p className="m-0">Suggested order {quantity(low.suggested_quantity, row.unit)}</p>
      )}
    </div>
  );
}
