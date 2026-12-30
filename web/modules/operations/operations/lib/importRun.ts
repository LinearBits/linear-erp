import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { gatherCustomFields } from '@erp-platform/api/customFields';
import type { ImportField, ImportTarget } from './importTarget';
import { mappedColumn, type ColumnMapping, type ImportPlan } from './importPlan';

/**
 * An import runs on the server: the page uploads the rows of the file, the
 * server checks each against the records that are already there, and once it is
 * started the page can be closed. A finished one can be undone for 30 days.
 */

/** What a row about a record that is already there does. */
export type OnMatch = 'skip' | 'update' | 'add';

export interface MatchChoice {
  readonly onMatch: OnMatch;
  /** The field that tells a record is already there; '' when rows are only added. */
  readonly field: string;
}

export type ImportRunStatus =
  | 'draft'
  | 'pending'
  | 'in_progress'
  | 'completed'
  | 'partial'
  | 'failed'
  | 'cancelled'
  | 'rolling_back'
  | 'rolled_back';

export interface ImportCounts {
  readonly unchecked: number;
  readonly to_create: number;
  readonly to_update: number;
  readonly created: number;
  readonly updated: number;
  readonly skipped: number;
  readonly refused: number;
  readonly undone: number;
  readonly kept: number;
}

export interface ImportNote {
  readonly line: number;
  readonly status: 'to_update' | 'skipped' | 'refused' | 'undone' | 'kept' | (string & {});
  readonly message: string;
}

export interface ImportRun {
  readonly id: string;
  readonly entity: string;
  readonly entity_label: string;
  readonly file_name: string;
  readonly status: ImportRunStatus;
  readonly on_match: OnMatch;
  readonly match_field?: string | undefined;
  readonly total: number;
  readonly counts: ImportCounts;
  readonly notes: readonly ImportNote[];
  readonly ignored_fields: readonly string[];
  readonly problem?: string | undefined;
  readonly undo_until?: string | undefined;
  readonly can_undo: boolean;
  /** Whether the viewer started it, and so may let it go on. */
  readonly mine: boolean;
}

export interface ImportUpload {
  readonly target: ImportTarget;
  readonly fileName: string;
  readonly plan: ImportPlan;
  readonly match: MatchChoice;
}

export interface UploadProgress {
  readonly doing: 'sending' | 'checking';
  readonly done: number;
  readonly total: number;
}

interface UploadRow {
  readonly line: number;
  readonly data?: Record<string, unknown>;
  readonly problem?: string;
}

const MAX_ROWS_PER_CALL = 200;
/** The server takes requests of up to 1 MB. */
const MAX_BYTES_PER_CALL = 600 * 1024;

/** The rows in calls the server accepts. */
export function uploadBatches(
  rows: readonly UploadRow[],
  maxRows = MAX_ROWS_PER_CALL,
  maxBytes = MAX_BYTES_PER_CALL,
): UploadRow[][] {
  const encoder = new TextEncoder();
  const out: UploadRow[][] = [];
  let bytes = 0;
  for (const row of rows) {
    const size = encoder.encode(JSON.stringify(row)).length + 1;
    if (size > maxBytes)
      throw new Error(`Line ${row.line} is too large to upload. Shorten its values and try again.`);
    const current = out.at(-1);
    if (!current || current.length >= maxRows || bytes + size > maxBytes) {
      out.push([row]);
      bytes = size;
    } else {
      current.push(row);
      bytes += size;
    }
  }
  return out;
}

function uploadRows(plan: ImportPlan): UploadRow[] {
  const good = plan.records.map((record, i): UploadRow => ({
    line: plan.lines[i] ?? i + 2,
    data: gatherCustomFields(record),
  }));
  const bad = plan.issues.map((issue): UploadRow => ({
    line: issue.line,
    problem: issue.message,
  }));
  return [...good, ...bad].sort((a, b) => a.line - b.line);
}

/** Uploads the rows and has the server check them all. Nothing is imported yet. */
export async function checkFile(
  upload: ImportUpload,
  onProgress: (progress: UploadProgress) => void,
  signal: AbortSignal,
): Promise<ImportRun> {
  const rows = uploadRows(upload.plan);
  const batches = uploadBatches(rows);
  const total = rows.length;
  signal.throwIfAborted();
  onProgress({ doing: 'sending', done: 0, total });
  let run = await callErpFunction<ImportRun>(
    'createImport',
    {
      entity: upload.target.entity,
      entity_label: upload.target.label,
      file_name: upload.fileName,
      total_rows: total,
      on_match: upload.match.onMatch,
      match_field: upload.match.onMatch === 'add' ? '' : upload.match.field,
      request_key: crypto.randomUUID(),
    },
    signal,
  );
  let sent = 0;
  const runId = run.id;
  if (!runId || run.entity !== upload.target.entity)
    throw new Error('The server returned a different import.');
  for (const batch of batches) {
    signal.throwIfAborted();
    await callErpFunction('addImportRows', { id: run.id, rows: batch }, signal);
    sent += batch.length;
    onProgress({ doing: 'sending', done: sent, total });
  }
  let left = Infinity;
  do {
    signal.throwIfAborted();
    run = await callErpFunction<ImportRun>('checkImport', { id: runId }, signal);
    if (run.id !== runId || run.entity !== upload.target.entity)
      throw new Error('The server returned a different import.');
    if (run.counts.unchecked >= left) throw new Error('The server could not check the rows.');
    left = run.counts.unchecked;
    onProgress({ doing: 'checking', done: total - left, total });
  } while (left > 0);
  return run;
}

export type ImportStep = 'startImport' | 'cancelImport' | 'undoImport';

export function moveImport(step: ImportStep, id: string): Promise<ImportRun> {
  return callErpFunction<ImportRun>(step, { id });
}

export function readImport(id: string, signal?: AbortSignal): Promise<ImportRun> {
  return callErpFunction<ImportRun>('getImport', { id }, signal);
}

const WORKING: readonly string[] = ['pending', 'in_progress', 'rolling_back'];

export function isWorking(run: Pick<ImportRun, 'status'>): boolean {
  return WORKING.includes(run.status);
}

/** Rows the run still has to bring in. */
export function rowsLeft(run: ImportRun): number {
  return run.counts.unchecked + run.counts.to_create + run.counts.to_update;
}

/** Records the import brought in or changed, also those an undo took back. */
export function rowsIn(run: ImportRun): number {
  const { created, updated, undone, kept } = run.counts;
  return created + updated + undone + kept;
}

/** Whether the server still has the rows; they go when the time to undo is over. */
export function rowsKept(run: ImportRun): boolean {
  return rowsLeft(run) + rowsIn(run) + run.counts.skipped + run.counts.refused > 0;
}

export function notesOf(run: ImportRun, status: ImportNote['status']): ImportNote[] {
  return run.notes.filter((note) => note.status === status);
}

/** Whether a stopped import has rows it can go on with. */
export function canGoOn(run: ImportRun): boolean {
  return (run.status === 'cancelled' || run.status === 'failed') && rowsLeft(run) > 0;
}

/** Where the bar stands: rows brought in, or taken back while it is being undone. */
export function runProgress(run: ImportRun): { readonly done: number; readonly total: number } {
  if (run.status === 'rolling_back') {
    return { done: run.counts.undone + run.counts.kept, total: rowsIn(run) };
  }
  return { done: run.total - rowsLeft(run), total: run.total };
}

/** The figures of a run in one line: "12 added · 3 changed · 1 left out". */
export function runFigures(run: ImportRun): string {
  const c = run.counts;
  const parts: readonly (readonly [number, string])[] =
    run.status === 'rolling_back' || c.undone + c.kept > 0
      ? [
          [c.undone, 'taken back'],
          [c.kept, 'kept'],
          [c.created + c.updated, 'still to take back'],
        ]
      : [
          [c.created, 'added'],
          [c.updated, 'changed'],
          [c.skipped, 'skipped'],
          [c.refused, 'left out'],
        ];
  const shown = parts.filter(([n]) => n > 0).map(([n, what]) => `${countOf(n, 'row')} ${what}`);
  return shown.length ? shown.join(' · ') : 'No rows yet';
}

/** The mapped columns that can tell a record is already there, best first. */
export function matchFields(target: ImportTarget, mapping: ColumnMapping): ImportField[] {
  return target.match.flatMap((key) => {
    const field = target.fields.find((f) => f.key === key);
    return field && mappedColumn(mapping, key) !== null ? [field] : [];
  });
}

/** The choice as it can be made with these columns: a lost column falls back to the best left. */
export function settleMatch(
  choice: MatchChoice,
  target: ImportTarget,
  mapping: ColumnMapping,
): MatchChoice {
  const fields = matchFields(target, mapping);
  const best = fields[0];
  if (!best || choice.onMatch === 'add') return { onMatch: 'add', field: '' };
  return {
    onMatch: choice.onMatch,
    field: fields.some((f) => f.key === choice.field) ? choice.field : best.key,
  };
}
