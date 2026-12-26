import { useMemo, useState } from 'react';
import { HistoryIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatQuantity, showingOf } from '@erp/kit/format';
import { dailyFlow, movementType, num, str } from '@erp/kit/supplyStock';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { StockFlowChart } from '@erp/components/StockFlowChart';
import { Timestamp } from '@erp/components/Timestamp';
import { movedAt, movementTypeFilter, sortMovements } from '../lib/product';
import { TextLink } from '../components/links';
import { useProductMovements } from './ProductDetailParts';

const FLOW_RANGES = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
] as const;
type FlowRange = (typeof FLOW_RANGES)[number]['value'];
const RANGE_VALUES = FLOW_RANGES.map((r) => r.value);

const LISTED = 50;

const COLUMNS: readonly DataTableColumn<ErpRecord>[] = [
  {
    key: 'moved_at',
    header: 'When',
    sortable: true,
    render: (m) => <Timestamp value={movedAt(m)} />,
  },
  {
    key: 'movement_type',
    header: 'Movement',
    render: (m) => {
      const t = movementType(m['movement_type']);
      return (
        <span className="inline-flex items-center gap-1.5">
          <span aria-hidden="true" data-tone={t.tone} className="erp-dot size-2 rounded-full" />
          {t.label}
        </span>
      );
    },
  },
  { key: 'warehouse_name', header: 'Warehouse', render: (m) => str(m['warehouse_name']) || '—' },
  {
    key: 'reference_number',
    header: 'Reference',
    render: (m) => str(m['reference_number']) || '—',
  },
  {
    key: 'quantity',
    header: 'Quantity',
    align: 'right',
    sortable: true,
    render: (m) => {
      const q = num(m['quantity']);
      return (
        <span className={cn('erp-num font-medium', q >= 0 ? 'text-good' : 'text-warn')}>
          {`${q >= 0 ? '+' : '−'}${formatQuantity(Math.abs(q))}`}
        </span>
      );
    },
  },
];

/** The last 30 days of flow, for the overview. */
export function RecentFlowPanel({ productId }: { readonly productId: string }) {
  const { movements, days } = useProductMovements(productId, 30);
  const flow = useMemo(() => dailyFlow(movements.data?.items ?? [], days), [movements.data, days]);
  return (
    <ErpSection title="Last 30 days" description="Units in and out of stock, by day" padded>
      {movements.error ? (
        <LoadFailed
          bare
          title="Could not load movements."
          error={movements.error}
          onRetry={movements.reload}
        />
      ) : !movements.data ? (
        <Skeleton className="h-44" ariaLabel="Loading movements" />
      ) : (
        <StockFlowChart days={flow} title="Units in and out of stock over the last 30 days" />
      )}
    </ErpSection>
  );
}

export function ProductMovementsTab({ product }: { readonly product: ErpRecord }) {
  const id = String(product.id);
  const [range, setRange] = useQueryParam<FlowRange>('period', '30', { allowed: RANGE_VALUES });
  const [type, setType] = useQueryParam('movement', '');
  const [sort, setSort] = useState<SortValue>('-moved_at');
  const { movements, days } = useProductMovements(id, Number(range));
  const rows = useMemo(() => movements.data?.items ?? [], [movements.data]);
  const { types, active } = useMemo(() => movementTypeFilter(rows, type), [rows, type]);
  const shown = useMemo(
    () => (active ? rows.filter((m) => str(m['movement_type']) === active) : rows),
    [rows, active],
  );
  const flow = useMemo(() => dailyFlow(shown, days), [shown, days]);
  const listed = useMemo(() => sortMovements(shown.slice(0, LISTED), sort), [shown, sort]);

  return (
    <ErpStack>
      <ErpToolbar
        label="Movement filters"
        start={
          <>
            <Segments label="Period" options={FLOW_RANGES} value={range} onChange={setRange} />
            {types.length > 1 && (
              <Segments
                label="Movement type"
                options={[
                  { value: '', label: 'All', count: rows.length },
                  ...types.map(([t, count]) => ({
                    value: t,
                    label: movementType(t).label,
                    tone: movementType(t).tone,
                    count,
                  })),
                ]}
                value={active}
                onChange={setType}
              />
            )}
          </>
        }
        end={
          <TextLink
            to={`${erpModulePath('inventory', 'movements')}?f.product_id=${encodeURIComponent(id)}`}
          >
            Stock ledger
          </TextLink>
        }
      />
      <ErpSection
        id="movement-flow"
        title={`Units in and out · last ${range} days`}
        padded
        resetKeys={[range, active]}
      >
        {movements.error ? (
          <LoadFailed
            bare
            title="Could not load movements."
            error={movements.error}
            onRetry={movements.reload}
          />
        ) : !movements.data ? (
          <Skeleton className="h-44" ariaLabel="Loading movements" />
        ) : (
          <StockFlowChart
            days={flow}
            title={`Units in and out of stock over the last ${range} days`}
          />
        )}
        {movements.data && movements.data.total > rows.length && (
          <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
            {`The latest ${formatCount(rows.length)} of ${formatCount(movements.data.total)} movements are drawn.`}
          </p>
        )}
      </ErpSection>
      {!movements.error && (
        <ErpSection
          id="movement-list"
          title="Movements"
          count={movements.data ? shown.length : undefined}
          description={
            shown.length > LISTED
              ? `${showingOf(LISTED, shown.length, 'movement')}, the most recent; the stock ledger has every one.`
              : undefined
          }
          resetKeys={[range, active]}
        >
          <DataTable
            label="Movements of this product"
            columns={COLUMNS}
            rows={listed}
            rowKey={(m) => String(m.id)}
            sort={sort}
            onSort={setSort}
            loading={movements.loading && !movements.data}
            empty={{
              icon: <HistoryIcon />,
              title: 'No movements in this period',
              hint: 'Receipts, sales, transfers and adjustments of this product list here.',
            }}
          />
        </ErpSection>
      )}
    </ErpStack>
  );
}
