import { addDays, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * People data as the HR screens read it: employees, departments, leave and
 * onboarding checklist items, shaped from raw ERP records. Pure, so the hub,
 * org chart, onboarding and leave calendar share one tested reading.
 */

/** Employment statuses of people still on staff (linear-erp `CURRENT_EMPLOYMENT_STATUSES`). */
export const CURRENT_EMPLOYMENT = ['active', 'probation', 'on_leave'] as const;

export const EMPLOYEE_FIELDS = [
  'id',
  'full_name',
  'job_title',
  'department_id',
  'manager_id',
  'employment_status',
  'hire_date',
  'email',
] as const;

export const DEPARTMENT_FIELDS = [
  'id',
  'name',
  'code',
  'parent_department_id',
  'manager_id',
  'is_active',
] as const;

export const LEAVE_FIELDS = [
  'id',
  'employee_id',
  'leave_type_id',
  'start_date',
  'end_date',
  'days',
  'status',
] as const;

/** An onboarding checklist item is a Task linked to the employee under this type. */
export const ONBOARDING_LINK_TYPE = 'EmployeeOnboarding';
export const TASK_DONE = 'completed';
export const TASK_OPEN = 'todo';
export const TASK_FIELDS = ['id', 'title', 'status', 'linked_entity_id', 'created_at'] as const;

export interface Person {
  readonly id: string;
  readonly name: string;
  readonly title: string;
  readonly departmentId: string;
  readonly managerId: string;
  readonly status: string;
  readonly hireDate: string | null;
  readonly email: string;
}

export interface DepartmentRow {
  readonly id: string;
  readonly name: string;
  readonly parentId: string;
  readonly managerId: string;
  readonly active: boolean;
}

export interface LeaveRow {
  readonly id: string;
  readonly employeeId: string;
  readonly typeId: string;
  /** First and last day off, `YYYY-MM-DD`. */
  readonly start: string;
  readonly end: string;
  readonly days: number;
  readonly status: string;
}

export interface ChecklistItem {
  readonly id: string;
  readonly employeeId: string;
  readonly title: string;
  readonly done: boolean;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

export function toPerson(record: ErpRecord): Person | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    name: text(record['full_name']) || 'Unnamed employee',
    title: text(record['job_title']),
    departmentId: text(record['department_id']),
    managerId: text(record['manager_id']),
    status: text(record['employment_status']) || 'active',
    hireDate: isoDayOf(record['hire_date']),
    email: text(record['email']),
  };
}

export function toDepartment(record: ErpRecord): DepartmentRow | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    name: text(record['name']) || 'Unnamed department',
    parentId: text(record['parent_department_id']),
    managerId: text(record['manager_id']),
    active: record['is_active'] !== false,
  };
}

export function toLeave(record: ErpRecord): LeaveRow | null {
  const id = text(record.id);
  const start = isoDayOf(record['start_date']);
  const end = isoDayOf(record['end_date']) ?? start;
  if (!id || !start || !end) return null;
  const days = Number(record['days']);
  return {
    id,
    employeeId: text(record['employee_id']),
    typeId: text(record['leave_type_id']),
    start,
    end: end < start ? start : end,
    days: Number.isFinite(days) ? days : 0,
    status: text(record['status']),
  };
}

export function toChecklistItem(record: ErpRecord): ChecklistItem | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    employeeId: text(record['linked_entity_id']),
    title: text(record['title']) || 'Untitled item',
    done: record['status'] === TASK_DONE,
  };
}

export function isCurrent(person: Person): boolean {
  return (CURRENT_EMPLOYMENT as readonly string[]).includes(person.status);
}

export function coversDay(leave: LeaveRow, day: string): boolean {
  return leave.start <= day && day <= leave.end;
}

/** The first day back: the day after the last day off. */
export function returnDay(leave: LeaveRow): string {
  return addDays(leave.end, 1);
}

export interface DepartmentHeadcount {
  readonly id: string;
  readonly name: string;
  readonly count: number;
}

/** Current staff per department, largest first; people without one land in "No department". */
export function headcountByDepartment(
  people: readonly Person[],
  departments: readonly DepartmentRow[],
): DepartmentHeadcount[] {
  const names = new Map(departments.map((d) => [d.id, d.name]));
  const counts = new Map<string, number>();
  for (const person of people) {
    if (!isCurrent(person)) continue;
    const key = names.has(person.departmentId) ? person.departmentId : '';
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  return [...counts.entries()]
    .map(([id, count]) => ({ id, name: id ? (names.get(id) ?? id) : 'No department', count }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
}

/** How many people hold each employment status, most common first. */
export function statusMix(people: readonly Person[]): { status: string; count: number }[] {
  const counts = new Map<string, number>();
  for (const person of people) counts.set(person.status, (counts.get(person.status) ?? 0) + 1);
  return [...counts.entries()]
    .map(([status, count]) => ({ status, count }))
    .sort((a, b) => b.count - a.count || a.status.localeCompare(b.status));
}

/**
 * Current staff hired within `days` up to `today` (newest first), and those
 * whose start date is still ahead (soonest first).
 */
export function hiresAround(
  people: readonly Person[],
  today: string,
  days: number,
): { recent: Person[]; upcoming: Person[] } {
  const since = addDays(today, -days);
  const current = people.filter((p) => isCurrent(p) && p.hireDate);
  return {
    recent: current
      .filter((p) => p.hireDate! >= since && p.hireDate! <= today)
      .sort((a, b) => b.hireDate!.localeCompare(a.hireDate!) || a.name.localeCompare(b.name)),
    upcoming: current
      .filter((p) => p.hireDate! > today)
      .sort((a, b) => a.hireDate!.localeCompare(b.hireDate!) || a.name.localeCompare(b.name)),
  };
}

export interface ChecklistProgress {
  readonly done: number;
  readonly total: number;
  /** 0–100, rounded; 0 without items. */
  readonly percent: number;
}

export function summarizeChecklist(items: readonly ChecklistItem[]): ChecklistProgress {
  const done = items.filter((item) => item.done).length;
  const total = items.length;
  return { done, total, percent: total > 0 ? Math.round((done / total) * 100) : 0 };
}

export interface RosterEntry {
  readonly person: Person;
  readonly department: string;
  readonly items: readonly ChecklistItem[];
  readonly progress: ChecklistProgress;
}

/** Current employees, newest hires first, each with their onboarding checklist. */
export function onboardingRoster(
  people: readonly Person[],
  departments: readonly DepartmentRow[],
  items: readonly ChecklistItem[],
): RosterEntry[] {
  const names = new Map(departments.map((d) => [d.id, d.name]));
  const byEmployee = new Map<string, ChecklistItem[]>();
  for (const item of items) {
    const list = byEmployee.get(item.employeeId) ?? [];
    list.push(item);
    byEmployee.set(item.employeeId, list);
  }
  return people
    .filter(isCurrent)
    .sort(
      (a, b) => (b.hireDate ?? '').localeCompare(a.hireDate ?? '') || a.name.localeCompare(b.name),
    )
    .map((person) => {
      const own = byEmployee.get(person.id) ?? [];
      return {
        person,
        department: names.get(person.departmentId) ?? '',
        items: own,
        progress: summarizeChecklist(own),
      };
    });
}

export interface OnboardingTotals {
  /** Hired between the cut-off day and today. */
  readonly newHires: number;
  /** Checklists with steps left. */
  readonly inProgress: number;
  /** Checklists with every step done. */
  readonly finished: number;
  /** People without a checklist. */
  readonly without: number;
  /** Steps not done yet, across everyone. */
  readonly openItems: number;
}

/** The onboarding headline figures; `hiredSince` is the first day that counts as a new hire. */
export function onboardingTotals(
  roster: readonly RosterEntry[],
  hiredSince: string,
  today: string,
): OnboardingTotals {
  let newHires = 0;
  let inProgress = 0;
  let finished = 0;
  let without = 0;
  let openItems = 0;
  for (const { person, progress } of roster) {
    if (person.hireDate && person.hireDate >= hiredSince && person.hireDate <= today) newHires += 1;
    if (progress.total === 0) without += 1;
    else if (progress.done < progress.total) inProgress += 1;
    else finished += 1;
    openItems += progress.total - progress.done;
  }
  return { newHires, inProgress, finished, without, openItems };
}

export type RosterFilter = 'all' | 'open' | 'done' | 'none';

export function filterRoster(
  roster: readonly RosterEntry[],
  search: string,
  filter: RosterFilter = 'all',
): RosterEntry[] {
  const needle = search.trim().toLowerCase();
  return roster.filter((entry) => {
    const { done, total } = entry.progress;
    if (filter === 'open' && !(total > 0 && done < total)) return false;
    if (filter === 'done' && !(total > 0 && done === total)) return false;
    if (filter === 'none' && total > 0) return false;
    if (!needle) return true;
    return (
      entry.person.name.toLowerCase().includes(needle) ||
      entry.department.toLowerCase().includes(needle) ||
      entry.person.title.toLowerCase().includes(needle)
    );
  });
}

/** The usual first-weeks steps, offered as one-click items on a new hire's checklist. */
export const STANDARD_ONBOARDING: readonly string[] = [
  'Sign the employment contract',
  'Collect ID and bank details',
  'Set up work email and accounts',
  'Hand over equipment',
  'Meet the team and manager',
  'Complete required training',
];

/** Standard steps not on the checklist yet (matched without regard to case or spacing). */
export function missingStandardItems(items: readonly ChecklistItem[]): string[] {
  const have = new Set(items.map((item) => item.title.trim().toLowerCase().replace(/\s+/g, ' ')));
  return STANDARD_ONBOARDING.filter((title) => !have.has(title.toLowerCase()));
}
