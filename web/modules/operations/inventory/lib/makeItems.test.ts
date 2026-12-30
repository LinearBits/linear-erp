import { describe, expect, it } from 'vitest';
import {
  makeCost,
  makeProblem,
  partNeeds,
  takenFrom,
  type MakeDraft,
  type MakePart,
  type MakePlan,
} from './makeItems';

const part = (name: string, per_unit: number, on_hand: number, more: Partial<MakePart> = {}) => ({
  product_id: name.toLowerCase(),
  variant_id: '',
  name,
  per_unit,
  on_hand,
  tracks_serials: false,
  tracks_batches: false,
  unit_cost: 2,
  ...more,
});
const plan = (parts: readonly MakePart[], more: Partial<MakePlan> = {}): MakePlan => ({
  name: 'Gift set',
  unit_of_measure: '',
  tracks_serials: false,
  tracks_batches: false,
  can_make: 5,
  parts,
  ...more,
});
const draft = (more: Partial<MakeDraft> = {}): MakeDraft => ({
  quantity: '2',
  serials: [],
  batch: '',
  partSerials: {},
  ...more,
});

describe('what making items takes', () => {
  it('multiplies each part and says what is missing', () => {
    const needs = partNeeds(plan([part('Tea', 0.1, 0.3), part('Mug', 1, -2)]), 3);
    expect(needs.map((n) => [n.needed, n.short])).toEqual([
      [0.3, 0],
      [3, 3],
    ]);
  });

  it('adds up what the parts cost, unless a cost is hidden', () => {
    expect(makeCost(partNeeds(plan([part('Tea', 2, 9), part('Mug', 1, 9)]), 2))).toBe(12);
    expect(
      makeCost(
        partNeeds(plan([part('Tea', 2, 9), part('Mug', 1, 9, { unit_cost: undefined })]), 2),
      ),
    ).toBeNull();
  });
});

describe('what is wrong with a draft', () => {
  const tea = plan([part('Tea', 2, 10)]);

  it('asks for a quantity the parts are enough for', () => {
    expect(makeProblem(plan([part('Tea', 1, 100)]), draft({ quantity: '6' }))?.field).toBe(
      'quantity',
    );
    expect(makeProblem(tea, draft())).toBeNull();
    for (const quantity of ['', '0', '-1', 'x', '0.00001'])
      expect(makeProblem(tea, draft({ quantity }))?.field).toBe('quantity');
    expect(makeProblem(tea, draft({ quantity: '6' }))?.message).toBe(
      'Not enough Tea: 2 more needed.',
    );
  });

  it('asks a tracked finished item for its serial numbers or batch', () => {
    const phone = plan(tea.parts, { tracks_serials: true });
    expect(makeProblem(phone, draft({ serials: ['A'] }))?.message).toContain('Enter 2 serial');
    expect(makeProblem(phone, draft({ serials: ['A', 'A'] }))?.message).toContain('twice');
    expect(makeProblem(phone, draft({ serials: ['A', 'B'] }))).toBeNull();
    const jam = plan(tea.parts, { tracks_batches: true });
    expect(makeProblem(jam, draft())?.field).toBe('batch');
    expect(makeProblem(jam, draft({ batch: 'J1' }))).toBeNull();
  });

  it('asks which units of a serial-tracked part are used', () => {
    const computer = plan([part('Disk', 2, 10, { tracks_serials: true })]);
    expect(makeProblem(computer, draft({ partSerials: { 'disk|': ['D1'] } }))?.message).toBe(
      'Choose 4 serial numbers of Disk (1 chosen).',
    );
    expect(
      makeProblem(computer, draft({ partSerials: { 'disk|': ['D1', 'D2', 'D3', 'D4'] } })),
    ).toBeNull();
  });
});

it('says which batches or serial numbers a part came from', () => {
  const used = {
    product_id: 'p',
    variant_id: '',
    name: 'Honey',
    quantity: 4,
    serial_numbers: [],
    batches: [
      { batch_number: 'H1', quantity: 3 },
      { batch_number: 'H2', quantity: 1 },
    ],
  };
  expect(takenFrom(used)).toBe('H1 (3), H2 (1)');
  expect(takenFrom({ ...used, serial_numbers: ['D1', 'D2'], batches: [] })).toBe('D1, D2');
  expect(takenFrom({ ...used, batches: [] })).toBe('');
});
