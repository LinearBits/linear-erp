import { describe, expect, it } from 'vitest';
import {
  coverLabel,
  defaultPicked,
  draftGroups,
  itemWarnings,
  needsAction,
  needsOrder,
  planTotals,
  type ReplenishmentItem,
} from './replenishment';

const item = (patch: Partial<ReplenishmentItem>): ReplenishmentItem => ({
  model_id: 'm1',
  model_name: 'Rice',
  product_id: 'p1',
  product_name: 'Basmati rice',
  sku: 'R-1',
  warehouse_id: '',
  supplier_id: 'v1',
  unit_cost: 2.5,
  lead_time_days: 5,
  lead_time_set: true,
  stale: false,
  spread_unknown: false,
  urgency: 'order_now',
  suggested_quantity: 32,
  suggested_value: 80,
  expedite: false,
  capped: false,
  on_hand: 11,
  reserved: 1,
  available: 10,
  on_order: 0,
  on_order_share: 1,
  overdue_on_order: 0,
  undated_on_order: 0,
  position: 10,
  daily_demand: 1,
  safety_stock: 0,
  reorder_point: 12,
  order_up_to: 42,
  cover_days: 10,
  buffer_breach: '2026-09-11',
  stockout: '2026-09-11',
  order_by: '2026-09-06',
  projection: [],
  ...patch,
});

const covered = item({
  model_id: 'm2',
  product_id: 'p2',
  product_name: 'Olive oil',
  urgency: 'covered',
  suggested_quantity: 0,
  suggested_value: 0,
  cover_days: null,
  order_by: null,
});
const late = item({
  model_id: 'm3',
  product_id: 'p3',
  product_name: 'Sugar',
  urgency: 'overdue',
  suggested_quantity: 0,
  suggested_value: 0,
  expedite: true,
  on_order: 100,
});
const noSupplier = item({
  model_id: 'm4',
  product_id: 'p4',
  product_name: 'Salt',
  supplier_id: '',
  urgency: 'overdue',
  suggested_quantity: 8,
  suggested_value: 8,
});

describe('plan totals', () => {
  it('uses the company precision when summing forecast costs', () => {
    const source = item({ suggested_value: 0.001, unit_cost: 0.001, suggested_quantity: 1 });
    expect(planTotals([source], 3).value).toBe(0.001);
    expect(draftGroups([source], defaultPicked([source]), 3)[0]?.value).toBe(0.001);
  });

  it('counts what to order, its value, what to expedite and what is covered', () => {
    expect(planTotals([item({}), covered, late, noSupplier])).toEqual({
      toOrder: 2,
      overdue: 2,
      value: 88,
      expedite: 1,
      covered: 1,
    });
    expect(planTotals([])).toEqual({ toOrder: 0, overdue: 0, value: 0, expedite: 0, covered: 0 });
  });

  it('tells an order from a call to hurry one along', () => {
    expect(needsOrder(item({}))).toBe(true);
    expect(needsOrder(late)).toBe(false);
    expect(needsAction(late)).toBe(true);
    expect(needsAction(covered)).toBe(false);
    expect(needsAction(item({ urgency: 'soon' }))).toBe(false);
  });
});

describe('cover', () => {
  it('reads as days, or as beyond the plan', () => {
    expect(coverLabel(item({}))).toBe('10 days');
    expect(coverLabel(item({ cover_days: 1 }))).toBe('1 day');
    expect(coverLabel(item({ cover_days: 0 }))).toBe('Out today');
    expect(coverLabel(covered)).toBe('Beyond the plan');
  });
});

describe('drafting', () => {
  const second = item({
    model_id: 'm5',
    product_id: 'p5',
    product_name: 'Arborio rice',
    lead_time_days: 12,
    suggested_quantity: 10,
    suggested_value: 40,
    unit_cost: 4,
  });
  const otherSupplier = item({
    model_id: 'm6',
    product_id: 'p6',
    product_name: 'Flour',
    supplier_id: 'v2',
    suggested_quantity: 100,
    suggested_value: 150,
    unit_cost: 1.5,
  });

  it('ticks what can be ordered from a known supplier', () => {
    expect([...defaultPicked([item({}), covered, late, noSupplier, second])].sort()).toEqual([
      'm1',
      'm5',
    ]);
  });

  it('builds one order per supplier, the larger order first', () => {
    const all = [item({}), second, otherSupplier, covered, noSupplier];
    const groups = draftGroups(all, defaultPicked(all));
    expect(groups.map((g) => g.supplierId)).toEqual(['v2', 'v1']);
    expect(groups[1]).toMatchObject({ leadTimeDays: 12, value: 120 });
    expect(groups[1]?.lines).toEqual([
      { product_id: 'p5', description: 'Arborio rice', quantity: 10, unit_price: 4 },
      { product_id: 'p1', description: 'Basmati rice', quantity: 32, unit_price: 2.5 },
    ]);
  });

  it('leaves out what is unticked, has nothing to order, or has no supplier', () => {
    const all = [item({}), second, noSupplier, late];
    expect(draftGroups(all, new Set(['m5', 'm4', 'm3']))).toHaveLength(1);
    expect(draftGroups(all, new Set(['m5', 'm4', 'm3']))[0]?.lines).toHaveLength(1);
    expect(draftGroups(all, new Set())).toEqual([]);
  });

  const north = item({
    model_id: 'm7',
    warehouse_id: 'north',
    suggested_quantity: 36,
    suggested_value: 90,
  });
  const south = item({
    model_id: 'm8',
    warehouse_id: 'south',
    suggested_quantity: 14,
    suggested_value: 35,
  });

  it('orders a product once when a forecast for all warehouses and one for a single warehouse plan it', () => {
    const groups = draftGroups([item({}), north], new Set(['m1', 'm7']));
    expect(groups).toHaveLength(1);
    expect(groups[0]).toMatchObject({ warehouseId: 'north', value: 90 });
    expect(groups[0]?.lines).toEqual([
      { product_id: 'p1', description: 'Basmati rice', quantity: 36, unit_price: 2.5 },
    ]);
    // What the company needs past its warehouses is ordered for none of them.
    const more = draftGroups([item({ suggested_quantity: 50 }), north], new Set(['m1', 'm7']));
    expect(more.map((g) => [g.warehouseId, g.lines[0]?.quantity])).toEqual([
      ['north', 36],
      ['', 14],
    ]);
  });

  it('orders what each warehouse needs for that warehouse', () => {
    const quantities = (groups: ReturnType<typeof draftGroups>) =>
      groups.map((g) => [g.warehouseId, g.lines[0]?.quantity]);
    const both = [
      ['north', 36],
      ['south', 14],
    ];
    expect(quantities(draftGroups([north, south], new Set(['m7', 'm8'])))).toEqual(both);
    // The all-warehouses view asks for less than the warehouses together.
    expect(quantities(draftGroups([item({}), north, south], new Set(['m1', 'm7', 'm8'])))).toEqual(
      both,
    );
    // Only the ticked forecasts count.
    expect(quantities(draftGroups([north, south], new Set(['m8'])))).toEqual([['south', 14]]);
  });

  it('orders once for a warehouse that a weekly and a monthly forecast plan', () => {
    const weekly = { ...north, model_id: 'm9', suggested_quantity: 30 };
    const groups = draftGroups([north, weekly], new Set(['m7', 'm9']));
    expect(groups.map((g) => g.lines[0]?.quantity)).toEqual([36]);
  });
});

describe('warnings', () => {
  it('names what stands in the way, most important first', () => {
    expect(itemWarnings(item({}))).toEqual([]);
    expect(itemWarnings(late)[0]).toMatch(/expedite/);
    expect(itemWarnings(noSupplier)[0]).toMatch(/No usual supplier/);
    const rough = item({ supplier_id: '', lead_time_set: false, stale: true, expedite: true });
    expect(itemWarnings(rough)).toHaveLength(4);
    // Nothing to order: a missing supplier does not matter yet.
    expect(itemWarnings({ ...covered, supplier_id: '' })).toEqual([]);
  });

  it('says what the company’s own reorder rule decided', () => {
    expect(itemWarnings({ ...covered, held_back: true })[0]).toMatch(
      /^Held back: your reorder rule/,
    );
    expect(itemWarnings(item({ rule_level: 40, priority: 'urgent' }))[0]).toBe(
      'At or below 40, the level of your reorder rule, which decides what to order (priority: urgent).',
    );
  });

  it('says what the plan took on trust', () => {
    const hurried = item({ urgency: 'overdue', expedite: true, on_order: 4 });
    expect(itemWarnings(hurried)[0]).toMatch(/arrives too late: expedite what is already on order/);
    expect(itemWarnings(item({ capped: true }))[0]).toMatch(/maximum stock is below/);
    expect(itemWarnings(item({ spread_unknown: true }))[0]).toMatch(/no safety stock/);
    const trusted = itemWarnings(
      item({ on_order: 12, overdue_on_order: 5, undated_on_order: 7, on_order_share: 0.25 }),
    );
    expect(trusted[0]).toMatch(/^5 on order is past its expected day/);
    expect(trusted[1]).toMatch(/^7 on order has no expected day/);
    expect(trusted[2]).toMatch(/counts 25% of them/);
  });
});
