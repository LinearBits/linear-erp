import { describe, expect, it } from 'vitest';
import {
  approvalHint,
  averageDeliveryDays,
  contractState,
  contractSummary,
  formatTotals,
  groupQuotes,
  isLate,
  largestTotal,
  onTimeRate,
  onTimeTone,
  orderMatches,
  orderTotalIn,
  orderStatus,
  orderSummary,
  preferredTotal,
  spendByMonth,
  spendBySupplier,
  stepForMove,
  stepPermission,
  totalsByCurrency,
} from './procurement';

describe('procurement helpers', () => {
  it('maps board moves to lifecycle steps', () => {
    expect(stepForMove('draft', 'submitted')).toBe('submit');
    expect(stepForMove('draft', 'approved')).toBe('approve');
    expect(stepForMove('submitted', 'approved')).toBe('approve');
    expect(stepForMove('approved', 'sent')).toBe('send');
    expect(stepForMove('sent', 'partially_received')).toBeNull();
    expect(stepForMove('approved', 'draft')).toBeNull();
    expect(stepPermission('approve')).toBe('purchaseorder:approve');
    expect(stepPermission('send')).toBe('purchaseorder:edit');
  });

  const orders = [
    {
      id: '1',
      supplier_id: 's1',
      status: 'received',
      total: 100,
      currency: 'usd',
      issued_at: '2026-11-03',
      expected_at: '2026-11-10',
      received_at: '2026-11-09',
    },
    {
      id: '2',
      supplier_id: 's1',
      status: 'received',
      total: 50,
      currency: 'USD',
      issued_at: '2026-10-15',
      expected_at: '2026-10-20',
      received_at: '2026-10-25',
    },
    {
      id: '3',
      supplier_id: 's2',
      status: 'sent',
      total: 300,
      currency: 'EUR',
      issued_at: '2026-11-20',
      expected_at: '2026-11-25',
    },
    { id: '4', supplier_id: 's2', status: 'cancelled', total: 999, issued_at: '2026-11-21' },
    { id: '5', supplier_id: 's3', status: 'approved', total: 10, issued_at: '2026-06-01' },
  ];

  it('totals per currency, leaving cancelled orders out', () => {
    expect(totalsByCurrency(orders, 'USD')).toEqual(
      new Map([
        ['USD', 160],
        ['EUR', 300],
      ]),
    );
  });

  it('ranks suppliers and spots late orders', () => {
    expect(spendBySupplier(orders, 2)).toEqual([
      { supplierId: 's2', total: 300, orders: 1, lastOrdered: '2026-11-20' },
      { supplierId: 's1', total: 150, orders: 2, lastOrdered: '2026-11-03' },
    ]);
    expect(isLate(orders[2]!, '2026-11-28')).toBe(true);
    expect(isLate(orders[0]!, '2026-11-28')).toBe(false);
    expect(isLate({ id: 'po-x', status: 'sent', expected_at: '1/5/2026' }, '2026-11-28')).toBe(
      false,
    );
    expect(
      isLate({ id: 'po-y', status: 'sent', expected_at: '2026-11-20T00:00:00Z' }, '2026-11-28'),
    ).toBe(true);
    expect(onTimeRate(orders)).toBe(0.5);
    expect(onTimeRate([])).toBeNull();
  });

  it('spreads spend over the last months', () => {
    expect(spendByMonth(orders, '2026-11-28', 3)).toEqual([
      { month: '2026-09', total: 0, orders: 0 },
      { month: '2026-10', total: 50, orders: 1 },
      { month: '2026-11', total: 400, orders: 2 },
    ]);
    expect(spendByMonth([], '2026-01-15', 2).map((m) => m.month)).toEqual(['2025-12', '2026-01']);
  });

  it('groups quotes by RFQ with the cheapest first', () => {
    const groups = groupQuotes([
      { id: 'q1', rfq_id: 'r1', total_amount: 30 },
      { id: 'q2', rfq_id: 'r1', total_amount: 20 },
      { id: 'q3', rfq_id: 'r2', total_amount: 5 },
      { id: 'q4', total_amount: 1 },
    ]);
    expect(groups.map((g) => [g.rfqId, g.cheapestId, g.quotes.length])).toEqual([
      ['r1', 'q2', 2],
      ['r2', 'q3', 1],
    ]);
    expect(orderStatus('partially_received').label).toBe('Partly received');
    expect(orderStatus('odd')).toEqual({ label: 'odd', tone: 'neutral' });
  });
});

describe('supplier scorecard', () => {
  const today = '2026-11-28';
  it('reads where a contract stands', () => {
    expect(contractState({ id: 'c', status: 'active', end_date: '2027-06-01' }, today)).toEqual({
      state: 'active',
      daysLeft: 185,
    });
    expect(contractState({ id: 'c', status: 'active', end_date: '2026-12-20' }, today).state).toBe(
      'ending',
    );
    expect(contractState({ id: 'c', status: 'active', end_date: '2026-11-01' }, today).state).toBe(
      'expired',
    );
    expect(
      contractState(
        { id: 'c', status: 'active', start_date: '2027-01-01', end_date: '2027-12-31' },
        today,
      ).state,
    ).toBe('upcoming');
    expect(
      contractState({ id: 'c', status: 'terminated', end_date: '2027-01-01' }, today).state,
    ).toBe('terminated');
    expect(contractState({ id: 'c', status: 'active' }, today)).toEqual({
      state: 'active',
      daysLeft: null,
    });
  });

  it('averages delivery days over received orders', () => {
    expect(
      averageDeliveryDays([
        { id: '1', issued_at: '2026-11-01', received_at: '2026-11-05' },
        { id: '2', issued_at: '2026-11-01', received_at: '2026-11-11T09:00:00Z' },
        { id: '3', issued_at: '2026-11-01' },
      ]),
    ).toBe(7);
    expect(averageDeliveryDays([])).toBeNull();
  });

  it('describes approval outcomes and joins currency totals', () => {
    expect(approvalHint('approve')).toBe('You can approve directly');
    expect(approvalHint('submit')).toBe('Requires approval chain');
    expect(approvalHint('route')).toBe('Waiting on approver');
    expect(formatTotals(new Map(), 'USD')).toBe('');
    expect(formatTotals(new Map([['', 5]]), 'USD')).toContain('5');
  });
});

describe('headline figures', () => {
  const totals = new Map([
    ['USD', 120],
    ['EUR', 300],
    ['GBP', 40],
  ]);

  it('leads with the preferred currency, else the first, else the fallback', () => {
    expect(preferredTotal(totals, 'EUR')).toEqual({ code: 'EUR', amount: 300, others: 2 });
    expect(preferredTotal(totals, 'JPY')).toEqual({ code: 'USD', amount: 120, others: 2 });
    expect(preferredTotal(new Map(), 'USD', 75)).toEqual({ code: 'USD', amount: 75, others: 0 });
    expect(preferredTotal(new Map(), undefined)).toEqual({ code: '', amount: 0, others: 0 });
  });

  it('leads with the largest total, or zero in the fallback', () => {
    expect(largestTotal(totals, 'USD')).toEqual({ code: 'EUR', amount: 300, others: 2 });
    expect(largestTotal(new Map(), 'USD')).toEqual({ code: 'USD', amount: 0, others: 0 });
  });

  it('finds an order by its number or its supplier', () => {
    const order = { id: '1', order_number: 'PO-1042' };
    expect(orderMatches(order, '', undefined)).toBe(true);
    expect(orderMatches(order, '  po-10 ', undefined)).toBe(true);
    expect(orderMatches(order, 'acme', 'Acme Supplies')).toBe(true);
    expect(orderMatches(order, 'globex', 'Acme Supplies')).toBe(false);
  });

  it('tones the on-time share', () => {
    expect(onTimeTone(null)).toBe('neutral');
    expect(onTimeTone(0.95)).toBe('good');
    expect(onTimeTone(0.9)).toBe('good');
    expect(onTimeTone(0.75)).toBe('warn');
    expect(onTimeTone(0.5)).toBe('bad');
  });

  it('sums up a supplier’s orders', () => {
    expect(
      orderSummary(
        [
          {
            id: '1',
            status: 'received',
            issued_at: '2026-11-01',
            expected_at: '2026-11-10',
            received_at: '2026-11-05',
          },
          { id: '2', status: 'sent', expected_at: '2026-11-20' },
          { id: '3', status: 'draft' },
          { id: '4', status: 'cancelled' },
        ],
        '2026-11-28',
      ),
    ).toEqual({ rate: 1, open: 2, late: 1, delivery: 4 });
    expect(orderSummary([], '2026-11-28')).toEqual({
      rate: null,
      open: 0,
      late: 0,
      delivery: null,
    });
  });

  it('counts the contracts in force and the soonest end', () => {
    expect(
      contractSummary([
        { state: 'active', daysLeft: 200 },
        { state: 'ending', daysLeft: 30 },
        { state: 'active', daysLeft: null },
        { state: 'expired', daysLeft: -5 },
      ]),
    ).toEqual({ live: 3, nextEnd: 30 });
    expect(contractSummary([{ state: 'draft', daysLeft: 10 }])).toEqual({
      live: 0,
      nextEnd: undefined,
    });
  });

  it('puts spend in one currency: converted at the approval rate, else left out', () => {
    const egp = { currency: 'EGP', company: 'EGP' };
    expect(orderTotalIn({ id: 'a', total: 100 }, egp)).toBe(100);
    expect(orderTotalIn({ id: 'b', total: 10, currency: 'USD', exchange_rate: 50 }, egp)).toBe(500);
    expect(orderTotalIn({ id: 'c', total: 10, currency: 'USD' }, egp)).toBeNull();
    expect(orderTotalIn({ id: 'd', total: 100 }, { currency: 'USD', company: 'EGP' })).toBeNull();
    const orders = [
      { id: '1', supplier_id: 's1', status: 'approved', total: 100 },
      {
        id: '2',
        supplier_id: 's1',
        status: 'approved',
        total: 10,
        currency: 'USD',
        exchange_rate: 50,
      },
      { id: '3', supplier_id: 's2', status: 'draft', total: 10, currency: 'USD' },
    ];
    expect(spendBySupplier(orders, 5, egp).map((s) => [s.supplierId, s.total])).toEqual([
      ['s1', 600],
    ]);
  });

  it('leaves expired quotes out of the quotes to award', () => {
    const groups = groupQuotes(
      [
        { id: 'q1', rfq_id: 'r1', total_amount: 5, valid_until: '2026-11-01' },
        { id: 'q2', rfq_id: 'r1', total_amount: 9, valid_until: '2026-12-31' },
      ],
      '2026-12-01',
    );
    expect(groups[0]?.cheapestId).toBe('q2');
  });
});
