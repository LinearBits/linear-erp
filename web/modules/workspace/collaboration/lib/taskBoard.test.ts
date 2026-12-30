import { describe, expect, it } from 'vitest';
import { assigneeColumns, UNASSIGNED } from './projectDetail';
import { errorText, fieldIn, progressOf, projectPagePath, taskRecordPath, text } from './records';
import {
  parseGrouping,
  planTaskMove,
  taskColumnOf,
  taskGroupColumns,
  visibleTasks,
} from './taskBoard';
import { tasksSurface } from './tasks';

const past = new Date(Date.now() - 3 * 86_400_000).toISOString();

const tasks = [
  {
    id: 't1',
    title: 'Ship invoice export',
    status: 'todo',
    priority: 'urgent',
    assigned_to: 'u1',
    assigned_to_name: 'Amira',
    due_at: past,
  },
  {
    id: 't2',
    title: 'Write release notes',
    status: 'in_progress',
    priority: 'low',
    assigned_to: 'u2',
    assigned_to_name: 'Omar',
  },
  {
    id: 't3',
    title: 'Fix invoice totals',
    status: 'completed',
    priority: 'high',
    assigned_to: 'u3',
    assigned_to_name: 'Lina',
  },
  { id: 't4', title: 'Plan sprint', status: 'review', priority: 'medium' },
];

describe('task board grouping', () => {
  it('reads the grouping from ?by=', () => {
    expect(parseGrouping('assignee')).toBe('assignee');
    expect(parseGrouping(null)).toBe('status');
    expect(parseGrouping('nonsense')).toBe('status');
  });

  it('files a task under its stage or the person holding it', () => {
    expect(taskColumnOf('status')(tasks[1]!)).toBe('in_progress');
    expect(taskColumnOf('assignee')(tasks[1]!)).toBe('u2');
    expect(taskColumnOf('assignee')(tasks[3]!)).toBe(UNASSIGNED);
  });
});

describe('visible tasks', () => {
  it('filters by priority, title and completed work', () => {
    const ids = (rows: readonly { id?: unknown }[]) => rows.map((t) => t.id);
    expect(ids(visibleTasks(tasks))).toEqual(['t1', 't2', 't3', 't4']);
    expect(ids(visibleTasks(tasks, { priority: 'high' }))).toEqual(['t1', 't3']);
    expect(ids(visibleTasks(tasks, { query: '  INVOICE ' }))).toEqual(['t1', 't3']);
    expect(ids(visibleTasks(tasks, { query: 'invoice', hideCompleted: true }))).toEqual(['t1']);
  });

  it('combines an assignee with deadline filters and excludes completed tasks from date views', () => {
    const now = new Date('2026-11-28T12:00:00');
    const rows = [
      { ...tasks[0]!, due_at: '2026-11-27' },
      { ...tasks[1]!, due_at: '2026-11-28' },
      { ...tasks[2]!, due_at: '2026-11-27' },
      { ...tasks[3]!, due_at: '2026-12-04' },
      { id: 't5', status: 'todo', due_at: '2026-12-05' },
      { id: 't6', status: 'todo' },
    ];
    expect(visibleTasks(rows, { deadline: 'overdue', now }).map((task) => task.id)).toEqual(['t1']);
    expect(visibleTasks(rows, { deadline: 'today', now }).map((task) => task.id)).toEqual(['t2']);
    expect(visibleTasks(rows, { deadline: 'week', now }).map((task) => task.id)).toEqual([
      't2',
      't4',
    ]);
    expect(
      visibleTasks(rows, { deadline: 'undated', assignee: UNASSIGNED, now }).map((task) => task.id),
    ).toEqual(['t6']);
    expect(
      visibleTasks(rows, { deadline: 'week', assignee: 'u2', now }).map((task) => task.id),
    ).toEqual(['t2']);
  });
});

describe('task group columns', () => {
  const people = assigneeColumns(tasks);

  it('notes overdue work per stage and keeps Completed as a drop target when it is hidden', () => {
    const columns = taskGroupColumns('status', tasks, people);
    expect(columns.map((c) => c.id)).toEqual(['todo', 'in_progress', 'review', 'completed']);
    expect(columns[0]!.meta).toBe('1 overdue');
    expect(columns[1]!.meta).toBeUndefined();
    const open = taskGroupColumns('status', tasks, people, { hideCompleted: true });
    expect(open.map((c) => c.id)).toEqual(['todo', 'in_progress', 'review', 'completed']);
    expect(open[3]!.meta).toBe('Completed tasks hidden');
  });

  it('keeps everyone, Unassigned first, as a drop target even when hiding done work', () => {
    const all = taskGroupColumns('assignee', tasks, people);
    expect(all.map((c) => c.id)).toEqual([UNASSIGNED, 'u1', 'u2', 'u3']);
    expect(all[0]!.tone).toBe('warn');
    expect(all.find((c) => c.id === 'u1')!.meta).toBe('1 open · 1 overdue');
    const open = taskGroupColumns('assignee', tasks, people, { hideCompleted: true });
    expect(open.map((c) => c.id)).toEqual([UNASSIGNED, 'u1', 'u2', 'u3']);
  });
});

describe('planning a move', () => {
  const people = assigneeColumns(tasks);
  const now = new Date('2026-12-01T10:00:00Z');

  it('re-stages a task, stamping completion', () => {
    expect(planTaskMove('status', 'completed', people, now)).toEqual({
      patch: { status: 'completed', completed_date: now.toISOString() },
      done: 'Moved to Completed',
      failed: 'Could not move the task.',
    });
  });

  it('reassigns a task, or clears its assignee', () => {
    expect(planTaskMove('assignee', 'u2', people, now)).toEqual({
      patch: { assigned_to: 'u2', assigned_to_name: 'Omar' },
      done: 'Assigned to Omar',
      failed: 'Could not reassign the task.',
    });
    expect(planTaskMove('assignee', UNASSIGNED, people, now)).toMatchObject({
      patch: { assigned_to: null, assigned_to_name: null },
      done: 'Unassigned',
    });
  });

  it('never saves the unnamed column’s placeholder as a person’s name', () => {
    const unnamed = assigneeColumns([{ id: 't9', status: 'todo', assigned_to: 'u9' }]);
    expect(planTaskMove('assignee', 'u9', unnamed, now)).toMatchObject({
      patch: { assigned_to: 'u9', assigned_to_name: null },
      done: 'Assigned to them',
    });
  });
});

describe('task actions', () => {
  it('offers Assign only to roles that can both save the task and read the people to pick', () => {
    expect(tasksSurface.actions?.find((a) => a.id === 'assign')?.permission).toBe('tasks:assign');
  });
});

describe('record helpers', () => {
  it('reads text, progress, fields and errors safely', () => {
    expect(text({ title: '  Hi ' }, 'title')).toBe('Hi');
    expect(text({ title: 4 }, 'title')).toBe('');
    expect(progressOf({ progress: '140' })).toBe(100);
    expect(progressOf({ progress: 'x' })).toBe(0);
    expect(fieldIn([], 'budget')).toEqual({ key: 'budget', label: 'budget', type: 'text' });
    expect(errorText(new Error('Nope'), 'Fallback')).toBe('Nope');
    expect(errorText('boom', 'Fallback')).toBe('Fallback');
  });

  it('builds the module paths with encoded ids', () => {
    expect(taskRecordPath('a b')).toBe('/erp/collaboration/tasks?record=a%20b');
    expect(projectPagePath('p1')).toBe('/erp/collaboration/project?id=p1');
  });
});
