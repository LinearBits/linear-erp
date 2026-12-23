import { describe, expect, it } from 'vitest';
import { sortRowsBy } from '@erp/kit/sort';
import {
  IMPORT_SORT,
  IMPORT_SORTS,
  canStillUndo,
  importPercent,
  isStale,
  monitorStats,
  parseErrorLog,
} from './importMonitor';

describe('import monitor', () => {
  it('reads progress from the percentage or the counts', () => {
    expect(importPercent({ progress_percentage: 42.4 })).toBe(42);
    expect(importPercent({ processed_records: 30, total_records: 120 })).toBe(25);
    expect(importPercent({})).toBe(0);
    expect(importPercent({ progress_percentage: 140 })).toBe(100);
  });

  it('flags a running import that stopped moving', () => {
    const now = Date.parse('2026-11-28T12:00:00Z');
    expect(isStale({ status: 'in_progress', updated_at: '2026-11-28T11:30:00Z' }, now)).toBe(true);
    expect(isStale({ status: 'in_progress', updated_at: '2026-11-28T11:55:00Z' }, now)).toBe(false);
    expect(isStale({ status: 'pending', updated_at: '2026-11-28T08:00:00Z' }, now)).toBe(false);
  });

  it('offers an undo while the server still has the rows and something is left to take back', () => {
    const now = Date.parse('2026-12-22T12:00:00Z');
    const done = {
      entity: 'Customer',
      status: 'completed',
      successful_records: 3,
      undone_records: 0,
      undo_until: '2027-01-20T12:00:00Z',
    };
    expect(canStillUndo(done, now)).toBe(true);
    expect(canStillUndo({ ...done, status: 'rolled_back', undone_records: 2 }, now)).toBe(true);
    expect(canStillUndo({ ...done, status: 'rolled_back', undone_records: 3 }, now)).toBe(false);
    expect(canStillUndo({ ...done, status: 'rolling_back' }, now)).toBe(false);
    expect(canStillUndo({ ...done, undo_until: '2026-12-21T12:00:00Z' }, now)).toBe(false);
    expect(canStillUndo({ ...done, undo_until: null }, now)).toBe(false);
    expect(canStillUndo({ ...done, entity: null }, now)).toBe(false);
  });

  it('reads the error log in either shape', () => {
    expect(
      parseErrorLog(
        '[{"row":3,"error":"Name required"},{"line":"Rows 2–3","message":"Server error"}]',
      ),
    ).toEqual([
      { line: '3', message: 'Name required' },
      { line: 'Rows 2–3', message: 'Server error' },
    ]);
    expect(parseErrorLog('Disk full')).toEqual([{ line: '', message: 'Disk full' }]);
    expect(parseErrorLog(null)).toEqual([]);
    expect(parseErrorLog([{ row: 1, error: 'x' }])).toEqual([{ line: '1', message: 'x' }]);
  });

  it('sums finished imports', () => {
    expect(
      monitorStats(
        [{ status: 'in_progress' }],
        [
          { status: 'completed', successful_records: 90, failed_records: 0 },
          { status: 'partial', successful_records: 5, failed_records: 5 },
          { status: 'failed', successful_records: 0, failed_records: 0 },
        ],
      ),
    ).toEqual({ running: 1, imported: 95, failedRows: 5, successRate: 0.95, failedImports: 1 });
    expect(monitorStats([], []).successRate).toBeNull();
  });

  it('orders finished imports by a column, keeping the read order otherwise', () => {
    const rows = [
      { id: 'a', successful_records: 5, failed_records: 0, import_date: '2026-11-27T09:00:00Z' },
      { id: 'b', successful_records: 2, failed_records: 7, import_date: '2026-11-28T09:00:00Z' },
      { id: 'c', successful_records: 9, failed_records: 1, import_date: '2026-11-26T09:00:00Z' },
    ];
    const ids = (sort: string | undefined) => sortRowsBy(rows, sort, IMPORT_SORT).map((r) => r.id);
    expect(ids('-out')).toEqual(['b', 'c', 'a']);
    expect(ids('in')).toEqual(['b', 'a', 'c']);
    expect(ids('-when')).toEqual(['b', 'a', 'c']);
    expect(ids('when')).toEqual(['c', 'a', 'b']);
    expect(sortRowsBy(rows, undefined, IMPORT_SORT)).toBe(rows);
    expect(sortRowsBy(rows, 'file', IMPORT_SORT)).toBe(rows);
  });

  it('orders by when each ran, whatever zone or precision the time was written in', () => {
    const rows = [
      { id: 'a', import_date: '2026-11-27T10:00:00+02:00' },
      { id: 'b', import_date: '2026-11-27T09:00:00Z' },
      { id: 'c', import_date: '2026-11-27T09:00:00.5Z' },
      { id: 'd', import_date: '2026-11-27T09:00:00.123456Z' },
      { id: 'e', import_date: '' },
    ];
    expect(sortRowsBy(rows, 'when', IMPORT_SORT).map((r) => r.id)).toEqual([
      'a',
      'b',
      'd',
      'c',
      'e',
    ]);
    expect(sortRowsBy(rows, '-when', IMPORT_SORT).map((r) => r.id)).toEqual([
      'c',
      'd',
      'b',
      'a',
      'e',
    ]);
  });

  it('lets the address hold each column in either direction', () => {
    expect(IMPORT_SORTS).toEqual(['in', '-in', 'out', '-out', 'when', '-when']);
  });
});
