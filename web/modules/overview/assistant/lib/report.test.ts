import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  barsOf,
  cellText,
  periodLabel,
  reportCsv,
  reportError,
  rowCurrency,
  specFacts,
  starterReports,
  trendOf,
  type ReportColumn,
  type ReportResult,
} from './report';

const month: ReportColumn = {
  key: 'sale_date',
  title: 'Sale date',
  kind: 'date',
  role: 'column',
  bucket: 'month',
};
const cashier: ReportColumn = {
  key: 'cashier_name',
  title: 'Cashier',
  kind: 'text',
  role: 'column',
};
const total: ReportColumn = { key: 'sum_total', title: 'Total', kind: 'money', role: 'measure' };
const count: ReportColumn = { key: 'count', title: 'Records', kind: 'number', role: 'measure' };

function report(over: Partial<ReportResult>): ReportResult {
  return {
    dataset: 'sales',
    title: 'Sales',
    columns: [month, total, count],
    rows: [
      { sale_date: '2026-10-01', sum_total: 120.5, count: 2 },
      { sale_date: '2026-11-01', sum_total: 80, count: 1 },
    ],
    truncated: false,
    time_zone: 'Africa/Cairo',
    spec: { dataset: 'sales' },
    ...over,
  };
}

describe('periodLabel', () => {
  it('names the period a bucketed day stands for', () => {
    expect(periodLabel('2026-11-01', 'year')).toBe('2026');
    expect(periodLabel('2026-10-01', 'quarter')).toBe('Q4 2026');
    expect(periodLabel('2026-01-01', 'quarter')).toBe('Q1 2026');
    expect(periodLabel('2026-11-01', 'month')).toMatch(/Nov.*2026/);
    expect(periodLabel('2026-11-02', 'week')).toMatch(/^Week of .*2026$/);
    expect(periodLabel('2026-11-02', 'day')).toMatch(/2.*Nov.*2026|Nov.*2.*2026/);
  });
});

describe('cellText', () => {
  it('formats by the kind of the column', () => {
    expect(cellText(total, 1234.5, 'USD')).toMatch(/1,234\.50/);
    expect(cellText(count, 1200, undefined)).toBe('1,200');
    expect(cellText(month, '2026-11-01', undefined)).toMatch(/Nov.*2026/);
    expect(cellText({ ...cashier, kind: 'boolean' }, true, undefined)).toBe('Yes');
    expect(cellText({ ...cashier, kind: 'boolean' }, false, undefined)).toBe('No');
    expect(cellText(cashier, 'Mona', undefined)).toBe('Mona');
    expect(cellText({ ...cashier, key: 'status' }, 'partially_paid', undefined)).toBe(
      'Partially paid',
    );
    expect(cellText({ ...cashier, key: 'status' }, 'INV_1', undefined)).toBe('INV_1');
  });

  it('tells an empty group from an empty figure', () => {
    expect(cellText(cashier, null, undefined)).toBe('None');
    expect(cellText(cashier, '', undefined)).toBe('None');
    expect(cellText(total, null, 'USD')).toBe('—');
    expect(cellText(month, undefined, undefined)).toBe('—');
  });

  it('shows a value it cannot format as it is', () => {
    expect(cellText(total, 'n/a', 'USD')).toBe('n/a');
    expect(cellText(month, 'someday', undefined)).toBe('someday');
  });
});

describe('rowCurrency', () => {
  it('is the row’s own, then the report’s one, then the company’s; none when mixed', () => {
    expect(rowCurrency({}, { currency: 'EUR' }, 'EGP')).toBe('EUR');
    expect(rowCurrency({ currency: 'USD' }, { total: 5 }, 'EGP')).toBe('USD');
    expect(rowCurrency({}, { total: 5 }, 'EGP')).toBe('EGP');
    // Amounts in several currencies get no symbol: any one would be wrong for some rows.
    expect(rowCurrency({ mixed_currencies: true }, { total: 5 }, 'EGP')).toBeUndefined();
    expect(rowCurrency({ mixed_currencies: true }, { currency: 'USD' }, 'EGP')).toBe('USD');
    expect(rowCurrency({ currency: 'USD' }, undefined, 'EGP')).toBe('USD');
    expect(rowCurrency({}, { currency: 'dollars' }, 'EGP')).toBe('EGP');
  });
});

describe('reportCsv', () => {
  it('keeps numbers and days raw and quotes what needs it', () => {
    const csv = reportCsv(
      report({
        columns: [cashier, month, total],
        rows: [
          { cashier_name: 'Adel, Mona', sale_date: '2026-11-01', sum_total: 120.5 },
          { cashier_name: null, sale_date: '2026-12-01T00:00:00Z', sum_total: 0 },
        ],
      }),
    );
    expect(csv.split('\r\n')).toEqual([
      'Cashier,Sale date,Total',
      '"Adel, Mona",2026-11-01,120.5',
      ',2026-12-01,0',
    ]);
  });
});

describe('trendOf', () => {
  it('reads a summary by one period as a series of its first measure', () => {
    const points = trendOf(report({}));
    expect(points?.map((point) => [point.date, point.value, point.count])).toEqual([
      ['2026-10-01', 120.5, 2],
      ['2026-11-01', 80, 1],
    ]);
    expect(points?.[0]?.label).toMatch(/Oct.*2026/);
  });

  it('is not a trend without a period, with a second group, out of order or with one row', () => {
    expect(trendOf(report({ columns: [cashier, total] }))).toBeNull();
    expect(trendOf(report({ columns: [month, cashier, total] }))).toBeNull();
    expect(trendOf(report({ columns: [month] }))).toBeNull();
    expect(trendOf(report({ rows: [{ sale_date: '2026-10-01', sum_total: 1 }] }))).toBeNull();
    expect(
      trendOf(
        report({
          rows: [
            { sale_date: '2026-11-01', sum_total: 9 },
            { sale_date: '2026-10-01', sum_total: 1 },
          ],
        }),
      ),
    ).toBeNull();
    expect(
      trendOf(report({ rows: [{ sale_date: null }, { sale_date: '2026-10-01' }] })),
    ).toBeNull();
  });
});

describe('barsOf', () => {
  const byCashier = report({
    columns: [cashier, total],
    rows: [
      { cashier_name: 'Mona', sum_total: 150 },
      { cashier_name: null, sum_total: 50 },
      { cashier_name: 'Omar', sum_total: 0 },
    ],
  });

  it('sizes each group against the largest', () => {
    expect(barsOf(byCashier)).toEqual([
      { label: 'Mona', value: 150, width: 100 },
      { label: 'None', value: 50, width: 33.3 },
      { label: 'Omar', value: 0, width: 0 },
    ]);
    expect(barsOf(byCashier, 2)).toHaveLength(2);
  });

  it('leaves a report as a table when bars would mislead', () => {
    expect(barsOf(report({}))).toBeNull();
    expect(barsOf(report({ columns: [cashier] }))).toBeNull();
    expect(barsOf({ ...byCashier, rows: byCashier.rows.slice(0, 1) })).toBeNull();
    expect(
      barsOf({
        ...byCashier,
        rows: [
          { cashier_name: 'Mona', sum_total: 150 },
          { cashier_name: 'Omar', sum_total: -20 },
        ],
      }),
    ).toBeNull();
    expect(
      barsOf({
        ...byCashier,
        rows: [
          { cashier_name: 'Mona', sum_total: 0 },
          { cashier_name: 'Omar', sum_total: 0 },
        ],
      }),
    ).toBeNull();
  });
});

describe('specFacts', () => {
  const titles = { sale_date: 'Sale date', cashier_name: 'Cashier', total: 'Total' };

  it('says the period and each filter in words', () => {
    const facts = specFacts(
      report({
        spec: {
          dataset: 'sales',
          date_from: '2026-01-01',
          date_to: '2026-12-31',
          date_field: 'sale_date',
          filters: [
            { field: 'cashier_name', op: 'eq', value: 'Mona Adel' },
            { field: 'total', op: 'gte', value: '100' },
            { field: 'payment_method', op: 'in', values: ['cash', ''] },
          ],
        },
      }),
      titles,
    );
    expect(facts).toHaveLength(4);
    expect(facts[0]).toMatch(/1 Jan 2026|Jan 1, 2026/);
    expect(facts[0]).toMatch(/ by sale date$/);
    expect(facts.slice(1)).toEqual([
      'Cashier is Mona Adel',
      'Total at least 100',
      'payment method is one of Cash, empty',
    ]);
  });

  it('says an open-ended period and nothing for none', () => {
    expect(
      specFacts(report({ spec: { dataset: 'sales', date_from: '2026-01-01' } }), titles)[0],
    ).toMatch(/^From /);
    expect(
      specFacts(report({ spec: { dataset: 'sales', date_to: '2026-01-31' } }), titles)[0],
    ).toMatch(/^Up to /);
    expect(specFacts(report({}), titles)).toEqual([]);
  });
});

describe('starterReports', () => {
  it('offers reports only on what the person may read', () => {
    const dataset = (key: string) => ({ key, title: key, fields: [] });
    expect(starterReports([dataset('expenses'), dataset('sales')])).toEqual([
      'Sales by month this year',
      'Sales by cashier last month',
      'Expenses by category this year',
    ]);
    expect(starterReports([])).toEqual([]);
    expect(starterReports([dataset('sales')], 1)).toEqual(['Sales by month this year']);
  });
});

describe('reportError', () => {
  it('explains the refusals the server names', () => {
    const failure = (status: number, reason?: string) =>
      new ErpApiError('raw', status, undefined, reason ? { reason } : undefined);
    expect(reportError(failure(400, 'refused'))).toMatch(/declined/);
    expect(reportError(failure(400, 'not_configured'))).toMatch(/not set up/);
    expect(reportError(failure(403, 'no_access'))).toMatch(/no access/);
    expect(reportError(failure(429))).toMatch(/AI budget/);
    expect(reportError(failure(422))).toBe('raw');
    expect(reportError(null)).toMatch(/could not be made/);
  });
});
