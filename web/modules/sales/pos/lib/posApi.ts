import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { num } from '@erp/kit/salesAnalytics';
import { normalizeCardNumber } from './giftCardSale';

/**
 * The POS backend's commands (backend/erp/internal/modules/pos, pos_session,
 * sales): sessions open with `openPosSession` and close through
 * `sessionOperations`; drawer cash is `adjustRegisterCash`; a sale is
 * `processSaleTransaction`. Every figure that decides money is the server's.
 */

/** `sessionOperations` answers `{ session, summary }`, sometimes one level down. */
function opsPayload(res: unknown): Record<string, unknown> {
  const root = (res ?? {}) as Record<string, unknown>;
  const inner = root['data'] ?? root['result'];
  return inner && typeof inner === 'object' ? (inner as Record<string, unknown>) : root;
}

function asRecord(value: unknown): ErpRecord | null {
  return value && typeof value === 'object' ? (value as ErpRecord) : null;
}

/** Opens a till on a register for the caller's own employee record (or returns their open one). */
export async function openTill(
  registerId: string,
  openingBalance: number,
  notes: string,
  approvalToken?: string,
): Promise<ErpRecord> {
  const res = await callErpFunction<unknown>('openPosSession', {
    register_id: registerId,
    opening_balance: openingBalance,
    ...(approvalToken ? { approval_token: approvalToken } : {}),
    session_data: notes.trim() ? { notes: notes.trim() } : {},
  });
  const session = asRecord(opsPayload(res)['session']);
  if (!session?.id) throw new Error('The server did not return the opened session.');
  return session;
}

interface TillSummary {
  /** Null when the company closes blind and keeps it from this closer. */
  readonly expectedCash: number | null;
  readonly openingBalance: number;
  /**
   * The takings below are null when a blind close keeps them from this closer:
   * a figure the summary leaves out is unknown, not zero.
   */
  readonly totalSales: number | null;
  readonly totalTax: number | null;
  /** Returns refunded on the session. */
  readonly totalRefunds: number | null;
  readonly totalCash: number | null;
  readonly totalCard: number | null;
  /** Net takings by tender key (`cash`, `card`, `mobile`, `bank_transfer`, `check`, `account`…). */
  readonly byTender: Readonly<Record<string, number>> | null;
  /**
   * Taken besides sales, less what was given back, by tender key and without cash: deposits,
   * payments on account, money put on a customer's credit.
   */
  readonly otherPayments: Readonly<Record<string, number>>;
  readonly cashIn: number;
  readonly cashOut: number;
  readonly transactions: number;
  /**
   * Offline sales and returns rung before a force-close and synced after it.
   * They are not in the figures above or the drawer the close reconciled.
   */
  readonly lateSales: AfterClose;
  readonly lateReturns: AfterClose;
}

interface AfterClose {
  readonly count: number;
  readonly total: number;
}

function afterClose(value: unknown): AfterClose {
  const totals = asRecord(value);
  return { count: num(totals?.['count']), total: num(totals?.['total']) };
}

function figure(value: unknown): number | null {
  return value === null || value === undefined || !Number.isFinite(Number(value))
    ? null
    : Number(value);
}

const amounts = (value: unknown): Record<string, number> =>
  Object.fromEntries(Object.entries(asRecord(value) ?? {}).map(([k, v]) => [k, num(v)]));

export async function fetchTillSummary(sessionId: string, signal?: AbortSignal) {
  const res = await callErpFunction<unknown>(
    'sessionOperations',
    { action: 'get_session_summary', session_id: sessionId },
    signal,
  );
  const summary = asRecord(opsPayload(res)['summary']) ?? {};
  return {
    expectedCash: figure(summary['expected_cash']),
    openingBalance: num(summary['opening_balance']),
    totalSales: figure(summary['total_sales']),
    totalTax: figure(summary['total_tax']),
    totalRefunds: figure(summary['total_refunds']),
    totalCash: figure(summary['total_cash']),
    totalCard: figure(summary['total_card']),
    byTender: asRecord(summary['takings_by_tender']) ? amounts(summary['takings_by_tender']) : null,
    otherPayments: amounts(summary['other_payments_by_tender']),
    cashIn: num(summary['cash_in']),
    cashOut: num(summary['cash_out']),
    transactions: num(summary['total_transactions']),
    lateSales: afterClose(summary['late_sales_summary']),
    lateReturns: afterClose(summary['late_returns_summary']),
  } satisfies TillSummary;
}

/**
 * Closes a till on the counted drawer cash; the server derives expected cash and the difference.
 * A supervisor closes a colleague's (`forColleague`) in their own name: it is recorded as closed
 * for the cashier, with the same count. Returns what the company's close rule warns about a close
 * it let through, or nothing.
 */
export async function closeTill(input: {
  readonly sessionId: string;
  readonly forColleague: boolean;
  readonly counted: number;
  readonly notes: string;
  readonly recountConfirmed: boolean;
  readonly approvalToken?: string | undefined;
  /** The count by note and coin (`denomination_breakdown`), when the drawer was counted that way. */
  readonly breakdown?: Record<string, unknown> | undefined;
}): Promise<string> {
  const count = {
    closing_balance: input.counted,
    ...(input.notes.trim() ? { notes: input.notes.trim() } : {}),
    ...(input.breakdown ? { denomination_breakdown: input.breakdown } : {}),
  };
  const res = await callErpFunction<unknown>('sessionOperations', {
    ...(input.forColleague
      ? {
          action: 'force_close_session',
          session_id: input.sessionId,
          updates: { ...count, status: 'force_closed', close_reason: 'closed_for_cashier' },
        }
      : { action: 'close_session', session_id: input.sessionId, session_update: count }),
    ...(input.approvalToken ? { approval_token: input.approvalToken } : {}),
    ...(input.recountConfirmed ? { recount_confirmed: true } : {}),
  });
  const warning = opsPayload(res)['warning'];
  return typeof warning === 'string' ? warning : '';
}

/** A manager's force close (pos:approve or pos:admin): no count, the reason is recorded. */
export async function forceCloseTill(sessionId: string, reason: string): Promise<void> {
  await callErpFunction('sessionOperations', {
    action: 'force_close_session',
    session_id: sessionId,
    updates: {
      status: 'force_closed',
      close_reason: 'force_closed',
      notes: `Force closed: ${reason.trim()}`,
    },
  });
}

/** A float from the safe (`cash_in`) or a drop to it (`drop`) on an open till. */
export async function recordDrawerCash(input: {
  readonly session: ErpRecord;
  readonly direction: 'in' | 'out';
  readonly amount: number;
  readonly reason: string;
  readonly notes: string;
  readonly idempotencyKey: string;
  readonly approvalToken?: string | undefined;
}): Promise<void> {
  await callErpFunction('adjustRegisterCash', {
    register_id: input.session['register_id'],
    session_id: input.session.id,
    movement_type: input.direction === 'in' ? 'cash_in' : 'drop',
    amount: input.amount,
    reason: input.reason,
    notes: input.notes.trim() || input.reason,
    idempotency_key: input.idempotencyKey,
    ...(input.approvalToken ? { approval_token: input.approvalToken } : {}),
  });
}

/* ── Device pairing (pos_session, pos:manage) ─────────────────────────── */

export interface PairedDevice {
  readonly device_id: string;
  readonly register_id: string;
  readonly label?: string | undefined;
  readonly status: string;
  readonly bound_at?: number | undefined;
  readonly last_seen_at?: number | undefined;
}

export async function listDevices(signal?: AbortSignal): Promise<readonly PairedDevice[]> {
  const body = unwrapData<{ devices?: PairedDevice[] } | null>(
    await erpRequest('/api/v1/pos/devices', { signal }),
  );
  return body?.devices ?? [];
}

export interface PairingCode {
  readonly linkId: string;
  readonly code: string;
  readonly expiresInSeconds: number;
}

export async function generatePairingCode(input: {
  readonly registerId: string;
  readonly registerName: string;
  readonly label: string;
}): Promise<PairingCode> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/auth/device-link/generate', {
      method: 'POST',
      body: {
        register_id: input.registerId,
        register_name: input.registerName,
        method: 'numeric',
        ...(input.label.trim() ? { label: input.label.trim() } : {}),
      },
    }),
  );
  const display = asRecord(res?.['display']);
  const code = String(display?.['numeric_code'] ?? res?.['numeric_code'] ?? '');
  const linkId = String(res?.['link_id'] ?? '');
  if (!code || !linkId) throw new Error('The server did not return a pairing code.');
  return { linkId, code, expiresInSeconds: num(res?.['expires_in_seconds']) };
}

export async function revokePairingCode(linkId: string): Promise<void> {
  await erpRequest('/api/v1/auth/device-link/revoke', {
    method: 'POST',
    body: { link_id: linkId },
  });
}

/** `pending`, `claimed`, `expired`, or `revoked`. */
export async function pairingStatus(linkId: string, signal?: AbortSignal): Promise<string> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/auth/device-link/status', { query: { link_id: linkId }, signal }),
  );
  return String(res?.['status'] ?? 'unknown');
}

export async function unpairDevice(deviceId: string): Promise<void> {
  await erpRequest('/api/v1/pos/device/unbind', { method: 'POST', body: { device_id: deviceId } });
}

/* ── Checkout helpers (sales, catalog, giftcards, loyalty) ─────────────── */

export interface VerifiedGiftCard {
  readonly id: string;
  readonly code: string;
  readonly balance: number;
  readonly currency: string;
  readonly status: string;
  /** Single use, short-lived: it goes on the sale's `gift_card_tokens`. */
  readonly token: string;
}

/**
 * The PIN check a gift card tender needs (`POST /giftcards/verify`); the PIN
 * never comes back. Card numbers are upper-case: a typed or scanned number is
 * trimmed and upper-cased first.
 */
export async function verifyGiftCard(code: string, pin: string): Promise<VerifiedGiftCard> {
  const number = normalizeCardNumber(code);
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/giftcards/verify', {
      method: 'POST',
      body: { code: number, pin: pin.trim() },
    }),
  );
  const id = String(res?.['id'] ?? '');
  const token = String(res?.['redemption_token'] ?? '');
  if (!id || !token) throw new Error('The server did not accept this gift card.');
  return {
    id,
    code: String(res?.['card_number'] ?? number),
    balance: num(res?.['balance']),
    currency: String(res?.['currency'] ?? ''),
    status: String(res?.['status'] ?? ''),
    token,
  };
}

export interface GiftCardBalance {
  readonly code: string;
  readonly balance: number;
  readonly currency: string;
  /** Lower case: `active`, `exhausted`, `cancelled`, `expired`. */
  readonly status: string;
}

/** A card's balance by its number (`GET /giftcards/balance/:code`), to top it up; null when no card has it. */
export async function giftCardBalance(
  code: string,
  signal?: AbortSignal,
): Promise<GiftCardBalance | null> {
  const number = normalizeCardNumber(code);
  try {
    const res = unwrapData<Record<string, unknown> | null>(
      await erpRequest(`/api/v1/giftcards/balance/${encodeURIComponent(number)}`, { signal }),
    );
    return {
      code: String(res?.['card_number'] ?? number),
      balance: num(res?.['balance']),
      currency: String(res?.['currency'] ?? ''),
      status: String(res?.['status'] ?? '')
        .trim()
        .toLowerCase(),
    };
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 404) return null;
    throw err;
  }
}

/** Whether the company sells gift cards at the till (Settings → POS); true when unknown. */
export async function giftCardsOnSale(signal?: AbortSignal): Promise<boolean> {
  try {
    const res = await callErpFunction<Record<string, unknown> | null>(
      'getPosFeatureSwitches',
      {},
      signal,
    );
    return opsPayload(res)['gift_cards'] !== false;
  } catch {
    return true;
  }
}

interface LoyaltyBalance {
  readonly points: number;
  readonly tier: string;
  readonly status: string;
  /** Money one point is worth at checkout; 0 when no active program gives points a value. */
  readonly redemptionRate: number;
}

/** A customer's points (`GET /loyalty/points/:id`); null when they have no loyalty account. */
export async function loyaltyBalance(
  customerId: string,
  signal?: AbortSignal,
): Promise<LoyaltyBalance | null> {
  try {
    const res = unwrapData<Record<string, unknown> | null>(
      await erpRequest(`/api/v1/loyalty/points/${encodeURIComponent(customerId)}`, { signal }),
    );
    if (!res) return null;
    const rate = num(res['redemption_rate']);
    return {
      points: num(res['total_points']),
      tier: String(res['tier'] ?? ''),
      status: String(res['status'] ?? 'active')
        .trim()
        .toLowerCase(),
      // Sent as 0, or left out, when points cannot be redeemed: never a default.
      redemptionRate: rate > 0 ? rate : 0,
    };
  } catch (err) {
    if (err instanceof ErpApiError && (err.status === 404 || err.status === 403)) return null;
    throw err;
  }
}

/** Whether the server rejected `first_match` (deployed before this page added it). */
const FIRST_MATCH_UNSUPPORTED_KEY = 'erp:pos:first-match-unsupported';

function isFirstMatchSupported(): boolean {
  try {
    return (
      typeof sessionStorage === 'undefined' || !sessionStorage.getItem(FIRST_MATCH_UNSUPPORTED_KEY)
    );
  } catch {
    return true;
  }
}

/** What a scanned code is (`lookupBarcode`): a product, variant, customer, or gift card. */
export async function lookupCode(code: string, signal?: AbortSignal): Promise<unknown> {
  const barcode = code.trim();
  if (isFirstMatchSupported()) {
    try {
      return await callErpFunction<unknown>(
        'lookupBarcode',
        { barcode, first_match: true },
        signal,
      );
    } catch (err) {
      if (!(err instanceof ErpApiError && err.status === 400)) throw err;
    }
  }
  const found = await callErpFunction<unknown>('lookupBarcode', { barcode }, signal);
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.setItem(FIRST_MATCH_UNSUPPORTED_KEY, '1');
    }
  } catch {
    // Storage unavailable; retry probe on next call.
  }
  return found;
}

export interface TillTenders {
  readonly cash: boolean;
  readonly card: boolean;
  readonly storeCredit?: boolean | undefined;
  readonly accountCredit?: boolean | undefined;
  /** Offered only once the company turns them on in Settings → POS. */
  readonly mobilePayment?: boolean | undefined;
  readonly bankTransfer?: boolean | undefined;
  readonly check?: boolean | undefined;
  /** Gift cards are taken: the Gift cards app and the till's switch are on. */
  readonly giftCard?: boolean | undefined;
}

/**
 * The payment methods the company takes at the till (Settings → POS). Fails when
 * the server does not answer, so a till that lost its connection keeps the last answer.
 */
export async function acceptedTenders(
  registerId: string,
  signal?: AbortSignal,
): Promise<TillTenders> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getPosTerminalConfig',
    { register_id: registerId },
    signal,
  );
  const settings = asRecord(res?.['company_settings']);
  const accepted = asRecord(settings?.['accepted_tenders']);
  return {
    cash: accepted?.['cash'] !== false,
    card: accepted?.['card'] !== false,
    storeCredit: accepted?.['store_credit'] !== false,
    accountCredit: accepted?.['account_credit'] !== false,
    mobilePayment: accepted?.['mobile_payment'] === true,
    bankTransfer: accepted?.['bank_transfer'] === true,
    check: accepted?.['check'] === true,
  };
}

/** After how many idle minutes a register's own device locks; 0 when it sets no limit. */
export async function fetchIdleMinutes(registerId: string, signal?: AbortSignal): Promise<number> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getPosTerminalConfig',
    { register_id: registerId },
    signal,
  );
  const minutes = Number(asRecord(res?.['config'])?.['idle_timeout_minutes']);
  return Number.isFinite(minutes) && minutes > 0 ? minutes : 0;
}

export interface AppliedPromotionMatch {
  readonly promotion_id: string;
  readonly promotion_name: string;
  readonly type: string;
  readonly discount: number;
  readonly description?: string | undefined;
  readonly coupon_code?: string | undefined;
}

export interface PromotionsEvaluation {
  readonly appliedPromotions: readonly AppliedPromotionMatch[];
  readonly totalDiscount: number;
  /** Per request item, the promotions the server places on it. */
  readonly lineDiscounts: readonly number[];
}

/** Evaluates automatic & coupon-unlocked promotions for the current POS cart. */
export async function evaluateCartPromotions(
  input: {
    readonly customerId?: string | undefined;
    readonly total: number;
    readonly items: readonly {
      readonly productId: string;
      readonly variantId?: string | undefined;
      readonly quantity: number;
      readonly unitPrice: number;
    }[];
    readonly couponCode?: string | undefined;
  },
  signal?: AbortSignal,
): Promise<PromotionsEvaluation> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'applyPromotions',
    {
      channel: 'pos',
      ...(input.customerId ? { customer_id: input.customerId } : {}),
      total: input.total,
      items: input.items.map((item) => ({
        product_id: item.productId,
        variant_id: item.variantId ?? '',
        quantity: item.quantity,
        unit_price: item.unitPrice,
        line_total: item.quantity * item.unitPrice,
      })),
      coupons: input.couponCode?.trim() ? [input.couponCode.trim()] : [],
    },
    signal,
  );
  const rawPromos = Array.isArray(res?.['applied_promotions'])
    ? (res['applied_promotions'] as Record<string, unknown>[])
    : [];
  const appliedPromotions: AppliedPromotionMatch[] = rawPromos
    .filter((p) => !!p && typeof p === 'object' && typeof p['promotion_id'] === 'string')
    .map((p) => ({
      promotion_id: String(p['promotion_id']),
      promotion_name: String(p['promotion_name'] ?? ''),
      type: String(p['type'] ?? ''),
      discount: num(p['discount']),
      description: typeof p['description'] === 'string' ? p['description'] : undefined,
      ...(input.couponCode?.trim() ? { coupon_code: input.couponCode.trim() } : {}),
    }));
  const lineDiscounts = input.items.map(() => 0);
  for (const p of rawPromos) {
    const shares = Array.isArray(p?.['lines']) ? (p['lines'] as Record<string, unknown>[]) : [];
    for (const share of shares) {
      const at = Number(share?.['index']);
      if (Number.isInteger(at) && at >= 0 && at < lineDiscounts.length) {
        lineDiscounts[at] = (lineDiscounts[at] ?? 0) + num(share['discount']);
      }
    }
  }
  return {
    appliedPromotions,
    totalDiscount: num(res?.['total_discount']),
    lineDiscounts,
  };
}

export interface ReceiptHtml {
  readonly html: string;
  /** `original` or `copy` for a printed receipt; empty for a preview. */
  readonly kind: string;
  readonly copyNumber: number;
}

function receiptOf(res: Record<string, unknown> | null): ReceiptHtml {
  const html = typeof res?.['html'] === 'string' ? res['html'] : '';
  if (!html) throw new Error('The server returned no receipt.');
  return {
    html,
    kind: String(res?.['receipt_type'] ?? ''),
    copyNumber: num(res?.['copy_number']),
  };
}

/** A sale's receipt as the server renders it, without issuing a printed copy. */
export async function previewReceipt(
  saleId: string,
  signal?: AbortSignal,
  language?: string,
): Promise<ReceiptHtml> {
  return receiptOf(
    await callErpFunction<Record<string, unknown> | null>(
      'getSaleReceipt',
      { sale_id: saleId, ...(language && language !== 'en' ? { language } : {}) },
      signal,
    ),
  );
}

/** Issues a printed receipt: the first is the original, later ones are numbered copies. */
export async function printReceipt(saleId: string, language?: string): Promise<ReceiptHtml> {
  return receiptOf(
    await callErpFunction<Record<string, unknown> | null>('printSaleReceipt', {
      sale_id: saleId,
      ...(language && language !== 'en' ? { language } : {}),
    }),
  );
}

/** Emails a sale's rendered receipt to a customer address (`emailSaleReceipt`). */
export async function emailSaleReceipt(input: {
  readonly saleId: string;
  readonly to: string;
  readonly language?: string | undefined;
}): Promise<void> {
  await callErpFunction('emailSaleReceipt', {
    sale_id: input.saleId,
    to: input.to.trim(),
    ...(input.language ? { language: input.language } : {}),
  });
}
