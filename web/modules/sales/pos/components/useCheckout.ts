import { useRef, useState } from 'react';
import { countOf } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';
import { linePicksText } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { noticeRuleRefusal, ruleBehind } from '@erp-platform/api/ruleRefusal';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  approvalNeedFrom,
  saleApprovalNeed,
  saleBlocked,
  type ApprovalNeed,
} from '../lib/approval';
import {
  itemsInCart,
  type CartDiscount,
  type CartLine,
  type CartTotals,
  type LineTracks,
  type TaxExemptOverride,
} from '../lib/cart';
import { newIdempotencyKey, roundMoney } from '../lib/checkout';
import { isGiftCardLine, issuedGiftCards, type IssuedGiftCard } from '../lib/giftCardSale';
import { saleTickets } from '../lib/receiptTypes';
import { printerManager } from '../lib/hardware/printerManager';
import type { OnlineOrderRef } from '../lib/parked';
import {
  captureOfflineQueueScope,
  isLikelyOfflineError,
  putOfflineEntry,
  scopeIsCurrent,
  type OfflineQueueScope,
} from '../lib/offlineQueue';
import { nextOfflineReceiptNumber } from '../lib/posSnapshot';
import { confirmedTransactionId } from '../lib/transactionResult';
import type { AppliedPromotionMatch } from '../lib/posApi';
import type { KitchenSettlement } from '../lib/posHospitalityApi';
import { evaluatePosCheckoutValidate } from '../lib/posPolicies';
import {
  buildCheckoutPayload,
  paymentAmounts,
  tenderLines,
  type TenderEntry,
  type TenderSummary,
} from '../lib/tender';
import { serviceChargeLabel, type OrderType } from '../lib/tableService';
import { needsServerBalance } from '../lib/tillMethods';
import { useHoldIdleLock } from '../lib/useIdleLock';
import { useAttemptKey } from '../lib/usePos';
import { errorText } from '../lib/errors';
import type { SaleReceipt } from './PaymentParts';
import { invalidateSaleReads } from '../lib/saleReads';

/** An approval given before the money is taken, held until the sale is booked. */
interface HeldApproval {
  readonly need: ApprovalNeed;
  readonly token: string;
  readonly at: number;
}

/** Less than the server's 5 minutes, so an approval is not offered as it runs out. */
const HELD_APPROVAL_MS = 4.5 * 60_000;

const NOTHING_PAID: TenderSummary = {
  due: 0,
  giftCards: 0,
  loyalty: 0,
  storeCredit: 0,
  exchangeCredit: 0,
  prepaid: 0,
  cash: 0,
  card: 0,
  referenced: 0,
  account: 0,
  paid: 0,
  outstanding: 0,
  change: 0,
  problems: [],
  ready: false,
};

/**
 * Completing a sale at the till (`processSaleTransaction`): the checkout
 * policy, the booking under one idempotency key per distinct request, a
 * manager approval for a step over the cashier's limit (asked as payment opens,
 * before the money is taken; again if checkout still refuses), and the offline queue
 * when the connection drops. A refusal booked nothing, so the till reprices;
 * any other failure keeps the key, so a retry can never book twice. A sale
 * that sells gift cards never waits offline: the server issues the cards.
 * The cards it issued come back with their PINs in `issuedCards`, held in
 * memory for the receipt screen only (never on the receipt, the queue or disk).
 */
export function useCheckout({
  session,
  registerId,
  lines,
  units,
  totals,
  customerId,
  customerName,
  cartDiscount,
  appliedPromotions = [],
  couponCode = '',
  couponDiscount = 0,
  currency,
  decimals,
  money,
  shortOfStock = false,
  unitsOf,
  verifiedAge = 0,
  orderType,
  salesRepId = '',
  onlineOrder = null,
  orderNote = '',
  taxExemptOverride = null,
  kitchen,
  onCompleted,
  onRefused,
  onAgeNeeded,
  onTrackingNeeded,
  onSavedOffline,
}: {
  readonly session: ErpRecord | null;
  readonly registerId: string;
  readonly lines: readonly CartLine[];
  readonly units: readonly number[];
  readonly totals: CartTotals | null;
  readonly customerId: string;
  readonly customerName: string;
  readonly cartDiscount: CartDiscount | null;
  readonly appliedPromotions?: readonly AppliedPromotionMatch[] | undefined;
  readonly couponCode?: string | undefined;
  readonly couponDiscount?: number | undefined;
  readonly currency: string;
  readonly decimals: number;
  readonly money: (n: number) => string;
  /** The cart holds more of something than the till last saw in stock. */
  readonly shortOfStock?: boolean | undefined;
  /** The serial numbers or batches a line takes, as the request carries them. */
  readonly unitsOf?: ((line: CartLine) => Readonly<Record<string, unknown>>) | undefined;
  /** The age the cashier checked the buyer to have, when a line needs it. */
  readonly verifiedAge?: number | undefined;
  /** How the order is served; none on a till that serves no tables. */
  readonly orderType?: OrderType | undefined;
  /** Who sold the order; empty is the cashier. */
  readonly salesRepId?: string | undefined;
  /** The online order this sale pays for. */
  readonly onlineOrder?: OnlineOrderRef | null | undefined;
  /** Optional inline order note typed in the cart. */
  readonly orderNote?: string | undefined;
  /** Manager-approved order-level tax-exempt override. */
  readonly taxExemptOverride?: TaxExemptOverride | null | undefined;
  /** A hospitality order's tickets and table, kept with a sale that is queued offline. */
  readonly kitchen?: KitchenSettlement | undefined;
  /** Invoked once a sale is booked on the server with its confirmed `saleId`. */
  readonly onCompleted?: ((saleId: string) => void) | undefined;
  /** The server refused the sale: read prices and tax again for the next try. */
  readonly onRefused: () => void;
  /** The server asks for the buyer's age on products this till did not know of. */
  readonly onAgeNeeded?: ((productIds: readonly string[], minAge: number) => void) | undefined;
  /** The server asks for the units of products this till did not know are tracked. */
  readonly onTrackingNeeded?:
    | ((productIds: readonly string[], tracks: LineTracks) => void)
    | undefined;
  /** The sale went to the offline queue: the till moves on to the next shopper. */
  readonly onSavedOffline: () => void;
}) {
  const attempt = useAttemptKey('sale');
  const completingRef = useRef(false);
  const [busy, setBusy] = useState(false);
  const [payError, setPayError] = useState<string | null>(null);
  /** A step over the cashier's limit waiting on a manager, and how to retry it once approved. */
  const [approval, setApproval] = useState<{
    readonly need: ApprovalNeed;
    readonly retry: (token: string) => void;
  } | null>(null);
  const [held, setHeld] = useState<HeldApproval | null>(null);
  const heldRef = useRef(held);
  heldRef.current = held;
  /** Counts payments opened and sent, so a late answer about an older one is dropped. */
  const asked = useRef(0);
  const [receipt, setReceipt] = useState<SaleReceipt | null>(null);
  /** A payment failed without a refusal: the server may have booked it. */
  const [unsettled, setUnsettled] = useState(false);
  useHoldIdleLock(busy || unsettled);
  /** Sends the unsettled request again, unchanged, so it keeps its idempotency key. */
  const retryRef = useRef<(() => void) | null>(null);
  const [issuedCards, setIssuedCards] = useState<readonly IssuedGiftCard[]>([]);
  const [lastSaleId, setLastSaleId] = useState('');

  const requestFor = (
    entries: readonly TenderEntry[],
    summary: TenderSummary,
    notes: string,
    tipAmount: number,
  ) =>
    session && totals
      ? buildCheckoutPayload({
          session,
          customer: customerId ? { id: customerId, name: customerName || 'Customer' } : null,
          lines: lines.map((line, i) => ({
            line,
            unitPrice: units[i] ?? 0,
            units: unitsOf?.(line),
          })),
          totals,
          currency,
          decimals,
          tenders: entries,
          summary,
          tipAmount,
          appliedPromotions,
          couponCode,
          couponDiscount,
          notes,
          verifiedAge,
          orderType,
          salesRepId,
          onlineOrderId: onlineOrder?.id,
          taxExemptOverride,
          formatAmount: money,
          idempotencyKey: '',
        })
      : null;

  /**
   * Asks the server, as payment opens, whether this discount needs a manager and
   * whether a cart past the stock last seen may be sold; and, for a way to pay the
   * cashier picks, whether a rule of the company refuses the sale. No answer
   * (offline, an older server) asks nothing: checkout decides again.
   */
  const askAhead = async (method?: TenderEntry['method']) => {
    const turn = (asked.current += 1);
    if (!totals || (!method && totals.discount <= 0 && !shortOfStock)) return;
    const request = requestFor([], NOTHING_PAID, '', 0);
    if (!request) return;
    let need: ApprovalNeed | null;
    try {
      const answer = await callErpFunction('checkSaleApproval', {
        ...request,
        ...(method ? { payment_method: method } : {}),
      });
      const blocked = saleBlocked(answer);
      if (blocked && asked.current === turn) setPayError(blocked);
      need = saleApprovalNeed(answer);
    } catch {
      return;
    }
    if (asked.current !== turn || !need) return;
    const have = heldRef.current;
    if (
      have &&
      have.need.action === need.action &&
      have.need.resourceId === need.resourceId &&
      have.need.amount === need.amount &&
      Date.now() - have.at < HELD_APPROVAL_MS
    )
      return;
    const wanted = need;
    setHeld(null);
    setApproval({
      need: wanted,
      retry: (token) => {
        setHeld({ need: wanted, token, at: Date.now() });
        setApproval(null);
      },
    });
  };

  const complete = async (
    entries: readonly TenderEntry[],
    summary: TenderSummary,
    notes: string,
    tipAmount = 0,
    /** Approval tokens a manager gave for this sale (`discount_approval_token`). */
    approvals: Readonly<Record<string, string>> = {},
  ) => {
    if (completingRef.current || !session || !totals) return;
    completingRef.current = true;
    asked.current += 1;
    const given = heldRef.current;
    const tokens = given ? { [given.need.tokenField]: given.token, ...approvals } : approvals;
    const saleNotes = [
      onlineOrder ? `Online order ${onlineOrder.number}` : '',
      cartDiscount?.reason.trim() ? `Cart discount: ${cartDiscount.reason.trim()}` : '',
      orderNote.trim(),
      notes.trim(),
    ]
      .filter(Boolean)
      .join(' · ');
    const payload = requestFor(entries, summary, saleNotes, tipAmount);
    if (!payload) {
      completingRef.current = false;
      return;
    }
    // An approval changes the request, so it gets its own key: the refused one booked nothing.
    const idempotencyKey = attempt.keyFor(JSON.stringify({ ...payload, ...tokens }));
    setBusy(true);
    setPayError(null);
    setApproval(null);
    let scope: OfflineQueueScope | undefined;
    let sent = false;
    /** The sale as the shopper gets it; the server fills in its number, or it waits offline. */
    const taken = (): SaleReceipt => ({
      saleId: '',
      invoiceNumber: '',
      subtotal: roundMoney(totals.subtotal + (totals.serviceCharge?.amount ?? 0), decimals),
      discount: totals.discount,
      tax: totals.tax,
      ...(tipAmount > 0 ? { tip: tipAmount } : {}),
      total: totals.total,
      tenders: tenderLines(entries),
      change: summary.change,
      lines: [
        ...lines.map((l, i) => ({
          name: [
            l.modifiers && l.modifiers.length > 0
              ? `${l.name} (${l.modifiers.map((m) => `+${m.name}`).join(', ')})`
              : l.name,
            linePicksText({ serial_numbers: unitsOf?.(l)['serial_numbers'] }),
          ]
            .filter(Boolean)
            .join(' · '),
          quantity: l.quantity,
          ...(l.unit ? { unit: l.unit } : {}),
          amount: totals.lines[i]?.gross ?? 0,
        })),
        // The server books the charge as a line of its own, so the receipt lists it as one.
        ...(totals.serviceCharge
          ? [
              {
                name: serviceChargeLabel(totals.serviceCharge.pct),
                quantity: 1,
                serviceCharge: true,
                amount: totals.serviceCharge.amount,
              },
            ]
          : []),
      ],
      ...(orderType ? { orderType } : {}),
      customer: customerName || 'Walk-in customer',
      warnings: [],
    });
    const openDrawer = () => {
      if (
        printerManager.isConnected() &&
        printerManager.getConfig()?.openDrawerOnCash !== false &&
        entries.some((e) => e.method === 'cash')
      ) {
        void printerManager.openDrawer('pin2').catch(() => undefined);
      }
    };
    try {
      scope = captureOfflineQueueScope();
      const policy = await evaluatePosCheckoutValidate({
        itemCount: itemsInCart(lines),
        cartTotal: roundMoney(totals.total - summary.giftCards - summary.loyalty, decimals),
        paymentMethod: String(payload['payment_method']),
        amountReceived: Number(payload['amount_received']),
        customerId: customerId || undefined,
        channel: onlineOrder ? 'web' : 'pos',
        paymentAmounts: paymentAmounts(entries, summary.change, decimals),
      });
      if (policy && !policy.valid) {
        const message =
          policy.rejectionReason || 'Checkout blocked by POS checkout validation policy.';
        noticeRuleRefusal(message, {
          rule: 'pos.checkout.validate',
          rule_title: 'Checkout validation policy',
        });
        setPayError(message);
        return;
      }
      if (!scopeIsCurrent(scope))
        throw new Error('The workspace changed. Reopen checkout in the original company.');
      sent = true;
      const res = await callErpFunction<Record<string, unknown> | null>('processSaleTransaction', {
        ...payload,
        ...tokens,
        idempotency_key: idempotencyKey,
      });
      if (!scopeIsCurrent(scope)) return;
      const total = Number(res?.['total']);
      const saleId = confirmedTransactionId(res, 'sale');
      openDrawer();
      setReceipt({
        ...taken(),
        saleId,
        invoiceNumber: String(res?.['invoice_number'] ?? ''),
        ...(Number.isFinite(total) ? { total } : {}),
        warnings: Array.isArray(res?.['warnings'])
          ? (res['warnings'] as unknown[]).filter((w): w is string => typeof w === 'string')
          : [],
        tickets: saleTickets(res),
      });
      setHeld(null);
      setIssuedCards(issuedGiftCards(res));
      if (saleId) {
        setLastSaleId(saleId);
        onCompleted?.(saleId);
      }
      attempt.done();
      setUnsettled(false);
      retryRef.current = null;
      invalidateSaleReads(lines.map((l) => l.productId));
      if (Array.isArray(res?.['tickets']) && res['tickets'].length > 0) {
        invalidateErpResources('entity:IssuedTicket:');
        invalidateErpResources('entity:TicketType:');
      }
    } catch (err) {
      const refused =
        err instanceof ErpApiError &&
        (ruleBehind(err.details) !== null ||
          (err.status >= 400 && err.status < 500 && err.status !== 408 && err.status !== 429));
      const message = errorText(err, 'The sale was not completed.');
      const details =
        err instanceof ErpApiError && err.details && typeof err.details === 'object'
          ? (err.details as Record<string, unknown>)
          : {};
      const reason = details['reason'];
      // A refusal booked nothing: reprice for the next try. Otherwise the sale may have
      // been booked, and only the same request (same key) can safely find out.
      const need = refused ? approvalNeedFrom(err) : null;
      if (!refused) {
        // A connection that went before the sale was sent booked nothing: the cashier
        // may still change how it is paid.
        if (sent) {
          setUnsettled(true);
          retryRef.current = () => void complete(entries, summary, notes, tipAmount, tokens);
        }
      } else if (!(err instanceof ErpApiError && err.status === 409)) {
        // The server weighed this request and refused it, so nothing was booked.
        setUnsettled(false);
        retryRef.current = null;
      }
      if (need) {
        // A manager approves exactly this discount; the sale then goes through as it is.
        setHeld(null);
        setPayError(need.refused ? null : `${message}.`);
        setApproval({
          need,
          retry: (token) =>
            void complete(entries, summary, notes, tipAmount, {
              ...tokens,
              [need.tokenField]: token,
            }),
        });
      } else if (refused) {
        setPayError(
          reason === 'approval_required'
            ? `${message}. Lower the discount, or have a manager ring this sale.`
            : message,
        );
        onRefused();
        if (reason === 'age_verification_required' && Array.isArray(details['product_ids'])) {
          onAgeNeeded?.(details['product_ids'].map(String), Number(details['min_age']) || 0);
        }
        const tracks = details['tracks'];
        if (
          reason === 'tracking_required' &&
          (tracks === 'serial' || tracks === 'batch') &&
          Array.isArray(details['product_ids'])
        ) {
          onTrackingNeeded?.(details['product_ids'].map(String), tracks);
        }
      } else if (scope && isLikelyOfflineError(err) && lines.some((line) => line.tracks)) {
        setPayError(
          'The connection dropped. Goods with serial numbers or batches are sold only online: retry once the till is back online, or take them off the sale.',
        );
      } else if (scope && isLikelyOfflineError(err) && lines.some(isGiftCardLine)) {
        // The server issues and loads the cards: a sale that sells one cannot wait offline.
        setPayError(
          'The connection dropped. Gift cards are sold only online: retry once the till is back online, or take the gift card off the sale.',
        );
      } else if (
        scope &&
        isLikelyOfflineError(err) &&
        entries.some((e) => e.method === 'prepaid_order')
      ) {
        // Only the server knows what is held for the order: the sale cannot wait offline.
        setPayError(
          'The connection dropped. This order was paid online, and the sale that takes that payment needs the server: retry once the till is back online.',
        );
      } else if (
        scope &&
        isLikelyOfflineError(err) &&
        entries.some((e) => needsServerBalance(e.method))
      ) {
        // The card or account balance is only checked when the sale books: a queued sale
        // could spend the same balance twice. The key stays, so a retry never books twice.
        setPayError(
          'The connection dropped. A gift card, points, store credit or on-account payment needs the server: take cash or card instead, or retry once back online.',
        );
      } else if (scope && isLikelyOfflineError(err)) {
        try {
          const offlineRef = nextOfflineReceiptNumber(registerId, idempotencyKey);
          await putOfflineEntry({
            id: newIdempotencyKey('offline-sale'),
            kind: 'sale',
            idempotencyKey,
            registerId,
            sessionId: String(session.id ?? ''),
            amount: totals.total,
            currency,
            summary: `${offlineRef} · ${countOf(itemsInCart(lines), 'item')} · ${customerName || 'Walk-in'}`,
            payload: { ...payload, ...tokens },
            createdAt: new Date().toISOString(),
            status: 'pending',
            attempts: 1,
            lastError: message,
            scope,
            ...(kitchen ? { kitchen } : {}),
          });
          if (!scopeIsCurrent(scope)) return;
          attempt.done();
          setUnsettled(false);
          retryRef.current = null;
          setHeld(null);
          openDrawer();
          setReceipt({ ...taken(), invoiceNumber: offlineRef, offline: true });
          onSavedOffline();
        } catch (storageError) {
          setPayError(
            errorText(storageError, 'The sale could not be saved offline. Keep it open and retry.'),
          );
        }
      } else {
        setPayError(`${message} Try again: the same sale is never booked twice.`);
      }
    } finally {
      completingRef.current = false;
      setBusy(false);
    }
  };

  return {
    busy,
    payError,
    approval,
    /** What a manager already approved for this payment. */
    approved: held?.need ?? null,
    receipt,
    issuedCards,
    lastSaleId,
    unsettled,
    complete,
    /** Sends the payment that may have booked again, exactly as it was. */
    retryUnsettled: () => retryRef.current?.(),
    /** As payment opens: no stale error from the last try, and any approval asked for first. */
    startPayment: () => {
      setPayError(null);
      setApproval(null);
      void askAhead();
    },
    /** The way to pay on screen, asked about before a card is charged. */
    payBy: (method: TenderEntry['method']) => {
      setPayError(null);
      void askAhead(method);
    },
    dropApproval: () => {
      asked.current += 1;
      setApproval(null);
    },
    /** The next shopper: the receipt, error, and approval go. */
    reset: () => {
      setReceipt(null);
      setUnsettled(false);
      retryRef.current = null;
      setIssuedCards([]);
      setPayError(null);
      setApproval(null);
      setHeld(null);
      asked.current += 1;
    },
  };
}
