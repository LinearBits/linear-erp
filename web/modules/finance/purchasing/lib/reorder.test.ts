import { describe, expect, it } from 'vitest';
import {
  draftLines,
  groupBySupplier,
  groupTransfers,
  hasEdits,
  isCovered,
  linesTotal,
  lowItems,
  toSuggestion,
  visibleGroups,
  type PlannedPurchase,
  type PlannedTransfer,
} from './reorder';

const MUG: PlannedPurchase = {
  product_id: 'p1',
  name: 'Mug',
  supplier_id: 's1',
  on_hand: 2,
  threshold: 10,
  on_order: 0,
  quantity: 18,
  unit_cost: 3,
  listed: false,
};
const COLA: PlannedPurchase = {
  ...MUG,
  product_id: 'p2',
  product_variant_id: 'v2',
  name: 'Cola',
  variant_name: '1 L',
  warehouse_id: 'north',
  quantity: 24,
  unit_cost: 2.0833,
  listed: true,
  unit_of_measure: 'Case',
  units_per_pack: 12,
  pack_quantity: 2,
  pack_price: 25,
};
const none = { unpicked: new Set<string>(), quantities: {}, costs: {} };
const [mug, cola] = [toSuggestion(MUG), toSuggestion(COLA)];

describe('reorder plan', () => {
  it('counts and prices an item in the packs its supplier sells', () => {
    expect(mug).toMatchObject({ key: '|p1|', quantity: 18, unitCost: 3, pack: null });
    expect(cola).toMatchObject({
      key: 'north|p2|v2',
      quantity: 2,
      unitCost: 25,
      pack: { unit: 'Case', size: 12 },
    });
    expect(toSuggestion({ ...MUG, unit_cost: 0, cost_hidden: true }).unitCost).toBeNull();
  });

  it('makes one group for each supplier and warehouse, those without a supplier last and urgent items first', () => {
    const nobody = toSuggestion({ ...MUG, product_id: 'p9', supplier_id: undefined });
    const short = toSuggestion({ ...MUG, product_id: 'p3', name: 'Bowl', on_hand: 0 });
    const urgent = toSuggestion({
      ...MUG,
      product_id: 'p4',
      name: 'Tray',
      on_hand: 9,
      priority: 'urgent',
    });
    expect(groupBySupplier([mug, short, urgent])[0]?.suggestions[0]?.name).toBe('Tray');
    const groups = groupBySupplier([nobody, mug, cola, short]);
    expect(groups.map((g) => [g.key, g.suggestions.map((s) => s.name)])).toEqual([
      ['s1|', ['Bowl', 'Mug']],
      ['s1|north', ['Cola']],
      ['|', ['Mug']],
    ]);
  });

  it('sends packs and their price, never a rounded price for one piece', () => {
    const { lines } = draftLines([mug, cola], none, 's1');
    expect(lines).toEqual([
      { product_id: 'p1', supplier_id: 's1', description: 'Mug', quantity: 18, unit_price: 3 },
      {
        product_id: 'p2',
        product_variant_id: 'v2',
        warehouse_id: 'north',
        supplier_id: 's1',
        description: 'Cola · 1 L',
        unit_of_measure: 'Case',
        pack_quantity: 2,
        pack_price: 25,
      },
    ]);
    expect(linesTotal(lines)).toBe(104);
  });

  it('takes what was typed, leaves out what was unticked, and names what is wrong', () => {
    const typed = { ...none, quantities: { [mug.key]: '20' }, costs: { [mug.key]: '0' } };
    expect(draftLines([mug], typed, 's1').lines[0]).toMatchObject({ quantity: 20, unit_price: 0 });
    expect(draftLines([mug], { ...none, unpicked: new Set([mug.key]) }, 's1').lines).toEqual([]);
    expect(draftLines([mug], { ...none, quantities: { [mug.key]: '0' } }, 's1').lines).toEqual([]);
    for (const value of ['', '-1', 'x']) {
      expect(draftLines([mug], { ...none, quantities: { [mug.key]: value } }, 's1').error).toBe(
        'Enter a quantity of zero or more for Mug.',
      );
      expect(draftLines([mug], { ...none, costs: { [mug.key]: value } }, 's1').error).toBe(
        'Enter a cost of zero or more for Mug.',
      );
    }
  });

  it('leaves a cost the viewer may not see to the server, unless they type one', () => {
    const hidden = toSuggestion({ ...MUG, unit_cost: 0, cost_hidden: true });
    expect(draftLines([hidden], none, 's1')).toEqual({
      lines: [{ product_id: 'p1', supplier_id: 's1', description: 'Mug', quantity: 18 }],
    });
    const typed = draftLines([hidden], { ...none, costs: { [hidden.key]: '4' } }, 's1');
    expect(typed.lines[0]?.unit_price).toBe(4);
  });

  it('hides covered rows and the groups they empty', () => {
    const covered = toSuggestion({ ...COLA, on_order: 30, quantity: 0, pack_quantity: 0 });
    expect(isCovered(covered)).toBe(true);
    const groups = groupBySupplier([mug, covered]);
    expect(visibleGroups(groups, true)).toHaveLength(2);
    expect(visibleGroups(groups, false).map(({ group }) => group.key)).toEqual(['s1|']);
  });

  it('notices edits to lines not drafted yet', () => {
    expect(hasEdits([mug], none, new Set())).toBe(false);
    const typed = { ...none, quantities: { [mug.key]: '5' } };
    expect(hasEdits([mug], typed, new Set())).toBe(true);
    expect(hasEdits([mug], typed, new Set(['s1|']))).toBe(false);
    expect(hasEdits([mug], { ...none, unpicked: new Set([mug.key]) }, new Set())).toBe(true);
  });

  it('makes one transfer of what one warehouse sends another, and counts each low item once', () => {
    const move: PlannedTransfer = {
      from_warehouse_id: 'main',
      to_warehouse_id: 'north',
      product_id: 'p1',
      name: 'Mug',
      on_hand: 0,
      threshold: 5,
      spare: 9,
      quantity: 6,
    };
    const transfers = [move, { ...move, product_id: 'p4' }, { ...move, to_warehouse_id: 'south' }];
    expect(groupTransfers(transfers).map((g) => [g.from, g.to, g.items.length])).toEqual([
      ['main', 'north', 2],
      ['main', 'south', 1],
    ]);
    expect(lowItems({ transfers, purchases: [MUG, COLA] })).toBe(3);
  });
});
