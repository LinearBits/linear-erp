import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { hueForName } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent, formatQuantity } from '@erp/kit/format';
import type { WarehouseStock } from '../lib/stockInsights';
import { TextLink } from './links';

/** One warehouse with what it holds, ready for a card or a table row. */
export interface WarehouseRow {
  readonly id: string;
  readonly name: string;
  readonly code: string;
  readonly place: string;
  readonly active: boolean;
  readonly stock: WarehouseStock | undefined;
  readonly units: number;
  readonly share: number;
  readonly reservedShare: number;
  readonly value: number | undefined;
}

export const percent = (share: number) => formatPercent(share * 100, 0);
export const stockPath = (id: string) =>
  `${erpModulePath('inventory', 'stock')}?f.warehouse_id=${encodeURIComponent(id)}`;

/** One warehouse as a card: value, SKUs, units, its share of all stock and what is reserved. */
export function WarehouseCard({
  row,
  valueText,
  stockPending,
  canCount,
}: {
  readonly row: WarehouseRow;
  readonly valueText: string;
  /** Shown for the stock figures until the stock lines load ('…'), or after they failed ('—'). */
  readonly stockPending: string | null;
  readonly canCount: boolean;
}) {
  const negative = row.stock?.negative ?? 0;
  const figures = [
    { label: 'Value', value: valueText },
    { label: 'SKUs', value: stockPending ?? formatCount(row.stock?.skus ?? 0) },
    { label: 'Units', value: stockPending ?? formatQuantity(row.units) },
  ];
  return (
    <li
      data-erp-hue={hueForName(row.name)}
      className="erp-card flex min-w-0 flex-col gap-2.5 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
    >
      <div className="flex items-start gap-2">
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-8 text-sm font-semibold">
          {(row.code || row.name).slice(0, 2).toUpperCase()}
        </span>
        <div className="min-w-0 flex-1">
          <Link
            to={stockPath(row.id)}
            className={cn(
              chromeText.sm,
              focusRing,
              'block truncate font-semibold text-ink hover:underline',
            )}
          >
            {row.name}
          </Link>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{row.place || '—'}</span>
        </div>
        {!row.active && (
          <Chip tone="default" icon={null}>
            Inactive
          </Chip>
        )}
        {negative > 0 && (
          <Chip tone="bad" icon={null}>
            {`${formatCount(negative)} below zero`}
          </Chip>
        )}
      </div>
      <dl className="m-0 grid grid-cols-3 gap-2">
        {figures.map((f) => (
          <div key={f.label}>
            <dt className={cn(chromeText.xs, 'text-ink3')}>{f.label}</dt>
            <dd className={cn(chromeText.sm, 'm-0 font-semibold text-ink tabular-nums')}>
              {f.value}
            </dd>
          </div>
        ))}
      </dl>
      <div className="flex flex-col gap-1">
        <span className={cn(chromeText.xs, 'flex justify-between text-ink3')}>
          <span>Share of all stock</span>
          <span className="erp-num">{stockPending ?? percent(row.share)}</span>
        </span>
        <Meter
          value={row.share}
          max={1}
          tone="accent"
          height={4}
          label={`${row.name}: ${percent(row.share)} of all units`}
        />
        <span className={cn(chromeText.xs, 'flex justify-between text-ink3')}>
          <span>Reserved for orders</span>
          <span className="erp-num">
            {stockPending ??
              `${formatQuantity(row.stock?.reserved ?? 0)} · ${percent(row.reservedShare)}`}
          </span>
        </span>
        <Meter
          value={row.reservedShare}
          max={1}
          tone={row.reservedShare > 0.8 ? 'warn' : 'good'}
          height={4}
          label={`${row.name}: ${percent(row.reservedShare)} of its units reserved`}
        />
      </div>
      <p className="flex flex-wrap gap-3">
        <TextLink to={stockPath(row.id)}>Stock</TextLink>
        {canCount && (
          <TextLink
            to={`${erpModulePath('inventory', 'count')}?warehouse=${encodeURIComponent(row.id)}`}
          >
            Count it
          </TextLink>
        )}
        <TextLink
          to={`${erpModulePath('inventory', 'warehouses')}?record=${encodeURIComponent(row.id)}`}
        >
          Details
        </TextLink>
      </p>
    </li>
  );
}
