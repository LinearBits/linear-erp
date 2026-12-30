import { afterEach, describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import {
  movementDateFilter,
  availableQuantity,
  daysUntil,
  expiryTimeline,
  expiryTotals,
  expiryWindow,
  firstOverdrawnLine,
  firstRepeatedSerial,
  flowByType,
  inWindow,
  serialEvents,
  stockPerWarehouse,
  typeTotals,
  warrantyState,
} from './stockInsights';

const today = '2026-11-28';

describe('movement days', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it('bounds movement timestamps by the company calendar days', () => {
    setCompanyTimeZone('UTC');
    expect(movementDateFilter('2026-11-29', '2026-11-30')).toEqual({
      $gte: '2026-11-29T00:00:00.000Z',
      $lt: '2026-12-01T00:00:00.000Z',
    });
    setCompanyTimeZone('Africa/Cairo');
    expect(movementDateFilter('2026-11-29', '2026-11-30')).toEqual({
      $gte: '2026-11-28T22:00:00.000Z',
      $lt: '2026-11-30T22:00:00.000Z',
    });
  });

  it('charts a movement on the company day it happened', () => {
    setCompanyTimeZone('Africa/Cairo');
    const rows = flowByType(
      [{ movement_type: 'sale', quantity: -4, moved_at: '2026-11-27T22:30:00Z' }],
      ['2026-11-27', '2026-11-28'],
    );
    expect(rows.map((r) => r.total)).toEqual([0, 4]);
  });
});

describe('batch expiry', () => {
  it('places a batch in its expiry window', () => {
    expect(daysUntil('2026-12-05', today)).toBe(7);
    expect(daysUntil('2026-11-27T10:00:00Z', today)).toBe(-1);
    expect(daysUntil('', today)).toBeNull();
    expect(expiryWindow('2026-11-27', today)).toBe('expired');
    expect(expiryWindow('2026-11-28', today)).toBe('week');
    expect(expiryWindow('2026-12-20', today)).toBe('month');
    expect(expiryWindow('2027-02-01', today)).toBe('quarter');
    expect(expiryWindow('2027-06-01', today)).toBe('later');
    expect(expiryWindow(null, today)).toBe('none');
    expect(inWindow('week', 'soon')).toBe(true);
    expect(inWindow('quarter', 'soon')).toBe(false);
    expect(inWindow('later', '')).toBe(true);
  });

  const batches = [
    { id: 'a', quantity: 5, expiry_date: '2026-11-20' },
    { id: 'b', quantity: 3, expiry_date: '2026-11-30' },
    { id: 'c', quantity: 2, expiry_date: '2026-12-06' },
    { id: 'd', quantity: 0, expiry_date: '2026-11-29' },
    { id: 'e', quantity: 4 },
  ];

  it('totals stocked batches per window', () => {
    const totals = expiryTotals(batches, today);
    expect(totals.expired).toEqual({ batches: 1, quantity: 5 });
    expect(totals.week).toEqual({ batches: 1, quantity: 3 });
    expect(totals.month).toEqual({ batches: 1, quantity: 2 });
    expect(totals.none).toEqual({ batches: 1, quantity: 4 });
  });

  it('draws units expiring per week from today', () => {
    const weeks = expiryTimeline(batches, today, 3);
    expect(weeks.map((w) => [w.start, w.quantity])).toEqual([
      ['2026-11-28', 3],
      ['2026-12-05', 2],
      ['2026-12-12', 0],
    ]);
  });
});

describe('serial trace', () => {
  it('orders movements by instant across time zones', () => {
    const events = serialEvents('SN-1', [
      { id: '1', serial_number: 'SN-1', moved_at: '2026-11-27T23:30:00Z', movement_type: 'sale' },
      {
        id: '2',
        serial_number: 'SN-1',
        moved_at: '2026-11-28T00:15:00+02:00',
        movement_type: 'goods_receipt',
      },
    ]);
    expect(events.map((e) => e.kind)).toEqual(['goods_receipt', 'sale']);
  });

  it('keeps the movements that carried the serial, oldest first', () => {
    const events = serialEvents('SN-2', [
      {
        id: '1',
        serial_number: 'SN-1, SN-2',
        movement_type: 'sale',
        quantity: -2,
        moved_at: '2026-11-10',
      },
      {
        id: '2',
        serial_number: 'sn-2',
        movement_type: 'goods_receipt',
        quantity: 1,
        moved_at: '2026-10-01',
      },
      {
        id: '3',
        serial_number: 'SN-20',
        movement_type: 'sale',
        quantity: -1,
        moved_at: '2026-11-11',
      },
    ]);
    expect(events.map((e) => e.kind)).toEqual(['goods_receipt', 'sale']);
  });

  it('finds a serial that has a space in it among the ones a movement lists', () => {
    const moves = [
      { id: '1', serial_number: 'AB 12, AB 13', movement_type: 'transfer_out', moved_at: '1' },
      { id: '2', serial_number: 'AB, 12', movement_type: 'adjustment', moved_at: '2' },
    ];
    expect(serialEvents('ab 13', moves).map((e) => e.kind)).toEqual(['transfer_out']);
  });

  it('reads the warranty state', () => {
    expect(warrantyState({ id: 's', warranty_end: '2026-12-10' }, today)).toBe('ending');
    expect(warrantyState({ id: 's', warranty_end: '2027-12-10' }, today)).toBe('active');
    expect(warrantyState({ id: 's', warranty_end: '2026-01-01' }, today)).toBe('ended');
    expect(warrantyState({ id: 's' }, today)).toBe('none');
  });
});

describe('warehouses and flow', () => {
  it('counts SKUs with stock, units, reservations and negative lines per warehouse', () => {
    const map = stockPerWarehouse([
      { id: '1', warehouse_id: 'w1', product_id: 'p1', quantity_on_hand: 4, quantity_reserved: 1 },
      {
        id: '2',
        warehouse_id: 'w1',
        product_id: 'p1',
        product_variant_id: 'v1',
        quantity_on_hand: 2,
      },
      { id: '3', warehouse_id: 'w1', product_id: 'p2', quantity_on_hand: -1 },
      { id: '4', warehouse_id: 'w2', product_id: 'p1', quantity_on_hand: 0 },
    ]);
    expect(map.get('w1')).toEqual({
      warehouseId: 'w1',
      skus: 2,
      units: 6,
      reserved: 1,
      negative: 1,
    });
    expect(map.get('w2')).toMatchObject({ skus: 0, units: 0 });
  });

  it('reads what a stock line has available, falling back to what is on hand', () => {
    expect(availableQuantity({ id: '1', quantity_available: 3, quantity_on_hand: 5 })).toBe(3);
    expect(availableQuantity({ id: '2', quantity_available: null, quantity_on_hand: '4' })).toBe(4);
    expect(availableQuantity({ id: '3', quantity_available: 'n/a' })).toBe(0);
    expect(availableQuantity({ id: '4' })).toBe(0);
  });

  it('adds up the transfer lines that take from the same stock row', () => {
    const available = (id: string) => (id === 'a' ? 5 : 0.3);
    const lines = [
      { stockId: 'a', quantity: 3 },
      { stockId: 'b', quantity: 0.1 },
      { stockId: 'b', quantity: 0.2 },
      { stockId: 'a', quantity: 2 },
    ];
    expect(firstOverdrawnLine(lines, available)).toBeNull();
    expect(firstOverdrawnLine([...lines, { stockId: 'a', quantity: 1 }], available)).toEqual({
      index: 4,
      asked: 6,
      available: 5,
    });
  });

  it('finds a serial number ticked on two transfer lines', () => {
    const line = (serials: string[]) => ({ stockId: 'a', quantity: serials.length, serials });
    expect(firstRepeatedSerial([line(['S-1']), line(['S-2'])])).toBeNull();
    expect(firstRepeatedSerial([line(['S-1']), line(['S-2', 'S-1'])])).toEqual({
      index: 1,
      serial: 'S-1',
    });
  });

  it('sums units per day and type', () => {
    const moves = [
      { id: '1', movement_type: 'sale', quantity: -3, moved_at: '2026-11-27T09:00:00Z' },
      { id: '2', movement_type: 'goods_receipt', quantity: 10, moved_at: '2026-11-27T10:00:00Z' },
      { id: '3', movement_type: 'sale', quantity: -1, created_at: '2026-11-28T08:00:00Z' },
      { id: '4', movement_type: 'sale', quantity: -9, moved_at: '2026-10-01' },
    ];
    const rows = flowByType(moves, ['2026-11-27', '2026-11-28']);
    expect(rows[0]).toEqual({
      day: '2026-11-27',
      byType: { sale: 3, goods_receipt: 10 },
      total: 13,
    });
    expect(rows[1]!.total).toBe(1);
    expect(typeTotals(moves)).toEqual([
      { type: 'sale', units: 13, count: 3 },
      { type: 'goods_receipt', units: 10, count: 1 },
    ]);
  });
});
