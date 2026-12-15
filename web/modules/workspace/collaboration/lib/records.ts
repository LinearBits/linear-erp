import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { erpModulePath } from '@erp/erpPaths';

/** A record's trimmed text field; '' when it is missing or not a string. */
export function text(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

/** A record's string id; '' when it has none. */
export function recordId(record: ErpRecord): string {
  return typeof record.id === 'string' ? record.id : '';
}

/** A surface's field by key, or a plain text field when it has none. */
export function fieldIn(fields: readonly ErpEntityField[], key: string): ErpEntityField {
  return fields.find((f) => f.key === key) ?? { key, label: key, type: 'text' };
}

/** A record's `progress`, clamped to 0–100. */
export function progressOf(record: ErpRecord): number {
  return Math.max(0, Math.min(100, Number(record['progress']) || 0));
}

/** The message a failed request carries, or `fallback`. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * Where focus goes once the `removed` rows leave a list: the first row after
 * them, else the nearest one before them; null when none is left.
 */
export function nextFocusId(ids: readonly string[], removed: readonly string[]): string | null {
  const gone = new Set(removed);
  const last = ids.findLastIndex((id) => gone.has(id));
  if (last === -1) return null;
  const after = ids.slice(last + 1).find((id) => !gone.has(id));
  return after ?? ids.slice(0, last).findLast((id) => !gone.has(id)) ?? null;
}

const withQuery = (page: string, key: string, value: string) =>
  `${erpModulePath('collaboration', page)}?${key}=${encodeURIComponent(value)}`;

/** A task's record sheet on the tasks list. */
export const taskRecordPath = (id: string) => withQuery('tasks', 'record', id);

/** A project's record sheet on the projects list (edit, status). */
export const projectRecordPath = (id: string) => withQuery('projects', 'record', id);

/** A project's own page: its board, progress and discussion. */
export const projectPagePath = (id: string) => withQuery('project', 'id', id);

/** The work board, narrowed to one project. */
export const projectBoardPath = (id: string) => withQuery('board', 'project', id);
