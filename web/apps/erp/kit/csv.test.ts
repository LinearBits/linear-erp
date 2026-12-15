import { describe, expect, it } from 'vitest';
import { csvFieldValue, csvFileName, toCsv, toTsv } from './csv';

describe('toCsv', () => {
  it('quotes cells with commas, quotes, and line breaks', () => {
    expect(toCsv(['Name', 'Note'], [['Nile, Co', 'said "hi"\nthen left']])).toBe(
      'Name,Note\r\n"Nile, Co","said ""hi""\nthen left"',
    );
  });

  it('leaves numbers alone and blanks empty cells', () => {
    expect(toCsv(['A', 'B', 'C'], [[-12.5, null, undefined]])).toBe('A,B,C\r\n-12.5,,');
  });

  it('defuses spreadsheet formulas', () => {
    expect(toCsv(['A'], [['=HYPERLINK("x")'], ['+1+1'], ['@cmd']])).toBe(
      `A\r\n"'=HYPERLINK(""x"")"\r\n'+1+1\r\n'@cmd`,
    );
  });
});

describe('csvFileName', () => {
  it('slugs the title and stamps the day', () => {
    expect(csvFileName('Sales orders · Open', new Date('2026-11-28T10:00:00Z'))).toBe(
      'sales-orders-open-2026-11-28.csv',
    );
    expect(csvFileName('Orders', new Date(2026, 11, 7, 0, 30))).toBe('orders-2026-12-07.csv');
    expect(csvFileName('Orders', new Date(2026, 11, 7, 23, 30))).toBe('orders-2026-12-07.csv');
  });
});

describe('csvFieldValue', () => {
  it('exports amounts as plain numbers, so a negative one is not quoted as a formula', () => {
    const total = { key: 'total', label: 'Total', type: 'money' } as const;
    const qty = { key: 'qty', label: 'Qty', type: 'number' } as const;
    const name = { key: 'name', label: 'Name', type: 'text' } as const;
    const record = { total: '-1234.5', qty: -1500, name: '=SUM(A1)', currency: 'EGP' };
    expect(csvFieldValue(total, record)).toBe(-1234.5);
    expect(
      toCsv(['Total', 'Qty', 'Name'], [[total, qty, name].map((f) => csvFieldValue(f, record))]),
    ).toBe("Total,Qty,Name\r\n-1234.5,-1500,'=SUM(A1)");
    expect(csvFieldValue(total, { total: null })).toBe('');
    expect(csvFieldValue(qty, { qty: 'n/a' })).toBe('n/a');
  });
});

it('keeps non-Latin file titles and raw large integers when exporting', () => {
  expect(csvFileName('طلبات البيع', new Date(2026, 0, 1))).toBe('طلبات-البيع-2026-01-01.csv');
  const qty = { key: 'qty', label: 'Qty', type: 'number' } as const;
  for (const raw of ['9007199254740993', '0xf', '  '])
    expect(csvFieldValue(qty, { qty: raw })).toBe(raw.trim());
});

describe('toTsv', () => {
  it('neutralizes formula leads, preserves negative numbers, and collapses tabs/newlines', () => {
    const tsv = toTsv(
      ['Name', 'Amount', 'Note'],
      [
        ['=HYPERLINK("https://evil.example")', -12.5, 'line1\nline2\tmore'],
        [' +1+1', '  @SUM(A1)', 'plain'],
      ],
    );
    expect(tsv).toBe(
      [
        'Name\tAmount\tNote',
        '\'=HYPERLINK("https://evil.example")\t-12.5\tline1 line2 more',
        "' +1+1\t'  @SUM(A1)\tplain",
      ].join('\r\n'),
    );
  });
});
