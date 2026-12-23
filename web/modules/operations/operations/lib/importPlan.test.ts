import { describe, expect, it } from 'vitest';
import { IMPORT_TARGETS } from './importCatalog';
import {
  autoMap,
  buildImport,
  chunk,
  coerceCell,
  mappedColumn,
  parseNumber,
  templateRows,
  unmappedRequired,
} from './importPlan';
import { runImport, type ImportApi } from './importRun';
import { withOwnFields } from './importTarget';

const customers = IMPORT_TARGETS.find((t) => t.id === 'customers')!;

describe('import plan', () => {
  it('maps columns by key, label or alias, each column once', () => {
    const mapping = autoMap(['Customer Name', 'E-mail', 'Tel', 'City', 'Name'], customers.fields);
    expect(mapping).toMatchObject({ full_name: 0, email: 1, phone: 2, shipping_city: 3 });
    expect(Object.values(mapping)).not.toContain(4);
    expect(unmappedRequired(customers.fields, mapping)).toEqual([]);
    expect(unmappedRequired(customers.fields, {}).map((f) => f.key)).toEqual(['full_name']);
  });

  it('takes the company’s own fields by name, in any language, and checks their choices', () => {
    const own = withOwnFields(customers, [
      { key: 'custom_fields.f1', label: 'منطقة التوصيل', type: 'text', required: true },
      { key: 'custom_fields.floor', label: 'Floor', type: 'number' },
      {
        key: 'custom_fields.wholesale',
        label: 'Wholesale',
        type: 'enum',
        options: [
          { value: 'true', label: 'Yes' },
          { value: 'false', label: 'No' },
        ],
      },
      { key: 'custom_fields.secret', label: 'Secret', type: 'text', readOnly: true },
    ]);
    expect(own.fields.map((f) => f.key)).not.toContain('custom_fields.secret');
    const mapping = autoMap(['Name', 'منطقة التوصيل', 'floor', 'WHOLESALE'], own.fields);
    const plan = buildImport(
      [
        ['Amira', 'Maadi', '3', 'yes'],
        ['Omar', '', '3', 'No'],
        ['Laila', 'Dokki', '3', 'perhaps'],
      ],
      own.fields,
      mapping,
    );
    expect(plan.records).toEqual([
      {
        full_name: 'Amira',
        'custom_fields.f1': 'Maadi',
        'custom_fields.floor': 3,
        'custom_fields.wholesale': 'true',
      },
    ]);
    expect(plan.issues).toEqual([
      { line: 3, message: 'منطقة التوصيل is empty.' },
      { line: 4, message: 'Wholesale "perhaps" is not one of: Yes, No.' },
    ]);
    expect(withOwnFields(customers, [])).toBe(customers);
  });

  it('reads a field left empty as no column', () => {
    expect(mappedColumn({ a: 0, b: -1 }, 'a')).toBe(0);
    expect(mappedColumn({ a: 0, b: -1 }, 'b')).toBeNull();
    expect(mappedColumn({}, 'c')).toBeNull();
  });

  it('reads the template it writes', () => {
    const [headers] = templateRows(customers.fields);
    const mapping = autoMap(headers!, customers.fields);
    expect(Object.keys(mapping)).toHaveLength(customers.fields.length);
  });

  it('reads numbers in either convention', () => {
    expect(parseNumber('1,234.50')).toBe(1234.5);
    expect(parseNumber('1.234,50')).toBe(1234.5);
    expect(parseNumber('2,5')).toBe(2.5);
    expect(parseNumber('1,234')).toBe(1234);
    expect(parseNumber('1.234.567')).toBe(1234567);
    expect(parseNumber('EGP 12')).toBe(12);
    expect(parseNumber('-3')).toBe(-3);
    expect(parseNumber('abc')).toBeNull();
  });

  it('types cells and names the problem', () => {
    const field = (type: 'number' | 'integer' | 'email' | 'date') => ({
      key: 'x',
      label: 'X',
      type,
    });
    expect(coerceCell(field('integer'), '30')).toBe(30);
    expect(() => coerceCell(field('integer'), '9007199254740993')).toThrow();
    expect(() => coerceCell(field('integer'), '2.5')).toThrow('whole number');
    expect(() => coerceCell(field('email'), 'nope')).toThrow('email');
    expect(coerceCell(field('date'), '2026-02-28')).toBe('2026-02-28');
    expect(() => coerceCell(field('date'), '2026-02-30')).toThrow('date');
    expect(coerceCell(field('number'), '  ')).toBeUndefined();
  });

  it('keeps good rows and reports bad ones by file line', () => {
    const plan = buildImport(
      [
        ['Amira', 'amira@example.com', '5,000'],
        ['', 'x@example.com', ''],
        ['Omar', 'not-an-email', 'lots'],
      ],
      customers.fields,
      { full_name: 0, email: 1, credit_limit: 2 },
    );
    expect(plan.records).toEqual([
      { full_name: 'Amira', email: 'amira@example.com', credit_limit: 5000 },
    ]);
    expect(plan.lines).toEqual([2]);
    expect(plan.issues.map((i) => i.line)).toEqual([3, 4]);
    expect(plan.issues[1]!.message).toMatch(/email.*number/);
  });

  it('names a bad row by its line in the file when blank rows came before it', () => {
    const plan = buildImport(
      [
        ['Amira', 'amira@example.com', ''],
        ['', 'x@example.com', ''],
      ],
      customers.fields,
      { full_name: 0, email: 1, credit_limit: 2 },
      [2, 5],
    );
    expect(plan.lines).toEqual([2]);
    expect(plan.issues.map((i) => i.line)).toEqual([5]);
  });

  it('chunks batches', () => {
    expect(chunk([1, 2, 3, 4, 5], 2)).toEqual([[1, 2], [3, 4], [5]]);
  });
});

function fakeApi(refuse: (item: Record<string, unknown>) => boolean, outage = false) {
  const history: Record<string, unknown>[] = [];
  let next = 0;
  const api: ImportApi = {
    createHistory: async (data) => {
      history.push({ create: data });
      return { id: 'h1' };
    },
    updateHistory: async (_id, data) => {
      history.push(data);
    },
    bulkCreate: async (items) => {
      if (outage) throw Object.assign(new Error('Server error'), { status: 503 });
      if (items.some(refuse)) throw Object.assign(new Error('Item 2: bad'), { status: 400 });
      return items.map(() => ({ id: `r${++next}` }));
    },
    createOne: async (item) => {
      if (refuse(item)) throw new Error(`refused ${String(item['name'])}`);
      return { id: `r${++next}` };
    },
    isRowRefusal: (err) => (err as { status?: number }).status === 400,
  };
  return { api, history };
}

describe('import run', () => {
  const records = ['a', 'b', 'c', 'd', 'e'].map((name) => ({ name }));
  const job = {
    entity: 'Brand',
    entityLabel: 'Brands',
    fileName: 'brands.csv',
    totalRows: 6,
    records,
    lines: [2, 3, 4, 5, 6],
    issues: [{ line: 7, message: 'Name is empty.' }],
    batchSize: 2,
  };
  const now = () => new Date('2026-11-28T10:00:00Z');

  it('saves batches, retries a refused batch row by row, and closes the history', async () => {
    const { api, history } = fakeApi((item) => item['name'] === 'd');
    const progress: number[] = [];
    const result = await runImport(job, api, (p) => progress.push(p.processed), now);
    expect(result.status).toBe('partial');
    expect(result.created).toBe(4);
    expect(result.failed).toBe(2);
    expect(result.createdIds).toHaveLength(4);
    expect(result.errors).toEqual([
      { line: 7, message: 'Name is empty.' },
      { line: 5, message: 'refused d' },
    ]);
    expect(progress).toEqual([2, 4, 5]);
    expect(history[0]).toMatchObject({
      create: { status: 'pending', total_records: 6, import_type: 'brand' },
    });
    expect(history[1]).toMatchObject({ status: 'in_progress', total_batches: 3 });
    expect(history.at(-1)).toMatchObject({
      status: 'partial',
      successful_records: 4,
      failed_records: 2,
    });
  });

  it('fails a batch whole when the server is down', async () => {
    const { api, history } = fakeApi(() => false, true);
    const progress: number[] = [];
    const result = await runImport(
      { ...job, issues: [] },
      api,
      (p) => progress.push(p.failed),
      now,
    );
    expect(result.status).toBe('failed');
    expect(result.errors[0]).toEqual({ line: 'Rows 2–3', message: 'Server error' });
    expect(result.errors).toHaveLength(3);
    expect(result.failed).toBe(5);
    expect(progress).toEqual([2, 4, 5]);
    expect(history.at(-1)).toMatchObject({ status: 'failed', failed_records: 5 });
  });

  it('completes clean files', async () => {
    const { api } = fakeApi(() => false);
    const result = await runImport({ ...job, issues: [] }, api, undefined, now);
    expect(result).toMatchObject({ status: 'completed', created: 5, errors: [] });
  });

  it('closes an import with no valid rows as failed', async () => {
    const { api, history } = fakeApi(() => false);
    const result = await runImport({ ...job, records: [], lines: [] }, api, undefined, now);
    expect(result.status).toBe('failed');
    expect(history.at(-1)).toMatchObject({ status: 'failed', failed_records: 1 });
  });
});

it('validates the complete input before interpreting an amount', () => {
  for (const raw of ['1e3', '1kg2', '1,2,3', '1.234,5,6', '1 2', '(+25)', 'USD 12 EUR'])
    expect(parseNumber(raw)).toBeNull();
  expect(parseNumber('(EGP 1 234,50)')).toBe(-1234.5);
  expect(parseNumber('١٬٢٣٤٫٥٦')).toBe(1234.56);
  expect(parseNumber('−۲۵')).toBe(-25);
});
it('only accepts real column indices and positive integer batch sizes', () => {
  for (const value of [0.5, NaN, Infinity]) expect(mappedColumn({ a: value }, 'a')).toBeNull();
  for (const size of [0, -1, 0.2, NaN, Infinity])
    expect(() => chunk([1], size)).toThrow(RangeError);
});

it('refuses amounts rounded to another whole number or outside the safe range', () => {
  for (const raw of [
    '9007199254740993',
    '9007199254740991.5',
    '1.99999999999999999',
    '1' + ' '.repeat(25000) + 'x',
  ]) {
    expect(parseNumber(raw)).toBeNull();
  }
  expect(parseNumber('USD -1,234.00')).toBe(-1234);
  expect(parseNumber(' - 10.00 EUR')).toBe(-10);
  expect(parseNumber('0.0000001')).toBe(0.0000001);
});
