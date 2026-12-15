import type { ParsedCsv } from './csvImport';

/**
 * A grid read out of a workbook or a JSON file, before it is split into a
 * header row and data rows. `rowNumbers` are the numbers the source shows, so
 * an issue on "row 14" points at row 14 of the sheet.
 */
export interface ImportTable {
  rows: string[][];
  rowNumbers: number[];
  /** Per row, the columns whose cell was a real number rather than text. */
  numeric?: Array<ReadonlySet<number>> | undefined;
}

/**
 * A number as a cell reads it. Spreadsheets keep 15 significant digits, so a
 * cell showing 1.23 comes back as "1.23" rather than the binary double under
 * it, and a price never gains a trail of nines on the way in.
 */
export function numberCellText(value: number): string {
  if (!Number.isFinite(value)) return '';
  if (Number.isInteger(value) && Math.abs(value) < 1e15) return String(value);
  const rounded = Number(value.toPrecision(15));
  return String(Number.isFinite(rounded) ? rounded : value);
}

function isBlankRow(row: readonly string[]): boolean {
  return row.every((cell) => (cell ?? '').trim() === '');
}

function filledCells(row: readonly string[]): number {
  return row.filter((cell) => (cell ?? '').trim() !== '').length;
}

/** A banner, a date line and a blank or two; rows further down are the list itself. */
const MAX_TITLE_ROWS = 10;

/**
 * Price lists exported from a POS often open with merged banners —
 * "SEPTEMBER PRICE LIST" across the top, a date under it, a blank line —
 * which read as rows of one value or none. Every such row above the first
 * row with several values is dropped, so the real header is the header. A
 * one-column sheet keeps every row, stray second cell or not: a header has
 * a row of several values under it too.
 */
export function dropTitleRows(table: ImportTable): ImportTable {
  const header = table.rows.findIndex((row) => filledCells(row) > 1);
  const under = table.rows.slice(header + 1).find((row) => !isBlankRow(row));
  const leads = under !== undefined && filledCells(under) > 1;
  const titles = leads && header > 0 && header <= MAX_TITLE_ROWS ? header : 0;
  return {
    rows: table.rows.slice(titles),
    rowNumbers: table.rowNumbers.slice(titles),
    ...(table.numeric ? { numeric: table.numeric.slice(titles) } : {}),
  };
}

const NONE: ReadonlySet<number> = new Set();

/** Trailing columns no row fills, which a sheet's used range often over-reports. */
function usedWidth(rows: readonly string[][]): number {
  let width = 0;
  for (const row of rows) {
    for (let column = row.length - 1; column >= width; column -= 1) {
      if ((row[column] ?? '').trim() !== '') {
        width = column + 1;
        break;
      }
    }
  }
  return width;
}

/**
 * Splits a grid into the shape the CSV import steps already work on: headers,
 * data rows and the source row number of each. Blank rows go, as they do in a
 * CSV, and empty trailing columns are trimmed off.
 */
export function tableToParsed(
  table: ImportTable,
  emptyMessage = 'That sheet has no rows.',
): ParsedCsv {
  const kept: Array<{ cells: string[]; rowNumber: number; index: number }> = [];
  table.rows.forEach((row, index) => {
    if (isBlankRow(row)) return;
    kept.push({ cells: row, rowNumber: table.rowNumbers[index] ?? index + 1, index });
  });
  const width = usedWidth(kept.map((entry) => entry.cells));
  const headers = (kept[0]?.cells ?? []).slice(0, width).map((cell) => (cell ?? '').trim());
  const data = kept.slice(1);
  return {
    headers,
    rows: data.map((entry) => {
      const cells = entry.cells.slice(0, width);
      while (cells.length < width) cells.push('');
      return cells;
    }),
    rowNumbers: data.map((entry) => entry.rowNumber),
    ...(table.numeric
      ? { numeric: data.map((entry) => table.numeric?.[entry.index] ?? NONE) }
      : {}),
    delimiter: ',',
    error: headers.length === 0 ? emptyMessage : null,
  };
}
