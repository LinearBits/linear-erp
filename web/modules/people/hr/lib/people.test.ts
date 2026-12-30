import { describe, expect, it } from 'vitest';
import {
  filterRoster,
  headcountByDepartment,
  hiresAround,
  onboardingRoster,
  onboardingTotals,
  returnDay,
  statusMix,
  summarizeChecklist,
  toChecklistItem,
  toLeave,
  toPerson,
  type DepartmentRow,
  type Person,
} from './people';

function person(id: string, extra: Partial<Person> = {}): Person {
  return {
    id,
    name: id.toUpperCase(),
    title: '',
    departmentId: '',
    managerId: '',
    status: 'active',
    hireDate: null,
    email: '',
    ...extra,
  };
}

const departments: DepartmentRow[] = [
  { id: 'd1', name: 'Sales', parentId: '', managerId: '', active: true },
  { id: 'd2', name: 'Ops', parentId: '', managerId: '', active: true },
];

describe('people records', () => {
  it('reads employees, leave and checklist items from raw records', () => {
    expect(toPerson({ id: 'e1', full_name: ' Amira ', hire_date: '2026-11-01T00:00:00Z' })).toEqual(
      expect.objectContaining({
        id: 'e1',
        name: 'Amira',
        hireDate: '2026-11-01',
        status: 'active',
      }),
    );
    expect(toPerson({ full_name: 'No id' })).toBeNull();
    const leave = toLeave({
      id: 'l1',
      employee_id: 'e1',
      start_date: '2026-11-27T00:00:00Z',
      end_date: '2026-11-28T00:00:00Z',
      days: 2,
      status: 'approved',
    });
    expect(leave).toEqual(expect.objectContaining({ start: '2026-11-27', end: '2026-11-28' }));
    expect(returnDay(leave!)).toBe('2026-11-29');
    expect(toChecklistItem({ id: 't1', status: 'completed', linked_entity_id: 'e1' })?.done).toBe(
      true,
    );
  });

  it('counts current staff per department, with a bucket for the unassigned', () => {
    const people = [
      person('a', { departmentId: 'd1' }),
      person('b', { departmentId: 'd1' }),
      person('c', { departmentId: 'gone' }),
      person('d', { departmentId: 'd2', status: 'terminated' }),
    ];
    expect(headcountByDepartment(people, departments)).toEqual([
      { id: 'd1', name: 'Sales', count: 2 },
      { id: '', name: 'No department', count: 1 },
    ]);
    expect(statusMix(people)[0]).toEqual({ status: 'active', count: 3 });
  });

  it('splits recent hires from starts still ahead', () => {
    const people = [
      person('old', { hireDate: '2026-01-01' }),
      person('new', { hireDate: '2026-11-20' }),
      person('newer', { hireDate: '2026-11-25' }),
      person('soon', { hireDate: '2026-12-02' }),
      person('left', { hireDate: '2026-11-21', status: 'resigned' }),
    ];
    const { recent, upcoming } = hiresAround(people, '2026-11-28', 30);
    expect(recent.map((p) => p.id)).toEqual(['newer', 'new']);
    expect(upcoming.map((p) => p.id)).toEqual(['soon']);
  });

  it('builds the onboarding roster newest hire first with checklist progress', () => {
    const people = [
      person('a', { hireDate: '2026-10-01', departmentId: 'd1' }),
      person('b', { hireDate: '2026-11-01' }),
      person('x', { status: 'terminated' }),
    ];
    const items = [
      { id: 't1', employeeId: 'a', title: 'Contract', done: true },
      { id: 't2', employeeId: 'a', title: 'Laptop', done: false },
    ];
    const roster = onboardingRoster(people, departments, items);
    expect(roster.map((r) => r.person.id)).toEqual(['b', 'a']);
    expect(roster[1]?.progress).toEqual({ done: 1, total: 2, percent: 50 });
    expect(roster[1]?.department).toBe('Sales');
    expect(filterRoster(roster, '', 'none').map((r) => r.person.id)).toEqual(['b']);
    expect(filterRoster(roster, 'sales', 'open').map((r) => r.person.id)).toEqual(['a']);
    expect(summarizeChecklist([])).toEqual({ done: 0, total: 0, percent: 0 });
  });

  it('totals the roster for the onboarding tiles', () => {
    const people = [
      person('a', { hireDate: '2026-10-01' }),
      person('b', { hireDate: '2026-11-15' }),
      person('c', { hireDate: null }),
    ];
    const items = [
      { id: 't1', employeeId: 'a', title: 'Contract', done: true },
      { id: 't2', employeeId: 'a', title: 'Laptop', done: false },
      { id: 't3', employeeId: 'b', title: 'Contract', done: true },
    ];
    const roster = onboardingRoster(people, departments, items);
    expect(onboardingTotals(roster, '2026-11-01', '2026-11-30')).toEqual({
      newHires: 1,
      inProgress: 1,
      finished: 1,
      without: 1,
      openItems: 1,
    });
    expect(onboardingTotals(roster, '2026-11-01', '2026-11-14').newHires).toBe(0);
    expect(onboardingTotals([], '2026-11-01', '2026-11-30')).toEqual({
      newHires: 0,
      inProgress: 0,
      finished: 0,
      without: 0,
      openItems: 0,
    });
  });
});
