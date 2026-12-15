import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { formatCount, formatQuantity } from '@erp/kit/format';
import type { DataTableColumn } from '@erp/components/DataTable';
import { percent, type WarehouseRow } from './WarehouseCard';

/** The warehouses table: name, value, SKUs, units, share, reserved and lines below zero. */
export function warehouseColumns(
  valueText: (row: WarehouseRow) => string,
  stockPending: string | null,
): DataTableColumn<WarehouseRow>[] {
  return [
    {
      key: 'name',
      sortable: true,
      header: 'Warehouse',
      render: (row) => (
        <span className="flex min-w-[10rem] flex-col">
          <span className="flex items-center gap-1.5">
            <span className="truncate font-medium text-ink">{row.name}</span>
            {!row.active && (
              <Chip tone="default" icon={null}>
                Inactive
              </Chip>
            )}
          </span>
          {row.place && <span className={cn(chromeText.xs, 'text-ink3')}>{row.place}</span>}
        </span>
      ),
    },
    {
      key: 'value',
      sortable: true,
      header: 'Value',
      align: 'right',
      render: (row) => <span className="erp-num">{valueText(row)}</span>,
    },
    {
      key: 'skus',
      sortable: true,
      header: 'SKUs',
      align: 'right',
      render: (row) => (
        <span className="erp-num">{stockPending ?? formatCount(row.stock?.skus ?? 0)}</span>
      ),
    },
    {
      key: 'units',
      sortable: true,
      header: 'Units',
      align: 'right',
      render: (row) => <span className="erp-num">{stockPending ?? formatQuantity(row.units)}</span>,
    },
    {
      key: 'share',
      sortable: true,
      header: 'Share',
      align: 'right',
      render: (row) => <span className="erp-num">{stockPending ?? percent(row.share)}</span>,
    },
    {
      key: 'reserved',
      sortable: true,
      header: 'Reserved',
      align: 'right',
      render: (row) => (
        <span className="erp-num">
          {stockPending ??
            `${formatQuantity(row.stock?.reserved ?? 0)} · ${percent(row.reservedShare)}`}
        </span>
      ),
    },
    {
      key: 'negative',
      sortable: true,
      header: 'Below zero',
      align: 'right',
      render: (row) =>
        (row.stock?.negative ?? 0) > 0 ? (
          <span className="erp-num font-medium text-bad">
            {formatCount(row.stock?.negative ?? 0)}
          </span>
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
  ];
}
