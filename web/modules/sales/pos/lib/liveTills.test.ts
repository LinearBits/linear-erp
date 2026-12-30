import { describe, expect, it } from 'vitest';
import {
  heartbeat,
  hourIn,
  shiftLength,
  takingsByCashier,
  takingsByHour,
  tillBoard,
  tradingHours,
} from './liveTills';

const NOW = Date.parse('2026-11-28T12:00:00Z');

describe('tillBoard', () => {
  it('orders shifts by instant across offsets and leaves an unreported drawer unknown', () => {
    const cards = tillBoard(
      [{ id: 'r1', name: 'Front', current_balance: '' }],
      [
        { id: 's1', register_id: 'r1', opened_at: '2026-11-28T01:00:00+03:00' },
        { id: 's2', register_id: 'r1', opened_at: '2026-11-27T23:30:00Z' },
      ],
    );
    expect(cards[0]?.session?.id).toBe('s2');
    expect(cards[0]?.drawer).toBeNull();
  });

  it('puts each register beside its latest open session, open tills first', () => {
    const cards = tillBoard(
      [
        { id: 'r1', name: 'Back', current_balance: 100 },
        { id: 'r2', name: 'Front', current_balance: null },
      ],
      [
        { id: 's1', register_id: 'r2', opened_at: '2026-11-28T08:00:00Z' },
        { id: 's2', register_id: 'r2', opened_at: '2026-11-28T09:00:00Z' },
        { id: 's3', register_id: 'r9', register_name: 'Kiosk', opened_at: '2026-11-28T07:00:00Z' },
      ],
    );
    expect(cards.map((c) => [c.registerName, c.session?.id ?? null, c.drawer])).toEqual([
      ['Front', 's2', null],
      ['Kiosk', 's3', null],
      ['Back', null, 100],
    ]);
  });
});

describe('shift and heartbeat', () => {
  it('says how long a shift has run', () => {
    expect(shiftLength('2026-11-28T08:48:00Z', NOW)).toBe('3h 12m');
    expect(shiftLength('2026-11-28T11:15:00Z', NOW)).toBe('45m');
    expect(shiftLength('2026-11-28T11:59:40Z', NOW)).toBe('<1m');
    expect(shiftLength(null, NOW)).toBe('—');
  });

  it('grades a terminal heartbeat', () => {
    expect(heartbeat('2026-11-28T11:59:00Z', NOW)).toBe('live');
    expect(heartbeat('2026-11-28T11:50:00Z', NOW)).toBe('quiet');
    expect(heartbeat('2026-11-28T10:00:00Z', NOW)).toBe('silent');
    expect(heartbeat(undefined, NOW)).toBe('none');
  });
});

describe('takings', () => {
  it('keeps the company currency precision after refunds', () => {
    const rows = [
      { status: 'completed', total: 0.001, sale_date: '2026-11-28T07:15:00Z', cashier_id: 'c1' },
      {
        status: 'partially_refunded',
        total: 0.003,
        raw_payload: { refund_amount: 0.001 },
        sale_date: '2026-11-28T07:45:00Z',
        cashier_id: 'c1',
      },
    ];
    expect(takingsByHour(rows, 'UTC', 'KWD')[7]?.amount).toBe(0.003);
    expect(takingsByCashier(rows, 'KWD')[0]?.amount).toBe(0.003);
  });

  const sales = [
    {
      status: 'completed',
      total: 20,
      sale_date: '2026-11-28T07:15:00Z',
      cashier_id: 'c1',
      cashier_name: 'Mona',
    },
    {
      status: 'completed',
      total: 30,
      sale_date: '2026-11-28T07:45:00Z',
      cashier_id: 'c2',
      cashier_name: 'Omar',
    },
    {
      status: 'partially_refunded',
      total: 50,
      sale_date: '2026-11-28T09:05:00Z',
      cashier_id: 'c1',
      cashier_name: 'Mona',
      raw_payload: { refund_amount: 10 },
    },
    { status: 'voided', total: 99, sale_date: '2026-11-28T09:30:00Z', cashier_id: 'c2' },
  ];

  it('reads the hour in the company zone', () => {
    expect(hourIn('2026-11-28T07:15:00Z', 'Africa/Cairo')).toBe(9);
    expect(hourIn('2026-11-28T23:15:00Z', undefined)).toBe(23);
    expect(hourIn('nope', undefined)).toBeNull();
  });

  it('buckets kept takings by hour, voids left out', () => {
    const buckets = takingsByHour(sales, 'Africa/Cairo');
    expect(buckets[9]).toEqual({ hour: 9, amount: 50, count: 2 });
    expect(buckets[11]).toEqual({ hour: 11, amount: 40, count: 1 });
    expect(tradingHours(buckets).map((b) => b.hour)).toEqual([9, 10, 11]);
    expect(tradingHours(takingsByHour([], undefined))).toHaveLength(13);
  });

  it('ranks cashiers by what they took', () => {
    expect(takingsByCashier(sales)).toEqual([
      { key: 'c1', name: 'Mona', amount: 60, count: 2 },
      { key: 'c2', name: 'Omar', amount: 30, count: 1 },
    ]);
  });
});
