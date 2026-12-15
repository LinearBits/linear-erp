import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { text } from './records';
import { dueInfo, TASK_COLUMNS } from './workBoard';

/**
 * One project in full (linear-erp `ProjectsHub` detail): its tasks — linked
 * as `linked_entity_type: 'Project'` — counted by stage, how far along the
 * work is, and where the calendar stands against the project's dates.
 */

const hours = (value: unknown): number => {
  const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(n) && n > 0 ? n : 0;
};

export interface ProjectProgress {
  readonly total: number;
  /** Tasks per board stage (`todo`, `in_progress`, `review`, `completed`). */
  readonly byStatus: Readonly<Record<string, number>>;
  readonly done: number;
  readonly open: number;
  readonly overdue: number;
  /** Share of tasks completed, 0–100; null without tasks. */
  readonly percent: number | null;
  /**
   * Share of estimated hours completed, 0–100, when every task has an
   * estimate; null otherwise (a half-estimated plan would mislead).
   */
  readonly hoursPercent: number | null;
  readonly estimatedHours: number;
  readonly actualHours: number;
}

export function projectProgress(
  tasks: readonly ErpRecord[],
  now: Date = new Date(),
): ProjectProgress {
  const byStatus: Record<string, number> = Object.fromEntries(TASK_COLUMNS.map((c) => [c.id, 0]));
  let done = 0;
  let overdue = 0;
  let estimated = 0;
  let estimatedDone = 0;
  let actual = 0;
  let unestimated = 0;
  for (const task of tasks) {
    const status = text(task, 'status').toLowerCase();
    if (status in byStatus) byStatus[status] = (byStatus[status] ?? 0) + 1;
    const complete = status === 'completed';
    if (complete) done++;
    else if (dueInfo(task, now)?.tone === 'bad') overdue++;
    const estimate = hours(task['estimated_hours']);
    if (estimate > 0) {
      estimated += estimate;
      if (complete) estimatedDone += estimate;
    } else {
      unestimated++;
    }
    actual += hours(task['actual_hours']);
  }
  const total = tasks.length;
  return {
    total,
    byStatus,
    done,
    open: total - done,
    overdue,
    percent: total > 0 ? Math.round((done / total) * 100) : null,
    hoursPercent:
      total > 0 && unestimated === 0 && estimated > 0
        ? Math.round((estimatedDone / estimated) * 100)
        : null,
    estimatedHours: Math.round(estimated * 10) / 10,
    actualHours: Math.round(actual * 10) / 10,
  };
}

const DAY_MS = 86_400_000;

export interface ProjectTimeline {
  /** Share of the planned days gone, 0–100; null without both dates. */
  readonly elapsedPercent: number | null;
  /** "12 days left", "Starts in 3 days", "4 days past the end", "Ends today". */
  readonly label: string;
  readonly tone: 'neutral' | 'warn' | 'bad' | 'good';
}

function dayStart(value: unknown): number | null {
  const at = Date.parse(String(value ?? '').slice(0, 10) + 'T00:00:00Z');
  return Number.isFinite(at) ? at : null;
}

/** Where today falls between the project's start and end dates. */
export function projectTimeline(project: ErpRecord, today: string): ProjectTimeline {
  const start = dayStart(project['start_date']);
  const end = dayStart(project['end_date']);
  const now = dayStart(today) ?? Date.now();
  const status = text(project, 'status').toLowerCase();
  if (status === 'completed') return { elapsedPercent: 100, label: 'Completed', tone: 'good' };
  if (status === 'cancelled') return { elapsedPercent: null, label: 'Cancelled', tone: 'neutral' };
  if (start !== null && now < start) {
    const days = Math.round((start - now) / DAY_MS);
    return { elapsedPercent: 0, label: `Starts in ${countOf(days, 'day')}`, tone: 'neutral' };
  }
  if (end === null) {
    return { elapsedPercent: null, label: 'No end date', tone: 'neutral' };
  }
  const left = Math.round((end - now) / DAY_MS);
  const elapsed =
    start !== null && end > start
      ? Math.max(0, Math.min(100, Math.round(((now - start) / (end - start)) * 100)))
      : null;
  if (left < 0)
    return { elapsedPercent: 100, label: `${countOf(-left, 'day')} past the end`, tone: 'bad' };
  if (left === 0) return { elapsedPercent: 100, label: 'Ends today', tone: 'warn' };
  return {
    elapsedPercent: elapsed,
    label: `${countOf(left, 'day')} left`,
    tone: left <= 7 ? 'warn' : 'neutral',
  };
}

/** The task fields a project task is created with, so it lands on the project. */
export function projectTaskDraft(
  project: ErpRecord,
  title: string,
  priority: string,
): Record<string, unknown> {
  return {
    title: title.trim(),
    status: 'todo',
    priority,
    progress: 0,
    linked_entity_type: 'Project',
    linked_entity_id: project.id,
    linked_entity_name: text(project, 'name') || null,
  };
}

/* ── Board by assignee ─────────────────────────────────────────────────── */

export const UNASSIGNED = 'unassigned';

export interface AssigneeColumn {
  readonly id: string;
  readonly title: string;
  readonly open: number;
}

/** The person a task is with: their user id, or {@link UNASSIGNED}. */
export function assigneeOf(task: ErpRecord): string {
  return text(task, 'assigned_to') || UNASSIGNED;
}

/** The column title of an assignee whose tasks carry no name. */
export const UNNAMED_PERSON = 'Someone';

/**
 * One column per person holding a task, busiest first by open work, with
 * "Unassigned" leading so work nobody owns is seen first.
 */
export function assigneeColumns(tasks: readonly ErpRecord[]): AssigneeColumn[] {
  const people = new Map<string, { title: string; open: number }>();
  people.set(UNASSIGNED, { title: 'Unassigned', open: 0 });
  for (const task of tasks) {
    const id = assigneeOf(task);
    const entry = people.get(id) ?? {
      title: text(task, 'assigned_to_name') || UNNAMED_PERSON,
      open: 0,
    };
    if (entry.title === UNNAMED_PERSON && text(task, 'assigned_to_name'))
      entry.title = text(task, 'assigned_to_name');
    if (text(task, 'status').toLowerCase() !== 'completed') entry.open++;
    people.set(id, entry);
  }
  const [unassigned, ...rest] = [...people.entries()].map(([id, p]) => ({ id, ...p }));
  rest.sort((a, b) => b.open - a.open || a.title.localeCompare(b.title));
  return unassigned ? [unassigned, ...rest] : rest;
}

/** The save a drop on another person's column makes. */
export function assigneeMovePatch(to: string, name: string): Record<string, unknown> {
  return to === UNASSIGNED
    ? { assigned_to: null, assigned_to_name: null }
    : { assigned_to: to, assigned_to_name: name || null };
}
