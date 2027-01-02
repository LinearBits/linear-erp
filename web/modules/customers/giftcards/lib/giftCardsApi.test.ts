// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  request: vi.fn(),
  listEntities: vi.fn(),
  byId: vi.fn(),
  updateEntity: vi.fn(),
  loads: new Map<string, (signal: AbortSignal) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: mocks.request,
  fetchEntitiesById: mocks.byId,
  getEntity: vi.fn(),
  listEntities: mocks.listEntities,
  updateEntity: mocks.updateEntity,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) mocks.loads.set(key, load);
    return { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() };
  },
}));

import {
  cancelGiftCard,
  useGiftCardPage,
  recognizeGiftCardBreakage,
  replaceGiftCard,
  useCardLedger,
  useGiftCardFigures,
  withCustomerNames,
} from './giftCardsApi';

afterEach(() => {
  vi.clearAllMocks();
  mocks.loads.clear();
});

const entry = (n: number, card = 'g1') => ({
  id: `t${n}`,
  gift_card_id: card,
  transaction_type: 'REDEEM',
  amount: -1,
});

describe('card review', () => {
  it('sends the reviewed version when cancelling', async () => {
    await cancelGiftCard('g1', '2026-12-01T10:00:00Z');
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'GiftCard',
      'g1',
      { status: 'CANCELLED' },
      '2026-12-01T10:00:00Z',
    );
  });

  it('separates the two issue-date orders in the page cache', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 0 });
    renderHook(() => useGiftCardPage('ACTIVE', '', 1));
    renderHook(() => useGiftCardPage('ACTIVE', '', 1, 'issued_date'));
    expect(mocks.loads.size).toBe(2);
    for (const read of mocks.loads.values()) await read(new AbortController().signal);
    expect(mocks.listEntities).toHaveBeenNthCalledWith(
      1,
      'GiftCard',
      expect.objectContaining({ sort: '-issued_date', page: 2 }),
    );
    expect(mocks.listEntities).toHaveBeenNthCalledWith(
      2,
      'GiftCard',
      expect.objectContaining({ sort: 'issued_date', page: 2 }),
    );
  });
});

describe('useCardLedger', () => {
  it('reads every page of the card’s ledger, so its totals count every entry', async () => {
    const all = [...Array.from({ length: 230 }, (_, i) => entry(i)), entry(999, 'g10')];
    mocks.listEntities.mockImplementation(
      (_entity: string, query: { page: number; size: number }) =>
        Promise.resolve({
          items: all.slice((query.page - 1) * query.size, query.page * query.size),
          total: all.length,
        }),
    );
    renderHook(() => useCardLedger('g1'));
    const read = (await mocks.loads.get('entity:GiftCardTransaction:card:g1')?.(
      new AbortController().signal,
    )) as { rows: readonly { gift_card_id: string }[]; cards: Record<string, string> };
    expect(mocks.listEntities).toHaveBeenCalledTimes(2);
    expect(mocks.listEntities).toHaveBeenCalledWith(
      'GiftCardTransaction',
      expect.objectContaining({
        filter: { gift_card_id: 'g1' },
        page: 2,
        fields: expect.arrayContaining(['reference_id']),
      }),
    );
    expect(read.rows).toHaveLength(230);
    expect((read as { truncated?: boolean }).truncated).toBe(false);
    expect(read.rows.every((row) => row.gift_card_id === 'g1')).toBe(true);
    expect(read.cards).toEqual({});
    expect(mocks.byId).not.toHaveBeenCalled();
  });

  it('names the other card of a replacement by its number', async () => {
    mocks.listEntities.mockResolvedValue({
      items: [
        {
          id: 't1',
          gift_card_id: 'g1',
          transaction_type: 'VOID',
          reference_type: 'CARD_REPLACEMENT',
          reference_id: 'g2',
        },
      ],
      total: 1,
    });
    mocks.byId.mockResolvedValue([{ id: 'g2', card_number: 'GC-0002' }]);
    renderHook(() => useCardLedger('g1'));
    const read = (await mocks.loads.get('entity:GiftCardTransaction:card:g1')?.(
      new AbortController().signal,
    )) as { cards: Record<string, string> };
    expect(mocks.byId).toHaveBeenCalledWith('GiftCard', ['g2'], expect.any(AbortSignal));
    expect(read.cards).toEqual({ g2: 'GC-0002' });
  });
});

describe('replaceGiftCard', () => {
  it('posts the reason and returns the new card with its one-time PIN', async () => {
    mocks.request.mockResolvedValue({
      data: {
        id: 'g2',
        card_number: 'GC-0002',
        pin: '1234',
        balance: 20,
        replaced_id: 'g1',
        replaced_card_number: 'GC-0001',
      },
    });
    await expect(replaceGiftCard('g1', 'stolen')).resolves.toMatchObject({
      id: 'g2',
      cardNumber: 'GC-0002',
      pin: '1234',
      replacedCardNumber: 'GC-0001',
    });
    expect(mocks.request).toHaveBeenCalledWith('/api/v1/giftcards/replace/g1', {
      method: 'POST',
      body: { reason: 'stolen' },
    });
  });

  it('refuses an answer without the new card’s number', async () => {
    mocks.request.mockResolvedValue({ data: { id: 'g2' } });
    await expect(replaceGiftCard('g1', '')).rejects.toThrow(/did not return the new card/);
    expect(mocks.request).toHaveBeenCalledWith('/api/v1/giftcards/replace/g1', {
      method: 'POST',
      body: {},
    });
  });
});

describe('withCustomerNames', () => {
  it('names a card issued to a customer record by that customer', async () => {
    mocks.byId.mockResolvedValue([{ id: 'c1', full_name: 'Sara Hassan Trading' }]);
    const cards = await withCustomerNames([
      { id: 'g1', customer_id: 'c1' },
      { id: 'g2', customer_id: 'c2', customer_name: 'Walk-in' },
      { id: 'g3' },
    ]);
    expect(mocks.byId).toHaveBeenCalledWith('Customer', ['c1'], undefined, [
      'full_name',
      'email',
      'customer_number',
    ]);
    expect(cards.map((c) => c['customer_name'])).toEqual([
      'Sara Hassan Trading',
      'Walk-in',
      undefined,
    ]);
  });
});

describe('useGiftCardFigures', () => {
  it('takes what is still owed from the server, not a sum of the active cards', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 7 });
    mocks.request.mockResolvedValue({
      data: {
        currency: 'EGP',
        outstanding: 800,
        cards: 5,
        expired_value: 35,
        expired_cards: 2,
        recognized_value: 40,
        recognized_cards: 3,
        can_recognize_breakage: false,
      },
    });
    renderHook(() => useGiftCardFigures('2026-12-01'));
    const load = mocks.loads.get('entity:GiftCard:figures:2026-12-01');
    if (!load) throw new Error('no figures read');
    const figures = await load(new AbortController().signal);
    expect(mocks.request).toHaveBeenCalledWith('/api/v1/giftcards/outstanding', {
      signal: expect.any(AbortSignal),
    });
    expect(figures).toMatchObject({
      outstanding: 800,
      owedCards: 5,
      expiredValue: 35,
      expiredCards: 2,
      recognizedValue: 40,
      recognizedCards: 3,
      canRecognizeBreakage: false,
    });
  });
});

describe('the active card count', () => {
  it('leaves out the cards still marked active past their expiry, and only those', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 6 });
    mocks.request.mockResolvedValue({ data: { expired_cards: 3, lapsed_cards: 1 } });
    renderHook(() => useGiftCardFigures('2026-11-01'));
    const load = mocks.loads.get('entity:GiftCard:figures:2026-11-01');
    if (!load) throw new Error('no figures read');
    const figures = await load(new AbortController().signal);
    expect(figures.active).toBe(5);
    expect(figures.expiredCards).toBe(3);
  });
});

describe('recognizeGiftCardBreakage', () => {
  it('posts the run and returns what went to income', async () => {
    mocks.request.mockResolvedValue({
      data: { currency: 'EGP', cards: 2, amount: 35, failed: [] },
    });
    const review = { amount: 35, cards: 2, currency: 'EGP' };
    await expect(recognizeGiftCardBreakage(review)).resolves.toEqual({
      amount: 35,
      cards: 2,
      currency: 'EGP',
      failed: [],
    });
    expect(mocks.request).toHaveBeenCalledWith('/api/v1/giftcards/breakage/reviewed', {
      method: 'POST',
      body: review,
    });
  });
});
