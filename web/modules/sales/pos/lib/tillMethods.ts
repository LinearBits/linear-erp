import type { ErpRecord } from '@erp/kit/entity';
import { roundMoney } from './checkout';
import type { TillTenders } from './posApi';
import {
  isReferenced,
  paymentLabel,
  pointsRedeemable,
  REFERENCED_METHODS,
  type TenderEntry,
} from './tender';

export type Method = TenderEntry['method'];

/** What a customer who may buy on account owes, their limit, and what it still leaves. */
export interface TillAccount {
  readonly owes: number;
  /** Null for a customer without a limit. */
  readonly limit: number | null;
  /** Null when the company's own credit rule decides that at checkout. */
  readonly left: number | null;
}

/** The customer's account at the till, or null when they may not buy on account (checkout's rule). */
export function tillAccount(
  customer: Readonly<ErpRecord> | null | undefined,
  decimals: number,
  creditRule = false,
): TillAccount | null {
  const limit = Number(customer?.['credit_limit']);
  const hasLimit = limit > 0;
  if (customer?.['allow_credit'] !== true || !(hasLimit || creditRule)) return null;
  const owes = roundMoney(Number(customer['account_balance']) || 0, decimals);
  return {
    owes,
    limit: hasLimit ? limit : null,
    left: creditRule ? null : Math.max(0, roundMoney(limit - owes, decimals)),
  };
}

/**
 * Whether a payment spends a balance the server holds. Two tills could spend
 * the same balance twice, so it is never taken without a connection.
 */
export function needsServerBalance(method: Method): boolean {
  return method !== 'cash' && method !== 'card' && !isReferenced(method);
}

/** Taken as the last payment when the sale completes, without adding it first. */
export function paysTheRest(method: Method): boolean {
  return !needsServerBalance(method) || method === 'account_credit';
}

export interface TillMethod {
  readonly value: Method;
  readonly label: string;
  /** Cannot be used right now: the till has no connection. */
  readonly offline: boolean;
}

/** The ways to pay the till offers for this sale, in the order of their buttons. */
export function tillMethods({
  accepted,
  hasCustomer,
  storeCredit,
  exchangeCredit,
  account,
  points,
  pointsRate,
  online,
}: {
  readonly accepted: TillTenders;
  readonly hasCustomer: boolean;
  readonly storeCredit: number;
  readonly exchangeCredit: number;
  readonly account: TillAccount | null;
  readonly points: number;
  readonly pointsRate: number;
  readonly online: boolean;
}): readonly TillMethod[] {
  const offers: Readonly<Record<Method, boolean>> = {
    cash: accepted.cash,
    card: accepted.card,
    mobile_payment: accepted.mobilePayment === true,
    bank_transfer: accepted.bankTransfer === true,
    check: accepted.check === true,
    account_credit: accepted.accountCredit !== false && hasCustomer && account !== null,
    store_credit: accepted.storeCredit !== false && hasCustomer && storeCredit > 0,
    exchange_credit: exchangeCredit > 0,
    // The payment sheet adds it by itself for an order that was paid online.
    prepaid_order: false,
    gift_card: accepted.giftCard !== false,
    loyalty: hasCustomer && points > 0 && pointsRedeemable(pointsRate),
  };
  const order: readonly Method[] = [
    'cash',
    'card',
    ...REFERENCED_METHODS,
    'account_credit',
    'store_credit',
    'exchange_credit',
    'gift_card',
    'loyalty',
  ];
  return order
    .filter((value) => offers[value])
    .map((value) => ({
      value,
      label: value === 'exchange_credit' ? 'Exchange' : paymentLabel(value),
      offline: !online && value !== 'exchange_credit' && needsServerBalance(value),
    }));
}
