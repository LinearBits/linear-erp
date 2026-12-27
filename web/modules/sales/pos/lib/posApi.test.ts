import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  acceptedTenders,
  closeTill,
  evaluateCartPromotions,
  fetchTillSummary,
  giftCardBalance,
  giftCardsOnSale,
  lookupCode,
  loyaltyBalance,
  verifyGiftCard,
} from './posApi';

const api = vi.hoisted(() => ({ call: vi.fn(), request: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call, erpRequest: api.request }));

beforeEach(() => {
  api.call.mockReset();
  api.request.mockReset();
});

describe('lookupCode', () => {
  it('asks for the first match only, and does without it on a server that refuses the field', async () => {
    const found = { matches: [{ entityType: 'product', entityId: 'p1' }] };
    api.call.mockResolvedValueOnce(found);
    await expect(lookupCode(' 622 ')).resolves.toEqual(found);
    expect(api.call.mock.calls[0]?.[1]).toEqual({ barcode: '622', first_match: true });

    api.call.mockRejectedValueOnce(new ErpApiError('Service unavailable', 503));
    await expect(lookupCode('622')).rejects.toThrow('Service unavailable');
    expect(api.call).toHaveBeenCalledTimes(2);

    // A code refused either way says nothing about the field.
    api.call.mockRejectedValue(new ErpApiError('invalid payload', 400));
    await expect(lookupCode('622')).rejects.toThrow('invalid payload');
    expect(api.call).toHaveBeenCalledTimes(4);

    api.call
      .mockReset()
      .mockRejectedValueOnce(new ErpApiError('invalid payload', 400))
      .mockResolvedValue(found);
    await expect(lookupCode('622')).resolves.toEqual(found);
    await expect(lookupCode('623')).resolves.toEqual(found);
    expect(api.call.mock.calls.map(([, body]) => body as unknown)).toEqual([
      { barcode: '622', first_match: true },
      { barcode: '622' },
      { barcode: '623' },
    ]);
  });
});

describe('acceptedTenders', () => {
  it('fails with no connection, so the till keeps the ways to pay it already knew', async () => {
    api.call.mockResolvedValueOnce({
      company_settings: { accepted_tenders: { mobile_payment: true, card: false } },
    });
    expect(await acceptedTenders('r-1')).toMatchObject({ mobilePayment: true, card: false });
    api.call.mockRejectedValueOnce(new ErpApiError('no connection', 0));
    await expect(acceptedTenders('r-1')).rejects.toThrow('no connection');
  });
});

describe('fetchTillSummary', () => {
  it('reads the figures a blind close leaves out as unknown, not as zero', async () => {
    api.call.mockResolvedValueOnce({
      summary: { opening_balance: 100, cash_in: 5, cash_out: 0, total_transactions: 3 },
    });
    expect(await fetchTillSummary('session-1')).toEqual({
      byTender: null,
      otherPayments: {},
      expectedCash: null,
      openingBalance: 100,
      totalSales: null,
      totalTax: null,
      totalRefunds: null,
      totalCash: null,
      totalCard: null,
      cashIn: 5,
      cashOut: 0,
      transactions: 3,
      lateSales: { count: 0, total: 0 },
      lateReturns: { count: 0, total: 0 },
    });
  });

  it('reads what was synced after a force-close', async () => {
    api.call.mockResolvedValueOnce({
      summary: {
        opening_balance: 100,
        late_sales_summary: { count: 2, total: 75, by_tender: { cash: 25, card: 50 } },
        late_returns_summary: { count: 1, total: 7, by_tender: { cash: 7 } },
      },
    });
    expect(await fetchTillSummary('session-1')).toMatchObject({
      lateSales: { count: 2, total: 75 },
      lateReturns: { count: 1, total: 7 },
    });
  });

  it('keeps a real zero as zero', async () => {
    api.call.mockResolvedValueOnce({
      summary: {
        opening_balance: 100,
        expected_cash: 100,
        total_sales: 0,
        total_tax: 0,
        total_refunds: 0,
        total_cash: 0,
        total_card: 0,
      },
    });
    expect(await fetchTillSummary('session-1')).toMatchObject({
      expectedCash: 100,
      totalSales: 0,
      totalTax: 0,
      totalRefunds: 0,
      totalCash: 0,
      totalCard: 0,
    });
  });
});

describe('closeTill', () => {
  const count = { sessionId: 's1', counted: 645, notes: ' Shift over ', recountConfirmed: false };

  it('closes one’s own till with its count', async () => {
    await closeTill({ ...count, forColleague: false, approvalToken: 'tok' });
    expect(api.call).toHaveBeenCalledWith('sessionOperations', {
      action: 'close_session',
      session_id: 's1',
      session_update: { closing_balance: 645, notes: 'Shift over' },
      approval_token: 'tok',
    });
  });

  it('closes a colleague’s in the supervisor’s own name, with the same count', async () => {
    await closeTill({ ...count, forColleague: true });
    expect(api.call).toHaveBeenCalledWith('sessionOperations', {
      action: 'force_close_session',
      session_id: 's1',
      updates: {
        closing_balance: 645,
        notes: 'Shift over',
        status: 'force_closed',
        close_reason: 'closed_for_cashier',
      },
    });
  });

  it('sends the second count and an approval for either till, and reads the warning back', async () => {
    api.call.mockResolvedValue({ session: { id: 's1' }, warning: 'Short twice this week' });
    for (const forColleague of [false, true]) {
      await expect(
        closeTill({ ...count, forColleague, recountConfirmed: true, approvalToken: 'tok' }),
      ).resolves.toBe('Short twice this week');
      expect(api.call.mock.lastCall?.[1]).toMatchObject({
        recount_confirmed: true,
        approval_token: 'tok',
      });
    }
    api.call.mockResolvedValue({ session: { id: 's1' } });
    await expect(closeTill({ ...count, forColleague: false })).resolves.toBe('');
  });
});

describe('gift card lookups', () => {
  it('trims and upper-cases a typed or scanned number before the PIN check', async () => {
    api.request.mockResolvedValueOnce({
      data: { id: 'c1', card_number: 'GC-12AB', balance: 40, redemption_token: 'tok' },
    });
    const card = await verifyGiftCard('  gc-12ab ', ' 1234 ');
    expect(api.request).toHaveBeenCalledWith('/api/v1/giftcards/verify', {
      method: 'POST',
      body: { code: 'GC-12AB', pin: '1234' },
    });
    expect(card).toMatchObject({ id: 'c1', code: 'GC-12AB', balance: 40 });
  });

  it('looks a card up by its upper-case number to top it up, and reads no card as null', async () => {
    api.request.mockResolvedValueOnce({
      card_number: 'GC 9/A',
      balance: 12.5,
      currency: 'USD',
      status: 'ACTIVE',
    });
    expect(await giftCardBalance(' gc 9/a')).toEqual({
      code: 'GC 9/A',
      balance: 12.5,
      currency: 'USD',
      status: 'active',
    });
    expect(api.request.mock.calls[0]?.[0]).toBe('/api/v1/giftcards/balance/GC%209%2FA');
    api.request.mockRejectedValueOnce(new ErpApiError('not found', 404));
    expect(await giftCardBalance('nope')).toBeNull();
    api.request.mockRejectedValueOnce(new ErpApiError('forbidden', 403));
    await expect(giftCardBalance('GC-1')).rejects.toThrow('forbidden');
  });

  it('hides the gift card sale only when the company switched gift cards off', async () => {
    api.call.mockResolvedValueOnce({ gift_cards: false });
    expect(await giftCardsOnSale()).toBe(false);
    api.call.mockResolvedValueOnce({ gift_cards: true });
    expect(await giftCardsOnSale()).toBe(true);
    api.call.mockRejectedValueOnce(new Error('forbidden'));
    expect(await giftCardsOnSale()).toBe(true);
  });
});

describe('loyaltyBalance', () => {
  it("keeps the server's redemption rate, and 0 when no program gives points a value", async () => {
    api.request.mockResolvedValueOnce({
      total_points: 500,
      tier: 'Gold',
      status: 'active',
      redemption_rate: 0.02,
    });
    expect(await loyaltyBalance('cust-1')).toMatchObject({ points: 500, redemptionRate: 0.02 });
    api.request.mockResolvedValueOnce({ total_points: 500, status: 'active', redemption_rate: 0 });
    expect(await loyaltyBalance('cust-1')).toMatchObject({ redemptionRate: 0 });
    // The server leaves a zero rate out: still no value, never a 0.01 default.
    api.request.mockResolvedValueOnce({ total_points: 500, status: 'active' });
    expect(await loyaltyBalance('cust-1')).toMatchObject({ redemptionRate: 0 });
  });
});

describe('evaluateCartPromotions', () => {
  it('reads how much of the promotions the server places on each line', async () => {
    api.call.mockResolvedValueOnce({
      total_discount: 47,
      applied_promotions: [
        {
          promotion_id: 'feet',
          discount: 7,
          lines: [
            { index: 0, discount: 6 },
            { index: 2, discount: 1 },
          ],
        },
        {
          promotion_id: 'shirts',
          discount: 40,
          lines: [
            { index: 1, discount: 40 },
            { index: 9, discount: 5 },
          ],
        },
      ],
    });
    const res = await evaluateCartPromotions({
      total: 150,
      items: [
        { productId: 'shoes', quantity: 1, unitPrice: 60 },
        { productId: 'shirt', quantity: 2, unitPrice: 40 },
        { productId: 'socks', quantity: 1, unitPrice: 10 },
      ],
    });
    expect(res.lineDiscounts).toEqual([6, 40, 1]);
    expect(res.totalDiscount).toBe(47);
  });
});
