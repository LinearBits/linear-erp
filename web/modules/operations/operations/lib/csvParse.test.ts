import { describe, expect, it } from 'vitest';
import { csvTable, detectDelimiter, parseCsv } from './csvParse';

describe('CSV import parser', () => {
  it('reads quoted cells with delimiters, quotes and line breaks', () => {
    const text = 'name,notes\r\n"Acme, Inc.","He said ""hi""\nthen left"\r\nBeta,plain\r\n';
    expect(parseCsv(text)).toEqual([
      ['name', 'notes'],
      ['Acme, Inc.', 'He said "hi"\nthen left'],
      ['Beta', 'plain'],
    ]);
  });

  it('drops a BOM and blank lines, and keeps empty cells', () => {
    expect(parseCsv('\uFEFFa,b\n\n1,\n,,\n')).toEqual([
      ['a', 'b'],
      ['1', ''],
    ]);
  });

  it('detects semicolon and tab files', () => {
    expect(detectDelimiter('name;price;"a;b"\n1;2;3')).toBe(';');
    expect(detectDelimiter('name\tprice\n1\t2')).toBe('\t');
    expect(detectDelimiter('name')).toBe(',');
    expect(parseCsv('name;price\nTea;2,50')).toEqual([
      ['name', 'price'],
      ['Tea', '2,50'],
    ]);
  });

  it('splits headers from rows and names blank headers', () => {
    expect(csvTable(' Name ,,Email\nA,1,a@x.io')).toEqual({
      headers: ['Name', 'Column 2', 'Email'],
      rows: [['A', '1', 'a@x.io']],
      lines: [2],
    });
    expect(csvTable('')).toEqual({ headers: [], rows: [], lines: [] });
  });

  it('numbers each row as the file does, counting the blank rows it drops', () => {
    const table = csvTable('\uFEFFname;note\r\nA;"two\nlines"\r\n\r\n;;\r\nB;x\r\n');
    expect(table.rows.map((row) => row[0])).toEqual(['A', 'B']);
    expect(table.lines).toEqual([2, 5]);
  });
});

it('detects the actual header after blank lines and across quoted newlines', () => {
  expect(detectDelimiter('\uFEFF \r\n\r\n"Name,\nCompany";Total\r\nA;1')).toBe(';');
  expect(csvTable('\r\nName\tTotal\r\nA\t1').lines).toEqual([3]);
  expect(detectDelimiter('Name;Total\rA;1,000,000')).toBe(';');
});
it('rejects unfinished records', () => {
  expect(() => csvTable('Name,Total\n"A,12\nB,6')).toThrow(/closing quote/);
});

it('treats spreadsheet sep directives as instructions and preserves the source row', () => {
  expect(csvTable('\uFEFFsep=;\r\nName;Amount\r\nA;2,50')).toEqual({
    headers: ['Name', 'Amount'],
    rows: [['A', '2,50']],
    lines: [3],
  });
  expect(parseCsv('SEP=\t\nName\tValue\nX\t3')).toEqual([
    ['Name', 'Value'],
    ['X', '3'],
  ]);
});
it('flags values that would be lost when there are more cells than headers', () => {
  expect(() => csvTable('Name,Amount\n\nAli,1,234')).toThrow(/Row 3/);
  expect(csvTable('Name,Amount\nAli,7,,').lines).toEqual([2]);
});
it('rejects text after a closing quote and permits padding before a delimiter', () => {
  expect(() => csvTable('Name,Amount\n"Ali"Z,100')).toThrow(/row 2/);
  expect(parseCsv('Name,Amount\n"Ali" ,7')[1]).toEqual(['Ali', '7']);
});
