import { useId, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { PackageOpenIcon, TruckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney, showingOf } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed as SectionFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { Timestamp } from '@erp/components/Timestamp';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { chipTone } from '../lib/options';
import {
  AWAITING_GOODS,
  isLate,
  OPEN_STATUSES,
  orderMatches,
  orderStatus,
} from '../lib/procurement';
import { orderPath } from './OrderCard';
import { PanelLink } from './parts';

const ORDERS_SHOWN = 12;

const orderKey = (o: ErpRecord) => String(o.id);

function columnsFor(today: string, currency: string | undefined, canReceive: boolean) {
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'order_number',
      header: 'Order',
      render: (o) => (
        <span className="font-medium text-ink">{str(o['order_number']) || 'Order'}</span>
      ),
    },
    {
      key: 'issued_at',
      header: 'Issued',
      render: (o) => {
        const issued = o['issued_at'] || o['created_at'];
        return isoDayOf(issued) ? <Timestamp value={issued} show="day" /> : '—';
      },
    },
    {
      key: 'expected_at',
      header: 'Expected',
      render: (o) => (
        <span className={isLate(o, today) ? 'font-medium text-bad' : undefined}>
          {isoDayOf(o['expected_at']) ? <Timestamp value={o['expected_at']} show="day" /> : '—'}
          {isLate(o, today) && ' · Late'}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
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
      key: 'total',
      header: 'Total',
      align: 'right',
      render: (o) => (
        <span className="erp-num">
          {formatMoney(num(o['total']), str(o['currency']) || currency)}
        </span>
      ),
    },
  ];
  if (canReceive) {
    columns.push({
      key: 'receive',
      header: 'Receiving',
      render: (order) =>
        AWAITING_GOODS.has(str(order['status'])) ? (
          <ButtonLink
            to={`${erpModulePath('inventory', 'receive')}?order=${encodeURIComponent(orderKey(order))}`}
            aria-label={`Receive ${str(order['order_number']) || 'goods'}`}
            size="xs"
            icon={<PackageOpenIcon aria-hidden="true" className="size-3.5" />}
            data-print="hide"
          >
            Receive
          </ButtonLink>
        ) : null,
    });
  }
  return columns;
}

/**
 * Search and filter the supplier's latest purchase orders before limiting the
 * displayed rows. `j`/`k` and Enter open an order.
 */
export function SupplierOrders({
  supplierId,
  name,
  orders,
  total,
  canReceive,
  loading,
  error,
  onRetry,
  today,
  currency,
}: {
  readonly supplierId: string;
  readonly name: string;
  readonly orders: readonly ErpRecord[];
  readonly total: number;
  readonly canReceive: boolean;
  readonly loading: boolean;
  /** The latest read of the orders failed; orders kept from an earlier read still show. */
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly today: string;
  readonly currency: string | undefined;
}) {
  const headingId = useId();
  const navigate = useNavigate();
  const [openOnly, setOpenOnly] = useScreenPref<boolean>('orders-open-only', false);
  const [lateOnly, setLateOnly] = useState(false);
  const [query, setQuery] = useState('');
  const [limit, setLimit] = useState(ORDERS_SHOWN);
  const inputRef = useRef<HTMLInputElement>(null);
  const matching = useMemo(
    () => orders.filter((o) => orderMatches(o, query, undefined)),
    [orders, query],
  );
  const late = useMemo(() => matching.filter((o) => isLate(o, today)), [matching, today]);
  const shown = useMemo(() => {
    if (lateOnly) return late;
    return openOnly ? matching.filter((o) => OPEN_STATUSES.includes(str(o['status']))) : matching;
  }, [matching, openOnly, lateOnly, late]);
  const columns = useMemo(
    () => columnsFor(today, currency, canReceive),
    [today, currency, canReceive],
  );
  const rows = useMemo(() => shown.slice(0, limit), [shown, limit]);
  const openOrder = (o: ErpRecord) => void navigate(orderPath(orderKey(o)));
  const { activeKey } = useListCursor(rows, orderKey, {
    onOpen: openOrder,
    enabled: !(error && orders.length === 0),
  });
  const changeQuery = (value: string) => {
    setQuery(value);
    setLimit(ORDERS_SHOWN);
  };
  const reset = () => {
    changeQuery('');
    setOpenOnly(false);
    setLateOnly(false);
  };

  return (
    <ErpStack as="section" tight aria-labelledby={headingId} className="min-w-0">
      <ErpToolbar
        label="Purchase orders view"
        print="params"
        start={
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <h2 id={headingId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
              Purchase orders
            </h2>
            {orders.length > 0 && (
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {showingOf(rows.length, shown.length, 'order')}
                {total > orders.length &&
                  ` · Latest ${formatCount(orders.length)} of ${formatCount(total)}`}
              </span>
            )}
          </div>
        }
        end={
          <>
            {orders.length > 0 && (
              <>
                <SearchField
                  label="Find an order number"
                  value={query}
                  onChange={changeQuery}
                  inputRef={inputRef}
                  onClear={() => changeQuery('')}
                  clearLabel="Clear order search"
                  className="min-w-0 max-w-56"
                />
                <ErpSwitch
                  label="Open only"
                  checked={openOnly}
                  onChange={(next) => {
                    setOpenOnly(next);
                    setLateOnly(false);
                    setLimit(ORDERS_SHOWN);
                  }}
                />
                <ErpSwitch
                  label={`Late only (${formatCount(late.length)})`}
                  checked={lateOnly}
                  onChange={(next) => {
                    setLateOnly(next);
                    setLimit(ORDERS_SHOWN);
                  }}
                />
              </>
            )}
            <PanelLink
              to={`${erpModulePath('purchasing', 'orders')}?f.supplier_id=${encodeURIComponent(supplierId)}&status=all`}
              data-print="hide"
            >
              All their orders
            </PanelLink>
          </>
        }
      />
      {error && orders.length > 0 && (
        <LoadFailed quiet what="this supplier's orders" error={error} onRetry={onRetry} />
      )}
      {error && orders.length === 0 ? (
        <SectionFailed
          title="Could not load this supplier's orders."
          error={error}
          onRetry={onRetry}
        />
      ) : (
        <DataTable
          label={`Purchase orders from ${name}`}
          columns={columns}
          rows={rows}
          rowKey={orderKey}
          loading={loading}
          onRowActivate={openOrder}
          activeKey={activeKey}
          empty={
            orders.length > 0 && (query.trim() || lateOnly)
              ? noMatchesEmpty({
                  query,
                  title: lateOnly ? 'No late orders match' : 'No matching orders',
                  hint:
                    total > orders.length
                      ? 'This search covers the latest orders. Open All their orders to see earlier ones.'
                      : 'Try another order number or clear the filters.',
                  onClear: reset,
                  focusAfterClear: () => inputRef.current,
                })
              : openOnly && orders.length > 0
                ? {
                    icon: <TruckIcon />,
                    title: 'No open orders with this supplier',
                    hint: 'Everything ordered from them is received, closed or cancelled.',
                    action: (
                      <Btn size="xs" onClick={() => setOpenOnly(false)}>
                        Show every order
                      </Btn>
                    ),
                  }
                : {
                    icon: <TruckIcon />,
                    title: 'No orders from this supplier yet',
                    hint: 'Orders raised for them, or awarded to their quotes, list here.',
                  }
          }
        />
      )}
      {rows.length < shown.length && (
        <Btn variant="quiet" size="sm" onClick={() => setLimit((n) => n + ORDERS_SHOWN)}>
          Show more orders
        </Btn>
      )}
    </ErpStack>
  );
}
