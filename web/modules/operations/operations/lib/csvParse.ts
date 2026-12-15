/**
 * Reads a CSV file the way spreadsheets write one (RFC 4180): quoted cells
 * may hold the delimiter, quotes ("") and line breaks; a BOM and blank lines
 * are dropped. The delimiter is the one of `,` `;` and tab the header uses
 * most, since spreadsheets in many locales save with `;`.
 */

const DELIMITERS = [',', ';', '\t'] as const;

const separatorDirective = /^\uFEFF?sep=([,;\t])(?=\r|\n)/i;

export function detectDelimiter(text: string): string {
  const directive = separatorDirective.exec(text);
  if (directive) return directive[1]!;
  const header = text.replace(/^\uFEFF/, '').replace(/^(?:[ \t]*[\r\n])+/, '');
  let end = 0;
  let inQuotes = false;
  for (; end < header.length; end++) {
    const char = header[end];
    if (char === '"') inQuotes = !inQuotes;
    if (!inQuotes && (char === '\r' || char === '\n')) break;
  }
  const firstLine = header.slice(0, end);
  let best: string = ',';
  let bestCount = 0;
  for (const delimiter of DELIMITERS) {
    let count = 0;
    let quoted = false;
    for (const char of firstLine) {
      if (char === '"') quoted = !quoted;
      else if (!quoted && char === delimiter) count++;
    }
    if (count > bestCount) {
      best = delimiter;
      bestCount = count;
    }
  }
  return best;
}

function parseRows(input: string, delimiter: string): string[][] {
  const text = input.replace(separatorDirective, '').replace(/^\uFEFF/, '');
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let quoted = false;
  let closed = false;
  for (let i = 0; i < text.length; i++) {
    const char = text[i]!;
    if (quoted) {
      if (char === '"') {
        if (text[i + 1] === '"') {
          cell += '"';
          i++;
        } else {
          quoted = false;
          closed = true;
        }
      } else {
        cell += char;
      }
      continue;
    }
    if (closed && char !== delimiter && char !== '\r' && char !== '\n') {
      if (char === ' ' || char === '\t') continue;
      throw new Error(`Unexpected text after a closing quote on row ${rows.length + 1}.`);
    }
    closed = false;
    if (char === '"' && cell === '') {
      quoted = true;
    } else if (char === delimiter) {
      row.push(cell);
      cell = '';
    } else if (char === '\n' || char === '\r') {
      if (char === '\r' && text[i + 1] === '\n') i++;
      row.push(cell);
      rows.push(row);
      row = [];
      cell = '';
    } else {
      cell += char;
    }
  }
  if (quoted) throw new Error('A quoted field is missing its closing quote.');
  if (cell !== '' || row.length > 0) {
    row.push(cell);
    rows.push(row);
  }
  return rows;
}

const hasValue = (row: readonly string[]) => row.some((value) => value.trim() !== '');

export function parseCsv(input: string, delimiter: string = detectDelimiter(input)): string[][] {
  return parseRows(input, delimiter).filter(hasValue);
}

export interface CsvTable {
  readonly headers: readonly string[];
  readonly rows: readonly (readonly string[])[];
  /** The row of the file each data row is, as a spreadsheet numbers it: blank rows count. */
  readonly lines: readonly number[];
}

/** The first row as headers (trimmed; blanks named "Column N"), the rest as data. */
export function csvTable(input: string): CsvTable {
  const kept = parseRows(input, detectDelimiter(input))
    .map((cells, index) => ({ cells, line: index + 1 }))
    .filter((row) => hasValue(row.cells));
  const [head, ...data] = kept;
  if (head) {
    for (const { cells, line } of data) {
      if (cells.length > head.cells.length && hasValue(cells.slice(head.cells.length))) {
        throw new Error(
          `Row ${line} has more values than the header. Check the delimiter and quotes.`,
        );
      }
    }
  }
  return {
    headers: (head?.cells ?? []).map((h, i) => h.trim() || `Column ${i + 1}`),
    rows: data.map((row) => row.cells),
    lines: data.map((row) => row.line),
  };
}
