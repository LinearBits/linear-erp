import { beforeEach, describe, expect, it, vi } from 'vitest';

const calls: { name: string; payload: Record<string, unknown> }[] = [];
let answer: (name: string) => unknown = () => ({});

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn((name: string, payload: Record<string, unknown>) => {
    calls.push({ name, payload });
    return Promise.resolve(answer(name));
  }),
}));

import { IMPORT_TARGETS } from './importCatalog';
import {
  canGoOn,
  checkFile,
  matchFields,
  runFigures,
  runProgress,
  settleMatch,
  uploadBatches,
  type ImportCounts,
  type ImportRun,
} from './importRun';

const customers = IMPORT_TARGETS.find((t) => t.id === 'customers')!;
const NONE: ImportCounts = {
  unchecked: 0,
  to_create: 0,
  to_update: 0,
  created: 0,
  updated: 0,
  skipped: 0,
  refused: 0,
  undone: 0,
  kept: 0,
};
const run = (over: Partial<ImportRun>, counts: Partial<ImportCounts> = {}): ImportRun => ({
  id: 'run-1',
  entity: 'Customer',
  entity_label: 'Customers',
  file_name: 'customers.csv',
  status: 'draft',
  on_match: 'skip',
  total: 4,
  notes: [],
  ignored_fields: [],
  can_undo: false,
  mine: true,
  ...over,
  counts: { ...NONE, ...counts },
});

beforeEach(() => {
  calls.length = 0;
});

describe('uploading a file', () => {
  const upload = {
    target: customers,
    fileName: 'customers.csv',
    plan: {
      records: [{ full_name: 'Amira' }, { full_name: 'Omar' }],
      lines: [2, 4],
      issues: [{ line: 3, message: 'Name is empty.' }],
    },
    match: { onMatch: 'skip', field: 'email' },
  } as const;

  it('sends every line once, in file order, then checks until none is left', async () => {
    let left = 3;
    answer = (name) => (name === 'checkImport' ? run({}, { unchecked: --left }) : run({}));
    const seen: string[] = [];
    const checked = await checkFile(
      upload,
      (p) => seen.push(`${p.doing} ${p.done}/${p.total}`),
      new AbortController().signal,
    );
    expect(checked.counts.unchecked).toBe(0);
    expect(calls.map((c) => c.name)).toEqual([
      'createImport',
      'addImportRows',
      'checkImport',
      'checkImport',
      'checkImport',
    ]);
    expect(calls[0]!.payload).toMatchObject({
      entity: 'Customer',
      total_rows: 3,
      on_match: 'skip',
      match_field: 'email',
    });
    expect(calls[1]!.payload).toEqual({
      id: 'run-1',
      rows: [
        { line: 2, data: { full_name: 'Amira' } },
        { line: 3, problem: 'Name is empty.' },
        { line: 4, data: { full_name: 'Omar' } },
      ],
    });
    expect(seen).toEqual([
      'sending 0/3',
      'sending 3/3',
      'checking 1/3',
      'checking 2/3',
      'checking 3/3',
    ]);
  });

  it('stops asking when the server makes no progress', async () => {
    answer = () => run({}, { unchecked: 2 });
    await expect(checkFile(upload, () => undefined, new AbortController().signal)).rejects.toThrow(
      'could not check',
    );
  });

  it('rejects oversized rows before creating any import', async () => {
    const plan = { records: [{ full_name: 'x'.repeat(620000) }], lines: [9], issues: [] };
    await expect(
      checkFile({ ...upload, plan }, () => undefined, new AbortController().signal),
    ).rejects.toThrow('Line 9');
    expect(calls).toHaveLength(0);
  });

  it('rejects a check response for a different run', async () => {
    answer = (name) => run(name === 'checkImport' ? { id: 'wrong-id' } : {});
    await expect(checkFile(upload, () => undefined, new AbortController().signal)).rejects.toThrow(
      'different import',
    );
  });

  it('keeps each call within the rows and the size the server takes', () => {
    const rows = Array.from({ length: 5 }, (_, i) => ({ line: i + 2, data: { name: 'محمد' } }));
    expect(uploadBatches(rows, 2).map((b) => b.length)).toEqual([2, 2, 1]);
    const size = new TextEncoder().encode(JSON.stringify(rows[0])).length + 1;
    expect(uploadBatches(rows, 200, size * 3).map((b) => b.length)).toEqual([3, 2]);
    expect(uploadBatches([])).toEqual([]);
  });
});

describe('recognizing records', () => {
  it('offers the mapped columns the server allows, best first', () => {
    expect(matchFields(customers, { full_name: 0, phone: 1 }).map((f) => f.key)).toEqual([
      'phone',
      'full_name',
    ]);
  });

  it('falls back when the chosen column is no longer mapped', () => {
    const choice = { onMatch: 'update', field: 'email' } as const;
    expect(settleMatch(choice, customers, { full_name: 0, email: 1 })).toEqual(choice);
    expect(settleMatch(choice, customers, { full_name: 0 })).toEqual({
      onMatch: 'update',
      field: 'full_name',
    });
    expect(settleMatch(choice, customers, { credit_limit: 0 })).toEqual({
      onMatch: 'add',
      field: '',
    });
  });
});

describe('a run', () => {
  it('counts rows brought in, and rows taken back while it is undone', () => {
    expect(runProgress(run({ status: 'in_progress' }, { created: 2, to_create: 2 }))).toEqual({
      done: 2,
      total: 4,
    });
    expect(
      runProgress(run({ status: 'rolling_back' }, { created: 1, undone: 1, kept: 1, refused: 1 })),
    ).toEqual({ done: 2, total: 3 });
  });

  it('says what happened in one line', () => {
    expect(runFigures(run({}, { created: 1, updated: 2, refused: 1 }))).toBe(
      '1 row added · 2 rows changed · 1 row left out',
    );
    expect(runFigures(run({}, { undone: 2, kept: 1 }))).toBe('2 rows taken back · 1 row kept');
    expect(runFigures(run({}, { to_create: 4 }))).toBe('No rows yet');
  });

  it('can go on only with rows left', () => {
    expect(canGoOn(run({ status: 'cancelled' }, { created: 1, to_create: 1 }))).toBe(true);
    expect(canGoOn(run({ status: 'cancelled' }, { created: 2 }))).toBe(false);
    expect(canGoOn(run({ status: 'partial' }, { to_create: 1 }))).toBe(false);
  });
});
