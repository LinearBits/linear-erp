import { describe, expect, it } from 'vitest';
import { dropTitleRows, numberCellText, tableToParsed } from './importTable';

describe('numberCellText', () => {
  it('keeps whole numbers whole', () => {
    expect(numberCellText(5)).toBe('5');
    expect(numberCellText(-12)).toBe('-12');
    expect(numberCellText(0)).toBe('0');
  });

  it('rounds away the binary noise a spreadsheet never shows', () => {
    expect(numberCellText(1.2299999999999999822)).toBe('1.23');
    expect(numberCellText(0.1 + 0.2)).toBe('0.3');
    expect(numberCellText(289.95)).toBe('289.95');
  });

  it('gives nothing for a value that is not a number', () => {
    expect(numberCellText(Number.NaN)).toBe('');
    expect(numberCellText(Number.POSITIVE_INFINITY)).toBe('');
  });
});

describe('dropTitleRows', () => {
  it('drops a merged banner above the header', () => {
    expect(
      dropTitleRows({
        rows: [
          ['SEPTEMBER PRICE LIST', '', ''],
          ['Name', 'Price', 'SKU'],
          ['Rice', '10', 'A1'],
        ],
        rowNumbers: [1, 2, 3],
      }),
    ).toEqual({
      rows: [
        ['Name', 'Price', 'SKU'],
        ['Rice', '10', 'A1'],
      ],
      rowNumbers: [2, 3],
    });
  });

  it('drops every banner, date line and blank row above the header', () => {
    expect(
      dropTitleRows({
        rows: [
          ['SEPTEMBER PRICE LIST', '', ''],
          ['Valid from 1 September', '', ''],
          ['', '', ''],
          ['Name', 'Price', 'Qty'],
          ['Rice', '10', '1.125'],
        ],
        rowNumbers: [1, 2, 3, 4, 5],
        numeric: [new Set(), new Set(), new Set(), new Set(), new Set([1, 2])],
      }),
    ).toEqual({
      rows: [
        ['Name', 'Price', 'Qty'],
        ['Rice', '10', '1.125'],
      ],
      rowNumbers: [4, 5],
      numeric: [new Set(), new Set([1, 2])],
    });
  });

  it('keeps a list whose first rows only have a name, far above any fuller row', () => {
    const rows = [
      ...Array.from({ length: 11 }, (_, index) => [`Item ${index}`, '']),
      ['Rice', '10'],
    ];
    const table = { rows, rowNumbers: rows.map((_, index) => index + 1) };
    expect(dropTitleRows(table)).toEqual(table);
  });

  it('keeps a genuinely one-column sheet whole', () => {
    const table = {
      rows: [['Name'], ['Rice'], ['Oil']],
      rowNumbers: [1, 2, 3],
    };
    expect(dropTitleRows(table)).toEqual(table);
  });

  it('keeps a one-column list whole when one row has a stray second cell', () => {
    const rows = [
      ['Product', ''],
      ['Apples', ''],
      ['Bananas', ''],
      ['Cherries', 'seasonal'],
      ['', ''],
      ['Dates', ''],
    ];
    const table = { rows, rowNumbers: [1, 2, 3, 4, 5, 6] };
    expect(dropTitleRows(table)).toEqual(table);
    expect(tableToParsed(dropTitleRows(table)).headers[0]).toBe('Product');
  });

  it('keeps a header that already has several values', () => {
    const table = {
      rows: [
        ['Name', 'Price'],
        ['Rice', '10'],
      ],
      rowNumbers: [1, 2],
    };
    expect(dropTitleRows(table)).toEqual(table);
  });
});

describe('tableToParsed', () => {
  it('splits a grid into headers, rows and their source row numbers', () => {
    expect(
      tableToParsed({
        rows: [
          ['Name', 'Price'],
          ['Rice', '10'],
          ['Oil', '20'],
        ],
        rowNumbers: [1, 2, 4],
      }),
    ).toEqual({
      headers: ['Name', 'Price'],
      rows: [
        ['Rice', '10'],
        ['Oil', '20'],
      ],
      rowNumbers: [2, 4],
      delimiter: ',',
      error: null,
    });
  });

  it('drops blank rows and trims columns nothing fills', () => {
    const parsed = tableToParsed({
      rows: [
        ['Name', 'Price', '', ''],
        ['', '', '', ''],
        ['Rice', '10', '', ''],
      ],
      rowNumbers: [1, 2, 3],
    });
    expect(parsed.headers).toEqual(['Name', 'Price']);
    expect(parsed.rows).toEqual([['Rice', '10']]);
    expect(parsed.rowNumbers).toEqual([3]);
  });

  it('keeps the number cells of each data row beside it', () => {
    const parsed = tableToParsed({
      rows: [
        ['Name', 'Price'],
        ['', ''],
        ['Rice', '11.988'],
        ['Oil', '20,50'],
      ],
      rowNumbers: [1, 2, 3, 4],
      numeric: [new Set(), new Set(), new Set([1]), new Set()],
    });
    expect(parsed.rows).toEqual([
      ['Rice', '11.988'],
      ['Oil', '20,50'],
    ]);
    expect(parsed.numeric).toEqual([new Set([1]), new Set()]);
  });

  it('pads a short row so every row has the same columns', () => {
    const parsed = tableToParsed({
      rows: [['Name', 'Price', 'SKU'], ['Rice']],
      rowNumbers: [1, 2],
    });
    expect(parsed.rows).toEqual([['Rice', '', '']]);
  });

  it("explains an empty grid in the caller's words", () => {
    expect(tableToParsed({ rows: [], rowNumbers: [] }, '“Sheet2” has no rows.').error).toBe(
      '“Sheet2” has no rows.',
    );
  });

  it('trims the header cells but leaves the data alone', () => {
    const parsed = tableToParsed({
      rows: [
        [' Name ', 'Price'],
        [' Rice ', '10'],
      ],
      rowNumbers: [1, 2],
    });
    expect(parsed.headers).toEqual(['Name', 'Price']);
    expect(parsed.rows).toEqual([[' Rice ', '10']]);
  });
});
