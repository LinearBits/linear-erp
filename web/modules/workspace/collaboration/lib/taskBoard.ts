import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { addDays, localDayOf, localIsoDay } from '@erp/kit/days';
import {
  assigneeMovePatch,
  assigneeOf,
  UNASSIGNED,
  UNNAMED_PERSON,
  type AssigneeColumn,
} from './projectDetail';
import { text } from './records';
import { dueInfo, TASK_COLUMNS, taskMovePatch } from './workBoard';

/**
 * What the work board and a project's board share: how tasks are grouped
 * (`?by=`), which of them show, and the columns (or list groups) they fall in.
 */

export const TASK_GROUPINGS = [
  { value: 'status', label: 'By stage' },
  { value: 'assignee', label: 'By person' },
] as const;

export type TaskGrouping = (typeof TASK_GROUPINGS)[number]['value'];

/** `?by=assignee` groups by person; anything else by stage. */
export function parseGrouping(value: string | null): TaskGrouping {
  return value === 'assignee' ? 'assignee' : 'status';
}

export const TASK_VIEWS = ['board', 'list'] as const;
export type TaskView = (typeof TASK_VIEWS)[number];

export type PriorityView = 'all' | 'high';
export const DEADLINE_VIEWS = ['all', 'overdue', 'today', 'week', 'undated'] as const;
export type DeadlineView = (typeof DEADLINE_VIEWS)[number];

export const PRIORITY_VIEWS = [
  { value: 'all', label: 'All work' },
  { value: 'high', label: 'High and urgent' },
] as const;

const isCompleted = (task: ErpRecord) => text(task, 'status').toLowerCase() === 'completed';

/** The tasks a board shows after its filters: priority, a title search, completed work. */
export function visibleTasks(
  tasks: readonly ErpRecord[],
  {
    priority = 'all',
    query = '',
    hideCompleted = false,
    assignee = '',
    deadline = 'all',
    now = new Date(),
  }: {
    readonly priority?: PriorityView;
    readonly query?: string;
    readonly hideCompleted?: boolean;
    readonly assignee?: string;
    readonly deadline?: DeadlineView;
    readonly now?: Date;
  } = {},
): ErpRecord[] {
  const needle = query.trim().toLowerCase();
  const today = localIsoDay(now);
  const weekEnd = addDays(today, 6);
  return tasks.filter((task) => {
    if (hideCompleted && isCompleted(task)) return false;
    if (assignee && assigneeOf(task) !== assignee) return false;
    if (deadline !== 'all') {
      if (isCompleted(task)) return false;
      const day = localDayOf(task['due_at']);
      if (deadline === 'overdue' && dueInfo(task, now)?.tone !== 'bad') return false;
      if (deadline === 'today' && day !== today) return false;
      if (deadline === 'week' && (!day || day < today || day > weekEnd)) return false;
      if (deadline === 'undated' && day) return false;
    }
    if (priority === 'high') {
      const p = text(task, 'priority').toLowerCase();
      if (p !== 'high' && p !== 'urgent') return false;
    }
    return !needle || text(task, 'title').toLowerCase().includes(needle);
  });
}

/** The column a task falls in for a grouping. */
export function taskColumnOf(grouping: TaskGrouping): (task: ErpRecord) => string {
  return grouping === 'assignee' ? assigneeOf : (task) => text(task, 'status');
}

export interface TaskGroupColumn {
  readonly id: string;
  readonly title: string;
  readonly tone?: ErpTone | undefined;
  readonly meta?: string | undefined;
}

/**
 * One column per stage, or per person holding a task (`people`, from
 * `assigneeColumns`), each noting how many of its shown tasks are overdue.
 * Hiding completed work hides tasks, never columns: every column stays a drop
 * (and Move menu) target, so a task can still be completed or handed on.
 */
export function taskGroupColumns(
  grouping: TaskGrouping,
  shown: readonly ErpRecord[],
  people: readonly AssigneeColumn[],
  { hideCompleted = false }: { readonly hideCompleted?: boolean } = {},
): TaskGroupColumn[] {
  const columnOf = taskColumnOf(grouping);
  const lateIn = (id: string) =>
    shown.filter((t) => columnOf(t) === id && dueInfo(t)?.tone === 'bad').length;
  if (grouping === 'assignee') {
    return people.map((person) => {
      const late = lateIn(person.id);
      return {
        id: person.id,
        title: person.title,
        tone: person.id === UNASSIGNED ? ('warn' as const) : undefined,
        meta: [
          `${formatCount(shown.filter((task) => columnOf(task) === person.id && !isCompleted(task)).length)} open`,
          late ? `${formatCount(late)} overdue` : '',
        ]
          .filter(Boolean)
          .join(' · '),
      };
    });
  }
  return TASK_COLUMNS.map((column) => {
    const late = lateIn(column.id);
    const meta =
      hideCompleted && column.id === 'completed'
        ? 'Completed tasks hidden'
        : late
          ? `${formatCount(late)} overdue`
          : undefined;
    return { ...column, meta };
  });
}

export interface TaskMovePlan {
  readonly patch: Record<string, unknown>;
  /** The toast once it is saved. */
  readonly done: string;
  /** The toast when the server gives no reason for refusing it. */
  readonly failed: string;
}

/** The save a drop on another column makes, and what to tell the viewer. */
export function planTaskMove(
  grouping: TaskGrouping,
  to: string,
  people: readonly AssigneeColumn[],
  now: Date = new Date(),
): TaskMovePlan {
  if (grouping === 'assignee') {
    const title = people.find((p) => p.id === to)?.title ?? '';
    const name = title === UNNAMED_PERSON ? '' : title;
    return {
      patch: assigneeMovePatch(to, name),
      done: to === UNASSIGNED ? 'Unassigned' : `Assigned to ${name || 'them'}`,
      failed: 'Could not reassign the task.',
    };
  }
  const stage = TASK_COLUMNS.find((c) => c.id === to);
  return {
    patch: taskMovePatch(to, now),
    done: `Moved to ${stage?.title ?? to}`,
    failed: 'Could not move the task.',
  };
}
