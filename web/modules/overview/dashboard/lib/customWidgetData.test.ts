import { describe, expect, it } from 'vitest';
import {
  batchErrorOwner,
  buildPivotRows,
  pickAlertColumns,
  statementFigures,
  summarizeKpiGridRows,
} from './customWidgetData';

const WIDGETS = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];

describe('batchErrorOwner', () => {
  it('names no widget while the batch read has not failed', () => {
    expect(batchErrorOwner(WIDGETS, undefined, null)).toBeUndefined();
    expect(batchErrorOwner(WIDGETS, { a: { data: 1 } }, null)).toBeUndefined();
  });

  it('gives the failure to the first widget without a result', () => {
    expect(batchErrorOwner(WIDGETS, undefined, 'Batch query failed')).toBe('a');
    expect(batchErrorOwner(WIDGETS, { a: { data: 1 } }, 'Batch query failed')).toBe('b');
  });

  it('names no widget when every one kept its earlier result', () => {
    const kept = {
      a: { data: 1 },
      b: { error: 'Unknown field' },
      c: { data: null },
    };
    expect(batchErrorOwner(WIDGETS, kept, 'Batch query failed')).toBeUndefined();
    expect(batchErrorOwner([], undefined, 'Batch query failed')).toBeUndefined();
  });
});

describe('server totals', () => {
  const metrics = [
    { label: 'Tax', field: 'tax', agg: 'sum', format: 'number' },
    { label: 'Average', field: 'total', agg: 'avg', format: 'number' },
    { label: 'Records', field: '__count__', agg: 'count', format: 'number' },
  ];

  it('reads a KPI grid from the totals over every row', () => {
    const totals = { count: 120, sums: { tax: 360, total: 2400 } };
    expect(
      summarizeKpiGridRows(totals, { metrics }, 'USD').map((m) => [m.label, m.formatted, m.count]),
    ).toEqual([
      ['Tax', '360', 120],
      ['Average', '20', 120],
      ['Records', '120', 120],
    ]);
    expect(summarizeKpiGridRows({ count: 7, sums: {} }, {}, 'USD')).toEqual([
      { label: 'Records', formatted: '7', count: 7 },
    ]);
  });

  it('still adds up rows when rows are what came back', () => {
    const rows = [
      { id: 'a', tax: 1, total: 10 },
      { id: 'b', tax: 2, total: 30 },
    ];
    expect(summarizeKpiGridRows(rows, { metrics }, 'USD').map((m) => m.formatted)).toEqual([
      '3',
      '20',
      '2',
    ]);
  });

  it('reads a pivot from the grouped totals, biggest first', () => {
    const data = {
      groups: [
        { key: 'draft', count: 4, sum: 40 },
        { key: 'paid', count: 90, sum: 1800 },
        { key: null, count: 2, sum: 0 },
      ],
    };
    expect(buildPivotRows(data, { agg: 'sum' })).toEqual([
      { key: 'paid', label: 'paid', value: 1800, count: 90 },
      { key: 'draft', label: 'draft', value: 40, count: 4 },
      { key: 'Other', label: 'Other', value: 0, count: 2 },
    ]);
    expect(buildPivotRows(data, { agg: 'avg' }).map((r) => r.value)).toEqual([20, 10, 0]);
    expect(buildPivotRows(data, {}, 1)).toEqual([
      { key: 'paid', label: 'paid', value: 90, count: 90 },
    ]);
  });
});

describe('pickAlertColumns', () => {
  const rows = [
    {
      id: 'i1',
      invoice_number: 'INV-7',
      status: 'sent',
      total: 40,
      created_at: '2026-03-01T09:00:00Z',
      payment_status: 'overdue',
    },
  ];

  it('leads with the title field and keeps the status the alert matched on', () => {
    expect(
      pickAlertColumns(rows, {
        titleField: 'invoice_number',
        statusField: 'payment_status',
      }),
    ).toEqual(['invoice_number', 'status', 'total', 'created_at', 'payment_status']);
    expect(
      pickAlertColumns([{ id: 'p1', po_number: 'PO-1', status: 'late' }], {
        titleField: 'po_number',
      }),
    ).toEqual(['po_number', 'status']);
  });

  it('skips a title the rows do not carry and keeps configured columns as they are', () => {
    expect(pickAlertColumns(rows, { titleField: 'nope' })).toEqual([
      'invoice_number',
      'status',
      'total',
      'created_at',
    ]);
    expect(
      pickAlertColumns(rows, {
        columns: ['total'],
        titleField: 'invoice_number',
      }),
    ).toEqual(['total']);
  });
});

describe('statementFigures', () => {
  // The statement as Go encodes it: keys sorted alphabetically, dates among the numbers.
  const PROFIT_LOSS = {
    date_from: '2026-11-01',
    date_to: '2026-11-30',
    gross_margin: 40,
    gross_profit: 400,
    net_margin: 10,
    net_profit: 100,
    total_cogs: 600,
    total_expenses: 300,
    total_revenue: 1000,
  };

  it('leads a profit and loss with revenue and marks the margins as percentages', () => {
    const figures = statementFigures(PROFIT_LOSS, '');
    expect(figures.map((f) => f.label)).toEqual([
      'Revenue',
      'Cost of goods sold',
      'Gross profit',
      'Expenses',
      'Net profit',
      'Gross margin',
      'Net margin',
    ]);
    expect(figures[0]).toMatchObject({ value: 1000, percent: false });
    expect(figures.filter((f) => f.percent).map((f) => f.key)).toEqual([
      'gross_margin',
      'net_margin',
    ]);
  });

  it('keeps total liabilities on a balance sheet and leaves the dates out', () => {
    const figures = statementFigures(
      {
        date_to: '2026-11-30',
        difference: 0,
        fiscal_year_start: '2026-01-01',
        is_balanced: true,
        total_assets: 900,
        total_current_assets: 500,
        total_current_liabilities: 200,
        total_equity: 600,
        total_fixed_assets: 400,
        total_liabilities: 300,
        total_liabilities_and_equity: 900,
        total_long_term_liabilities: 100,
      },
      'balance_sheet',
    );
    expect(figures.map((f) => f.key)).toContain('total_liabilities');
    expect(figures.map((f) => f.key)).not.toContain('date_to');
  });

  it('reads the cash flow section totals', () => {
    const figures = statementFigures(
      {
        closing_cash: 150,
        financing: { total: -20 },
        investing: { total: -30 },
        net_cash_change: 50,
        opening_cash: 100,
        operating: { total: 100 },
      },
      'cash_flow',
    );
    expect(figures.map((f) => [f.label, f.value])).toEqual([
      ['Opening cash', 100],
      ['Operating activities', 100],
      ['Investing activities', -30],
      ['Financing activities', -20],
      ['Net cash change', 50],
      ['Closing cash', 150],
    ]);
  });

  it('answers nothing for a missing or unknown statement', () => {
    expect(statementFigures(null, 'profit_loss')).toEqual([]);
    expect(statementFigures(PROFIT_LOSS, 'aging')).toEqual([]);
  });
});
