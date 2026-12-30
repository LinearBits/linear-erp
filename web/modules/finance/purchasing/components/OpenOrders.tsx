import { useDeferredValue, useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardListIcon, ListIcon, SquareKanbanIcon } from 'lucide-react';
import { announce, Btn, Chip, chromeText, cn, EmptyState, INPUT_CLS } from '@linearbits/sdk/ui';
import { addDays, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { num, str } from '@erp/kit/supplyStock';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { LoadFailed as LoadNotice } from '@erp/components/CommerceBlocks';
import { ErpBoard } from '@erp/components/ErpBoard';
import { LoadFailed, NoMatches, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Timestamp } from '@erp/components/Timestamp';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { chipTone } from '../lib/options';
import {
  formatTotals,
  AWAITING_GOODS,
  isLate,
  OPEN_STAGES,
  orderMatches,
  orderStatus,
  totalsByCurrency,
} from '../lib/procurement';
import { OrderCard, orderPath, type OrderContext } from './OrderCard';

const ORDER_VIEWS = ['board', 'list'] as const;
type OrderView = (typeof ORDER_VIEWS)[number];
const VIEW_OPTIONS = [
  { value: 'board', label: 'Board by stage', icon: SquareKanbanIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;
const TOTAL_LABEL = cn(chromeText.xs, 'text-start font-semibold text-ink3');

const orderKey = (o: ErpRecord) => String(o.id);

function orderColumns(context: OrderContext): DataTableColumn<ErpRecord>[] {
  return [
    {
      key: 'order_number',
      header: 'Order',
      sortable: true,
      render: (o) => (
        <span className="font-medium text-ink">{str(o['order_number']) || 'Purchase order'}</span>
      ),
    },
    {
      key: 'supplier',
      header: 'Supplier',
      sortable: true,
      render: (o) => context.supplierName(str(o['supplier_id'])) ?? '—',
    },
    {
      key: 'status',
      header: 'Stage',
      render: (o) => {
        const s = orderStatus(o['status']);
        return (
          <Chip tone={chipTone(s.tone)} icon={null}>
            {s.label}
          </Chip>
        );
      },
    },
    {
      key: 'expected_at',
      header: 'Expected',
      sortable: true,
      render: (o) => {
        const late = isLate(o, context.today);
        const expected = isoDayOf(o['expected_at']);
        return (
          <span className={cn('tabular-nums', late ? 'font-medium text-bad' : undefined)}>
            {expected ? <Timestamp value={expected} show="short" /> : '—'}
            {late && ' · late'}
          </span>
        );
      },
    },
    {
      key: 'total',
      header: 'Total',
      align: 'right',
      sortable: true,
      render: (o) => (
        <span className="erp-num">
          {formatMoney(num(o['total']), str(o['currency']) || context.currency)}
        </span>
      ),
    },
  ];
}

/**
 * The open purchase orders, as a board you move through approval or as a
 * sortable list (`j`/`k` and Enter open an order); either narrows to the late
 * ones or to a search, kept in the URL (`?q=`). The view and the late-only
 * choice are kept for the screen; the toolbar stays in reach while the orders
 * scroll.
 */
export function OpenOrders({
  orders,
  total,
  partial,
  refreshing,
  loaded,
  error,
  onRetry,
  context,
  canMove,
  onMove,
  emptyAction,
}: {
  readonly orders: readonly ErpRecord[];
  /** Open orders on the server; more than `orders` when the board's sample is cut short. */
  readonly total: number;
  readonly partial: boolean;
  readonly refreshing: boolean;
  readonly loaded: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly context: OrderContext;
  readonly canMove: (order: ErpRecord, toStage: string) => boolean;
  readonly onMove: (order: ErpRecord, toStage: string) => Promise<void>;
  /** The next step offered when there are no open orders at all. */
  readonly emptyAction?: ReactNode;
}) {
  const navigate = useNavigate();
  const [view, setView] = useViewMode<OrderView>(ORDER_VIEWS, 'board', 'orders-view');
  const [lateOnly, setLateOnly] = useScreenPref<boolean>('orders-late-only', false);
  const [query, setQuery] = useQueryText('q');
  const [stage, setStage] = useQueryParam('stage', '', { allowed: OPEN_STAGES.map((s) => s.id) });
  const [delivery, setDelivery] = useQueryParam<string>('delivery', '', {
    allowed: ['today', 'week', 'undated'],
  });
  const [sort, setSort] = useState<SortValue>(undefined);
  const search = useDeferredValue(query);
  const { today, currency, supplierName } = context;

  const lateCount = useMemo(() => orders.filter((o) => isLate(o, today)).length, [orders, today]);
  const matching = useMemo(
    () =>
      orders.filter((o) => {
        const status = str(o['status']);
        if (stage && status !== stage) return false;
        if (!orderMatches(o, search, supplierName(str(o['supplier_id'])))) return false;
        if (!delivery) return true;
        if (!AWAITING_GOODS.has(status)) return false;
        const day = isoDayOf(o['expected_at']);
        if (delivery === 'undated') return !day;
        if (delivery === 'today') return day === today;
        return day !== null && day >= today && day < addDays(today, 7);
      }),
    [orders, search, supplierName, stage, delivery, today],
  );
  const shown = useMemo(
    () => (lateOnly ? matching.filter((o) => isLate(o, today)) : matching),
    [matching, lateOnly, today],
  );
  const totalsLine = useMemo(
    () => formatTotals(totalsByCurrency(shown, currency), currency),
    [shown, currency],
  );
  const columns = useMemo(
    () =>
      OPEN_STAGES.map((stage) => {
        const inStage = shown.filter((o) => str(o['status']) === stage.id);
        return {
          ...stage,
          meta: inStage.length
            ? formatTotals(totalsByCurrency(inStage, currency), currency)
            : undefined,
        };
      }),
    [shown, currency],
  );
  const rows = useMemo(
    () =>
      sortRowsBy(shown, sort, {
        order_number: (o) => str(o['order_number']),
        supplier: (o) => supplierName(str(o['supplier_id'])),
        expected_at: (o) => isoDayOf(o['expected_at']),
        total: (o) => num(o['total']),
      }),
    [shown, sort, supplierName],
  );
  const listColumns = useMemo(
    () =>
      orderColumns(context).filter(
        (column) => context.canSeeSuppliers || column.key !== 'supplier',
      ),
    [context],
  );
  const openOrder = (o: ErpRecord) => void navigate(orderPath(String(o.id)));
  const { activeKey } = useListCursor(rows, orderKey, {
    onOpen: openOrder,
    enabled: view === 'list' && loaded,
  });

  const clearFilters = () => {
    setQuery('');
    setStage(null);
    setDelivery(null);
    setLateOnly(false);
  };
  const unmatched = lateOnly ? 'No late orders match' : 'No open orders match';
  const noMatches = {
    query: search,
    title: search.trim() ? `${unmatched} “${search.trim()}”` : unmatched,
    hint:
      stage || delivery
        ? 'Try another stage or delivery date.'
        : context.canSeeSuppliers
          ? 'Search by order number or supplier name.'
          : 'Search by order number.',
    onClear: clearFilters,
  };
  const toggleLate = (on: boolean) => {
    if (on) setDelivery(null);
    setLateOnly(on);
    const count =
      on && delivery
        ? orders.filter(
            (o) =>
              (!stage || o['status'] === stage) &&
              isLate(o, today) &&
              orderMatches(o, search, supplierName(str(o['supplier_id']))),
          ).length
        : on
          ? matching.filter((o) => isLate(o, today)).length
          : matching.length;
    if (count > 0) announce(`${countOf(count, 'open order')} shown`);
    else if (on && !search.trim()) announce('No late orders');
  };

  const summary = loaded
    ? [
        shown.length < orders.length
          ? partial
            ? // A search or the late filter only looks through the sample.
              `${countOf(shown.length, 'order')} found in the latest ${formatCount(orders.length)} of ${formatCount(total)}`
            : showingOf(shown.length, orders.length, 'order')
          : showingOf(orders.length, total, 'order'),
        partial && totalsLine ? `Visible total ${totalsLine}` : totalsLine,
      ]
        .filter(Boolean)
        .join(' · ')
    : '—';

  return (
    <ErpStack as="section" tight aria-label="Open purchase orders" className="min-w-0">
      <ErpToolbar
        sticky
        stickyFrom="lg"
        print="params"
        label="Open orders view"
        start={
          <>
            <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
              <h2 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Open orders</h2>
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>{summary}</span>
            </div>
            <SearchField
              slashFocus
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              label="Find an open order"
              printLabel="Search"
              placeholder={context.canSeeSuppliers ? 'Order or supplier' : 'Order number'}
              className="w-full sm:w-56"
            />
            <select
              aria-label="Order stage"
              className={cn(INPUT_CLS, 'w-auto max-w-full')}
              value={stage}
              onChange={(event) => setStage(event.target.value)}
            >
              <option value="">All stages</option>
              {OPEN_STAGES.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.title}
                </option>
              ))}
            </select>
            <select
              aria-label="Expected delivery"
              className={cn(INPUT_CLS, 'w-auto max-w-full')}
              value={delivery}
              onChange={(event) => {
                setDelivery(event.target.value);
                if (event.target.value) setLateOnly(false);
              }}
            >
              <option value="">All deliveries</option>
              <option value="today">Due today</option>
              <option value="week">Next 7 days</option>
              <option value="undated">No expected date</option>
            </select>
          </>
        }
        end={
          <>
            <ErpSwitch
              label={lateCount ? `Late only (${formatCount(lateCount)})` : 'Late only'}
              checked={lateOnly}
              onChange={toggleLate}
            />
            <ViewToggle
              label="Show open orders as"
              options={VIEW_OPTIONS}
              value={view}
              onChange={setView}
            />
            <ReportCsvButton
              title="Open purchase orders"
              accessibleLabel="Download visible orders as CSV"
              disabled={!shown.length || refreshing || Boolean(error)}
              csvOnly
              header={[
                'Order',
                ...(context.canSeeSuppliers ? ['Supplier'] : []),
                'Stage',
                'Expected',
                'Currency',
                'Total',
              ]}
              rows={() =>
                (view === 'list' ? rows : shown).map((order) => [
                  str(order['order_number']),
                  ...(context.canSeeSuppliers
                    ? [supplierName(str(order['supplier_id'])) ?? '']
                    : []),
                  orderStatus(order['status']).label,
                  isoDayOf(order['expected_at']) ?? '',
                  str(order['currency']) || currency || '',
                  num(order['total']),
                ])
              }
            />
          </>
        }
      />
      {error && loaded && (
        <LoadNotice quiet what="the latest open orders" error={error} onRetry={onRetry} />
      )}
      <PanelBoundary what="the open orders" resetKeys={[view]}>
        {error && !loaded ? (
          <LoadFailed title="Could not load open orders." error={error} onRetry={onRetry} />
        ) : loaded && orders.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
            <EmptyState
              icon={<ClipboardListIcon />}
              title="No open purchase orders"
              hint="Award a quotation or raise an order from low stock; it moves across this board to received."
              action={emptyAction}
            />
          </div>
        ) : loaded && shown.length === 0 ? (
          search.trim() || stage || delivery || partial ? (
            <NoMatches {...noMatches} />
          ) : (
            <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
              <EmptyState
                icon={<ClipboardListIcon />}
                title="No late orders"
                hint="Every open order is on time."
                action={
                  <Btn size="xs" onClick={() => setLateOnly(false)}>
                    Show every order
                  </Btn>
                }
              />
            </div>
          )
        ) : view === 'list' ? (
          <DataTable
            label="Open purchase orders"
            columns={listColumns}
            rows={rows}
            rowKey={orderKey}
            loading={!loaded}
            sort={sort}
            onSort={setSort}
            onRowActivate={openOrder}
            activeKey={activeKey}
            empty={noMatchesEmpty(noMatches)}
            footer={
              rows.length > 1 ? (
                <tr>
                  <th scope="row" colSpan={listColumns.length - 1} className={TOTAL_LABEL}>
                    Total
                  </th>
                  <td className="erp-num text-end">{totalsLine}</td>
                </tr>
              ) : undefined
            }
          />
        ) : (
          <ErpBoard
            label="Open purchase orders by stage"
            columns={columns}
            items={shown}
            itemKey={orderKey}
            columnOf={(o) => str(o['status'])}
            loading={!loaded}
            canMove={canMove}
            onMove={onMove}
            emptyColumn="None"
            renderCard={(o) => <OrderCard order={o} context={context} />}
          />
        )}
      </PanelBoundary>
    </ErpStack>
  );
}
