import type { PlatformCategory } from '@linearbits/sdk';
import { dayMediumLabel, dayRangeLabel, isoDayOf } from '@erp/kit/days';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { num } from '@erp/kit/salesAnalytics';
import { plural } from '@/lib/utils/plural';
import {
  daysFrom,
  listLink,
  SAMPLE_LIMIT,
  trimmedText,
  type AdvisorFinding,
  type AdvisorPage,
  type AdvisorRow as Row,
} from './advisors';
import { recordLink } from './dashboardWidgets';

/** Advisor checks on records waiting in an approval status. */

export type ApprovalKind = 'purchase-orders' | 'sales-orders' | 'leave' | 'timesheets';

interface ApprovalMeta {
  readonly area: PlatformCategory;
  readonly module: string;
  readonly surface: string;
  readonly status: string;
  readonly one: string;
  readonly many: string;
  readonly label: (row: Row) => string;
}

const dayRange = (row: Row) => {
  const from = isoDayOf(row['start_date']) ?? isoDayOf(row['period_start']);
  const to = isoDayOf(row['end_date']) ?? isoDayOf(row['period_end']);
  if (from && to) return dayRangeLabel(from, to, { year: 'auto' });
  return dayMediumLabel(from ?? to ?? '');
};

export const APPROVAL_META: Readonly<Record<ApprovalKind, ApprovalMeta>> = {
  'purchase-orders': {
    area: 'Operations',
    module: 'purchasing',
    surface: 'orders',
    status: 'submitted',
    one: 'purchase order',
    many: 'purchase orders',
    label: (row) => trimmedText(row['order_number']) || 'Purchase order',
  },
  'sales-orders': {
    area: 'Sales',
    module: 'sales',
    surface: 'orders',
    status: 'pending_approval',
    one: 'sales order',
    many: 'sales orders',
    label: (row) =>
      [trimmedText(row['order_number']) || 'Sales order', trimmedText(row['customer_name'])]
        .filter(Boolean)
        .join(' · '),
  },
  leave: {
    area: 'People',
    module: 'hr',
    surface: 'leave-requests',
    status: 'pending',
    one: 'leave request',
    many: 'leave requests',
    label: (row) => {
      const days = num(row['days']);
      const range = dayRange(row);
      return days > 0
        ? `${range || 'Leave'} · ${formatQuantity(days)} ${plural(days, 'day', 'days')}`
        : range || 'Leave request';
    },
  },
  timesheets: {
    area: 'People',
    module: 'timesheets',
    surface: 'timesheets',
    status: 'submitted',
    one: 'timesheet',
    many: 'timesheets',
    label: (row) => trimmedText(row['name']) || dayRange(row) || 'Timesheet',
  },
};

/** After this many days a waiting request is a warning rather than a suggestion. */
const APPROVAL_STALE_DAYS = 3;

/** Records in a "waiting for approval" status, oldest first. */
export function approvalFindings(
  kind: ApprovalKind,
  page: AdvisorPage,
  today: string,
  currency: string | undefined,
): AdvisorFinding[] {
  if (page.total === 0) return [];
  const meta = APPROVAL_META[kind];
  const waited = page.items.map((row) => daysFrom(row['created_at'], today) ?? 0);
  const oldest = waited.length > 0 ? Math.max(...waited) : 0;
  const stale = oldest > APPROVAL_STALE_DAYS;
  return [
    {
      id: `approvals-${kind}`,
      severity: stale ? 'warning' : 'info',
      area: meta.area,
      title:
        page.total === 1
          ? `A ${meta.one} is waiting for approval`
          : `${formatCount(page.total)} ${meta.many} are waiting for approval`,
      description: stale
        ? `The oldest has waited ${formatCount(oldest)} days. Approve or send it back so the work can move.`
        : page.total === 1
          ? 'Approve it or send it back so the work can move.'
          : 'Approve or send them back so the work can move.',
      count: page.total,
      countLabel: formatCount(page.total),
      link: {
        label: `Review ${meta.many}`,
        to: listLink(meta.module, meta.surface, { status: meta.status }),
      },
      samples: page.items.slice(0, SAMPLE_LIMIT).map((row, i) => {
        const id = trimmedText(row['id']);
        const days = waited[i] ?? 0;
        const amount = num(row['total']);
        const parts = [
          amount > 0 ? formatMoney(amount, trimmedText(row['currency']) || currency) : '',
          days <= 0
            ? 'waiting since today'
            : `waiting ${formatCount(days)} ${plural(days, 'day', 'days')}`,
        ].filter(Boolean);
        return {
          id,
          label: meta.label(row),
          detail: parts.join(' · '),
          to: recordLink(meta.module, meta.surface, id),
        };
      }),
    },
  ];
}
