import { readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { PLATFORM_CATEGORIES } from '@linearbits/sdk';
import { setCompanyTimeZone } from '@erp/kit/days';
import {
  BLANK_KEY,
  bucketOf,
  buildPivot,
  countedRecords,
  currencyNote,
  drillLink,
  inPeriod,
  largestRow,
  measureIsMoney,
  measureLabel,
  measureToken,
  kindNote,
  OTHER_KEY,
  parseMeasure,
  periodFilter,
  pivotCsvRows,
  pivotCurrency,
  recordCurrencies,
} from './pivot';
import {
  pivotEntity,
  PIVOT_ENTITIES,
  pivotFields,
  recordNoun,
  type PivotDimension,
} from './pivotCatalog';

const erpRoot = new URL('../../../../../backend/', import.meta.url);
const schemas = (
  JSON.parse(readFileSync(new URL('docs/entity-schemas.json', erpRoot), 'utf8')) as {
    schemas: Record<string, { properties?: Record<string, unknown> }>;
  }
).schemas;
const backendModules = new Set(
  readdirSync(new URL('internal/modules/', erpRoot), { withFileTypes: true })
    .filter((d) => d.isDirectory())
    .map((d) => d.name),
);

const schemaFor = (entity: string) =>
  schemas[`Entity_${entity.charAt(0).toUpperCase()}${entity.slice(1).toLowerCase()}`];

describe('pivot catalog', () => {
  it('names only entities and fields the backend serves', () => {
    const ids = new Set<string>();
    for (const entity of PIVOT_ENTITIES) {
      expect(ids.has(entity.id), `repeated pivot id ${entity.id}`).toBe(false);
      ids.add(entity.id);
      expect(PLATFORM_CATEGORIES).toContain(entity.group);
      const properties = schemaFor(entity.entity)?.properties;
      expect(properties, `no backend entity ${entity.entity}`).toBeTruthy();
      for (const field of pivotFields(entity)) {
        expect(properties, `${entity.entity} has no field ${field}`).toHaveProperty([field]);
      }
      const dims = new Set(entity.dimensions.map((d) => d.id));
      expect(dims.size, `${entity.id} repeats a dimension`).toBe(entity.dimensions.length);
      expect(entity.dimensions.length).toBeGreaterThan(0);
    }
  });

  it('names one record of every entity in the singular', () => {
    for (const entity of PIVOT_ENTITIES) {
      expect(entity.label.endsWith('s'), `${entity.id} label is not a plural`).toBe(true);
    }
    const sales = pivotEntity('sales')!;
    expect(recordNoun(sales, 1)).toBe('till sale');
    expect(recordNoun(sales, 0)).toBe('till sales');
    expect(recordNoun(pivotEntity('leave')!, 3)).toBe('leave requests');
  });

  it('gates on backend modules that exist (or their module-code aliases)', () => {
    const aliases = new Set(['accounting', 'core_dashboard']);
    for (const entity of PIVOT_ENTITIES) {
      for (const code of entity.backendModules) {
        expect(backendModules.has(code) || aliases.has(code), `${entity.id}: ${code}`).toBe(true);
      }
    }
  });
});

describe('pivot period and measure', () => {
  const sales = pivotEntity('sales')!;

  it("filters the date field from the start of the period's first company day", () => {
    try {
      setCompanyTimeZone('Asia/Riyadh');
      expect(periodFilter(sales, '30d', '2026-11-28')).toEqual({
        sale_date: { $gte: '2026-10-29T21:00:00.000Z' },
      });
      expect(periodFilter(pivotEntity('leave')!, '30d', '2026-11-28')).toEqual({
        start_date: { $gte: '2026-10-30' },
      });
      // West of UTC a day picked in a date field (kept as midnight UTC) starts first.
      setCompanyTimeZone('America/New_York');
      expect(periodFilter(sales, '30d', '2026-11-28')).toEqual({
        sale_date: { $gte: '2026-10-30T00:00:00.000Z' },
      });
    } finally {
      setCompanyTimeZone(undefined);
    }
    expect(periodFilter(sales, 'all', '2026-11-28')).toEqual({});
  });

  it('keeps the records of the period by their company day', () => {
    setCompanyTimeZone('America/New_York');
    try {
      const rows = [
        { id: 'moment-in', sale_date: '2026-10-30T04:30:00Z' },
        { id: 'picked-day-in', sale_date: '2026-10-30T00:00:00Z' },
        { id: 'moment-day-before', sale_date: '2026-10-30T03:59:00Z' },
        { id: 'no-date', sale_date: null },
      ];
      expect(inPeriod(rows, sales, '30d', '2026-11-28').map((r) => r.id)).toEqual([
        'moment-in',
        'picked-day-in',
      ]);
      expect(inPeriod(rows, sales, 'all', '2026-11-28')).toHaveLength(4);
    } finally {
      setCompanyTimeZone(undefined);
    }
  });

  it('marks exactly the calendar-day date fields as days', () => {
    for (const entity of PIVOT_ENTITIES) {
      const field = schemaFor(entity.entity)?.properties?.[entity.dateField] as
        | { format?: string }
        | undefined;
      expect(entity.dateIsDay === true, `${entity.id}.${entity.dateField}`).toBe(
        field?.format === 'date',
      );
    }
  });

  it('parses measures the entity offers and falls back to a count', () => {
    expect(parseMeasure('sum:total', sales)).toEqual({
      aggregate: 'sum',
      field: 'total',
    });
    expect(parseMeasure('avg:nope', sales)).toEqual({
      aggregate: 'count',
      field: null,
    });
    expect(parseMeasure(null, sales)).toEqual({
      aggregate: 'count',
      field: null,
    });
    // Nothing keeps what a customer bought on their card: a pivot saved while
    // that was offered counts the customers.
    expect(parseMeasure('sum:total_purchases', pivotEntity('customers')!)).toEqual({
      aggregate: 'count',
      field: null,
    });
    expect(measureToken({ aggregate: 'avg', field: 'tax' })).toBe('avg:tax');
    expect(measureLabel({ aggregate: 'sum', field: 'total' }, sales)).toBe('Total sale value');
    expect(measureLabel({ aggregate: 'count', field: null }, sales)).toBe('Number of till sales');
    expect(measureIsMoney({ aggregate: 'sum', field: 'total' }, sales)).toBe(true);
    expect(measureIsMoney({ aggregate: 'count', field: null }, sales)).toBe(false);
  });
});

const status: PivotDimension = {
  id: 'status',
  field: 'status',
  label: 'Status',
  kind: 'enum',
  drill: 'status',
};
const month: PivotDimension = {
  id: 'day:month',
  field: 'day',
  label: 'Month',
  kind: 'month',
};
const method: PivotDimension = {
  id: 'method',
  field: 'method',
  label: 'Method',
  kind: 'text',
};

const records = [
  { status: 'paid', day: '2026-10-03', method: 'cash', total: 10 },
  { status: 'paid', day: '2026-11-03T10:00:00Z', method: 'card', total: '30' },
  { status: 'draft', day: '2026-11-20', method: 'card', total: 5 },
  { status: '', day: null, method: 'cash', total: 1 },
];

describe('bucketOf', () => {
  it('buckets enums, months, booleans and blanks', () => {
    expect(bucketOf(records[0]!, status)).toEqual({
      key: 'paid',
      label: 'Paid',
    });
    expect(bucketOf(records[1]!, month).key).toBe('2026-11');
    setCompanyTimeZone('Asia/Riyadh');
    try {
      expect(bucketOf({ day: '2026-10-31T22:30:00Z' }, month).key).toBe('2026-11');
      expect(bucketOf({ day: '2026-10-31T00:00:00Z' }, month).key).toBe('2026-10');
    } finally {
      setCompanyTimeZone(undefined);
    }
    expect(bucketOf(records[3]!, status).key).toBe(BLANK_KEY);
    expect(bucketOf(records[3]!, month).label).toBe('(no date)');
    const flag: PivotDimension = {
      id: 'on',
      field: 'on',
      label: 'On',
      kind: 'boolean',
    };
    expect(bucketOf({ on: true }, flag).label).toBe('Yes');
    expect(bucketOf({ on: false }, flag).label).toBe('No');
  });
});

describe('buildPivot', () => {
  it('counts rows, largest first, blanks last', () => {
    const table = buildPivot(records, status, null, {
      aggregate: 'count',
      field: null,
    });
    expect(table.rows.map((r) => r.key)).toEqual(['paid', 'draft', BLANK_KEY]);
    expect(table.rowTotals).toEqual([2, 1, 1]);
    expect(table.total).toBe(4);
    expect(table.rows[2]?.value).toBeNull();
  });

  it('cross-tabulates sums with row, column and grand totals', () => {
    const table = buildPivot(records, method, status, {
      aggregate: 'sum',
      field: 'total',
    });
    expect(table.rows.map((r) => r.key)).toEqual(['card', 'cash']);
    expect(table.cols.map((c) => c.key)).toEqual(['paid', 'draft', BLANK_KEY]);
    expect(table.cells).toEqual([
      [30, 5, 0],
      [10, 0, 1],
    ]);
    expect(table.rowTotals).toEqual([35, 11]);
    expect(table.colTotals).toEqual([40, 5, 1]);
    expect(table.total).toBe(46);
    expect(table.maxCell).toBe(30);
  });

  it('orders months oldest first and averages', () => {
    const table = buildPivot(records, month, null, {
      aggregate: 'avg',
      field: 'total',
    });
    expect(table.rows.map((r) => r.key)).toEqual(['2026-10', '2026-11', BLANK_KEY]);
    expect(table.rowTotals).toEqual([10, 17.5, 1]);
  });

  it('folds columns past the limit into Other', () => {
    const many = Array.from({ length: 6 }, (_, i) => ({
      status: 'paid',
      method: `m${i}`,
      total: i + 1,
    }));
    const table = buildPivot(many, status, method, { aggregate: 'sum', field: 'total' }, 3);
    expect(table.cols.map((c) => c.key)).toEqual(['m5', 'm4', OTHER_KEY]);
    expect(table.foldedCols).toBe(4);
    expect(table.cells[0]).toEqual([6, 5, 10]);
    expect(table.colTotals).toEqual([6, 5, 10]);
  });

  it('finds the largest row, the first on a tie, and none in an empty pivot', () => {
    expect(largestRow({ rowTotals: [3, 9, 9, -2] })).toBe(1);
    expect(largestRow({ rowTotals: [-5, -1] })).toBe(1);
    expect(largestRow({ rowTotals: [] })).toBe(-1);
  });

  it('exports the table as CSV rows', () => {
    const table = buildPivot(records, method, status, {
      aggregate: 'sum',
      field: 'total',
    });
    const rows = pivotCsvRows(table, method, status, 'Total');
    expect(rows[0]).toEqual(['Method / Status', 'Paid', 'Draft', '(blank)', 'Total']);
    expect(rows[1]).toEqual(['card', 30, 5, 0, 35]);
    expect(rows.at(-1)).toEqual(['Total', 40, 5, 1, 46]);
    const flat = pivotCsvRows(
      buildPivot(records, status, null, { aggregate: 'count', field: null }),
      status,
      null,
      'Count',
    );
    expect(flat[0]).toEqual(['Status', 'Count']);
    expect(flat.at(-1)).toEqual(['Total', 4]);
  });

  it('drills a row into its record list when the list can filter by it', () => {
    const invoices = pivotEntity('invoices')!;
    const statusDim = invoices.dimensions.find((d) => d.id === 'status')!;
    expect(
      drillLink(invoices, statusDim, {
        key: 'paid',
        label: 'Paid',
        value: 'paid',
      }),
    ).toBe('/erp/sales/invoices?status=paid');
    expect(
      drillLink(invoices, statusDim, {
        key: BLANK_KEY,
        label: '(blank)',
        value: null,
      }),
    ).toBeNull();
    const customer = invoices.dimensions.find((d) => d.id === 'customer_name')!;
    expect(
      drillLink(invoices, customer, {
        key: 'Acme Co',
        label: 'Acme Co',
        value: 'Acme Co',
      }),
    ).toBe('/erp/sales/invoices?q=Acme+Co');
  });
});

describe('what a pivot counts', () => {
  const sales = pivotEntity('sales')!;
  const payments = pivotEntity('payments')!;
  const dimOf = (entity: typeof sales, id: string) => entity.dimensions.find((d) => d.id === id)!;
  const tillSales = [
    { status: 'completed', payment_method: 'cash', total: 100, currency: 'EGP' },
    { status: 'partially_refunded', payment_method: 'card', total: 50, currency: 'EGP' },
    { status: 'voided', payment_method: 'cash', total: 900, currency: 'EGP' },
    { status: 'refunded', payment_method: 'card', total: 70, currency: 'EGP' },
  ];

  it('fetches the fields it counts by', () => {
    expect(pivotFields(sales)).toEqual(expect.arrayContaining(['status', 'currency']));
    expect(pivotFields(payments)).toEqual(
      expect.arrayContaining(['status', 'direction', 'currency']),
    );
  });

  it('leaves voided and refunded sales out of the totals, as the sales reports do', () => {
    const method = dimOf(sales, 'payment_method');
    const { records, note } = countedRecords(tillSales, sales, [method, null]);
    expect(records).toHaveLength(2);
    expect(note).toMatch(/^Completed sales only.* 2 are not counted\.$/);
    const table = buildPivot(records, method, null, { aggregate: 'sum', field: 'total' });
    expect(table.total).toBe(150);
  });

  it('keeps every status when the pivot groups by status', () => {
    const counted = countedRecords(tillSales, sales, [dimOf(sales, 'status'), null]);
    expect(counted.records).toHaveLength(4);
    expect(counted.note).toBeNull();
  });

  it('warns when a money total adds money in and money out', () => {
    const rows = [
      { status: 'completed', direction: 'inbound', payment_method: 'cash', amount: 100 },
      { status: 'completed', direction: 'outbound', payment_method: 'cash', amount: 40 },
    ];
    const sum = { aggregate: 'sum', field: 'amount' } as const;
    const method = dimOf(payments, 'payment_method');
    expect(kindNote(rows, payments, sum, [method, null])).toMatch(/money in and money out/);
    expect(kindNote(rows, payments, sum, [method, dimOf(payments, 'direction')])).toBeNull();
    expect(kindNote(rows, payments, { aggregate: 'count', field: null }, [method, null])).toBe(
      null,
    );
    expect(kindNote(rows.slice(0, 1), payments, sum, [method, null])).toBeNull();
  });

  it('writes amounts in the records’ own currency, and none when they mix', () => {
    const sum = { aggregate: 'sum', field: 'total' } as const;
    const method = dimOf(sales, 'payment_method');
    const dollars = [{ total: 5, currency: 'usd' }];
    expect(pivotCurrency(recordCurrencies(dollars, sales, 'EGP'), 'EGP')).toBe('USD');
    expect(pivotCurrency(recordCurrencies([{ total: 5 }], sales, 'EGP'), 'EGP')).toBe('EGP');
    expect(pivotCurrency([], 'EGP')).toBe('EGP');

    const mixed = recordCurrencies([...dollars, { total: 7, currency: 'EGP' }], sales, 'EGP');
    expect(mixed).toEqual(['EGP', 'USD']);
    expect(pivotCurrency(mixed, 'EGP')).toBeUndefined();
    expect(currencyNote(mixed, sales, sum, [method, null])).toMatch(
      /in EGP, USD .*Group by currency/,
    );
    expect(currencyNote(mixed, sales, sum, [method, dimOf(sales, 'currency')])).toMatch(
      /Each currency group keeps its own/,
    );
    expect(currencyNote(mixed, sales, { aggregate: 'count', field: null }, [method, null])).toBe(
      null,
    );
    expect(currencyNote(['EGP'], sales, sum, [method, null])).toBeNull();
  });
});
