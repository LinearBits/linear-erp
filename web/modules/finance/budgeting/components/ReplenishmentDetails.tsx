import { CalendarClockIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatQuantity } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { Sheet } from '@erp/components/Sheet';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { ButtonLink } from '@erp/components/ButtonLink';
import { budgetingPath } from '../lib/presentation';
import {
  itemWarnings,
  needsAction,
  needsOrder,
  URGENCY,
  type ProjectionRow,
  type ReplenishmentItem,
} from '../lib/replenishment';

const dash = <span className="text-ink3">—</span>;
const projectionKey = (row: ProjectionRow) => row.period_start;

const PROJECTION_COLUMNS: readonly DataTableColumn<ProjectionRow>[] = [
  { key: 'label', header: 'Period', render: (r) => <span className="text-ink">{r.label}</span> },
  {
    key: 'opening',
    header: 'Opens with',
    align: 'right',
    render: (r) => <span className="erp-num">{formatQuantity(r.opening)}</span>,
  },
  {
    key: 'receipts',
    header: 'Arriving',
    align: 'right',
    render: (r) =>
      r.receipts ? <span className="erp-num">{formatQuantity(r.receipts)}</span> : dash,
  },
  {
    key: 'demand',
    header: 'Forecast demand',
    align: 'right',
    render: (r) => <span className="erp-num">{formatQuantity(r.demand)}</span>,
  },
  {
    key: 'closing',
    header: 'Closes with',
    align: 'right',
    render: (r) =>
      r.closing < 0 ? (
        <Chip tone="bad" icon={null} mono>
          {`Short ${formatQuantity(-r.closing)}`}
        </Chip>
      ) : (
        <span className="erp-num">{formatQuantity(r.closing)}</span>
      ),
  },
];

function Fact({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-edge py-1.5 last:border-b-0">
      <dt className={cn(chromeText.sm, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>{value}</dd>
    </div>
  );
}

export function ReplenishmentDetails({
  openItem,
  onClose,
  labels,
  money,
}: {
  readonly openItem: ReplenishmentItem | undefined;
  readonly onClose: () => void;
  readonly labels: ReadonlyMap<string, string>;
  readonly money: (value: number) => string;
}) {
  return (
    <Sheet
      open={openItem !== undefined}
      onClose={onClose}
      title={openItem?.product_name ?? ''}
      subtitle={
        openItem
          ? [
              openItem.sku,
              openItem.warehouse_id ? labels.get(openItem.warehouse_id) : 'All warehouses',
              `From “${openItem.model_name}”`,
            ]
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
    >
      {openItem && (
        <div className="flex flex-col gap-4 p-4">
          {itemWarnings(openItem).map((warning) => (
            <p key={warning} className={cn(chromeText.sm, 'm-0 text-warn')}>
              {warning}
            </p>
          ))}
          <dl className="m-0">
            <Fact label="Status" value={URGENCY[openItem.urgency].label} />
            <Fact
              label="Order"
              value={
                needsOrder(openItem)
                  ? `${formatQuantity(openItem.suggested_quantity)} · ${money(openItem.suggested_value)}`
                  : openItem.expedite
                    ? 'Nothing more: expedite what is on order'
                    : needsAction(openItem) && openItem.capped
                      ? 'Nothing more: the maximum stock is reached'
                      : 'Nothing yet'
              }
            />
            <Fact
              label="Order by"
              value={openItem.order_by ? dayLongLabel(openItem.order_by) : '—'}
            />
            <Fact
              label="Runs out"
              value={openItem.stockout ? dayLongLabel(openItem.stockout) : 'Not within the plan'}
            />
            <Fact label="Forecast demand a day" value={formatQuantity(openItem.daily_demand)} />
            <Fact
              label="On hand · reserved"
              value={`${formatQuantity(openItem.on_hand)} · ${formatQuantity(openItem.reserved)}`}
            />
            <Fact label="On order" value={formatQuantity(openItem.on_order)} />
            <Fact
              label="Lead time"
              value={openItem.lead_time_set ? `${openItem.lead_time_days} days` : 'Not set'}
            />
            <Fact label="Safety stock" value={formatQuantity(openItem.safety_stock)} />
            <Fact label="Reorder point" value={formatQuantity(openItem.reorder_point)} />
            <Fact label="Order up to" value={formatQuantity(openItem.order_up_to)} />
          </dl>
          <DataTable
            label="Projected stock per period"
            columns={PROJECTION_COLUMNS}
            rows={openItem.projection}
            rowKey={projectionKey}
            empty={{ icon: <CalendarClockIcon />, title: 'No forecast periods ahead' }}
          />
          <ButtonLink
            variant="quiet"
            to={budgetingPath('forecast', `id=${encodeURIComponent(openItem.model_id)}`)}
          >
            Open the forecast
          </ButtonLink>
        </div>
      )}
    </Sheet>
  );
}

export function PlanExport({
  rows,
  asOf,
  labels,
  decimals,
  currency,
  ready,
}: {
  readonly rows: readonly ReplenishmentItem[];
  readonly asOf: string;
  readonly labels: ReadonlyMap<string, string>;
  readonly decimals: number;
  readonly currency: string | undefined;
  readonly ready: boolean;
}) {
  return (
    <ReportCsvButton
      title={`Replenishment plan ${asOf}`}
      header={[
        'Product',
        'SKU',
        'Warehouse',
        'Supplier',
        'Urgency',
        'Order by',
        'Available',
        'On order',
        'Suggested quantity',
        'Suggested value',
        'Currency',
      ]}
      rows={() =>
        rows.map((item) => [
          item.product_name,
          item.sku,
          labels.get(item.warehouse_id) ?? item.warehouse_id,
          labels.get(item.supplier_id) ?? item.supplier_id,
          URGENCY[item.urgency].label,
          item.order_by ?? '',
          String(item.available),
          String(item.on_order),
          String(item.suggested_quantity),
          item.suggested_value.toFixed(decimals),
          currency ?? '',
        ])
      }
      disabled={!ready || !rows.length}
    />
  );
}
