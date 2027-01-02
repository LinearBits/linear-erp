import { collectPages } from '@erp/kit/collectPages';
import { localDayStart } from '@erp/kit/days';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import {
  erpRequest,
  fetchEntitiesById,
  getEntity,
  listEntities,
  updateEntity,
} from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import {
  parseBalance,
  parseBreakage,
  parseIssued,
  parseOutstanding,
  parseReplaced,
  replacementOf,
  type BreakageResult,
  type CardBalance,
  type IssuedCard,
  type ReplacedCard,
  type ReplaceReason,
} from './giftCards';

/** The gift card routes (`/api/v1/giftcards/*`, backend/erp/internal/modules/giftcards/handlers/http). */

export const CARDS_PAGE_SIZE = 25;

const CARD_FIELDS = [
  'id',
  'card_number',
  'customer_id',
  'customer_name',
  'balance',
  'initial_balance',
  'currency',
  'status',
  'issued_date',
  'expiry_date',
  'issued_by',
  'notes',
  'created_at',
  'updated_at',
];

export interface GiftCardFigures {
  readonly total: number;
  /** Cards marked active whose expiry has not passed: the till still takes them. */
  readonly active: number;
  /** Owed on active cards with value left that have not expired (`GET /giftcards/outstanding`). */
  readonly outstanding: number;
  /** The cards the owed sum is on. */
  readonly owedCards: number;
  /** Left on expired cards: owed to no one, and not yet taken to income. */
  readonly expiredValue: number;
  readonly expiredCards: number;
  /** Taken to income from expired cards (breakage), less what was restored. */
  readonly recognizedValue: number;
  readonly recognizedCards: number;
  readonly canRecognizeBreakage?: boolean | undefined;
  readonly currency?: string;
  /** Cards issued since `monthStart`. */
  readonly fresh: number;
}

export async function readGiftCardOutstanding(signal?: AbortSignal) {
  const raw = await erpRequest('/api/v1/giftcards/outstanding', { signal });
  return parseOutstanding(unwrapData<unknown>(raw));
}

/** Every card, the active ones, what is still owed, and the cards issued since `monthStart`. */
export function useGiftCardFigures(monthStart: string) {
  return useErpResource(
    `entity:GiftCard:figures:${monthStart}`,
    async (signal): Promise<GiftCardFigures> => {
      const [all, active, owed, fresh] = await Promise.all([
        listEntities('GiftCard', { size: 1, fields: ['id'], signal }),
        listEntities('GiftCard', { filter: { status: 'ACTIVE' }, size: 1, fields: ['id'], signal }),
        readGiftCardOutstanding(signal),
        listEntities('GiftCard', {
          filter: { created_at: { $gte: localDayStart(monthStart) } },
          size: 1,
          fields: ['id'],
          signal,
        }),
      ]);
      return {
        total: all.total,
        // Cards past their expiry whose status still says active are not counted.
        active: Math.max(0, active.total - owed.lapsedCards),
        outstanding: owed.outstanding,
        owedCards: owed.cards,
        expiredValue: owed.expiredValue,
        expiredCards: owed.expiredCards,
        recognizedValue: owed.recognizedValue,
        recognizedCards: owed.recognizedCards,
        canRecognizeBreakage: owed.canRecognizeBreakage,
        ...(owed.currency ? { currency: owed.currency } : {}),
        fresh: fresh.total,
      };
    },
  );
}

/**
 * Cards issued to a customer record carry its id but no name of their own:
 * they show the customer's name.
 */
export async function withCustomerNames(
  cards: readonly ErpRecord[],
  signal?: AbortSignal,
): Promise<ErpRecord[]> {
  const unnamed = (card: ErpRecord) =>
    !String(card['customer_name'] ?? '').trim() && String(card['customer_id'] ?? '').trim();
  const ids = cards.filter(unnamed).map((card) => String(card['customer_id']).trim());
  if (ids.length === 0) return [...cards];
  const customers = await fetchEntitiesById('Customer', ids, signal, labelFields('Customer')).catch(
    () => [],
  );
  const names = new Map(customers.map((c) => [String(c.id), pickRecordLabel(c)]));
  return cards.map((card) => {
    const name = unnamed(card) ? names.get(String(card['customer_id']).trim()) : undefined;
    return name ? { ...card, customer_name: name } : card;
  });
}

/** One page of cards (newest issued first), narrowed by status and a number or customer search. */
export function useGiftCardPage(status: string, q: string, page: number, sort = '-issued_date') {
  return useErpResource(`entity:GiftCard:cards:${status}:${q}:${page}:${sort}`, async (signal) => {
    const result = await listEntities('GiftCard', {
      filter: status ? { status } : {},
      q: q || undefined,
      searchFields: ['card_number', 'customer_name'],
      sort,
      page: page + 1,
      size: CARDS_PAGE_SIZE,
      fields: CARD_FIELDS,
      signal,
    });
    return { ...result, items: await withCustomerNames(result.items, signal) };
  });
}

/** One card by id (a `?record=` link to a card outside the listed page). */
export function useGiftCard(cardId: string) {
  return useErpResource(cardId ? `entity:GiftCard:record:${cardId}` : null, async (signal) => {
    const card = await getEntity('GiftCard', cardId, signal);
    return (await withCustomerNames([card], signal))[0] ?? card;
  });
}

/**
 * A generic save to `CANCELLED`; a cancelled card cannot be redeemed, topped
 * up, or reactivated. The server refuses (409) a card that still holds money.
 */
export async function cancelGiftCard(cardId: string, expectedUpdatedAt?: string): Promise<void> {
  await updateEntity('GiftCard', cardId, { status: 'CANCELLED' }, expectedUpdatedAt);
}

/**
 * Sets a card's expiry (a calendar day, or none). Extending an expired card's
 * expiry makes it usable again; if its balance was taken to income, a manager
 * gets the balance back on it (the server reverses the breakage).
 */
export async function setGiftCardExpiry(
  cardId: string,
  day: string,
  expectedUpdatedAt?: string,
): Promise<ErpRecord> {
  return updateEntity('GiftCard', cardId, { expiry_date: day || null }, expectedUpdatedAt);
}

/**
 * A manager moves a lost, stolen, or damaged card's balance to a new card
 * (same currency, customer, and expiry); the old card is cancelled. The new
 * PIN is returned once.
 */
export async function replaceGiftCard(
  cardId: string,
  reason: ReplaceReason | '',
): Promise<ReplacedCard> {
  const raw = unwrapData<unknown>(
    await erpRequest(`/api/v1/giftcards/replace/${encodeURIComponent(cardId)}`, {
      method: 'POST',
      body: reason ? { reason } : {},
    }),
  );
  const card = parseReplaced(raw);
  if (!card) {
    throw new Error('The card was replaced, but the server did not return the new card’s number.');
  }
  return card;
}

/**
 * A manager recognises the value left on expired cards as income (gift card
 * breakage): each card is emptied with a ledger entry and its own journal.
 */
export async function recognizeGiftCardBreakage(review: {
  readonly currency: string;
  readonly cards: number;
  readonly amount: number;
}): Promise<BreakageResult> {
  return parseBreakage(
    unwrapData<unknown>(
      await erpRequest('/api/v1/giftcards/breakage/reviewed', { method: 'POST', body: review }),
    ),
  );
}

export async function issueGiftCard(body: {
  readonly amount: number;
  readonly customerId: string;
  readonly idempotencyKey: string;
  readonly fields: Record<string, string>;
}): Promise<IssuedCard> {
  const raw = unwrapData<unknown>(
    await erpRequest('/api/v1/giftcards/issue', {
      method: 'POST',
      body: {
        amount: body.amount,
        idempotency_key: body.idempotencyKey,
        ...(body.customerId ? { customer_id: body.customerId } : {}),
        ...body.fields,
      },
    }),
  );
  const card = parseIssued(raw);
  if (!card) throw new Error('The card was issued, but the server did not return its number.');
  return card;
}

/** Tops a card up; `requestKey` names this top-up, so a retry is applied once. */
export async function loadGiftCard(body: {
  readonly code: string;
  readonly amount: number;
  readonly requestKey: string;
  readonly fields: Record<string, string>;
}): Promise<number> {
  const raw = unwrapData<Record<string, unknown> | null>(
    await erpRequest(`/api/v1/giftcards/load/${encodeURIComponent(body.code)}`, {
      method: 'POST',
      body: {
        amount: body.amount,
        reference_type: 'MANUAL_TOPUP',
        reference_id: body.requestKey,
        ...body.fields,
      },
    }),
  );
  const balance = Number(raw?.['balance']);
  return Number.isFinite(balance) ? balance : 0;
}

/** A failure the server gave no words for keeps the balance check's own. */
function withMessage(err: unknown, message: string): unknown {
  if (err instanceof Error && err.message) return err;
  const status = (err as { status?: unknown } | null)?.status;
  return Object.assign(new Error(message), typeof status === 'number' ? { status } : {});
}

async function checkBalance(code: string, signal: AbortSignal): Promise<CardBalance> {
  let raw: unknown;
  try {
    raw = unwrapData<unknown>(
      await erpRequest(`/api/v1/giftcards/balance/${encodeURIComponent(code)}`, { signal }),
    );
  } catch (err) {
    throw withMessage(err, 'That card could not be checked.');
  }
  const card = parseBalance(raw);
  if (!card) throw new Error('No gift card has that number.');
  return card;
}

/**
 * A card's standing by its number. Each `attempt` reads afresh (a balance may
 * have been spent at a till since), and any card write here re-reads it.
 */
export function useBalanceCheck(code: string, attempt: number) {
  return useErpResource(code ? `giftcards:balance:${attempt}:${code}` : null, (signal) =>
    checkBalance(code, signal),
  );
}

/** A manager's PIN reset; the new PIN is returned once. */
export async function resetGiftCardPin(cardId: string): Promise<string> {
  const raw = unwrapData<Record<string, unknown> | null>(
    await erpRequest(`/api/v1/giftcards/reset-pin/${encodeURIComponent(cardId)}`, {
      method: 'POST',
      body: {},
    }),
  );
  const pin = typeof raw?.['pin'] === 'string' ? raw['pin'] : '';
  if (!pin) throw new Error('The PIN was reset, but the server did not return it.');
  return pin;
}

/** Open tills, for cash taken into a drawer. */
export function useOpenDrawers(enabled: boolean) {
  return useErpResource(enabled ? 'entity:CashierSession:giftcard-drawers' : null, (signal) =>
    listEntities('CashierSession', {
      filter: { status: 'open' },
      sort: '-opened_at',
      size: 50,
      fields: ['id', 'session_number', 'register_name', 'cashier_name'],
      signal,
    }),
  );
}

export function invalidateGiftCards(): void {
  invalidateErpResources('entity:GiftCard:');
  invalidateErpResources('entity:GiftCardTransaction:');
  invalidateErpResources('giftcards:');
}

const LEDGER_FIELDS = [
  'id',
  'gift_card_id',
  'transaction_type',
  'amount',
  'balance_after',
  'reference_type',
  'reference_id',
  'sale_id',
  'description',
  'created_at',
];

/** The card numbers of the cards a ledger's replacement entries point at, by id. */
async function replacementNumbers(
  rows: readonly ErpRecord[],
  signal: AbortSignal,
): Promise<Readonly<Record<string, string>>> {
  const ids = [...new Set(rows.flatMap((row) => replacementOf(row)?.cardId ?? []))];
  if (ids.length === 0) return {};
  const cards = await fetchEntitiesById('GiftCard', ids, signal).catch(() => []);
  const out: Record<string, string> = {};
  for (const card of cards) {
    const number = card['card_number'];
    if (typeof card.id === 'string' && typeof number === 'string' && number) out[card.id] = number;
  }
  return out;
}

/**
 * One card's whole ledger, newest first, so its totals count every entry.
 * The ledger cannot be filtered by card on the server (`gift_card_id` is not
 * an indexed filter), so it is searched by the card's id, every page is read,
 * and only that card's rows are kept. `cards` names the other card of a
 * replacement.
 */
export function useCardLedger(cardId: string) {
  return useErpResource(
    cardId ? `entity:GiftCardTransaction:card:${cardId}` : null,
    async (signal) => {
      const read = await collectPages(
        (page, size) =>
          listEntities('GiftCardTransaction', {
            filter: { gift_card_id: cardId },
            sort: '-created_at',
            page,
            size,
            fields: LEDGER_FIELDS,
            signal,
          }),
        { maxPages: Infinity },
      );
      const rows = read.items.filter((row) => row['gift_card_id'] === cardId);
      return { rows, cards: await replacementNumbers(rows, signal), truncated: read.truncated };
    },
  );
}
