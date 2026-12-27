import { describe, expect, it } from 'vitest';
import {
  draftProblem,
  myStandIns,
  newDraft,
  standInCovers,
  standInDays,
  type StandIn,
  type StandInList,
} from './standIns';

const row = (over: Partial<StandIn>): StandIn => ({
  id: 's1',
  approver_id: 'amal',
  approver_name: 'Amal',
  stand_in_id: 'omar',
  stand_in_name: 'Omar',
  starts_on: '2026-12-24',
  ends_on: '2027-01-03',
  record_types: [],
  state: 'active',
  can_edit: true,
  can_end: true,
  ...over,
});
const list = (items: readonly StandIn[]): StandInList => ({
  today: '2026-12-24',
  items,
  people: [
    { id: 'omar', name: 'Omar', can_name_for: false },
    { id: 'amal', name: 'Amal', can_name_for: true },
  ],
  record_types: ['purchase_order'],
});

describe('stand-ins', () => {
  it('names the days and what is covered', () => {
    expect(standInDays({ starts_on: '2026-12-24', ends_on: '2026-12-24' })).not.toContain(' to ');
    expect(standInDays(row({}))).toContain(' to ');
    expect(standInCovers([])).toBe('Every request');
    expect(standInCovers(['purchase_order', 'expense'])).toBe('Purchase order, expense');
  });

  it('starts a draft from the viewer, for today', () => {
    expect(newDraft(list([]), 'amal')).toMatchObject({ approver: 'amal', from: '2026-12-24' });
    expect(newDraft(list([]), 'omar')).toMatchObject({ approver: 'amal' });
  });

  it('says what is missing', () => {
    const draft = { ...newDraft(list([]), 'amal'), standIn: 'omar' };
    expect(draftProblem(draft)).toBe('');
    expect(draftProblem({ ...draft, standIn: '' })).toBe('Choose who stands in.');
    expect(draftProblem({ ...draft, to: '2026-12-01' })).toBe('The last day is before the first.');
  });

  it('finds the ones in force that concern the viewer', () => {
    const all = list([row({}), row({ id: 's2', state: 'upcoming' })]);
    expect(myStandIns(all, 'omar').decidesFor.map((r) => r.id)).toEqual(['s1']);
    expect(myStandIns(all, 'amal').decidedBy.map((r) => r.id)).toEqual(['s1']);
    expect(myStandIns(undefined, 'amal').decidedBy).toEqual([]);
  });
});
