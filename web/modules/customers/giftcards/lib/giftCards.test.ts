import { afterEach, describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import {
  balanceMeter,
  balanceShare,
  buildFunding,
  canCancel,
  canReplace,
  canTopUp,
  cardCurrency,
  cardStatus,
  cardsOnPage,
  pageBalances,
  effectiveCardStatus,
  currencyDigits,
  EMPTY_FUNDING,
  errorText,
  formatDay,
  fundingDirty,
  keepsValueNote,
  ledgerSummary,
  parseAmount,
  parseBalance,
  parseBreakage,
  parseIssued,
  parseOutstanding,
  parseReplaced,
  replacementOf,
  saleIdOf,
  signedAmount,
  transactionType,
} from './giftCards';

describe('gift card review', () => {
  it('counts only funded cards expiring today through the next seven days', () => {
    const days = ['2026-12-29', '2026-12-30', '2027-01-06', '2027-01-07'];
    const rows = days.map((expiry_date) => ({ status: 'ACTIVE', balance: 10, expiry_date }));
    expect(cardsOnPage(rows, 'expiring', '2026-12-30')).toEqual(rows.slice(1, 3));
    expect(cardsOnPage(rows, 'expired', '2026-12-30')).toEqual(rows.slice(0, 1));
  });

  it('keeps currencies separate and withholds figures for missing balances', () => {
    const rows = [{ currency: 'KWD', balance: 1.235 }, { balance: 0.1 }, { balance: 0.2 }];
    expect(pageBalances(rows, 'USD')).toEqual([
      { currency: 'KWD', amount: 1.235 },
      { currency: 'USD', amount: 0.3 },
    ]);
    expect(pageBalances([{}], 'USD')).toBeNull();
    expect(canCancel({ status: 'ACTIVE', balance: null })).toBe(false);
    expect(canCancel({ status: 'ACTIVE', balance: '' })).toBe(false);
  });
});

describe('gift card funding', () => {
  it('takes a cash payment into an open till', () => {
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '50', sessionId: 'sess-1' })).toEqual({
      ok: true,
      amount: 50,
      fields: { funding: 'payment', payment_method: 'cash', session_id: 'sess-1' },
    });
  });

  it('refuses cash without a till, and keeps the till off card and bank payments', () => {
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '50' }).ok).toBe(false);
    expect(
      buildFunding({
        ...EMPTY_FUNDING,
        amount: '50',
        method: 'card',
        reference: ' 4242 ',
        sessionId: 'sess-1',
      }),
    ).toEqual({
      ok: true,
      amount: 50,
      fields: { funding: 'payment', payment_method: 'card', payment_reference: '4242' },
    });
  });

  it('needs a reason for goodwill value', () => {
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '10', mode: 'goodwill' }).ok).toBe(false);
    expect(
      buildFunding({ ...EMPTY_FUNDING, amount: '10', mode: 'goodwill', reason: 'Late delivery' }),
    ).toEqual({ ok: true, amount: 10, fields: { funding: 'goodwill', reason: 'Late delivery' } });
  });

  it('names the field each refusal belongs to', () => {
    expect(buildFunding({ ...EMPTY_FUNDING, amount: 'abc' })).toMatchObject({
      ok: false,
      field: 'amount',
    });
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '5' })).toMatchObject({
      ok: false,
      field: 'sessionId',
    });
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '5', mode: 'goodwill' })).toMatchObject({
      ok: false,
      field: 'reason',
    });
  });

  it('counts the form as changed only once something was entered or switched', () => {
    expect(fundingDirty(EMPTY_FUNDING, '')).toBe(false);
    expect(fundingDirty({ ...EMPTY_FUNDING, amount: '  ' }, '')).toBe(false);
    expect(fundingDirty({ ...EMPTY_FUNDING, amount: '10' }, '')).toBe(true);
    expect(fundingDirty({ ...EMPTY_FUNDING, mode: 'goodwill' }, '')).toBe(true);
    expect(fundingDirty(EMPTY_FUNDING, 'cust-1')).toBe(true);
  });

  it('refuses amounts that are not positive or carry too many decimals', () => {
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '0', sessionId: 's' }).ok).toBe(false);
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '-5', sessionId: 's' }).ok).toBe(false);
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '1.005', sessionId: 's' }, 2).ok).toBe(false);
    expect(buildFunding({ ...EMPTY_FUNDING, amount: '1.005', sessionId: 's' }, 3).ok).toBe(true);
    expect(parseAmount('12,50', 2)).toBe(12.5);
    expect(parseAmount('12.5.0', 2)).toBeNull();
  });

  it('reads currency decimals', () => {
    expect(currencyDigits('USD')).toBe(2);
    expect(currencyDigits('JPY')).toBe(0);
    expect(currencyDigits('KWD')).toBe(3);
    expect(currencyDigits('nope')).toBe(2);
    expect(currencyDigits(undefined)).toBe(2);
  });
});

describe('gift card reads', () => {
  it('reads an issued card and its one-time PIN', () => {
    expect(
      parseIssued({ id: 'g1', card_number: 'GC-0001', pin: '1234', balance: 50, currency: 'EGP' }),
    ).toEqual({
      id: 'g1',
      cardNumber: 'GC-0001',
      pin: '1234',
      pinWithheld: false,
      balance: 50,
      currency: 'EGP',
    });
    expect(parseIssued({ card_number: 'GC-1', pin_withheld: true })?.pinWithheld).toBe(true);
    expect(parseIssued({})).toBeNull();
  });

  it('reads a balance check', () => {
    expect(
      parseBalance({
        id: 'g1',
        card_number: 'GC-0001',
        balance: 12.5,
        initial_balance: 50,
        status: 'active',
        expires_at: '2027-01-01T00:00:00Z',
      }),
    ).toMatchObject({
      balance: 12.5,
      initial: 50,
      status: 'ACTIVE',
      expiresAt: '2027-01-01T00:00:00Z',
    });
    expect(parseBalance(null)).toBeNull();
  });

  it('labels statuses and gates top ups', () => {
    expect(cardStatus('exhausted').label).toBe('Used up');
    expect(cardStatus('FROZEN').label).toBe('Frozen');
    expect(canTopUp({ status: 'EXHAUSTED' })).toBe(true);
    expect(canTopUp({ status: 'CANCELLED' })).toBe(false);
  });

  it('offers cancel only on an empty card and a replacement on an active one with money', () => {
    expect(canCancel({ status: 'ACTIVE', balance: 0 })).toBe(true);
    expect(canCancel({ status: 'EXHAUSTED', balance: '0' })).toBe(true);
    expect(canCancel({ status: 'ACTIVE', balance: 20 })).toBe(false);
    expect(canCancel({ status: 'EXPIRED', balance: 5 })).toBe(false);
    expect(canCancel({ status: 'CANCELLED', balance: 0 })).toBe(false);
    expect(canReplace({ status: 'active', balance: '20' })).toBe(true);
    expect(canReplace({ status: 'ACTIVE', balance: 0 })).toBe(false);
    expect(canReplace({ status: 'EXPIRED', balance: 5 })).toBe(false);
  });

  it('says plainly why a card that holds money is not cancelled', () => {
    expect(keepsValueNote({ status: 'ACTIVE', balance: 20 }, '$20.00')).toBe(
      'This card still holds $20.00, so it can’t be cancelled: the customer would lose that money. If it was lost, stolen, or damaged, replace it and the balance moves to a new card.',
    );
    expect(keepsValueNote({ status: 'EXPIRED', balance: 5 }, '$5.00')).toBe(
      'This card still holds $5.00, so it can’t be cancelled: the customer would lose that money.',
    );
    expect(keepsValueNote({ status: 'ACTIVE', balance: 0 }, '$0.00')).toBeNull();
    expect(keepsValueNote({ status: 'CANCELLED', balance: 5 }, '$5.00')).toBeNull();
  });

  it('reads a replacement and its one-time PIN', () => {
    expect(
      parseReplaced({
        id: 'g2',
        card_number: 'GC-0002',
        pin: '4321',
        balance: '20',
        replaced_id: 'g1',
        replaced_card_number: 'GC-0001',
      }),
    ).toEqual({
      id: 'g2',
      cardNumber: 'GC-0002',
      pin: '4321',
      balance: 20,
      replacedId: 'g1',
      replacedCardNumber: 'GC-0001',
    });
    expect(parseReplaced({ id: 'g2', code: 'GC-0002' })).toBeNull();
    expect(parseReplaced(null)).toBeNull();
  });

  it('reads what is still owed apart from the value left on expired cards', () => {
    expect(
      parseOutstanding({
        currency: 'EGP',
        outstanding: '800.5',
        cards: 5,
        expired_value: 35,
        expired_cards: 2,
        lapsed_cards: 1,
        recognized_value: '12.5',
        recognized_cards: 1,
      }),
    ).toEqual({
      outstanding: 800.5,
      cards: 5,
      expiredValue: 35,
      expiredCards: 2,
      lapsedCards: 1,
      recognizedValue: 12.5,
      recognizedCards: 1,
      currency: 'EGP',
    });
    expect(parseOutstanding(null)).toEqual({
      outstanding: 0,
      cards: 0,
      expiredValue: 0,
      expiredCards: 0,
      lapsedCards: 0,
      recognizedValue: 0,
      recognizedCards: 0,
      currency: '',
    });
  });

  it('preserves an explicit breakage capability and accepts older summaries', () => {
    expect(parseOutstanding({ can_recognize_breakage: true }).canRecognizeBreakage).toBe(true);
    expect(parseOutstanding({ can_recognize_breakage: false }).canRecognizeBreakage).toBe(false);
    expect(parseOutstanding({}).canRecognizeBreakage).toBeUndefined();
  });

  it('reads a breakage run: what went to income and the cards it left', () => {
    expect(
      parseBreakage({
        currency: 'EGP',
        cards: 2,
        amount: 35,
        failed: [{ card_id: 'g3', card_number: '****0003', reason: 'period closed' }],
      }),
    ).toEqual({
      amount: 35,
      cards: 2,
      currency: 'EGP',
      failed: [{ cardNumber: '****0003', reason: 'period closed' }],
    });
    expect(parseBreakage(null)).toEqual({ amount: 0, cards: 0, currency: '', failed: [] });
  });
});

describe('gift card ledger', () => {
  it('sums a card’s ledger by kind and signs amounts from the card’s side', () => {
    const rows = [
      { transaction_type: 'ISSUE', amount: 50 },
      { transaction_type: 'LOAD', amount: 25 },
      { transaction_type: 'REDEEM', amount: -30 },
      { transaction_type: 'REFUND', amount: 5 },
      { transaction_type: 'VOID', amount: 10 },
    ];
    expect(ledgerSummary(rows)).toEqual({
      loaded: 75,
      redeemed: 30,
      refunded: 5,
      voided: 10,
      expired: 0,
    });
    expect(signedAmount(rows[2]!)).toBe(-30);
    expect(signedAmount(rows[1]!)).toBe(25);
  });

  it('counts value taken to income at expiry, less what extending the expiry restored', () => {
    const rows = [
      { transaction_type: 'ISSUE', amount: 50 },
      { transaction_type: 'BREAKAGE', amount: -20 },
      { transaction_type: 'BREAKAGE_REVERSAL', amount: 20 },
      { transaction_type: 'BREAKAGE', amount: -15 },
    ];
    expect(ledgerSummary(rows).expired).toBe(15);
    expect(
      ledgerSummary([
        { transaction_type: 'BREAKAGE', amount: -0.1 },
        { transaction_type: 'BREAKAGE', amount: -0.2 },
        { transaction_type: 'BREAKAGE_REVERSAL', amount: 0.3 },
      ]).expired,
    ).toBe(0);
    expect(signedAmount(rows[1]!)).toBe(-20);
    expect(signedAmount(rows[2]!)).toBe(20);
    expect(transactionType('BREAKAGE').label).toBe('Expired balance taken to income');
    expect(transactionType('breakage_reversal').label).toBe('Expired balance restored');
  });

  it('finds an entry’s sale by its own id, or by the sale reference before the first colon', () => {
    expect(saleIdOf({ sale_id: 's1', reference_type: 'SALE', reference_id: 's9:g1' })).toBe('s1');
    expect(saleIdOf({ reference_type: 'SALE', reference_id: 's2:g1' })).toBe('s2');
    expect(saleIdOf({ reference_type: 'sale', reference_id: 's3:2:1' })).toBe('s3');
    expect(saleIdOf({ reference_type: 'Sale', reference_id: 's4' })).toBe('s4');
    expect(saleIdOf({ reference_type: 'MANUAL_TOPUP', reference_id: 'topup-1' })).toBe('');
    expect(saleIdOf({ reference_type: 'SALE' })).toBe('');
  });

  it('points a replacement entry at the other card', () => {
    expect(
      replacementOf({
        transaction_type: 'VOID',
        reference_type: 'CARD_REPLACEMENT',
        reference_id: 'g2',
      }),
    ).toEqual({ cardId: 'g2', replacedBy: true });
    expect(
      replacementOf({
        transaction_type: 'ISSUE',
        reference_type: 'card_replacement',
        reference_id: 'g1',
      }),
    ).toEqual({ cardId: 'g1', replacedBy: false });
    expect(replacementOf({ transaction_type: 'VOID', reference_type: 'SALE' })).toBeNull();
  });
});

describe('gift card display helpers', () => {
  it('labels ledger entries, with a readable stand-in for unknown kinds', () => {
    expect(transactionType('load')).toMatchObject({ label: 'Topped up', tone: 'good' });
    expect(transactionType('ADJUST')).toEqual({
      value: 'ADJUST',
      label: 'Adjust',
      tone: 'neutral',
    });
    expect(transactionType(null).label).toBe('Entry');
    expect(cardStatus(undefined).label).toBe('—');
  });

  it('prefers the card’s own currency and falls back to the workspace’s', () => {
    expect(cardCurrency({ currency: 'EUR' }, 'USD')).toBe('EUR');
    expect(cardCurrency({ currency: '' }, 'USD')).toBe('USD');
    expect(cardCurrency({}, undefined)).toBeUndefined();
  });

  it('measures the balance left against the first value, clamped to 0–1', () => {
    expect(balanceShare(25, 100)).toBe(0.25);
    expect(balanceShare(150, 100)).toBe(1);
    expect(balanceShare(-5, 100)).toBe(0);
    expect(balanceShare(10, 0)).toBe(0);
  });

  it('keeps the balance meter’s reading within its range', () => {
    expect(balanceMeter(25, 100)).toEqual({ now: 25, max: 100 });
    expect(balanceMeter(150, 100)).toEqual({ now: 150, max: 150 });
    expect(balanceMeter(-5, 100)).toEqual({ now: 0, max: 100 });
    expect(balanceMeter(0, 0)).toEqual({ now: 0, max: 1 });
  });

  it('formats days and errors with safe fallbacks', () => {
    expect(formatDay('')).toBe('—');
    expect(formatDay('not a date')).toBe('—');
    expect(formatDay('2026-03-04')).not.toBe('—');
    expect(errorText(new Error('Card frozen'), 'Failed')).toBe('Card frozen');
    expect(errorText('nope', 'Failed')).toBe('Failed');
  });

  it('shows a plain day as that calendar day whatever the timezone', () => {
    const utcDay = new Intl.DateTimeFormat(undefined, { timeZone: 'UTC', dateStyle: 'medium' });
    expect(formatDay('2026-03-04')).toBe(utcDay.format(Date.UTC(2026, 2, 4)));
    expect(formatDay('2026-03-04T10:30:00')).toBe(
      new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(
        new Date('2026-03-04T10:30:00'),
      ),
    );
  });
});

describe('effectiveCardStatus', () => {
  it('shows an active card past its expiry day as expired', () => {
    expect(effectiveCardStatus({ status: 'ACTIVE', expiry_date: '2026-11-24' }, '2026-12-12')).toBe(
      'EXPIRED',
    );
    expect(effectiveCardStatus({ status: 'ACTIVE', expiry_date: '2026-12-12' }, '2026-12-12')).toBe(
      'ACTIVE',
    );
    expect(effectiveCardStatus({ status: 'ACTIVE' }, '2026-12-12')).toBe('ACTIVE');
    expect(
      effectiveCardStatus({ status: 'CANCELLED', expiry_date: '2020-01-01' }, '2026-12-12'),
    ).toBe('CANCELLED');
    expect(
      effectiveCardStatus({ status: 'EXHAUSTED', expiry_date: '2020-01-01' }, '2026-12-12'),
    ).toBe('EXPIRED');
    expect(canTopUp({ status: 'EXHAUSTED', expiry_date: '2020-01-01' })).toBe(false);
  });
});

describe('card days on the company calendar', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it('reads an expiry kept as the last instant of a Chicago day as that day', () => {
    setCompanyTimeZone('America/Chicago');
    const lastInstant = '2027-07-01T04:59:59.999Z';
    expect(formatDay(lastInstant)).toBe(formatDay('2027-06-30'));
    expect(effectiveCardStatus({ status: 'ACTIVE', expiry_date: lastInstant }, '2027-06-30')).toBe(
      'ACTIVE',
    );
    expect(effectiveCardStatus({ status: 'ACTIVE', expiry_date: lastInstant }, '2027-07-01')).toBe(
      'EXPIRED',
    );
  });
});
