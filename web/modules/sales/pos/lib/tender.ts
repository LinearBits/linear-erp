import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { roundMoney } from './checkout';
import {
  fromMinor,
  lineNote,
  toMinor,
  type CartLine,
  type CartTotals,
  type TaxExemptOverride,
} from './cart';
import { giftCardSaleItem } from './giftCardSale';
import type { AppliedPromotionMatch } from './posApi';
import type { OrderType } from './tableService';

/**
 * How a sale is paid, checked the way checkout settles it (sales
 * `resolveSaleTenders`): gift cards and loyalty points settle part of the
 * amount due first; cash, card, store credit, and exchange credit pay the
 * rest. Non-cash tenders may never pay more than what is left, so only cash
 * gives change. Every sum runs in minor units of the sale currency.
 */

/** Money that reaches the bank outside the till, taken against its reference. */
export const REFERENCED_METHODS = ['mobile_payment', 'bank_transfer', 'check'] as const;
export type ReferencedMethod = (typeof REFERENCED_METHODS)[number];

export function isReferenced(method: string): method is ReferencedMethod {
  return (REFERENCED_METHODS as readonly string[]).includes(method);
}

export type TenderEntry =
  | { readonly id: string; readonly method: 'cash'; readonly amount: number }
  | {
      readonly id: string;
      readonly method: 'card';
      readonly amount: number;
      readonly reference: string;
    }
  | {
      readonly id: string;
      readonly method: 'gift_card';
      readonly amount: number;
      /** The card id the PIN check (`POST /giftcards/verify`) returned. */
      readonly cardId: string;
      readonly code: string;
      readonly token: string;
      readonly balance: number;
    }
  | {
      readonly id: string;
      readonly method: 'loyalty';
      readonly points: number;
      /** The points' value at the program's redemption rate. */
      readonly amount: number;
    }
  | {
      readonly id: string;
      readonly method: 'store_credit';
      readonly amount: number;
      readonly balance: number;
    }
  | {
      readonly id: string;
      readonly method: 'exchange_credit';
      readonly amount: number;
      readonly balance: number;
      readonly returnId: string;
      readonly originalSaleId: string;
    }
  | {
      readonly id: string;
      /** What the guest of an online order paid on the ordering page. */
      readonly method: 'prepaid_order';
      readonly amount: number;
      /** What is held for the order. */
      readonly balance: number;
    }
  | {
      readonly id: string;
      readonly method: ReferencedMethod;
      readonly amount: number;
      /** The wallet's or bank's transaction number, or the number on the cheque. */
      readonly reference: string;
    }
  | {
      readonly id: string;
      readonly method: 'account_credit';
      readonly amount: number;
      /** What the customer's credit limit still leaves; null when a credit rule decides that. */
      readonly balance: number | null;
    };

function isReferencedEntry(
  entry: TenderEntry,
): entry is Extract<TenderEntry, { method: ReferencedMethod }> {
  return isReferenced(entry.method);
}

export interface TenderSummary {
  readonly due: number;
  readonly giftCards: number;
  readonly loyalty: number;
  readonly storeCredit: number;
  readonly exchangeCredit: number;
  /** Paid by the guest on the ordering page. */
  readonly prepaid: number;
  readonly cash: number;
  readonly card: number;
  /** Mobile wallets, bank transfers and cheques. */
  readonly referenced: number;
  /** Charged to the customer's account. */
  readonly account: number;
  readonly paid: number;
  /** Still to pay (0 once covered). */
  readonly outstanding: number;
  /** Cash handed back: the overpayment, never more than the cash taken. */
  readonly change: number;
  readonly problems: readonly string[];
  readonly ready: boolean;
}

export const STORED_VALUE_PAYS_NO_TIP =
  'Gift cards, points and credit pay at most the sale total. Pay the tip with cash or card.';

export const REFERENCE_MISSING: Readonly<Record<ReferencedMethod, string>> = {
  mobile_payment: 'Type the wallet’s transaction number.',
  bank_transfer: 'Type the bank transfer’s reference.',
  check: 'Type the number on the check.',
};

/** The most the server keeps of one: a sale queued offline with more would never sync. */
const REFERENCE_MAX = 64;
export const REFERENCE_TOO_LONG = `Type only the number: a payment reference has at most ${REFERENCE_MAX} characters.`;

export function summarizeTenders(
  due: number,
  entries: readonly TenderEntry[],
  decimals: number,
  formatAmount: (n: number) => string,
  /** The sale total before the tip: the most stored value may pay (the server's rule). */
  storedValueCap?: number,
): TenderSummary {
  const m = (n: number) => toMinor(n, decimals);
  const dueM = m(due);
  let gift = 0;
  let loyalty = 0;
  let storeCredit = 0;
  let exchangeCredit = 0;
  let prepaid = 0;
  let cash = 0;
  let card = 0;
  let referenced = 0;
  let account = 0;
  const problems: string[] = [];
  for (const entry of entries) {
    const amount = m(entry.amount);
    if (amount <= 0) {
      problems.push('Every payment needs an amount above zero.');
      continue;
    }
    if (entry.method === 'gift_card') {
      if (amount > m(entry.balance)) {
        problems.push(`Gift card ${entry.code} holds only ${formatAmount(entry.balance)}.`);
      }
      gift += amount;
    } else if (entry.method === 'loyalty') loyalty += amount;
    else if (entry.method === 'store_credit') {
      if (amount > m(entry.balance)) {
        problems.push(`Store credit holds only ${formatAmount(entry.balance)}.`);
      }
      storeCredit += amount;
    } else if (entry.method === 'exchange_credit') {
      if (amount > m(entry.balance)) {
        problems.push(`Exchange credit holds only ${formatAmount(entry.balance)}.`);
      }
      exchangeCredit += amount;
    } else if (entry.method === 'prepaid_order') {
      if (amount > m(entry.balance)) {
        problems.push(`The guest paid only ${formatAmount(entry.balance)} online.`);
      }
      prepaid += amount;
    } else if (entry.method === 'account_credit') {
      if (entry.balance !== null && amount > m(entry.balance)) {
        problems.push(`The credit limit leaves only ${formatAmount(entry.balance)}.`);
      }
      account += amount;
    } else if (isReferencedEntry(entry)) {
      const reference = entry.reference.trim();
      if (!reference) problems.push(REFERENCE_MISSING[entry.method]);
      else if ([...reference].length > REFERENCE_MAX) problems.push(REFERENCE_TOO_LONG);
      referenced += amount;
    } else if (entry.method === 'cash') cash += amount;
    else card += amount;
  }
  if (gift > dueM) problems.push('Gift cards cover more than the amount due.');
  if (
    storedValueCap !== undefined &&
    gift + loyalty + storeCredit + exchangeCredit + prepaid + account > m(storedValueCap)
  ) {
    problems.push(STORED_VALUE_PAYS_NO_TIP);
  }
  const afterGift = Math.max(0, dueM - gift);
  if (loyalty > afterGift) problems.push('Points are worth more than what is left to pay.');
  const remaining = Math.max(0, afterGift - loyalty);
  const nonCashRemainder = storeCredit + exchangeCredit + prepaid + account + referenced + card;
  if (card > remaining && nonCashRemainder === card) {
    problems.push('Card payments are more than what is left to pay.');
  } else if (nonCashRemainder > remaining) {
    problems.push('Non-cash payments are more than what is left to pay.');
  }
  const paid = gift + loyalty + nonCashRemainder + cash;
  const outstanding = Math.max(0, dueM - paid);
  const change = paid > dueM ? Math.min(paid - dueM, cash) : 0;
  const unique = [...new Set(problems)];
  return {
    due: fromMinor(dueM, decimals),
    giftCards: fromMinor(gift, decimals),
    loyalty: fromMinor(loyalty, decimals),
    storeCredit: fromMinor(storeCredit, decimals),
    exchangeCredit: fromMinor(exchangeCredit, decimals),
    prepaid: fromMinor(prepaid, decimals),
    cash: fromMinor(cash, decimals),
    card: fromMinor(card, decimals),
    referenced: fromMinor(referenced, decimals),
    account: fromMinor(account, decimals),
    paid: fromMinor(paid, decimals),
    outstanding: fromMinor(outstanding, decimals),
    change: fromMinor(change, decimals),
    problems: unique,
    ready: outstanding === 0 && unique.length === 0,
  };
}

/**
 * Points are worth the server's `redemption_rate` (`GET /loyalty/points`, the
 * rate checkout values them at). There is no fallback: at 0 no active loyalty
 * program gives points a value, and checkout refuses any redemption.
 */
export const POINTS_NOT_REDEEMABLE =
  'Points can’t be redeemed right now: no active loyalty program gives them a value.';

/** Whether points can pay at `rate`. */
export function pointsRedeemable(rate: number): boolean {
  return Number.isFinite(rate) && rate > 0;
}

/** Value of redeemed points at the program rate, as checkout values them (0 when they have none). */
export function pointsValue(points: number, rate: number, decimals: number): number {
  if (!(points > 0) || !pointsRedeemable(rate)) return 0;
  return roundMoney(points * rate, decimals);
}

/** The most points worth no more than `room` at `rate` (whole points; none when points have no value). */
export function maxPointsFor(room: number, balance: number, rate: number): number {
  if (!(room > 0) || !(balance > 0) || !pointsRedeemable(rate)) return 0;
  return Math.max(0, Math.min(Math.floor(balance), Math.floor(room / rate + 1e-9)));
}

/** What a customer is likely to hand over for `amount`: exact, then rounded up to the notes in use. */
export function quickCash(amount: number, decimals: number): number[] {
  if (!(amount > 0)) return [];
  const steps = decimals === 0 ? [100, 500, 1000, 5000, 10000] : [5, 10, 50, 100, 200];
  const out = [roundMoney(amount, decimals)];
  for (const step of steps) {
    const next = Math.ceil(amount / step) * step;
    if (next > amount && !out.includes(next)) out.push(next);
    if (out.length >= 5) break;
  }
  return out;
}

export interface CheckoutLine {
  readonly line: CartLine;
  readonly unitPrice: number;
  /** The serial numbers or batches it takes, as `picksPayload` words them. */
  readonly units?: Readonly<Record<string, unknown>> | undefined;
}

/** The `processSaleTransaction` request for a cart and its tenders. */
export function buildCheckoutPayload(input: {
  readonly session: ErpRecord;
  readonly customer: { readonly id: string; readonly name: string } | null;
  readonly lines: readonly CheckoutLine[];
  readonly totals: CartTotals;
  readonly currency: string;
  readonly decimals: number;
  readonly tenders: readonly TenderEntry[];
  readonly summary: TenderSummary;
  readonly tipAmount?: number | undefined;
  readonly appliedPromotions?: readonly AppliedPromotionMatch[] | undefined;
  readonly couponCode?: string | undefined;
  readonly couponDiscount?: number | undefined;
  readonly notes?: string | undefined;
  /** The age the cashier checked the buyer to have, when a line needs it. */
  readonly verifiedAge?: number | undefined;
  /** How the order is served, on a till that serves tables. */
  readonly orderType?: OrderType | undefined;
  /** Who sold it, when that is not the cashier. */
  readonly salesRepId?: string | undefined;
  /** The online order this sale pays for. */
  readonly onlineOrderId?: string | undefined;
  /** Manager-approved order-level tax exemption. */
  readonly taxExemptOverride?: TaxExemptOverride | null | undefined;
  readonly formatAmount: (n: number) => string;
  readonly idempotencyKey: string;
}): Record<string, unknown> {
  const { totals, decimals, tenders, summary } = input;
  const r = (n: number) => roundMoney(n, decimals);
  const payable = tenders.filter(
    (t): t is Exclude<TenderEntry, { method: 'gift_card' | 'loyalty' }> =>
      t.method !== 'gift_card' && t.method !== 'loyalty',
  );
  const giftCards = tenders.filter(
    (t): t is Extract<TenderEntry, { method: 'gift_card' }> => t.method === 'gift_card',
  );
  const loyalty = tenders.filter(
    (t): t is Extract<TenderEntry, { method: 'loyalty' }> => t.method === 'loyalty',
  );
  const points = loyalty.reduce((sum, t) => sum + t.points, 0);
  const cards = payable.filter(
    (t): t is Extract<TenderEntry, { method: 'card' }> => t.method === 'card',
  );
  const exchange = payable.find(
    (t): t is Extract<TenderEntry, { method: 'exchange_credit' }> => t.method === 'exchange_credit',
  );
  let paymentMethod: string;
  if (payable.length > 1) paymentMethod = 'split';
  else if (payable[0]) paymentMethod = payable[0].method;
  else if (giftCards.length > 0) paymentMethod = 'gift_card';
  // A sale discounted to nothing takes no tender; it is not a points sale.
  else paymentMethod = loyalty.length > 0 ? 'loyalty_points' : 'cash';

  const paymentDetails: Record<string, unknown> = {};
  if (cards.length > 0) {
    paymentDetails['card_references'] = cards
      .filter((c) => c.reference.trim())
      .map((c) => ({ amount: r(c.amount), reference: c.reference.trim() }));
  }
  const references = payable.flatMap((t) =>
    isReferencedEntry(t) && t.reference.trim()
      ? [{ method: t.method, amount: r(t.amount), reference: t.reference.trim() }]
      : [],
  );
  if (references.length > 0) paymentDetails['tender_references'] = references;
  if (exchange) {
    paymentDetails['exchange_return_id'] = exchange.returnId;
    paymentDetails['original_sale_id'] = exchange.originalSaleId;
  }

  const tip = r(Math.max(0, input.tipAmount ?? 0));
  const receivedTotal = r(
    summary.cash +
      summary.card +
      summary.referenced +
      summary.storeCredit +
      summary.exchangeCredit +
      summary.prepaid,
  );

  return {
    register_id: input.session['register_id'],
    session_id: input.session.id,
    ...(input.customer ? { customer_id: input.customer.id } : {}),
    customer_name: input.customer?.name ?? 'Walk-in customer',
    items: input.lines.map(({ line, unitPrice, units }, i) => {
      if (line.giftCard) return giftCardSaleItem({ ...line, giftCard: line.giftCard }, decimals);
      const t = totals.lines[i];
      const note = lineNote(line, input.formatAmount);
      const openPrice = line.openPrice !== undefined && line.openPrice > 0;
      // The server adds the modifiers to an open price itself, so an
      // open-price line sends its base price without them.
      const modifierDelta = openPrice
        ? (line.modifiers ?? []).reduce(
            (sum, m) => sum + (Number.isFinite(m.priceDelta) ? m.priceDelta : 0),
            0,
          )
        : 0;
      return {
        ...(line.isCustom
          ? { is_custom: true, taxable: line.taxable !== false }
          : { product_id: line.productId }),
        ...(line.variantId ? { variant_id: line.variantId } : {}),
        product_name: line.name,
        quantity: line.quantity,
        unit_price: openPrice ? r(unitPrice - modifierDelta) : unitPrice,
        discount_total: t?.lineDiscount ?? 0,
        tax_total: t?.tax ?? 0,
        line_total: t?.net ?? 0,
        ...(line.modifiers && line.modifiers.length > 0
          ? { modifier_option_ids: line.modifiers.map((m) => m.id) }
          : {}),
        ...(openPrice ? { open_price: true } : {}),
        // What came off is a new price, not a discount: the overring policy tells them apart.
        ...(line.discount?.kind === 'price' && (t?.lineDiscount ?? 0) > 0
          ? { price_override: true }
          : {}),
        ...(note ? { notes: note } : {}),
        ...(line.appointmentId ? { appointment_id: line.appointmentId } : {}),
        ...units,
      };
    }),
    subtotal: totals.subtotal,
    discount: totals.discount,
    tax: totals.tax,
    total: totals.total,
    tip_amount: tip,
    currency: input.currency,
    payment_method: paymentMethod,
    ...(paymentMethod === 'split'
      ? { split_payments: payable.map((t) => ({ method: t.method, amount: r(t.amount) })) }
      : {}),
    amount_received: receivedTotal,
    change_given: summary.change,
    amount_to_account: summary.account,
    ...(input.appliedPromotions && input.appliedPromotions.length > 0
      ? { applied_promotions: input.appliedPromotions }
      : {}),
    ...(input.couponCode?.trim() ? { coupon_code: input.couponCode.trim() } : {}),
    ...(input.couponDiscount && input.couponDiscount > 0
      ? { coupon_discount: r(input.couponDiscount) }
      : {}),
    ...(giftCards.length > 0
      ? {
          gift_card_redemptions: giftCards.map((g) => ({ card_id: g.cardId, amount: r(g.amount) })),
          gift_card_tokens: Object.fromEntries(giftCards.map((g) => [g.cardId, g.token])),
        }
      : {}),
    ...(points > 0 ? { loyalty_points_redeemed: points, loyalty_discount: summary.loyalty } : {}),
    payment_details: paymentDetails,
    ...(input.notes?.trim() ? { notes: input.notes.trim() } : {}),
    ...(input.verifiedAge ? { verified_age: input.verifiedAge } : {}),
    ...(input.orderType ? { order_type: input.orderType } : {}),
    ...(input.salesRepId ? { sales_rep_id: input.salesRepId } : {}),
    ...(input.onlineOrderId ? { online_order_id: input.onlineOrderId } : {}),
    ...(input.orderType && totals.serviceCharge
      ? { service_charge: totals.serviceCharge.amount }
      : {}),
    ...(input.taxExemptOverride
      ? {
          tax_exempt_override: true,
          tax_exempt_reason: input.taxExemptOverride.reason,
          ...(input.taxExemptOverride.certificate
            ? { tax_exempt_certificate: input.taxExemptOverride.certificate }
            : {}),
          tax_exempt_approval_token: input.taxExemptOverride.approvalToken,
        }
      : {}),
    idempotency_key: input.idempotencyKey,
  };
}

/** What each payment method pays, net of change, as the checkout rule is told it. */
export function paymentAmounts(
  entries: readonly TenderEntry[],
  change: number,
  decimals: number,
): Readonly<Record<string, number>> {
  const minor: Record<string, number> = {};
  for (const entry of entries) {
    const method = entry.method === 'loyalty' ? 'loyalty_points' : entry.method;
    minor[method] = (minor[method] ?? 0) + toMinor(entry.amount, decimals);
  }
  if (minor['cash'] !== undefined) minor['cash'] -= toMinor(change, decimals);
  return Object.fromEntries(
    Object.entries(minor).map(([method, amount]) => [method, fromMinor(amount, decimals)]),
  );
}

/** One line per tender for the receipt: "Cash 20.00", "Gift card •1234 5.00". */
export function tenderLines(
  entries: readonly TenderEntry[],
): readonly { readonly label: string; readonly amount: number }[] {
  return entries.map((t) => {
    switch (t.method) {
      case 'cash':
        return { label: 'Cash', amount: t.amount };
      case 'card':
        return {
          label: t.reference.trim() ? `Card · ${t.reference.trim()}` : 'Card',
          amount: t.amount,
        };
      case 'gift_card':
        return { label: `Gift card ·${t.code.slice(-4)}`, amount: t.amount };
      case 'loyalty':
        return { label: countOf(t.points, 'point'), amount: t.amount };
      case 'store_credit':
        return { label: 'Store credit', amount: t.amount };
      case 'exchange_credit':
        return { label: 'Exchange credit', amount: t.amount };
      case 'prepaid_order':
        return { label: 'Paid online', amount: t.amount };
      case 'account_credit':
        return { label: 'On account', amount: t.amount };
      default:
        return {
          label: [paymentLabel(t.method), t.reference.trim()].filter(Boolean).join(' · '),
          amount: t.amount,
        };
    }
  });
}

const PAYMENT_LABELS: Readonly<Record<string, string>> = {
  cash: 'Cash',
  card: 'Card',
  credit_card: 'Card',
  debit_card: 'Card',
  mobile: 'Mobile wallet',
  mobile_payment: 'Mobile wallet',
  bank_transfer: 'Bank transfer',
  check: 'Check',
  exchange: 'Exchange credit',
  account: 'On account',
  bank: 'Bank transfer',
  gift_card: 'Gift card',
  loyalty: 'Points',
  loyalty_points: 'Points',
  store_credit: 'Store credit',
  exchange_credit: 'Exchange credit',
  prepaid_order: 'Paid online',
  account_credit: 'On account',
  credit: 'On account',
};

export function paymentLabel(method: string): string {
  const key = method.trim().toLowerCase();
  if (PAYMENT_LABELS[key]) return PAYMENT_LABELS[key];
  const words = key.replace(/_/g, ' ');
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : 'Payment';
}

/** The wallet, bank transfer and cheque references kept with a sale, by method. */
export function tenderReferences(details: unknown): ReadonlyMap<string, string> {
  const rows =
    details && typeof details === 'object'
      ? (details as Record<string, unknown>)['tender_references']
      : null;
  const out = new Map<string, string>();
  if (!Array.isArray(rows)) return out;
  for (const row of rows as unknown[]) {
    if (!row || typeof row !== 'object') continue;
    const { method, reference } = row as Record<string, unknown>;
    if (typeof method !== 'string' || typeof reference !== 'string' || !reference.trim()) continue;
    out.set(method, [out.get(method), reference.trim()].filter(Boolean).join(', '));
  }
  return out;
}

/**
 * A booked sale's tender lines from its completed payments, as the server's
 * receipt prints them: one line per payment, the cash line showing what was
 * handed over (its payment plus the change). Empty when no payment completed.
 */
export function receiptTendersFromPayments(
  payments: readonly Readonly<Record<string, unknown>>[],
  change: number,
  /** The sale's `payment_details`, for the references kept with it. */
  details?: unknown,
): readonly { readonly label: string; readonly amount: number }[] {
  const references = tenderReferences(details);
  const completed = payments.filter(
    (p) =>
      String(p['status'] ?? '').toLowerCase() === 'completed' &&
      Number(p['amount']) > 0 &&
      String(p['payment_method'] ?? '').trim() !== '',
  );
  let cashAt = -1;
  completed.forEach((p, i) => {
    if (String(p['payment_method']).trim().toLowerCase() === 'cash') cashAt = i;
  });
  return completed.map((p, i) => ({
    label: [
      paymentLabel(String(p['payment_method'])),
      references.get(String(p['payment_method']).trim().toLowerCase()),
    ]
      .filter(Boolean)
      .join(' · '),
    amount: Number(p['amount']) + (i === cashAt && change > 0 ? change : 0),
  }));
}
