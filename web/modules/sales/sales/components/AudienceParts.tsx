import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { DataTableColumn, SortValue } from '@erp/components/DataTable';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatDecimal, formatPercent } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { recommendedActions, segmentRules } from '../lib/audiences';
import { describeRule, storedRules } from '../lib/segmentRules';
import { num, text } from '../lib/documents';
import { percent } from '../lib/format';

export const recordPath = (surface: string, row: ErpRecord) =>
  `${erpModulePath('sales', surface)}?record=${encodeURIComponent(String(row.id ?? ''))}`;

export const segmentPath = (row: ErpRecord) =>
  `${erpModulePath('sales', 'segment')}?id=${encodeURIComponent(String(row.id ?? ''))}`;

export const isActiveGroup = (group: ErpRecord) => group['is_active'] !== false;
export const isActiveSegment = (segment: ErpRecord) =>
  text(segment['status']).toLowerCase() !== 'inactive';

const INACTIVE = { value: 'inactive', label: 'Inactive', tone: 'neutral' } as const;

/** One customer group: its discount, its members, and its share of all customers. */
export function GroupRow({
  group,
  members,
  totalCustomers,
}: {
  readonly group: ErpRecord;
  /** -1 when the count could not be read. */
  readonly members: number;
  readonly totalCustomers: number;
}) {
  const share = totalCustomers > 0 && members > 0 ? members / totalCustomers : 0;
  const active = isActiveGroup(group);
  const discount = num(group['discount_percentage']);
  return (
    <Link
      to={recordPath('customer-groups', group)}
      className={cn(focusRing, 'flex flex-col gap-1 rounded px-1.5 py-1.5 hover:bg-panel2')}
    >
      <span className="flex items-center gap-2">
        <span
          className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink', !active && 'text-ink3')}
        >
          {text(group['name']) || 'Group'}
        </span>
        {discount > 0 && (
          <span
            className={cn(
              chromeText.xs,
              'rounded-full bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] tabular-nums',
            )}
          >
            {`${formatPercent(discount, 2)} off`}
          </span>
        )}
        {!active && <StatusChip option={{ ...INACTIVE, label: 'Off' }} />}
        <span className={cn(chromeText.xs, 'erp-num w-20 text-ink2')}>
          {members < 0 ? '—' : countOf(members, 'member')}
        </span>
      </span>
      <Meter
        value={share}
        max={1}
        height={4}
        tone="accent"
        label={`${percent(share)} of customers`}
      />
    </Link>
  );
}

/** One segment as a card: size against the largest, value, rules, and next steps. */
export function SegmentCard({
  segment,
  largest,
  money,
  own,
}: {
  readonly segment: ErpRecord;
  readonly largest: number;
  readonly money: (value: number) => string;
  /** The company's own fields of a customer, which a rule can name. */
  readonly own: readonly ErpEntityField[];
}) {
  const asked = storedRules(segment).map((r) => ({
    label: '',
    value: describeRule(r, { money, own }),
  }));
  const rules = asked.length ? asked : segmentRules(segment['characteristics']);
  const problem = text(segment['refresh_problem']);
  const todo = recommendedActions(segment['recommended_actions']);
  const count = num(segment['customer_count']);
  return (
    <Link
      to={segmentPath(segment)}
      className={cn(
        focusRing,
        'flex h-full flex-col gap-1.5 rounded-[var(--radius)] border border-edge px-2.5 py-2 hover:border-[var(--eh-line)] hover:bg-panelup',
      )}
    >
      <span className="flex items-center gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-semibold text-ink')}>
          {text(segment['name']) || 'Segment'}
        </span>
        <span className={cn(chromeText.xs, 'font-mono text-ink3')}>{text(segment['code'])}</span>
        {!isActiveSegment(segment) && <StatusChip option={INACTIVE} />}
      </span>
      <Meter
        value={count / largest}
        max={1}
        height={4}
        tone="accent"
        label={countOf(count, 'customer')}
      />
      <span className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 text-ink2 tabular-nums')}>
        <span>{countOf(count, 'customer')}</span>
        <span>{`LTV ${money(num(segment['avg_ltv']))}`}</span>
        <span>{`${formatDecimal(num(segment['avg_order_frequency']), 1)} orders avg`}</span>
      </span>
      {rules.length > 0 && (
        <span className="flex flex-wrap gap-1">
          {rules.slice(0, 5).map((rule) => (
            <span
              key={`${rule.label}:${rule.value}`}
              className={cn(
                chromeText.xs,
                'rounded border border-edge bg-panel2 px-1.5 py-0.5 text-ink2',
              )}
            >
              {rule.label ? `${rule.label}: ${rule.value}` : rule.value}
            </span>
          ))}
        </span>
      )}
      {problem && <span className={cn(chromeText.xs, 'text-warn')}>{problem}</span>}
      {todo.length > 0 && (
        <span className={cn(chromeText.xs, 'text-ink3')}>{`Next: ${todo
          .slice(0, 2)
          .join(' · ')}`}</span>
      )}
    </Link>
  );
}

const SEGMENT_SORT: Readonly<Record<string, (segment: ErpRecord) => number | string>> = {
  name: (segment) => text(segment['name']),
  customers: (segment) => num(segment['customer_count']),
  ltv: (segment) => num(segment['avg_ltv']),
  orders: (segment) => num(segment['avg_order_frequency']),
};

/** Segments in the order a column header asks for; as given otherwise. */
export function sortSegments(rows: readonly ErpRecord[], sort: SortValue): readonly ErpRecord[] {
  return sortRowsBy(rows, sort, SEGMENT_SORT);
}

/** The segments as table columns, for the compact view. */
export function segmentColumns(money: (value: number) => string): DataTableColumn<ErpRecord>[] {
  return [
    {
      key: 'name',
      header: 'Segment',
      sortable: true,
      render: (segment) => (
        <span className="flex flex-col">
          <span className="font-medium text-ink">{text(segment['name']) || 'Segment'}</span>
          {text(segment['code']) && (
            <span className={cn(chromeText.xs, 'font-mono text-ink3')}>
              {text(segment['code'])}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'customers',
      header: 'Customers',
      align: 'right',
      sortable: true,
      render: (segment) => (
        <span className="erp-num">{formatCount(num(segment['customer_count']))}</span>
      ),
    },
    {
      key: 'ltv',
      header: 'Avg. lifetime value',
      align: 'right',
      sortable: true,
      render: (segment) => <span className="erp-num">{money(num(segment['avg_ltv']))}</span>,
    },
    {
      key: 'orders',
      header: 'Avg. orders',
      align: 'right',
      sortable: true,
      render: (segment) => (
        <span className="erp-num">{formatDecimal(num(segment['avg_order_frequency']), 1)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (segment) =>
        isActiveSegment(segment) ? (
          <StatusChip option={{ value: 'active', label: 'Active', tone: 'good' }} />
        ) : (
          <StatusChip option={INACTIVE} />
        ),
    },
  ];
}
