import { useId, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { TruckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, showingOf } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed as SectionFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { Timestamp } from '@erp/components/Timestamp';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { chipTone } from '../lib/options';
import { isLate, OPEN_STATUSES, orderStatus } from '../lib/procurement';
import { PanelLink } from './parts';

const ORDERS_SHOWN = 12;

const orderKey = (o: ErpRecord) => String(o.id);

function columnsFor(today: string, currency: string | undefined): DataTableColumn<ErpRecord>[] {
  return [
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
}

/**
 * The supplier's latest purchase orders; the viewer can narrow them to the open
 * ones. `j`/`k` and Enter open an order.
 */
export function SupplierOrders({
  supplierId,
  name,
  orders,
  loading,
  error,
  onRetry,
  today,
  currency,
}: {
  readonly supplierId: string;
  readonly name: string;
  readonly orders: readonly ErpRecord[];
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
  const shown = useMemo(
    () => (openOnly ? orders.filter((o) => OPEN_STATUSES.includes(str(o['status']))) : orders),
    [orders, openOnly],
  );
  const columns = useMemo(() => columnsFor(today, currency), [today, currency]);
  const rows = useMemo(() => shown.slice(0, ORDERS_SHOWN), [shown]);
  const openOrder = (o: ErpRecord) =>
    void navigate(`${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(String(o.id))}`);
  const { activeKey } = useListCursor(rows, orderKey, {
    onOpen: openOrder,
    enabled: !(error && orders.length === 0),
  });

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
            {shown.length > rows.length && (
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                {showingOf(rows.length, shown.length, 'order')}
              </span>
            )}
          </div>
        }
        end={
          <>
            <ErpSwitch label="Open only" checked={openOnly} onChange={setOpenOnly} />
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
            openOnly && orders.length > 0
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
    </ErpStack>
  );
}
