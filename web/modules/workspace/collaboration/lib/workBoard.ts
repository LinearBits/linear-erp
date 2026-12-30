import type { ErpTone, ErpRecord } from '@erp/kit/entity';
import { dayShortLabel, isIsoDay, localDayOf, localDayStart, localIsoDay } from '@erp/kit/days';

/**
 * The work board (linear-erp `TaskKanban`): tasks in their four columns. A
 * help-desk ticket on the same table keeps its own statuses and stays off it.
 */
export const TASK_COLUMNS: readonly { id: string; title: string; tone: ErpTone }[] = [
  { id: 'todo', title: 'To do', tone: 'neutral' },
  { id: 'in_progress', title: 'In progress', tone: 'accent' },
  { id: 'review', title: 'In review', tone: 'warn' },
  { id: 'completed', title: 'Completed', tone: 'good' },
];

const BOARD_STATUSES = TASK_COLUMNS.map((c) => c.id);

/**
 * Tasks linked to a project carry it as `linked_entity_type: 'Project'`. The
 * steps under a task are ticked off inside it, so they are no cards of their own.
 */
export function taskBoardFilter(projectId: string): Record<string, unknown> {
  return {
    status: { $in: BOARD_STATUSES },
    parent_task_id: null,
    ...(projectId ? { linked_entity_type: 'Project', linked_entity_id: projectId } : {}),
  };
}

/** The save a move makes: `completed_date` follows the status, as the task manager writes it. */
export function taskMovePatch(to: string, now: Date = new Date()): Record<string, unknown> {
  return { status: to, completed_date: to === 'completed' ? now.toISOString() : null };
}

export interface DueInfo {
  readonly label: string;
  readonly tone: 'bad' | 'warn' | 'neutral';
}

const DAY_MS = 86_400_000;

function dueTime(task: ErpRecord): number {
  const value = String(task['due_at'] ?? '');
  return Date.parse(isIsoDay(value) ? localDayStart(value) : value);
}

/** "Overdue 3 d", "Due today", "Due tomorrow", "Due Dec 4"; null when done or undated. */
export function dueInfo(task: ErpRecord, now: Date = new Date()): DueInfo | null {
  if (String(task['status'] ?? '').toLowerCase() === 'completed') return null;
  const at = dueTime(task);
  if (!Number.isFinite(at)) return null;
  const day = localDayOf(task['due_at']);
  if (!day) return null;
  const days = (Date.parse(day) - Date.parse(localIsoDay(now))) / DAY_MS;
  if (days < 0) {
    return { label: `Overdue ${-days} d`, tone: 'bad' };
  }
  if (days === 0)
    return {
      label: 'Due today',
      tone: !isIsoDay(task['due_at']) && at < now.getTime() ? 'bad' : 'warn',
    };
  if (days === 1) return { label: 'Due tomorrow', tone: 'warn' };
  return { label: `Due ${dayShortLabel(day)}`, tone: 'neutral' };
}

export interface BoardStats {
  readonly open: number;
  readonly inProgress: number;
  readonly review: number;
  readonly completed: number;
  readonly overdue: number;
  readonly urgent: number;
}

export function boardStats(tasks: readonly ErpRecord[], now: Date = new Date()): BoardStats {
  let open = 0;
  let inProgress = 0;
  let review = 0;
  let completed = 0;
  let overdue = 0;
  let urgent = 0;
  for (const task of tasks) {
    const status = String(task['status'] ?? '').toLowerCase();
    if (status === 'completed') {
      completed++;
      continue;
    }
    open++;
    if (status === 'in_progress') inProgress++;
    if (status === 'review') review++;
    if (dueInfo(task, now)?.tone === 'bad') overdue++;
    const priority = String(task['priority'] ?? '').toLowerCase();
    if (priority === 'urgent' || priority === 'high') urgent++;
  }
  return { open, inProgress, review, completed, overdue, urgent };
}

const PRIORITY_RANK: Readonly<Record<string, number>> = { urgent: 0, high: 1, medium: 2, low: 3 };

/** Urgent first, then by due date (undated last), then newest. */
export function compareTasks(a: ErpRecord, b: ErpRecord): number {
  const pa = PRIORITY_RANK[String(a['priority'] ?? '').toLowerCase()] ?? 2;
  const pb = PRIORITY_RANK[String(b['priority'] ?? '').toLowerCase()] ?? 2;
  if (pa !== pb) return pa - pb;
  return compareDeadlines(a, b);
}

export function compareDeadlines(a: ErpRecord, b: ErpRecord): number {
  const da = dueTime(a);
  const db = dueTime(b);
  const ha = Number.isFinite(da);
  const hb = Number.isFinite(db);
  if (ha !== hb) return ha ? -1 : 1;
  if (ha && hb && da !== db) return da - db;
  return String(b['created_at'] ?? '').localeCompare(String(a['created_at'] ?? ''));
}
