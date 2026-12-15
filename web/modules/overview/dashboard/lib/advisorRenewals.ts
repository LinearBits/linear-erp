import type { PlatformCategory } from '@linearbits/sdk';
import { addDays } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { num } from '@erp/kit/salesAnalytics';
import { plural } from '@/lib/utils/plural';
import {
  boundedCount,
  daysFrom,
  listLink,
  moneyByCurrency,
  SAMPLE_LIMIT,
  trimmedText,
  type AdvisorFinding,
  type AdvisorPage,
  type AdvisorRow as Row,
  type AdvisorSample,
} from './advisors';
import { recordLink } from './dashboardWidgets';

/**
 * Advisor checks on agreements that run out: supplier and B2B contracts past
 * or near their end date, and customer subscriptions overdue or about to bill.
 */

/** How far ahead an active contract's end counts as "ending soon". */
const CONTRACT_WINDOW_DAYS = 30;

/**
 * The `end_date` bound the contract checks read with: every contract that has
 * lapsed or ends inside the window, and none of the rest of the book.
 */
export function contractsEndingBy(today: string, windowDays = CONTRACT_WINDOW_DAYS) {
  return { $lt: addDays(today, windowDays + 1) };
}

type ContractKind = 'vendor' | 'customer';

const CONTRACT_META: Readonly<
  Record<
    ContractKind,
    { area: PlatformCategory; module: string; surface: string; noun: string; party: string }
  >
> = {
  vendor: {
    area: 'Operations',
    module: 'purchasing',
    surface: 'contracts',
    noun: 'supplier contract',
    party: 'supplier',
  },
  customer: {
    area: 'Customers',
    module: 'b2b',
    surface: 'contracts',
    noun: 'B2B contract',
    party: 'customer',
  },
};

/** Active contracts already past their end date, and those ending within the window. */
export function contractFindings(
  kind: ContractKind,
  page: AdvisorPage,
  today: string,
  windowDays = CONTRACT_WINDOW_DAYS,
): AdvisorFinding[] {
  const meta = CONTRACT_META[kind];
  const withEnd = page.items
    .map((row) => ({ row, left: daysFrom(today, row['end_date']) }))
    .filter((entry): entry is { row: Row; left: number } => entry.left !== null)
    .sort((a, b) => a.left - b.left);
  const lapsed = withEnd.filter((entry) => entry.left < 0);
  const ending = withEnd.filter((entry) => entry.left >= 0 && entry.left <= windowDays);
  const partial = page.total > page.items.length;
  const sample = (entry: { row: Row; left: number }): AdvisorSample => {
    const id = trimmedText(entry.row['id']);
    return {
      id,
      label: [trimmedText(entry.row['contract_number']), trimmedText(entry.row['name'])]
        .filter(Boolean)
        .join(' · '),
      detail:
        entry.left < 0
          ? `Ended ${formatCount(-entry.left)} ${plural(-entry.left, 'day', 'days')} ago`
          : entry.left === 0
            ? 'Ends today'
            : `Ends in ${formatCount(entry.left)} ${plural(entry.left, 'day', 'days')}`,
      to: recordLink(meta.module, meta.surface, id),
    };
  };
  const link = {
    label: 'Open contracts',
    to: listLink(meta.module, meta.surface, { status: 'active' }),
  };
  const findings: AdvisorFinding[] = [];
  if (lapsed.length > 0) {
    findings.push({
      id: `${kind}-contracts-lapsed`,
      severity: 'critical',
      area: meta.area,
      title:
        lapsed.length === 1
          ? `A ${meta.noun} is still active after its end date`
          : `${formatCount(lapsed.length)} ${meta.noun}s are still active after their end date`,
      description: `Renew the terms with the ${meta.party}, or close the contract so its prices stop applying.`,
      count: lapsed.length,
      countLabel: boundedCount(lapsed.length, page.total, page.items.length),
      link,
      samples: lapsed.slice(0, SAMPLE_LIMIT).map(sample),
    });
  }
  if (ending.length > 0) {
    findings.push({
      id: `${kind}-contracts-ending`,
      severity: 'warning',
      area: meta.area,
      title:
        ending.length === 1
          ? `A ${meta.noun} ends within ${windowDays} days`
          : `${formatCount(ending.length)} ${meta.noun}s end within ${windowDays} days`,
      description: `Start the renewal talk with the ${meta.party} now${partial ? ' (from the first active contracts read)' : ''}.`,
      count: ending.length,
      countLabel: boundedCount(ending.length, page.total, page.items.length),
      link,
      samples: ending.slice(0, SAMPLE_LIMIT).map(sample),
    });
  }
  return findings;
}

/** How far ahead a subscription's next bill counts as an upcoming renewal. */
const RENEWAL_WINDOW_DAYS = 7;

interface SubscriptionPages {
  readonly overdue: AdvisorPage | null;
  /** Active subscriptions; the renewals are read from their next billing day. */
  readonly active: AdvisorPage | null;
}

function subscriptionSample(row: Row, detail: string): AdvisorSample {
  const id = trimmedText(row['id']);
  return {
    id,
    label:
      [trimmedText(row['subscription_number']), trimmedText(row['customer_name'])]
        .filter(Boolean)
        .join(' · ') || 'Subscription',
    detail,
    to: recordLink('subscriptions', 'customers', id),
  };
}

export function subscriptionFindings(
  pages: SubscriptionPages,
  today: string,
  currency: string | undefined,
  windowDays = RENEWAL_WINDOW_DAYS,
): AdvisorFinding[] {
  const findings: AdvisorFinding[] = [];
  const { overdue, active } = pages;
  if (overdue && overdue.total > 0) {
    findings.push({
      id: 'subscriptions-overdue',
      severity: 'critical',
      area: 'Customers',
      title:
        overdue.total === 1
          ? 'A subscription is overdue'
          : `${formatCount(overdue.total)} subscriptions are overdue`,
      description:
        'Their last bill is unpaid. Collect it, or pause the subscription before the next cycle bills again.',
      count: overdue.total,
      countLabel: formatCount(overdue.total),
      link: {
        label: 'Open overdue subscriptions',
        to: listLink('subscriptions', 'customers', { status: 'overdue' }),
      },
      samples: overdue.items
        .slice(0, SAMPLE_LIMIT)
        .map((row) =>
          subscriptionSample(
            row,
            `${formatMoney(num(row['amount']), trimmedText(row['currency']) || currency)} per cycle`,
          ),
        ),
    });
  }
  if (active) {
    const renewing = active.items
      .map((row) => ({ row, left: daysFrom(today, row['next_billing_date']) }))
      .filter(
        (entry): entry is { row: Row; left: number } =>
          entry.left !== null && entry.left >= 0 && entry.left <= windowDays,
      )
      .sort((a, b) => a.left - b.left);
    if (renewing.length > 0) {
      const value = moneyByCurrency(
        renewing.map((entry) => entry.row),
        'amount',
        currency,
      );
      findings.push({
        id: 'subscriptions-renewing',
        severity: 'info',
        area: 'Customers',
        title:
          renewing.length === 1
            ? `A subscription bills within ${windowDays} days`
            : `${formatCount(renewing.length)} subscriptions bill within ${windowDays} days`,
        description: `${value} is due to bill. Check the cards and addresses on file before the run.`,
        count: renewing.length,
        countLabel: boundedCount(renewing.length, active.total, active.items.length),
        link: {
          label: 'Open active subscriptions',
          to: listLink('subscriptions', 'customers', { status: 'active' }),
        },
        samples: renewing
          .slice(0, SAMPLE_LIMIT)
          .map((entry) =>
            subscriptionSample(
              entry.row,
              entry.left === 0
                ? 'Bills today'
                : `Bills in ${formatCount(entry.left)} ${plural(entry.left, 'day', 'days')}`,
            ),
          ),
      });
    }
  }
  return findings;
}
