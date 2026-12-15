import { afterEach, describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from './days';
import {
  dailyFlow,
  isBackendOn,
  marginPercent,
  monogram,
  movementType,
  stockByWarehouse,
  stockHealth,
  stockMatrix,
  topMovers,
} from './supplyStock';

const levels = [
  {
    product_id: 'p1',
    warehouse_id: 'w1',
    quantity_on_hand: 5,
    quantity_reserved: 1,
    quantity_available: 4,
  },
  {
    product_id: 'p1',
    product_variant_id: 'v1',
    warehouse_id: 'w1',
    quantity_on_hand: '3',
    quantity_reserved: 0,
    quantity_available: 3,
  },
  { product_id: 'p1', warehouse_id: 'w2', quantity_on_hand: -2 },
  { product_id: 'p2', warehouse_id: 'w2', quantity_on_hand: 10 },
  { product_id: '', warehouse_id: 'w2', quantity_on_hand: 99 },
];

describe('supply stock helpers', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it('rates stock against the reorder level', () => {
    expect(stockHealth(0, 5)).toBe('out');
    expect(stockHealth(-1, 0)).toBe('out');
    expect(stockHealth(5, 5)).toBe('low');
    expect(stockHealth(6, 5)).toBe('ok');
    expect(stockHealth(1, 0)).toBe('ok');
  });

  it('sums levels per warehouse and per product × warehouse', () => {
    const byWarehouse = stockByWarehouse(levels);
    expect(byWarehouse.get('w1')).toEqual({ onHand: 8, reserved: 1, available: 7 });
    expect(byWarehouse.get('w2')?.onHand).toBe(107);
    const matrix = stockMatrix(levels);
    expect(matrix.get('p1')?.get('w1')).toBe(8);
    expect(matrix.get('p1')?.get('w2')).toBe(-2);
    expect(matrix.has('')).toBe(false);
  });

  it('buckets signed movements into days, in and out', () => {
    const flow = dailyFlow(
      [
        { moved_at: '2026-11-27T10:00:00Z', quantity: 4 },
        { moved_at: '2026-11-27T12:00:00Z', quantity: -3 },
        { created_at: '2026-11-28T08:00:00Z', quantity: -1 },
        { moved_at: '2026-10-01T00:00:00Z', quantity: 50 },
      ],
      ['2026-11-27', '2026-11-28'],
    );
    expect(flow).toEqual([
      { day: '2026-11-27', in: 4, out: 3, count: 2 },
      { day: '2026-11-28', in: 0, out: 1, count: 1 },
    ]);
  });

  it('buckets movements on the company calendar day, not UTC', () => {
    setCompanyTimeZone('Africa/Cairo');
    const flow = dailyFlow(
      [
        { moved_at: '2026-11-27T22:30:00Z', quantity: 2 },
        { created_at: '2026-11-27T21:59:00Z', quantity: -1 },
      ],
      ['2026-11-27', '2026-11-28'],
    );
    expect(flow).toEqual([
      { day: '2026-11-27', in: 0, out: 1, count: 1 },
      { day: '2026-11-28', in: 2, out: 0, count: 1 },
    ]);
  });

  it('ranks movers by units out', () => {
    const movers = topMovers(
      [
        { product_id: 'a', product_name: 'Apple', quantity: -2 },
        { product_id: 'b', product_name: 'Bread', quantity: -5 },
        { product_id: 'a', product_name: 'Apple', quantity: 10 },
        { product_id: 'a', product_name: 'Apple', quantity: -1 },
      ],
      1,
    );
    expect(movers).toEqual([{ productId: 'b', name: 'Bread', in: 0, out: 5, moves: 1 }]);
  });

  it('labels movement types, known or not', () => {
    expect(movementType('goods_receipt')).toEqual({ label: 'Goods receipt', tone: 'good' });
    expect(movementType('cycle_count').label).toBe('Cycle count');
    expect(movementType(undefined).label).toBe('Movement');
  });

  it('makes monograms, margins and module checks', () => {
    expect(monogram('blue widget')).toBe('BW');
    expect(monogram('Ünïcode')).toBe('ÜN');
    expect(monogram('  ')).toBe('?');
    expect(marginPercent(100, 60)).toBe(40);
    expect(marginPercent(0, 60)).toBeNull();
    expect(isBackendOn(undefined, 'inventory')).toBe(true);
    expect(isBackendOn(new Set(), 'inventory')).toBe(true);
    expect(isBackendOn(new Set(['sales']), 'inventory')).toBe(false);
  });
});
