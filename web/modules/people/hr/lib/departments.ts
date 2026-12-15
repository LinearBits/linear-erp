import { addDays } from '@erp/kit/days';
import { sortRowsBy } from '@erp/kit/sort';
import { isCurrent, type DepartmentRow, type Person } from './people';

/**
 * Departments as a directory of teams: who leads each, how many people it
 * holds directly and with its sub-departments, and how it is changing.
 */

export interface DepartmentCard {
  readonly id: string;
  readonly name: string;
  readonly active: boolean;
  readonly parentId: string;
  readonly managerId: string;
  /** Current staff placed directly in the department. */
  readonly direct: number;
  /** Direct staff plus every sub-department's. */
  readonly total: number;
  readonly children: readonly string[];
  /** Current staff hired within the window. */
  readonly newHires: number;
  readonly onLeave: number;
  readonly probation: number;
  /** The manager is not on staff any more (or was never set). */
  readonly managerMissing: boolean;
  /** Depth in the tree: 0 for a top-level department. */
  readonly depth: number;
}

/** Every department with its headcounts, ordered as a tree (parents before children, by name). */
export function departmentCards(
  departments: readonly DepartmentRow[],
  people: readonly Person[],
  today: string,
  hireWindowDays = 90,
): DepartmentCard[] {
  const since = addDays(today, -hireWindowDays);
  const staff = people.filter(isCurrent);
  const onStaff = new Set(staff.map((p) => p.id));
  const hiredLately = (own: readonly Person[]) =>
    own.filter((p) => p.hireDate && p.hireDate >= since && p.hireDate <= today).length;
  const known = new Set(departments.map((d) => d.id));
  const children = new Map<string, string[]>();
  for (const d of departments) {
    const parent = d.parentId && known.has(d.parentId) && d.parentId !== d.id ? d.parentId : '';
    const list = children.get(parent) ?? [];
    list.push(d.id);
    children.set(parent, list);
  }
  const byId = new Map(departments.map((d) => [d.id, d]));
  const direct = new Map<string, Person[]>();
  for (const person of staff) {
    if (!known.has(person.departmentId)) continue;
    const list = direct.get(person.departmentId) ?? [];
    list.push(person);
    direct.set(person.departmentId, list);
  }

  const totals = new Map<string, number>();
  const visiting = new Set<string>();
  const totalOf = (id: string): number => {
    const cached = totals.get(id);
    if (cached !== undefined) return cached;
    if (visiting.has(id)) return 0; // a parent loop in the data
    visiting.add(id);
    const sum =
      (direct.get(id)?.length ?? 0) +
      (children.get(id) ?? []).reduce((acc, child) => acc + totalOf(child), 0);
    visiting.delete(id);
    totals.set(id, sum);
    return sum;
  };

  const out: DepartmentCard[] = [];
  const seen = new Set<string>();
  const walk = (parent: string, depth: number) => {
    const ids = [...(children.get(parent) ?? [])].sort((a, b) =>
      (byId.get(a)?.name ?? '').localeCompare(byId.get(b)?.name ?? ''),
    );
    for (const id of ids) {
      if (seen.has(id)) continue;
      seen.add(id);
      const d = byId.get(id)!;
      const own = direct.get(id) ?? [];
      out.push({
        id,
        name: d.name,
        active: d.active,
        parentId: d.parentId,
        managerId: d.managerId,
        direct: own.length,
        total: totalOf(id),
        children: children.get(id) ?? [],
        newHires: hiredLately(own),
        onLeave: own.filter((p) => p.status === 'on_leave').length,
        probation: own.filter((p) => p.status === 'probation').length,
        managerMissing: !d.managerId || !onStaff.has(d.managerId),
        depth,
      });
      walk(id, depth + 1);
    }
  };
  walk('', 0);
  // Departments caught in a parent loop never hang off the root; list them last.
  for (const d of departments) {
    if (seen.has(d.id)) continue;
    seen.add(d.id);
    const own = direct.get(d.id) ?? [];
    out.push({
      id: d.id,
      name: d.name,
      active: d.active,
      parentId: d.parentId,
      managerId: d.managerId,
      direct: own.length,
      total: own.length,
      children: [],
      newHires: hiredLately(own),
      onLeave: own.filter((p) => p.status === 'on_leave').length,
      probation: own.filter((p) => p.status === 'probation').length,
      managerMissing: !d.managerId || !onStaff.has(d.managerId),
      depth: 0,
    });
  }
  return out;
}

/** Current staff in no known department. */
export function unplaced(departments: readonly DepartmentRow[], people: readonly Person[]): number {
  const known = new Set(departments.map((d) => d.id));
  return people.filter((p) => isCurrent(p) && !known.has(p.departmentId)).length;
}

export function matchesDepartment(card: DepartmentCard, needle: string, managerName: string) {
  const q = needle.trim().toLowerCase();
  return !q || card.name.toLowerCase().includes(q) || managerName.toLowerCase().includes(q);
}

const TEAM_SORT_KEYS = ['name', 'manager', 'direct', 'total', 'new', 'leave', 'probation'] as const;

/** The teams table's sort values: a column key, or `-key` for descending. */
export const TEAM_SORTS: readonly string[] = TEAM_SORT_KEYS.flatMap((key) => [key, `-${key}`]);

/**
 * The cards in a table column's order (`-key` descending, ties keep their
 * place, a department without a manager last); an empty or unknown sort keeps
 * the tree order.
 */
export function sortDepartmentCards(
  cards: readonly DepartmentCard[],
  sort: string,
  managerOf: (card: DepartmentCard) => string,
): readonly DepartmentCard[] {
  return sortRowsBy(cards, sort, {
    name: (card) => card.name,
    manager: managerOf,
    direct: (card) => card.direct,
    total: (card) => card.total,
    new: (card) => card.newHires,
    leave: (card) => card.onLeave,
    probation: (card) => card.probation,
  });
}
