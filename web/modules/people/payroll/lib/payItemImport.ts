import Papa from 'papaparse';

/** One line of a pay items file, as `importPayrollPayItems` takes it. */
export interface PayItemRow {
  readonly employee: string;
  readonly name: string;
  readonly kind: string;
  readonly amount: number;
  readonly taxable: boolean | null;
  readonly books_to: string;
  readonly effective_date: string;
  readonly reason: string;
}

export interface PayItemFile {
  readonly rows: readonly PayItemRow[];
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
  taxed: 'taxable',
  taxable: 'taxable',
  'goes to': 'books_to',
  notes: 'reason',
  reason: 'reason',
};
const ADDS = new Set(['', 'add', 'adds', 'adds to pay', 'earning', '+']);
const TAKES = new Set(['take off', 'takes off', 'comes off pay', 'deduct', 'deduction', '-']);
const YES = new Set(['yes', 'y', 'true', '1']);
const NO = new Set(['no', 'n', 'false', '0']);

/** Reads a CSV of pay items. A row that cannot be read is reported, not guessed at. */
export function readPayItemFile(text: string): PayItemFile {
  const parsed = Papa.parse<string[]>(text.replace(/^\uFEFF/, ''), { skipEmptyLines: 'greedy' });
  const [header, ...body] = parsed.data;
  const columns = (header ?? []).map((cell) => KEYS[cell.trim().toLowerCase()]);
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
    return {
      rows: [],
      problems: [{ row: 1, message: `The first row must name these columns: ${names}.` }],
    };
  }
  if (body.length === 0)
    return { rows: [], problems: [{ row: 1, message: 'The file has no pay items.' }] };
  if (body.length > MAX_ROWS) {
    return {
      rows: [],
      problems: [{ row: MAX_ROWS + 2, message: `A file holds at most ${MAX_ROWS} pay items.` }],
    };
  }
  const rows: PayItemRow[] = [];
  const problems: { row: number; message: string }[] = [];
  body.forEach((cells, index) => {
    const cell = (key: keyof PayItemRow) => {
      const at = columns.indexOf(key);
      return at < 0 ? '' : (cells[at] ?? '').trim();
    };
    const wrong: string[] = [];
    const effect = cell('kind').toLowerCase();
    if (!ADDS.has(effect) && !TAKES.has(effect)) wrong.push('Effect on pay is "add" or "take off"');
    // Commas only group thousands: "1250,00" is a decimal comma, not 125000.
    const amountText = cell('amount');
    const amount = /^(\d+|\d{1,3}(,\d{3})+)(\.\d+)?$/.test(amountText)
      ? Number(amountText.replaceAll(',', ''))
      : 0;
    if (!(amount > 0)) wrong.push('Amount is a number above zero, like 1250.00');
    const date = cell('effective_date');
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) wrong.push('Due from is a date like 2026-06-25');
    const taxed = cell('taxable').toLowerCase();
    if (taxed !== '' && !YES.has(taxed) && !NO.has(taxed)) wrong.push('Taxed is "yes" or "no"');
    if (!cell('employee')) wrong.push('Employee is missing');
    if (!cell('name')) wrong.push('What for is missing');
    if (wrong.length > 0) {
      problems.push({ row: index + 2, message: `${wrong.join('. ')}.` });
      return;
    }
    rows.push({
      employee: cell('employee'),
      name: cell('name'),
      kind: TAKES.has(effect) ? 'deduction' : 'earning',
      amount,
      taxable: taxed === '' ? null : YES.has(taxed),
      books_to: cell('books_to').toLowerCase(),
      effective_date: date,
      reason: cell('reason'),
    });
  });
  return { rows: problems.length > 0 ? [] : rows, problems };
}
