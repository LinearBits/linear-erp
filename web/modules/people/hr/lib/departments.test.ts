import { describe, expect, it } from 'vitest';
import { departmentCards, matchesDepartment, sortDepartmentCards, unplaced } from './departments';
import {
  missingStandardItems,
  STANDARD_ONBOARDING,
  type DepartmentRow,
  type Person,
} from './people';

const dept = (id: string, parentId = '', managerId = ''): DepartmentRow => ({
  id,
  name: id.toUpperCase(),
  parentId,
  managerId,
  active: true,
});

const person = (id: string, departmentId: string, extra: Partial<Person> = {}): Person => ({
  id,
  name: id,
  title: '',
  departmentId,
  managerId: '',
  status: 'active',
  hireDate: null,
  email: '',
  ...extra,
});

describe('departmentCards', () => {
  const departments = [dept('ops', '', 'p1'), dept('kitchen', 'ops', 'gone'), dept('bar', 'ops')];
  const people = [
    person('p1', 'ops'),
    person('p2', 'kitchen', { hireDate: '2026-11-01' }),
    person('p3', 'kitchen', { status: 'on_leave' }),
    person('p4', 'bar', { status: 'probation' }),
    person('p5', 'bar', { status: 'terminated' }),
    person('p6', ''),
  ];
  const cards = departmentCards(departments, people, '2026-11-28');

  it('orders parents before children, by name', () => {
    expect(cards.map((c) => [c.id, c.depth])).toEqual([
      ['ops', 0],
      ['bar', 1],
      ['kitchen', 1],
    ]);
  });

  it('counts direct and rolled-up current staff', () => {
    const ops = cards.find((c) => c.id === 'ops')!;
    expect(ops).toMatchObject({ direct: 1, total: 4, managerMissing: false });
    const kitchen = cards.find((c) => c.id === 'kitchen')!;
    expect(kitchen).toMatchObject({ direct: 2, total: 2, newHires: 1, onLeave: 1 });
    expect(kitchen.managerMissing).toBe(true);
    expect(cards.find((c) => c.id === 'bar')).toMatchObject({ direct: 1, probation: 1 });
  });

  it('survives a parent loop', () => {
    const loop = departmentCards(
      [dept('a', 'b'), dept('b', 'a')],
      [person('x', 'a')],
      '2026-11-28',
    );
    expect(loop.map((c) => c.id).sort()).toEqual(['a', 'b']);
  });

  it('counts the new hires of a department caught in a parent loop', () => {
    const loop = departmentCards(
      [dept('a', 'b'), dept('b', 'a')],
      [person('x', 'a', { hireDate: '2026-11-01' }), person('y', 'a', { hireDate: '2025-01-01' })],
      '2026-11-28',
    );
    expect(loop.find((c) => c.id === 'a')).toMatchObject({ direct: 2, newHires: 1 });
    expect(loop.find((c) => c.id === 'b')).toMatchObject({ direct: 0, newHires: 0 });
  });

  it('counts people with no department and matches search', () => {
    expect(unplaced(departments, people)).toBe(1);
    expect(matchesDepartment(cards[0]!, 'op', '')).toBe(true);
    expect(matchesDepartment(cards[0]!, 'amira', 'Amira Hassan')).toBe(true);
    expect(matchesDepartment(cards[0]!, 'zzz', 'Amira')).toBe(false);
  });
});

describe('missingStandardItems', () => {
  it('offers only standard steps not already listed', () => {
    const missing = missingStandardItems([
      { id: '1', employeeId: 'e', title: '  sign the employment   contract ', done: false },
    ]);
    expect(missing).toHaveLength(STANDARD_ONBOARDING.length - 1);
    expect(missing).not.toContain('Sign the employment contract');
  });
});

describe('sortDepartmentCards', () => {
  const cards = departmentCards(
    [dept('ops'), dept('eng'), dept('hr')],
    [person('a', 'eng'), person('b', 'eng'), person('c', 'hr')],
    '2026-12-01',
  );
  const names = (sorted: readonly { readonly name: string }[]) => sorted.map((c) => c.name);

  it('keeps the tree order without a sort', () => {
    expect(names(sortDepartmentCards(cards, '', () => ''))).toEqual(names(cards));
    expect(names(sortDepartmentCards(cards, 'bogus', () => ''))).toEqual(names(cards));
  });

  it('sorts names and figures both ways', () => {
    expect(names(sortDepartmentCards(cards, 'name', () => ''))).toEqual(['ENG', 'HR', 'OPS']);
    expect(names(sortDepartmentCards(cards, '-direct', () => ''))).toEqual(['ENG', 'HR', 'OPS']);
    expect(names(sortDepartmentCards(cards, 'direct', () => ''))).toEqual(['OPS', 'HR', 'ENG']);
  });

  it('sorts by the manager name it is given', () => {
    const managers = new Map([
      ['ENG', 'Zoe'],
      ['HR', 'Ann'],
      ['OPS', 'Bo'],
    ]);
    const manager = (c: { readonly name: string }) => managers.get(c.name) ?? '';
    expect(names(sortDepartmentCards(cards, 'manager', manager))).toEqual(['HR', 'OPS', 'ENG']);
  });

  it('puts a department without a manager last in both directions', () => {
    const manager = (c: { readonly name: string }) => (c.name === 'HR' ? '' : c.name);
    expect(names(sortDepartmentCards(cards, 'manager', manager))).toEqual(['ENG', 'OPS', 'HR']);
    expect(names(sortDepartmentCards(cards, '-manager', manager))).toEqual(['OPS', 'ENG', 'HR']);
  });
});
