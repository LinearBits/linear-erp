import { describe, expect, it } from 'vitest';
import { monthlyCharge, previousMonth, projectSchedule, registerSummary } from './depreciation';

describe('monthly depreciation charge', () => {
  it('spreads straight line evenly and finishes on the last month', () => {
    expect(monthlyCharge('straight_line', 1200, 0, 12, 0, 0)).toEqual({
      amount: 100,
      fullyDepreciated: false,
    });
    expect(monthlyCharge('straight_line', 1000, 0, 3, 666.66, 2)).toEqual({
      amount: 333.34,
      fullyDepreciated: true,
    });
    expect(monthlyCharge('straight_line', 1200, 0, 12, 1200, 12)).toEqual({
      amount: 0,
      fullyDepreciated: true,
    });
  });

  it('takes twice the straight-line rate on declining balance, then straight line', () => {
    expect(monthlyCharge('declining_balance', 1200, 200, 10, 0, 0)?.amount).toBe(240);
    // Late in the life, straight line over the months left is larger.
    expect(monthlyCharge('declining_balance', 1200, 200, 10, 700, 8)?.amount).toBe(150);
  });

  it('refuses what the server refuses', () => {
    expect(monthlyCharge('straight_line', 0, 0, 12, 0, 0)).toBeNull();
    expect(monthlyCharge('straight_line', 100, 200, 12, 0, 0)).toBeNull();
    expect(monthlyCharge('straight_line', 100, 0, 0, 0, 0)).toBeNull();
    expect(monthlyCharge('sum_of_years', 100, 0, 12, 0, 0)).toBeNull();
    expect(monthlyCharge('straight_line', 1, 0, 300, 0, 0, 2)).toBeNull();
    expect(monthlyCharge('straight_line', 1.5, 0, 300, 0, 0, 2)).toBeNull();
    expect(monthlyCharge('straight_line', 1, 0.999, 1, 0, 0, 2)).toBeNull();
  });
});

describe('schedule projection', () => {
  it('projects a straight-line schedule to salvage', () => {
    const p = projectSchedule({
      method: 'straight_line',
      cost: 1200,
      salvage: 0,
      lifeMonths: 12,
      startDate: '2026-01-15',
      entries: [],
    });
    expect(p.months).toHaveLength(12);
    expect(p.months[0]).toEqual({ month: '2026-01', charge: 100, bookValue: 1100, posted: false });
    expect(p.months[11]).toMatchObject({ month: '2026-12', bookValue: 0 });
    expect(p.endsIn).toBe('2026-12');
    expect(p.depreciable).toBe(1200);
  });

  it('keeps posted months as posted and projects the rest after them', () => {
    const p = projectSchedule({
      method: 'straight_line',
      cost: 1200,
      salvage: 0,
      lifeMonths: 12,
      startDate: '2026-01-01',
      entries: [
        { month: '2026-02', amount: 100 },
        { month: '2026-01', amount: 100 },
      ],
    });
    expect(p.posted).toBe(200);
    expect(p.months.slice(0, 3).map((m) => [m.month, m.posted])).toEqual([
      ['2026-01', true],
      ['2026-02', true],
      ['2026-03', false],
    ]);
    expect(p.months).toHaveLength(12);
    expect(p.months.at(-1)?.bookValue).toBe(0);
  });

  it('brings a declining-balance asset down to salvage within its life', () => {
    const p = projectSchedule({
      method: 'declining_balance',
      cost: 1200,
      salvage: 200,
      lifeMonths: 10,
      startDate: '2026-11-01',
      entries: [],
    });
    expect(p.months.length).toBeLessThanOrEqual(10);
    expect(p.months.at(-1)?.bookValue).toBe(200);
    expect(p.months[1]?.month).toBe('2026-12');
    expect(p.months[2]?.month).toBe('2027-01');
  });
});

describe('asset register', () => {
  it('uses company precision for the register and each category', () => {
    const assets = [
      { category: 'vehicles', status: 'active', purchase_cost: 10.125, current_value: 7.124 },
    ];
    const dinars = registerSummary(assets, 3);
    expect(dinars).toMatchObject({ cost: 10.125, bookValue: 7.124, accumulated: 3.001 });
    expect(dinars.categories[0]).toMatchObject({ cost: 10.125, bookValue: 7.124 });
    expect(registerSummary(assets, 0)).toMatchObject({ cost: 10, bookValue: 7, accumulated: 3 });
  });

  it('groups the register by type, counting book values of assets in use only', () => {
    const summary = registerSummary([
      { category: 'vehicles', status: 'active', purchase_cost: 30000, current_value: 20000 },
      { category: 'vehicles', status: 'disposed', purchase_cost: 10000, current_value: 0 },
      { category: 'computers', status: 'active', purchase_cost: '2000', current_value: '1500' },
      { category: 'computers', status: 'draft', purchase_cost: 900 },
      { status: 'active', purchase_cost: 100 },
    ]);
    expect(summary.categories.map((c) => c.category)).toEqual(['vehicles', 'computers', 'other']);
    expect(summary.categories[0]).toMatchObject({
      count: 2,
      inUse: 1,
      cost: 30000,
      bookValue: 20000,
    });
    expect(summary.categories[0]?.remainingShare).toBeCloseTo(2 / 3);
    expect(summary.categories[2]).toMatchObject({ cost: 100, bookValue: 100 });
    expect(summary).toMatchObject({
      inUse: 3,
      drafts: 1,
      disposed: 1,
      cost: 32100,
      bookValue: 21600,
      accumulated: 10500,
    });
    expect(previousMonth('2026-01-10')).toBe('2025-12');
  });
});
