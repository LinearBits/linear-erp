import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';

/** What the next period costs and covers, or why there is none (`quoteMembership`). */
export interface MembershipQuote {
  readonly allowed: boolean;
  readonly reason?: string;
  /** The membership to renew, when the customer already has one. */
  readonly member_id?: string;
  readonly membership_tier_id?: string;
  readonly tier_name?: string;
  readonly months?: number;
  /** Before tax. */
  readonly price: number;
  readonly currency: string;
  readonly starts_on?: string;
  readonly ends_on?: string;
}

/** What `sellMembership` and `renewMembership` answer. */
export interface MembershipSale {
  readonly member_id: string;
  readonly period_id: string;
  readonly starts_on: string;
  readonly ends_on: string;
  readonly price: number;
  readonly currency: string;
  readonly invoice_id?: string;
  readonly invoice_number?: string;
  readonly invoice_status?: string;
  readonly started: boolean;
}

export interface MembershipPeriod extends MembershipSale {
  readonly tier_name?: string;
  /** Its invoice was voided or credited. */
  readonly reversed: boolean;
}

export interface SaleTarget {
  /** The membership to renew; empty sells a new one. */
  readonly memberId: string;
  readonly customerId: string;
  readonly tierId: string;
}

/** Asked only once there is enough to answer: the member, or a customer and a tier. */
export function useMembershipQuote({ memberId, customerId, tierId }: SaleTarget) {
  const ready = memberId !== '' || (customerId !== '' && tierId !== '');
  return useErpResource(
    ready ? `memberships:quote:${memberId}:${customerId}:${tierId}` : null,
    (signal) =>
      callErpFunction<MembershipQuote>(
        'quoteMembership',
        memberId
          ? { id: memberId, membership_tier_id: tierId }
          : { customer_id: customerId, membership_tier_id: tierId },
        signal,
      ),
  );
}

export function useMembershipPeriods(memberId: string) {
  return useErpResource(memberId ? `memberships:periods:${memberId}` : null, (signal) =>
    callErpFunction<{ periods: MembershipPeriod[] }>(
      'getMembershipPeriods',
      { id: memberId },
      signal,
    ),
  );
}

/** Everything a sold membership changes. */
export function invalidateAfterSale() {
  for (const prefix of ['memberships:', 'entity:Member:', 'entity:Invoice:', 'customers:']) {
    invalidateErpResources(prefix);
  }
}

/** "Gold, 12 months: Jan 1, 2027 to Dec 31, 2027". */
export function quoteTerms(quote: MembershipQuote): string {
  return `${quote.tier_name ?? 'Membership'}, ${countOf(quote.months ?? 0, 'month')}: ${dayMediumLabel(quote.starts_on ?? '')} to ${dayMediumLabel(quote.ends_on ?? '')}`;
}

export function priceText(price: number, currency: string): string {
  return price > 0 ? `${formatMoney(price, currency)} before tax` : 'Free';
}

/** What the person is told once it is recorded. */
export function saleDone(sale: MembershipSale, renewed: boolean): string {
  const invoice = sale.invoice_number ? `invoice ${sale.invoice_number}` : 'the invoice';
  if (!sale.started) {
    return `Recorded. The membership starts when ${invoice} is issued.`;
  }
  const until = dayMediumLabel(sale.ends_on);
  return `${renewed ? 'Renewed' : 'Sold'} until ${until}${sale.invoice_id ? ` on ${invoice}` : ''}`;
}
