import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';

/**
 * The import monitor (linear-erp `ImportMonitor`): imports still running with
 * their progress, finished ones with what went in, and the rows left out.
 * An import that was checked but never started is in neither list.
 */

export const ACTIVE_IMPORT = ['pending', 'in_progress', 'rolling_back'] as const;
export const FINISHED_IMPORT = [
  'completed',
  'partial',
  'failed',
  'cancelled',
  'rolled_back',
] as const;

/** `ImportHistory.status` as people read it, with its tone (the list, the monitor, the hub). */
export const IMPORT_STATUS_FIELD = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: [
    { value: 'draft', label: 'Not started', tone: 'neutral' },
    { value: 'pending', label: 'Queued', tone: 'neutral' },
    { value: 'in_progress', label: 'Running', tone: 'accent' },
    { value: 'completed', label: 'Completed', tone: 'good' },
    { value: 'partial', label: 'Partly imported', tone: 'warn' },
    { value: 'failed', label: 'Failed', tone: 'bad' },
    { value: 'cancelled', label: 'Cancelled', tone: 'neutral' },
    { value: 'rolling_back', label: 'Undoing', tone: 'accent' },
    { value: 'rolled_back', label: 'Undone', tone: 'neutral' },
  ],
} as const satisfies ErpEntityField;

/** Whether the server runs it: those can be stopped, continued and undone. */
export function runsOnServer(record: ErpRecord): boolean {
  return recordText(record, 'entity') !== '';
}

/** Whether what a finished import brought in can still be taken back. */
export function canStillUndo(record: ErpRecord, now: number = Date.now()): boolean {
  return (
    runsOnServer(record) &&
    (FINISHED_IMPORT as readonly string[]).includes(recordText(record, 'status')) &&
    recordNumber(record, 'successful_records') > recordNumber(record, 'undone_records') &&
    Date.parse(recordText(record, 'undo_until')) > now
  );
}

/** An import silent this long has likely stopped. */
const STALE_IMPORT_MS = 15 * 60 * 1000;

function count(record: ErpRecord, key: string): number {
  const n = Number(record[key]);
  return Number.isFinite(n) && n > 0 ? n : 0;
}

/** A text column, trimmed; '' when absent or not text. */
export function recordText(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

/** A numeric column; 0 when absent or not a number. */
export function recordNumber(record: ErpRecord, key: string): number {
  const n = Number(record[key]);
  return Number.isFinite(n) ? n : 0;
}

/** 0–100 from `progress_percentage`, else processed over total. */
export function importPercent(record: ErpRecord): number {
  const stored = Number(record['progress_percentage']);
  if (Number.isFinite(stored) && stored > 0) return Math.min(100, Math.round(stored));
  const total = count(record, 'total_records');
  return total ? Math.min(100, Math.round((count(record, 'processed_records') / total) * 100)) : 0;
}

/** Whether a running import has not moved for `STALE_IMPORT_MS`. */
export function isStale(record: ErpRecord, now: number = Date.now()): boolean {
  if (String(record['status'] ?? '') !== 'in_progress') return false;
  const last = Date.parse(String(record['updated_at'] ?? record['started_at'] ?? ''));
  return Number.isFinite(last) && now - last > STALE_IMPORT_MS;
}

export interface ImportErrorRow {
  readonly line: string;
  readonly message: string;
}

/** `error_log` as rows: a JSON array of `{ row | line, error | message }`, or plain text. */
export function parseErrorLog(raw: unknown): ImportErrorRow[] {
  if (raw === null || raw === undefined || raw === '') return [];
  let value: unknown = raw;
  if (typeof raw === 'string') {
    try {
      value = JSON.parse(raw);
    } catch {
      return [{ line: '', message: raw }];
    }
  }
  if (!Array.isArray(value)) {
    return typeof value === 'string' ? [{ line: '', message: value }] : [];
  }
  return value.map((entry) => {
    if (entry && typeof entry === 'object') {
      const e = entry as Record<string, unknown>;
      return {
        line: String(e['line'] ?? e['row'] ?? ''),
        message: String(e['message'] ?? e['error'] ?? JSON.stringify(e)),
      };
    }
    return { line: '', message: String(entry) };
  });
}

/**
 * What each sortable monitor column sorts by (`sortRowsBy` from
 * `@erp/kit/sort`): rows that went in, rows left out, and when it ran.
 */
export const IMPORT_SORT: Readonly<Record<string, (record: ErpRecord) => number | string>> = {
  in: (record) => recordNumber(record, 'successful_records'),
  out: (record) => recordNumber(record, 'failed_records'),
  when: (record) => Date.parse(recordText(record, 'import_date')),
};

/** The monitor's sort values the URL may hold (`?sort=-out`). */
export const IMPORT_SORTS: readonly string[] = Object.keys(IMPORT_SORT).flatMap((key) => [
  key,
  `-${key}`,
]);

export interface MonitorStats {
  readonly running: number;
  readonly imported: number;
  readonly failedRows: number;
  /** Rows that went in, of the rows tried, in finished imports (0–1), or null. */
  readonly successRate: number | null;
  readonly failedImports: number;
}

export function monitorStats(
  active: readonly ErpRecord[],
  finished: readonly ErpRecord[],
): MonitorStats {
  let imported = 0;
  let failedRows = 0;
  let failedImports = 0;
  for (const record of finished) {
    imported += count(record, 'successful_records');
    failedRows += count(record, 'failed_records');
    if (String(record['status'] ?? '') === 'failed') failedImports++;
  }
  const tried = imported + failedRows;
  return {
    running: active.length,
    imported,
    failedRows,
    successRate: tried ? imported / tried : null,
    failedImports,
  };
}
