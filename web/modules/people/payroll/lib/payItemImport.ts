import Papa from 'papaparse';
import { isIsoDay } from '@erp/kit/days';
import { currencyMinorUnits } from '@erp/kit/format';

/** One line of a pay items file, as `importPayrollPayItems` takes it. */
export interface PayItemRow {
  readonly employee: string;
  readonly name: string;
  readonly kind: string;
  readonly amount: number;
  readonly is_taxable: boolean | null;
  readonly books_to: string;
  readonly effective_date: string;
  readonly reason: string;
}

export interface PayItemFile {
  readonly rows: readonly PayItemRow[];
  readonly sourceRows: readonly number[];
  /** What is wrong, by the row's number in the file (the header is row 1). */
  readonly problems: readonly { readonly row: number; readonly message: string }[];
}

export const PAY_ITEM_COLUMNS = [
  'Employee',
  'What for',
  'Effect on pay',
  'Amount',
  'Due from',
  'Taxed',
  'Notes',
] as const;

/** Two lines to start from; the names are examples. */
export const PAY_ITEM_TEMPLATE: readonly (readonly string[])[] = [
  ['E-001', 'Sales commission', 'add', '1250.00', '2026-06-25', 'yes', 'May sales'],
  ['mona@example.com', 'Late penalty', 'take off', '100.00', '2026-06-25', 'no', ''],
];

const MAX_ROWS = 1000;
const KEYS: Readonly<Record<string, keyof PayItemRow>> = {
  employee: 'employee',
  'employee number': 'employee',
  email: 'employee',
  'what for': 'name',
  name: 'name',
  item: 'name',
  'effect on pay': 'kind',
  kind: 'kind',
  type: 'kind',
  amount: 'amount',
  'due from': 'effective_date',
  date: 'effective_date',
  taxed: 'is_taxable',
  taxable: 'is_taxable',
  is_taxable: 'is_taxable',
  'goes to': 'books_to',
  notes: 'reason',
  reason: 'reason',
};
const ADDS = new Set(['', 'add', 'adds', 'adds to pay', 'earning', '+']);
const TAKES = new Set(['take off', 'takes off', 'comes off pay', 'deduct', 'deduction', '-']);
const YES = new Set(['yes', 'y', 'true', '1']);
const NO = new Set(['no', 'n', 'false', '0']);

/** Reads a CSV of pay items. A row that cannot be read is reported, not guessed at. */
export function readPayItemFile(text: string, currency?: string): PayItemFile {
  const csv = text.replace(/^\uFEFF/, '');
  const records: { cells: string[]; row: number }[] = [];
  const problems: { row: number; message: string }[] = [];
  let cursor = 0;
  let row = 1;
  Papa.parse<string[]>(csv, {
    step: ({ data, errors, meta }, parser) => {
      const line = row;
      row += csv.slice(cursor, meta.cursor).match(/\r\n|\r|\n/g)?.length ?? 0;
      cursor = meta.cursor;
      if (errors.some((error) => error.type === 'Quotes')) {
        problems.push({ row: line, message: 'Check the quotation marks in this row.' });
      }
      if (data.some((cell) => cell.trim())) records.push({ cells: data, row: line });
      if (records.length > MAX_ROWS + 1) parser.abort();
    },
  });
  const [header, ...body] = records;
  const columns = (header?.cells ?? []).map((cell) => KEYS[cell.trim().toLowerCase()]);
  const invalid = (row: number, message: string): PayItemFile => ({
    rows: [],
    sourceRows: [],
    problems: [{ row, message }],
  });
  const recognized = columns.filter(Boolean);
  if (new Set(recognized).size !== recognized.length)
    return invalid(header?.row ?? 1, 'Each pay item column must appear only once.');
  const missing = (
    [
      ['employee', 'Employee'],
      ['name', 'What for'],
      ['amount', 'Amount'],
      ['effective_date', 'Due from'],
    ] as const
  ).filter(([key]) => !columns.includes(key));
  if (missing.length > 0) {
    const names = missing.map(([, label]) => label).join(', ');
    return invalid(header?.row ?? 1, `The first row must name these columns: ${names}.`);
  }
  if (body.length === 0) return invalid(header?.row ?? 1, 'The file has no pay items.');
  if (body.length > MAX_ROWS) {
    return invalid(body[MAX_ROWS]!.row, `A file holds at most ${MAX_ROWS} pay items.`);
  }
  const rows: PayItemRow[] = [];
  const digits = currencyMinorUnits(currency);
  body.forEach(({ cells, row }) => {
    const cell = (key: keyof PayItemRow) => {
      const at = columns.indexOf(key);
      return at < 0 ? '' : (cells[at] ?? '').trim();
    };
    const wrong: string[] = [];
    if (cells.length !== columns.length) wrong.push('Use the same number of columns as the header');
    const effect = cell('kind').toLowerCase();
    if (!ADDS.has(effect) && !TAKES.has(effect)) wrong.push('Effect on pay is "add" or "take off"');
    // Commas only group thousands: "1250,00" is a decimal comma, not 125000.
    const amountText = cell('amount');
    const amount = /^(\d+|\d{1,3}(,\d{3})+)(\.\d+)?$/.test(amountText)
      ? Number(amountText.replaceAll(',', ''))
      : 0;
    if (!(amount > 0) || !Number.isFinite(amount))
      wrong.push('Amount is a number above zero, like 1250.00');
    else if (amount > 1e9) wrong.push('Amount cannot exceed 1,000,000,000');
    else if (currency && amount !== Number(amount.toFixed(digits)))
      wrong.push(`Use at most ${digits} decimal places for ${currency}`);
    const date = cell('effective_date');
    if (!isIsoDay(date)) wrong.push('Due from is a date like 2026-06-25');
    const taxed = cell('is_taxable').toLowerCase();
    if (taxed !== '' && !YES.has(taxed) && !NO.has(taxed)) wrong.push('Taxed is "yes" or "no"');
    if (!cell('employee')) wrong.push('Employee is missing');
    if (!cell('name')) wrong.push('What for is missing');
    if ([...cell('name')].length > 120) wrong.push('What for can be at most 120 characters');
    if ([...cell('reason')].length > 500) wrong.push('Notes can be at most 500 characters');
    const booksTo = cell('books_to').toLowerCase();
    if (TAKES.has(effect) && booksTo && booksTo !== 'expense' && booksTo !== 'withheld')
      wrong.push('Goes to must be expense or withheld');
    if (wrong.length > 0) {
      problems.push({ row, message: `${wrong.join('. ')}.` });
      return;
    }
    rows.push({
      employee: cell('employee'),
      name: cell('name'),
      kind: TAKES.has(effect) ? 'deduction' : 'earning',
      amount,
      is_taxable: taxed === '' ? null : YES.has(taxed),
      books_to: booksTo,
      effective_date: date,
      reason: cell('reason'),
    });
  });
  return problems.length > 0
    ? { rows: [], sourceRows: [], problems }
    : { rows, sourceRows: body.map((line) => line.row), problems };
}

export function payItemSummary(file: PayItemFile, currency: string | undefined) {
  const scale = 10 ** currencyMinorUnits(currency);
  const seen = new Map<string, number>();
  const duplicates = new Set<number>();
  let pay = 0;
  let deductions = 0;
  file.rows.forEach((item, index) => {
    const earning = item.kind === 'earning';
    const amount = Math.round(item.amount * scale);
    if (earning) pay += amount;
    else deductions += amount;
    const key = JSON.stringify([
      item.employee.toLowerCase(),
      item.name,
      item.kind,
      amount,
      item.effective_date,
      item.is_taxable ?? earning,
      earning ? 'expense' : item.books_to || 'expense',
      item.reason,
    ]);
    const row = file.sourceRows[index]!;
    const previous = seen.get(key);
    if (previous !== undefined) {
      duplicates.add(previous);
      duplicates.add(row);
    } else seen.set(key, row);
  });
  return {
    pay: pay / scale,
    deductions: deductions / scale,
    difference: (pay - deductions) / scale,
    duplicates,
  };
}
