import { Link } from 'react-router-dom';
import { ChevronRight } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { CHIP_TONE } from '@erp/components/tones';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { HEALTH_LABEL, HEALTH_TONE, str } from '@erp/kit/supplyStock';
import type { MatrixRow } from '../lib/matrix';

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
  complete,
}: {
  rows: readonly MatrixRow[];
  warehouses: readonly ErpRecord[];
  activeId: string | null | undefined;
  onSelect: (id: string) => void;
  productPath: ((id: string) => string) | undefined;
  canSeeMovements: boolean;
  hiddenEmpty: boolean;
  complete: boolean;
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
        subtitle: [row.sku, complete ? HEALTH_LABEL[row.health] : 'Partial stock']
          .filter(Boolean)
          .join(' · '),
        tone: complete ? HEALTH_TONE[row.health] : 'warn',
        meta: !complete && !row.cells.size ? 'Unknown' : quantity(row.total, row.unit),
      })}
    >
      {(row) => (
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-base font-semibold text-ink">{row.name}</h2>
            <Chip tone={CHIP_TONE[complete ? HEALTH_TONE[row.health] : 'warn']} icon={null}>
              {complete ? HEALTH_LABEL[row.health] : 'Partial stock'}
            </Chip>
          </div>
          <dl className="flex flex-wrap gap-x-6 gap-y-2">
            <div>
              <dt className={cn(chromeText.xs, 'text-ink3')}>
                {complete ? 'Total on hand' : 'Quantity recorded'}
              </dt>
              <dd className="font-semibold text-ink tabular-nums">
                {!complete && !row.cells.size ? 'Unknown' : quantity(row.total, row.unit)}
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
          {warehouses.length > 0 ? (
            <ul
              aria-label="Stock by location"
              className="divide-y divide-edge rounded-[var(--radius)] border border-edge"
            >
              {warehouses.map((warehouse) => {
                const id = String(warehouse.id);
                const name = str(warehouse['name']) || str(warehouse['code']) || 'Warehouse';
                const value = row.cells.get(id);
                const params = new URLSearchParams({
                  'f.product_id': row.id,
                  'f.warehouse_id': id,
                });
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
                        ? complete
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
                        to={`${erpModulePath('inventory', 'movements')}?${params.toString()}`}
                        className={cn(itemClass, focusRing, 'hover:bg-panel2')}
                      >
                        {item}
                        <span className="sr-only">Stock movements</span>
                        <ChevronRight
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
