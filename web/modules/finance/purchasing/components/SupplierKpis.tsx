import { useMemo } from 'react';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { num } from '@erp/kit/supplyStock';
import { plural } from '@/lib/utils/plural';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import {
  contractSummary,
  largestTotal,
  onTimeTone,
  orderSummary,
  totalsByCurrency,
  type ContractState,
} from '../lib/procurement';
import type { OpenItem } from './SupplierInspector';

/**
 * A supplier's headline figures: what was ordered, open and late orders, the
 * on-time share and delivery time, what you owe, and the contracts in force.
 * Figures from orders that did not load show a dash.
 */
export function SupplierKpis({
  supplierId,
  orders,
  ordersTotal,
  ordersState,
  busy,
  today,
  currency,
  companyCurrency,
  balance,
  openItems,
  contractStates,
}: {
  readonly supplierId: string;
  /** The latest orders (a sample when `ordersTotal` is larger). */
  readonly orders: readonly ErpRecord[];
  readonly ordersTotal: number;
  readonly ordersState: 'loading' | 'failed' | 'ready' | 'restricted';
  readonly busy: boolean;
  readonly today: string;
  /** The supplier's currency, else the company's. */
  readonly currency: string | undefined;
  readonly companyCurrency: string | undefined;
  /** The balance kept on the supplier, used until the open items load. */
  readonly balance: number;
  readonly openItems: { readonly items?: OpenItem[]; readonly total?: number } | undefined;
  /** Undefined until the contracts load, or when the viewer may not see them. */
  readonly contractStates:
    | readonly { readonly state: ContractState; readonly daysLeft: number | null }[]
    | undefined;
}) {
  const summary = useMemo(() => orderSummary(orders, today), [orders, today]);
  const spend = useMemo(
    () => largestTotal(totalsByCurrency(orders, currency), currency),
    [orders, currency],
  );
  if (ordersState === 'loading') return <KpiStripSkeleton count={6} />;

  const failed = ordersState === 'failed';
  const { rate, open, late, delivery } = summary;
  const days = delivery === null ? null : Math.round(delivery * 10) / 10;
  const owed = openItems ? num(openItems.total) : balance;
  const contracts = contractSummary(contractStates ?? []);
  const nextEnd = contracts.nextEnd;

  return (
    <KpiRow label="Supplier figures" busy={busy}>
      {ordersState !== 'restricted' && (
        <>
          <StatTile
            label="Ordered"
            value={failed ? '—' : formatMoney(spend.amount, spend.code || currency)}
            hint={
              failed
                ? undefined
                : spend.others > 0
                  ? `Plus orders in ${countOf(spend.others, 'other currency', 'other currencies')}`
                  : ordersTotal > orders.length
                    ? `Latest ${countOf(orders.length, 'order')}`
                    : 'Every order not cancelled'
            }
          />
          <StatTile
            label="Open orders"
            value={failed ? '—' : formatCount(open)}
            hint={
              failed
                ? undefined
                : late > 0
                  ? `${formatCount(late)} late`
                  : `${formatCount(ordersTotal)} in all`
            }
            tone={late > 0 ? 'bad' : 'neutral'}
            to={`${erpModulePath('purchasing', 'orders')}?f.supplier_id=${encodeURIComponent(supplierId)}&status=all`}
          />
          <StatTile
            label="On time"
            value={rate === null || failed ? '—' : formatPercent(rate * 100, 0)}
            hint="Received by the expected day"
            tone={onTimeTone(rate)}
          />
          <StatTile
            label="Delivery time"
            value={days === null || failed ? '—' : `${formatQuantity(days)} ${plural(days, 'day')}`}
            hint="Average, order to receipt"
          />
        </>
      )}
      <StatTile
        label="You owe"
        // Open items and the supplier's balance are both kept in the company currency.
        value={formatMoney(owed, companyCurrency)}
        hint={openItems ? countOf(openItems.items?.length ?? 0, 'open item') : 'Supplier balance'}
        tone={owed > 0 ? 'warn' : 'neutral'}
      />
      <StatTile
        label="Contracts"
        value={contractStates ? formatCount(contracts.live) : '—'}
        hint={
          nextEnd === undefined
            ? 'In force'
            : nextEnd <= 60
              ? `One ends in ${countOf(nextEnd, 'day')}`
              : `Next ends in ${countOf(nextEnd, 'day')}`
        }
        tone={nextEnd !== undefined && nextEnd <= 60 ? 'warn' : 'neutral'}
        to={`${erpModulePath('purchasing', 'contracts')}?f.vendor_id=${encodeURIComponent(supplierId)}`}
      />
    </KpiRow>
  );
}
