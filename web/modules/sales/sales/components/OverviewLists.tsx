import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  AlarmClockIcon,
  BadgePercentIcon,
  FilePlus2Icon,
  FilterIcon,
  KanbanSquareIcon,
  ReceiptTextIcon,
  ScrollTextIcon,
  ShoppingBagIcon,
  TagsIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import type { DashboardAction } from '@erp/components/StudioStatBar';
import { ErpGrid } from '@erp/components/PageKit';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { Monogram, StatusChip } from '@erp/components/CommerceBlocks';
import {
  DOCUMENT_SPECS,
  dayDiff,
  documentPath,
  num,
  statusOptionOf,
  text,
  dueDayOf,
} from '../lib/documents';
import { percent } from '../lib/format';
import {
  agingKey,
  type AgingBucket,
  type FunnelStep,
  type LatestDocument,
  type TopCustomer,
} from '../lib/overview';
import type { DocumentCounts, TillSale } from '../lib/overviewLoad';
import { FootNote, ShortDay } from './layout';

const ROW_LINK = cn(focusRing, 'flex items-center gap-2 rounded hover:bg-panel2');
const BAR_FILL = 'bg-[linear-gradient(90deg,var(--eh),var(--eh-2))]';

const STEP_LINKS: Readonly<Record<FunnelStep['key'], string>> = {
  quoted: erpModulePath('sales', 'quotations'),
  won: `${erpModulePath('sales', 'quotations')}?status=accepted`,
  ordered: erpModulePath('sales', 'orders'),
  invoiced: erpModulePath('sales', 'invoices'),
  paid: `${erpModulePath('sales', 'invoices')}?status=paid`,
};

/** Quote → won → ordered → invoiced → paid, each a link to its list. */
export function FunnelList({ steps }: { readonly steps: readonly FunnelStep[] }) {
  return (
    <>
      <ol aria-label="Quote to cash funnel" className="flex flex-col gap-0.5">
        {steps.map((step) => (
          <li key={step.key}>
            <Link
              to={STEP_LINKS[step.key]}
              className={cn(
                focusRing,
                'flex min-h-7 items-center gap-2 rounded px-1 hover:bg-panel2 pointer-coarse:min-h-11',
              )}
            >
              <span className={cn(chromeText.sm, 'w-28 shrink-0 text-ink')}>{step.label}</span>
              <span
                aria-hidden="true"
                className="h-1.5 flex-1 overflow-hidden rounded-full bg-panel2"
              >
                <span
                  className={cn('block h-full rounded-full', BAR_FILL)}
                  style={{ width: `${Math.max(step.count > 0 ? 3 : 0, step.width * 100)}%` }}
                />
              </span>
              <span className={cn(chromeText.sm, 'erp-num min-w-8 font-semibold text-ink')}>
                {formatCount(step.count)}
              </span>
              <span className={cn(chromeText.xs, 'erp-num min-w-12 text-ink3')}>
                {step.rate === null ? '' : percent(step.rate)}
              </span>
            </Link>
          </li>
        ))}
      </ol>
      <FootNote className="mt-1.5">Orders without quotes can put conversion above 100%.</FootNote>
    </>
  );
}

/** Customers ranked by what was invoiced to them, with a bar against the leader. */
export function TopCustomerList({
  leaders,
  money,
}: {
  readonly leaders: readonly TopCustomer[];
  readonly money: (value: number) => string;
}) {
  const topRevenue = leaders[0]?.revenue ?? 0;
  return (
    <ol aria-label="Customers by invoiced amount" className="flex flex-col">
      {leaders.map((row, index) => (
        <li key={row.id}>
          <Link
            to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(row.id)}`}
            className={cn(ROW_LINK, 'gap-2.5 px-1.5 py-1.5')}
          >
            <span className={cn(chromeText.xs, 'erp-num w-4 text-ink3')}>{index + 1}</span>
            <Monogram name={row.name} size="sm" />
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate text-ink')}>{row.name}</span>
              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                {`${countOf(row.invoices, 'invoice')}${row.owed > 0 ? ` · owes ${money(row.owed)}` : ''}`}
              </span>
            </span>
            <span className="flex w-28 shrink-0 flex-col items-end gap-1">
              <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                {money(row.revenue)}
              </span>
              <span
                aria-hidden="true"
                className={cn('h-1 rounded-full', BAR_FILL)}
                style={{
                  width: `${topRevenue > 0 ? Math.max(6, (row.revenue / topRevenue) * 100) : 0}%`,
                }}
              />
            </span>
          </Link>
        </li>
      ))}
    </ol>
  );
}

/** Aging buckets, then the oldest past-due invoices. */
export function PastDueList({
  aging,
  rows,
  today,
  currency,
  compact,
}: {
  readonly aging: readonly AgingBucket[];
  readonly rows: readonly ErpRecord[];
  readonly today: string;
  readonly currency: string | undefined;
  readonly compact: (value: number) => string;
}) {
  const [selected, setSelected] = useState('');
  const [expanded, setExpanded] = useState(false);
  const active = aging.find((bucket) => bucket.key === selected && bucket.count > 0);
  const matching = active ? rows.filter((row) => agingKey(row, today) === active.key) : rows;
  const select = (key: string) => {
    setSelected(key);
    setExpanded(false);
  };
  return (
    <>
      <ErpGrid min="6.5rem">
        {aging.map((bucket) => (
          <button
            tabIndex={bucket.count ? 0 : -1}
            key={bucket.key}
            type="button"
            aria-pressed={active?.key === bucket.key}
            disabled={!bucket.count}
            onClick={() => select(active?.key === bucket.key ? '' : bucket.key)}
            className={cn(
              focusRing,
              'flex min-w-0 flex-col gap-0.5 rounded border border-edge px-2 py-1.5 text-start enabled:hover:bg-panel2 aria-pressed:bg-panel2 aria-pressed:border-accent',
            )}
          >
            <span className={cn(chromeText.xs, 'text-ink3')}>{bucket.label}</span>
            <span
              className={cn(
                chromeText.sm,
                'm-0 truncate font-semibold tabular-nums',
                bucket.amount > 0
                  ? bucket.key === '1-30'
                    ? 'text-warn'
                    : 'text-bad'
                  : 'text-ink3',
              )}
            >
              {compact(bucket.amount)}
            </span>
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {countOf(bucket.count, 'invoice')}
            </span>
          </button>
        ))}
      </ErpGrid>
      {active && (
        <Btn size="sm" variant="quiet" onClick={() => select('')}>
          All overdue invoices
        </Btn>
      )}
      <ul aria-label="Oldest past-due invoices" className="flex flex-col">
        {(expanded ? matching : matching.slice(0, 6)).map((row) => {
          const id = String(row.id ?? '');
          const late = dayDiff(dueDayOf(row['due_at']), today);
          return (
            <li key={id}>
              <Link to={documentPath('invoice', id)} className={cn(ROW_LINK, 'px-1 py-1')}>
                <span className={cn(chromeText.sm, 'w-24 shrink-0 truncate font-medium text-ink')}>
                  {text(row['invoice_number']) || 'Invoice'}
                </span>
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink2')}>
                  {text(row['customer_name']) || 'Customer'}
                </span>
                <span className={cn(chromeText.xs, 'erp-num shrink-0 text-bad')}>
                  {`${formatCount(late)}d late`}
                </span>
                <span className={cn(chromeText.sm, 'erp-num w-24 shrink-0 font-medium text-ink')}>
                  {formatMoney(num(row['balance_due']), text(row['currency']) || currency)}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
      {matching.length > 6 && (
        <Btn size="sm" variant="quiet" onClick={() => setExpanded(!expanded)}>
          {expanded ? 'Show oldest six' : `Show all ${formatCount(matching.length)}`}
        </Btn>
      )}
    </>
  );
}

/** The newest quotations, orders, and invoices in one list. */
function LatestDocumentList({
  items,
  currency,
}: {
  readonly items: readonly LatestDocument[];
  readonly currency: string | undefined;
}) {
  return (
    <ul aria-label="Latest sales documents" className="flex flex-col">
      {items.map(({ kind, row, at }) => {
        const spec = DOCUMENT_SPECS[kind];
        const id = String(row.id ?? '');
        return (
          <li key={`${kind}:${id}`}>
            <Link
              to={documentPath(kind, id)}
              className={cn(ROW_LINK, 'px-1.5 py-1.5 pointer-coarse:min-h-11')}
            >
              <span className={cn(chromeText.xs, 'hidden w-20 shrink-0 text-ink3 sm:inline')}>
                {spec.title}
              </span>
              <span
                className={cn(chromeText.sm, 'min-w-0 flex-1 sm:flex sm:items-center sm:gap-2')}
              >
                <span className="block truncate font-medium text-ink sm:w-32 sm:shrink-0">
                  <span className="text-ink3 sm:hidden">{spec.title} · </span>
                  {text(row[spec.numberField]) || 'Draft'}
                </span>
                <span className="block min-w-0 flex-1 truncate text-ink2">
                  {text(row['customer_name'])}
                </span>
              </span>
              <StatusChip option={statusOptionOf(spec, row)} />
              <ShortDay
                value={at}
                className={cn(chromeText.xs, 'erp-num hidden w-14 shrink-0 text-ink3 sm:inline')}
              />
              <span className={cn(chromeText.sm, 'erp-num shrink-0 text-ink')}>
                {formatMoney(num(row['total']), text(row['currency']) || currency)}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/**
 * The latest documents, or what stands in for them: a skeleton on the first
 * read, a retry when a read failed, and a way to start one when there are none.
 */
export function LatestDocuments({
  items,
  currency,
  loading,
  onRetry,
  canCompose,
}: {
  readonly items: readonly LatestDocument[];
  readonly currency: string | undefined;
  readonly loading: boolean;
  /** Set when a read failed. */
  readonly onRetry: (() => void) | undefined;
  readonly canCompose: boolean;
}) {
  if (items.length > 0) return <LatestDocumentList items={items} currency={currency} />;
  if (loading) return <Skeleton className="m-1.5 h-32" />;
  if (onRetry) {
    return <LoadFailed title="Sales documents did not load" onRetry={onRetry} bare quiet />;
  }
  return (
    <EmptyState
      layout="inline"
      icon={<ScrollTextIcon />}
      title="No sales documents yet"
      hint="Start with a quotation or an order under New document."
      action={
        canCompose ? (
          <ButtonLink
            to={erpModulePath('sales', 'compose')}
            variant="primary"
            icon={<FilePlus2Icon className="size-3.5" />}
          >
            New document
          </ButtonLink>
        ) : undefined
      }
    />
  );
}

function AllTimeTile({
  label,
  counts,
  money,
}: {
  readonly label: string;
  readonly counts: DocumentCounts;
  readonly money: (value: number) => string;
}) {
  return (
    <div className="rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2">
      <span className={cn(chromeText.xs, 'block text-ink3')}>{label}</span>
      <span className={cn(chromeText.sm, 'font-semibold text-ink tabular-nums')}>
        {formatCount(counts.total_count ?? 0)}
      </span>
      <span className={cn(chromeText.tight, 'block text-ink3 tabular-nums')}>
        {counts.amounts_by_currency && Object.keys(counts.amounts_by_currency).length
          ? Object.entries(counts.amounts_by_currency)
              .map(([code, amount]) => formatMoney(amount, code))
              .join(' · ')
          : money(counts.total_amount ?? 0)}
      </span>
    </div>
  );
}

/** All-time order and quote figures, and the latest till sales. */
export function CommercialSnapshot({
  orders,
  quotes,
  sales,
  money,
}: {
  readonly orders: DocumentCounts | undefined;
  readonly quotes: DocumentCounts | undefined;
  readonly sales: readonly TillSale[];
  readonly money: (value: number) => string;
}) {
  return (
    <div className="flex flex-col gap-[var(--erp-gap,0.5rem)]">
      <ErpGrid min="9rem" fit>
        {orders && <AllTimeTile label="All-time orders" counts={orders} money={money} />}
        {quotes && <AllTimeTile label="All-time quotes" counts={quotes} money={money} />}
      </ErpGrid>
      {sales.length > 0 && (
        <ul aria-label="Latest till sales" className={cn(chromeText.xs, 'divide-y divide-edge')}>
          {sales.slice(0, 4).map((sale, idx) => (
            <li
              key={sale.id ?? String(idx)}
              className="flex items-center justify-between gap-2 py-1.5"
            >
              <span className="min-w-0 truncate text-ink">
                {sale.sale_number || 'Sale'}
                {sale.customer_name ? ` · ${sale.customer_name}` : ''}
              </span>
              <span className="erp-num shrink-0 font-medium text-ink">
                {sale.currency
                  ? formatMoney(Number(sale.total ?? 0), sale.currency)
                  : money(Number(sale.total ?? 0))}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function salesToolActions(can: (permission: string) => boolean): DashboardAction[] {
  const actions: DashboardAction[] = [];
  if (can('sale:create')) {
    actions.push({
      id: 'pos',
      label: 'Open till',
      icon: ReceiptTextIcon,
      to: erpModulePath('pos', 'sell'),
    });
  }
  if (can('quotations:view')) {
    actions.push({
      id: 'pipeline',
      label: 'Pipeline',
      icon: KanbanSquareIcon,
      to: erpModulePath('sales', 'pipeline'),
    });
  }
  if (can('sales_orders:view')) {
    actions.push(
      {
        id: 'promising',
        label: 'Order promising',
        icon: AlarmClockIcon,
        to: erpModulePath('sales', 'promising'),
      },
      {
        id: 'confirmed',
        label: 'Orders to invoice',
        icon: ShoppingBagIcon,
        to: `${erpModulePath('sales', 'orders')}?status=confirmed`,
      },
    );
  }
  if (can('customers:view')) {
    actions.push({
      id: 'customers',
      label: 'Customers',
      icon: UsersIcon,
      to: erpModulePath('customers', ''),
    });
  }
  if (can('coupons:view')) {
    actions.push({
      id: 'coupons',
      label: 'Coupon usage',
      icon: BadgePercentIcon,
      to: erpModulePath('sales', 'coupon-usage'),
    });
  }
  if (can('customer_groups:view')) {
    actions.push({
      id: 'groups',
      label: 'Groups and segments',
      icon: FilterIcon,
      to: erpModulePath('sales', 'audiences'),
    });
  }
  if (can('price_lists:view')) {
    actions.push({
      id: 'prices',
      label: 'Price lists',
      icon: TagsIcon,
      to: erpModulePath('sales', 'price-lists'),
    });
  }
  return actions;
}
