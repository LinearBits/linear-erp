import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';
import { addDays, localDayOf, localIsoDay } from '@erp/kit/days';

/**
 * Gift cards (backend/erp/internal/modules/giftcards, linear-erp
 * `GiftCardsContent` + `giftCardFunding`). Value is added only against a
 * payment (cash into an open till's drawer, card, or bank) or a manager's
 * goodwill reason; the server enforces the same rules and that goodwill needs
 * a manager. Card statuses are stored upper-case.
 */

export const GIFT_CARD_STATUSES: readonly ErpFieldOption[] = [
  { value: 'ACTIVE', label: 'Active', tone: 'good' },
  { value: 'EXHAUSTED', label: 'Used up', tone: 'neutral' },
  { value: 'EXPIRED', label: 'Expired', tone: 'warn' },
  { value: 'CANCELLED', label: 'Cancelled', tone: 'bad' },
];

export const GIFT_CARD_TRANSACTION_TYPES: readonly ErpFieldOption[] = [
  { value: 'ISSUE', label: 'Issued', tone: 'good' },
  { value: 'LOAD', label: 'Topped up', tone: 'good' },
  { value: 'REDEEM', label: 'Redeemed', tone: 'accent' },
  { value: 'REFUND', label: 'Refunded', tone: 'warn' },
  { value: 'VOID', label: 'Voided', tone: 'bad' },
  { value: 'BREAKAGE', label: 'Expired balance taken to income', tone: 'warn' },
  { value: 'BREAKAGE_REVERSAL', label: 'Expired balance restored', tone: 'good' },
];

/** The option for an upper-case stored value, or a readable neutral stand-in for an unknown one. */
function optionFor(
  options: readonly ErpFieldOption[],
  value: unknown,
  emptyLabel: string,
): ErpFieldOption {
  const key = String(value ?? '').toUpperCase();
  return (
    options.find((option) => option.value === key) ?? {
      value: key,
      label: key ? key.charAt(0) + key.slice(1).toLowerCase() : emptyLabel,
      tone: 'neutral',
    }
  );
}

export function cardStatus(value: unknown): ErpFieldOption {
  return optionFor(GIFT_CARD_STATUSES, value, '—');
}

/**
 * A card's status as the till treats it: an active card whose expiry day has
 * passed is expired, though its stored status still says active.
 */
export function effectiveCardStatus(row: Record<string, unknown>, today = localIsoDay()): unknown {
  const status = row['status'];
  const upper = String(status ?? '').toUpperCase();
  if (upper !== 'ACTIVE' && upper !== 'EXHAUSTED') return status;
  const expires = localDayOf(row['expiry_date'] ?? row['expires_at']);
  return expires && expires < today ? 'EXPIRED' : status;
}

export function transactionType(value: unknown): ErpFieldOption {
  return optionFor(GIFT_CARD_TRANSACTION_TYPES, value, 'Entry');
}

/** The card's own currency, or the workspace's when the card has none. */
export function cardCurrency(card: ErpRecord, fallback: string | undefined): string | undefined {
  const own = card['currency'];
  return typeof own === 'string' && own ? own : fallback;
}

/** How much of the first value is left, from 0 to 1 (0 when it was issued empty). */
export function balanceShare(balance: number, initial: number): number {
  return initial > 0 ? Math.max(0, Math.min(1, balance / initial)) : 0;
}

/**
 * The balance meter's range: never below zero, and a card topped up past its
 * first value reaches its own balance, so the reading never exceeds the maximum.
 */
export function balanceMeter(
  balance: number,
  initial: number,
): { readonly now: number; readonly max: number } {
  const now = Math.max(0, balance);
  return { now, max: Math.max(initial, now) || 1 };
}

/** A plain `yyyy-mm-dd` day as that calendar day in every timezone; a timestamp as its local day. */
/**
 * A card's day (issued, expires) on the company's calendar: an expiry is kept
 * as the last instant of that day in the company's zone, which is the next
 * day in UTC for a company west of it.
 */
export function formatDay(value: unknown): string {
  return (typeof value === 'string' && formatDate(localDayOf(value) ?? value)) || '—';
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** Top up is offered on an active or used-up card; a PIN reset on any card not cancelled. */
export function canTopUp(card: ErpRecord): boolean {
  const status = String(effectiveCardStatus(card) ?? '').toUpperCase();
  return status === 'ACTIVE' || status === 'EXHAUSTED';
}

export function canResetPin(card: ErpRecord): boolean {
  const status = String(card['status'] ?? '').toUpperCase();
  return GIFT_CARD_STATUSES.some((option) => option.value === status) && status !== 'CANCELLED';
}

export function knownBalance(card: ErpRecord): number | null {
  const value = card['balance'];
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
  const amount = Number(value);
  return Number.isFinite(amount) && amount >= 0 ? amount : null;
}

const balanceOf = (card: ErpRecord) => knownBalance(card) ?? 0;

export function sameCardSnapshot(before: ErpRecord, after: ErpRecord): boolean {
  return [
    'id',
    'card_number',
    'balance',
    'status',
    'currency',
    'expiry_date',
    'customer_id',
    'updated_at',
  ].every((key) => before[key] === after[key]);
}

export function cardsOnPage(rows: readonly ErpRecord[], filter: string, today = localIsoDay()) {
  if (!filter) return rows;
  const limit = addDays(today, 7);
  return rows.filter((card) => {
    if (balanceOf(card) <= 0) return false;
    if (filter === 'funded') return true;
    const status = effectiveCardStatus(card, today);
    if (filter === 'expired') return status === 'EXPIRED';
    const expires = localDayOf(card['expiry_date']);
    return status === 'ACTIVE' && expires && expires >= today && expires <= limit;
  });
}

export function pageBalances(rows: readonly ErpRecord[], fallback: string | undefined) {
  const totals = new Map<string, number>();
  for (const card of rows) {
    const currency = cardCurrency(card, fallback)?.toUpperCase();
    const balance = knownBalance(card);
    if (!currency || balance === null) return null;
    const scale = 10 ** currencyDigits(currency);
    const units = (totals.get(currency) ?? 0) + Math.round(balance * scale);
    if (!Number.isSafeInteger(units)) return null;
    totals.set(currency, units);
  }
  return [...totals].map(([currency, units]) => ({
    currency,
    amount: units / 10 ** currencyDigits(currency),
  }));
}

/**
 * Cancel is offered only on a card with nothing left on it: cancelling one
 * that still holds money would strand the customer's value (the server
 * refuses it too). A card with money on it is replaced instead.
 */
export function canCancel(card: ErpRecord): boolean {
  return canResetPin(card) && knownBalance(card) === 0;
}

/** A lost, stolen, or damaged active card with money on it moves to a new card. */
export function canReplace(card: ErpRecord): boolean {
  return String(effectiveCardStatus(card) ?? '').toUpperCase() === 'ACTIVE' && balanceOf(card) > 0;
}

/** Why a card that still holds money is not offered a cancel, in plain words. */
export function keepsValueNote(card: ErpRecord, held: string): string | null {
  if (!canResetPin(card) || balanceOf(card) <= 0) return null;
  return canReplace(card)
    ? `This card still holds ${held}, so it can’t be cancelled: the customer would lose that money. If it was lost, stolen, or damaged, replace it and the balance moves to a new card.`
    : `This card still holds ${held}, so it can’t be cancelled: the customer would lose that money.`;
}

export const REPLACE_REASONS = [
  { value: 'lost', label: 'Lost' },
  { value: 'stolen', label: 'Stolen' },
  { value: 'damaged', label: 'Damaged' },
] as const;

export type ReplaceReason = (typeof REPLACE_REASONS)[number]['value'];

export type FundingMode = 'payment' | 'goodwill';
export type PaymentMethod = 'cash' | 'card' | 'bank';

export interface FundingForm {
  readonly amount: string;
  readonly mode: FundingMode;
  readonly method: PaymentMethod;
  readonly reference: string;
  readonly reason: string;
  /** The open till whose drawer takes the cash. */
  readonly sessionId: string;
}

export const EMPTY_FUNDING: FundingForm = {
  amount: '',
  mode: 'payment',
  method: 'cash',
  reference: '',
  reason: '',
  sessionId: '',
};

/** Fraction digits of `currency` (0 for JPY, 3 for KWD); 2 when unknown. */
export function currencyDigits(currency: string | undefined): number {
  if (!currency) return 2;
  try {
    return (
      new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions()
        .maximumFractionDigits ?? 2
    );
  } catch {
    return 2;
  }
}

/** A typed amount (`25`, `25.5`, `25,50`), or null when it is not one in `digits` decimals. */
export function parseAmount(raw: string, digits: number): number | null {
  const cleaned = raw.trim().replace(/\s/g, '').replace(',', '.');
  if (!/^\d+(\.\d+)?$/.test(cleaned)) return null;
  const [, fraction = ''] = cleaned.split('.');
  if (fraction.length > digits) return null;
  const n = Number(cleaned);
  return Number.isFinite(n) ? n : null;
}

/** The field a funding error belongs to. */
export type FundingField = 'amount' | 'reason' | 'sessionId';

export type FundingResult =
  | { readonly ok: true; readonly amount: number; readonly fields: Record<string, string> }
  | { readonly ok: false; readonly error: string; readonly field: FundingField };

/** The issue / top-up form holds something the viewer would lose by closing it. */
export function fundingDirty(form: FundingForm, customerId: string): boolean {
  return (
    customerId !== '' ||
    form.mode !== EMPTY_FUNDING.mode ||
    form.method !== EMPTY_FUNDING.method ||
    form.sessionId !== EMPTY_FUNDING.sessionId ||
    form.amount.trim() !== '' ||
    form.reference.trim() !== '' ||
    form.reason.trim() !== ''
  );
}

/** Validates the issue / top-up form into the request's funding fields. */
export function buildFunding(form: FundingForm, digits = 2): FundingResult {
  const amount = parseAmount(form.amount, digits);
  if (amount === null || amount <= 0) {
    return {
      ok: false,
      field: 'amount',
      error:
        digits === 0
          ? 'Enter an amount greater than zero, in whole units.'
          : `Enter an amount greater than zero, with up to ${digits} decimals.`,
    };
  }
  if (form.mode === 'goodwill') {
    const reason = form.reason.trim();
    if (!reason) {
      return { ok: false, field: 'reason', error: 'Value given as goodwill needs a reason.' };
    }
    return { ok: true, amount, fields: { funding: 'goodwill', reason } };
  }
  const reference = form.reference.trim();
  const sessionId = form.method === 'cash' ? form.sessionId.trim() : '';
  if (form.method === 'cash' && !sessionId) {
    return {
      ok: false,
      field: 'sessionId',
      error: 'Choose the open till whose drawer takes the cash.',
    };
  }
  return {
    ok: true,
    amount,
    fields: {
      funding: 'payment',
      payment_method: form.method,
      ...(reference ? { payment_reference: reference } : {}),
      ...(sessionId ? { session_id: sessionId } : {}),
    },
  };
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown) => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

export interface IssuedCard {
  readonly id: string;
  readonly cardNumber: string;
  /** Shown once; empty when the server withheld it (a retried issue). */
  readonly pin: string;
  readonly pinWithheld: boolean;
  readonly balance: number;
  readonly currency: string;
}

/** `POST /giftcards/issue` → the new card and its one-time PIN. */
export function parseIssued(raw: unknown): IssuedCard | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const cardNumber = text(row['card_number']);
  if (!cardNumber) return null;
  return {
    id: text(row['id']),
    cardNumber,
    pin: text(row['pin']),
    pinWithheld: row['pin_withheld'] === true,
    balance: num(row['balance']),
    currency: text(row['currency']),
  };
}

export interface CardBalance {
  readonly id: string;
  readonly cardNumber: string;
  readonly balance: number;
  readonly initial: number;
  readonly currency: string;
  readonly status: string;
  readonly expiresAt: string;
  readonly customerId: string;
}

/** `GET /giftcards/balance/{code}` → the card's standing. */
export function parseBalance(raw: unknown): CardBalance | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const cardNumber = text(row['card_number']);
  if (!cardNumber) return null;
  return {
    id: text(row['id']),
    cardNumber,
    balance: num(row['balance']),
    initial: num(row['initial_balance']),
    currency: text(row['currency']),
    status: text(row['status']).toUpperCase(),
    expiresAt: text(row['expires_at']) || text(row['expiry_date']),
    customerId: text(row['customer_id']),
  };
}

/**
 * `GET /giftcards/outstanding`: what the company still owes on its cards
 * (active cards with value left that have not expired, by the till's expiry
 * rule); the value left on expired cards, owed to no one but still in the gift
 * card liability until it is recognised as income; and what has been
 * recognised as income (breakage) so far.
 */
export interface OutstandingSummary {
  readonly outstanding: number;
  readonly cards: number;
  readonly expiredValue: number;
  readonly expiredCards: number;
  /** Expired cards with value whose status still says active. */
  readonly lapsedCards: number;
  readonly recognizedValue: number;
  readonly recognizedCards: number;
  readonly currency: string;
  readonly canRecognizeBreakage?: boolean | undefined;
}

export function parseOutstanding(raw: unknown): OutstandingSummary {
  const row = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const canRecognizeBreakage = row['can_recognize_breakage'];
  return {
    outstanding: num(row['outstanding']),
    cards: num(row['cards']),
    expiredValue: num(row['expired_value']),
    expiredCards: num(row['expired_cards']),
    lapsedCards: num(row['lapsed_cards']),
    recognizedValue: num(row['recognized_value']),
    recognizedCards: num(row['recognized_cards']),
    currency: text(row['currency']),
    ...(typeof canRecognizeBreakage === 'boolean' ? { canRecognizeBreakage } : {}),
  };
}

/**
 * `POST /giftcards/breakage`: what one run took to income, and the cards it
 * left as they were, with the reason.
 */
export interface BreakageResult {
  readonly amount: number;
  readonly cards: number;
  readonly currency: string;
  readonly failed: readonly { readonly cardNumber: string; readonly reason: string }[];
}

export function parseBreakage(raw: unknown): BreakageResult {
  const row = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  const failed = Array.isArray(row['failed']) ? (row['failed'] as unknown[]) : [];
  return {
    amount: num(row['amount']),
    cards: num(row['cards']),
    currency: text(row['currency']),
    failed: failed.map((entry) => {
      const f = entry && typeof entry === 'object' ? (entry as Record<string, unknown>) : {};
      return { cardNumber: text(f['card_number']), reason: text(f['reason']) };
    }),
  };
}

/** One key per dialog: a retry after a timeout reuses it, so value is never added twice. */
export function newRequestKey(prefix: string): string {
  const random =
    typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
  return `${prefix}-${random}`;
}

export interface LedgerSummary {
  /** Issued and topped up. */
  readonly loaded: number;
  readonly redeemed: number;
  readonly refunded: number;
  readonly voided: number;
  /** Taken to income when the card expired, less what was restored. */
  readonly expired: number;
}

/**
 * A card's ledger summed by what moved: value put on (issue, top up), spent
 * at the till, given back by a refund, taken off by a void, and taken to
 * income when the card expired (less what extending its expiry restored).
 * Amounts are read as sizes, whatever sign the server stored them with.
 */
export function ledgerSummary(rows: readonly ErpRecord[]): LedgerSummary {
  const scale = 10_000;
  const minor = { loaded: 0, redeemed: 0, refunded: 0, voided: 0, expired: 0 };
  for (const row of rows) {
    const units = Math.round(Math.abs(num(row['amount'])) * scale);
    switch (String(row['transaction_type'] ?? '').toUpperCase()) {
      case 'ISSUE':
      case 'LOAD':
        minor.loaded += units;
        break;
      case 'REDEEM':
        minor.redeemed += units;
        break;
      case 'REFUND':
        minor.refunded += units;
        break;
      case 'VOID':
        minor.voided += units;
        break;
      case 'BREAKAGE':
        minor.expired += units;
        break;
      case 'BREAKAGE_REVERSAL':
        minor.expired -= units;
        break;
    }
  }
  return {
    loaded: minor.loaded / scale,
    redeemed: minor.redeemed / scale,
    refunded: minor.refunded / scale,
    voided: minor.voided / scale,
    expired: minor.expired / scale,
  };
}

export interface ReplacedCard {
  /** The new card. */
  readonly id: string;
  readonly cardNumber: string;
  /** Shown once; never kept. */
  readonly pin: string;
  readonly balance: number;
  readonly replacedId: string;
  readonly replacedCardNumber: string;
}

/** `POST /giftcards/replace/{id}` → the new card, its one-time PIN, and the card it replaces. */
export function parseReplaced(raw: unknown): ReplacedCard | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const cardNumber = text(row['card_number']);
  if (!cardNumber) return null;
  return {
    id: text(row['id']),
    cardNumber,
    pin: text(row['pin']),
    balance: num(row['balance']),
    replacedId: text(row['replaced_id']),
    replacedCardNumber: text(row['replaced_card_number']),
  };
}

/**
 * The sale an entry belongs to: its `sale_id`, else, for a sale's own entry
 * (`reference_type` sale), the `reference_id` up to its first `:` (a charge is
 * `<sale>:<card>`, an issue `<sale>:<line>[:<unit>]`).
 */
export function saleIdOf(row: ErpRecord): string {
  const own = text(row['sale_id']);
  if (own) return own;
  if (text(row['reference_type']).toLowerCase() !== 'sale') return '';
  return (text(row['reference_id']).split(':')[0] ?? '').trim();
}

/**
 * The other card of a replacement: the void that emptied the old card points
 * at the new one, and the new card's issue points back at the old one.
 */
export function replacementOf(
  row: ErpRecord,
): { readonly cardId: string; readonly replacedBy: boolean } | null {
  if (text(row['reference_type']).toUpperCase() !== 'CARD_REPLACEMENT') return null;
  const cardId = text(row['reference_id']);
  if (!cardId) return null;
  return { cardId, replacedBy: text(row['transaction_type']).toUpperCase() === 'VOID' };
}

/** Signed from the card's side: value put on is positive, value taken off negative. */
export function signedAmount(row: ErpRecord): number {
  const amount = Math.abs(num(row['amount']));
  const type = String(row['transaction_type'] ?? '').toUpperCase();
  return type === 'REDEEM' || type === 'VOID' || type === 'BREAKAGE' ? -amount : amount;
}
