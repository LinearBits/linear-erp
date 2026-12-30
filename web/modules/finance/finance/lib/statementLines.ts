/**
 * The statements laid out as lines (`getProfitLoss`, `getBalanceSheet`,
 * `getCashFlow`): headings, lines, subtotals, and totals, each with an
 * optional comparison column and its change, and as CSV rows.
 */
import {
  num,
  percentChange,
  type BalanceSheet,
  type CashFlow,
  type ProfitLoss,
} from './statements';

type StatementLineKind = 'heading' | 'line' | 'subtotal' | 'total';

export interface StatementLine {
  readonly key: string;
  readonly label: string;
  readonly kind: StatementLineKind;
  readonly current: number | null;
  readonly previous: number | null;
  /** Percent change against the comparison; null without one or from zero. */
  readonly change: number | null;
  /** A rise is bad news (costs). */
  readonly costly?: boolean | undefined;
}

type Getter<S> = (statement: S) => unknown;

interface LineSpec<S> {
  readonly key: string;
  readonly label: string;
  readonly kind: StatementLineKind;
  readonly get?: Getter<S> | undefined;
  readonly costly?: boolean | undefined;
  /** Shown only when either side is non-zero. */
  readonly optional?: boolean | undefined;
}

function buildLines<S>(
  specs: readonly LineSpec<S>[],
  current: S,
  previous: S | null | undefined,
  decimals = 2,
): StatementLine[] {
  const out: StatementLine[] = [];
  const threshold = 0.5 / 10 ** decimals;
  for (const spec of specs) {
    if (!spec.get) {
      out.push({
        key: spec.key,
        label: spec.label,
        kind: spec.kind,
        current: null,
        previous: null,
        change: null,
      });
      continue;
    }
    const now = num(spec.get(current));
    const before = previous ? num(spec.get(previous)) : null;
    if (spec.optional && Math.abs(now) < threshold && Math.abs(before ?? 0) < threshold) continue;
    out.push({
      key: spec.key,
      label: spec.label,
      kind: spec.kind,
      current: now,
      previous: before,
      change: percentChange(now, before, decimals),
      ...(spec.costly ? { costly: true } : {}),
    });
  }
  return out;
}

const PROFIT_LOSS: readonly LineSpec<ProfitLoss>[] = [
  { key: 'revenue', label: 'Revenue', kind: 'heading' },
  { key: 'sales', label: 'Sales', kind: 'line', get: (s) => s.revenue?.sales },
  {
    key: 'service',
    label: 'Service income',
    kind: 'line',
    get: (s) => s.revenue?.service_income,
    optional: true,
  },
  {
    key: 'other-income',
    label: 'Other income',
    kind: 'line',
    get: (s) => s.revenue?.other_income,
    optional: true,
  },
  { key: 'total-revenue', label: 'Total revenue', kind: 'subtotal', get: (s) => s.total_revenue },
  { key: 'cogs', label: 'Cost of sales', kind: 'line', get: (s) => s.total_cogs, costly: true },
  { key: 'gross-profit', label: 'Gross profit', kind: 'subtotal', get: (s) => s.gross_profit },
  { key: 'opex', label: 'Operating expenses', kind: 'heading' },
  {
    key: 'salaries',
    label: 'Salaries & wages',
    kind: 'line',
    get: (s) => s.expenses?.salaries,
    costly: true,
    optional: true,
  },
  {
    key: 'rent',
    label: 'Rent',
    kind: 'line',
    get: (s) => s.expenses?.rent,
    costly: true,
    optional: true,
  },
  {
    key: 'utilities',
    label: 'Utilities',
    kind: 'line',
    get: (s) => s.expenses?.utilities,
    costly: true,
    optional: true,
  },
  {
    key: 'marketing',
    label: 'Marketing',
    kind: 'line',
    get: (s) => s.expenses?.marketing,
    costly: true,
    optional: true,
  },
  {
    key: 'depreciation',
    label: 'Depreciation',
    kind: 'line',
    get: (s) => s.expenses?.depreciation,
    costly: true,
    optional: true,
  },
  {
    key: 'other-expenses',
    label: 'Other expenses',
    kind: 'line',
    get: (s) => s.expenses?.other,
    costly: true,
    optional: true,
  },
  {
    key: 'total-expenses',
    label: 'Total operating expenses',
    kind: 'subtotal',
    get: (s) => s.total_expenses,
    costly: true,
  },
  { key: 'net-profit', label: 'Net profit', kind: 'total', get: (s) => s.net_profit },
];

/** The profit and loss lines, in the order of the statement. */
export const PROFIT_LOSS_ORDER: readonly string[] = PROFIT_LOSS.map((line) => line.key);

export function profitLossLines(
  current: ProfitLoss,
  previous?: ProfitLoss | null,
  decimals = 2,
): StatementLine[] {
  return buildLines(PROFIT_LOSS, current, previous, decimals);
}

const BALANCE_SHEET: readonly LineSpec<BalanceSheet>[] = [
  { key: 'assets', label: 'Assets', kind: 'heading' },
  { key: 'cash', label: 'Cash & bank', kind: 'line', get: (s) => s.assets?.current?.cash },
  {
    key: 'receivables',
    label: 'Receivables',
    kind: 'line',
    get: (s) => s.assets?.current?.receivables,
  },
  {
    key: 'inventory',
    label: 'Inventory',
    kind: 'line',
    get: (s) => s.assets?.current?.inventory,
    optional: true,
  },
  {
    key: 'prepaid',
    label: 'Prepaid expenses',
    kind: 'line',
    get: (s) => s.assets?.current?.prepaid,
    optional: true,
  },
  {
    key: 'other-current',
    label: 'Other current assets',
    kind: 'line',
    get: (s) => s.assets?.current?.other,
    optional: true,
  },
  {
    key: 'current-assets',
    label: 'Total current assets',
    kind: 'subtotal',
    get: (s) => s.total_current_assets,
  },
  {
    key: 'property',
    label: 'Property & equipment',
    kind: 'line',
    get: (s) => s.assets?.fixed?.property,
    optional: true,
  },
  {
    key: 'depreciation',
    label: 'Accumulated depreciation',
    kind: 'line',
    get: (s) => s.assets?.fixed?.accumulated_depreciation,
    optional: true,
  },
  {
    key: 'fixed-assets',
    label: 'Total fixed assets',
    kind: 'subtotal',
    get: (s) => s.total_fixed_assets,
    optional: true,
  },
  { key: 'total-assets', label: 'Total assets', kind: 'total', get: (s) => s.total_assets },
  { key: 'liabilities', label: 'Liabilities', kind: 'heading' },
  {
    key: 'payables',
    label: 'Payables',
    kind: 'line',
    get: (s) => s.liabilities?.current?.payables,
    costly: true,
  },
  {
    key: 'accrued',
    label: 'Accrued liabilities',
    kind: 'line',
    get: (s) => s.liabilities?.current?.accrued,
    costly: true,
    optional: true,
  },
  {
    key: 'other-liabilities',
    label: 'Other current liabilities',
    kind: 'line',
    get: (s) => s.liabilities?.current?.other,
    costly: true,
    optional: true,
  },
  {
    key: 'current-liabilities',
    label: 'Total current liabilities',
    kind: 'subtotal',
    get: (s) => s.total_current_liabilities,
    costly: true,
  },
  {
    key: 'long-term-debt',
    label: 'Long-term debt',
    kind: 'line',
    get: (s) => s.liabilities?.long_term?.long_term_debt,
    costly: true,
    optional: true,
  },
  {
    key: 'total-liabilities',
    label: 'Total liabilities',
    kind: 'subtotal',
    get: (s) => s.total_liabilities,
    costly: true,
  },
  { key: 'equity', label: 'Equity', kind: 'heading' },
  { key: 'capital', label: 'Capital', kind: 'line', get: (s) => s.equity?.capital },
  {
    key: 'retained',
    label: 'Retained earnings',
    kind: 'line',
    get: (s) => s.equity?.retained_earnings,
  },
  {
    key: 'other-equity',
    label: 'Other equity',
    kind: 'line',
    get: (s) => s.equity?.other,
    optional: true,
  },
  {
    key: 'year-profit',
    label: 'Profit this fiscal year',
    kind: 'line',
    get: (s) => s.equity?.current_year_profit,
  },
  { key: 'total-equity', label: 'Total equity', kind: 'subtotal', get: (s) => s.total_equity },
  {
    key: 'total-le',
    label: 'Total liabilities and equity',
    kind: 'total',
    get: (s) => s.total_liabilities_and_equity,
  },
];

export function balanceSheetLines(
  current: BalanceSheet,
  previous?: BalanceSheet | null,
  decimals = 2,
): StatementLine[] {
  return buildLines(BALANCE_SHEET, current, previous, decimals);
}

const CASH_FLOW: readonly LineSpec<CashFlow>[] = [
  { key: 'operating', label: 'Operating activities', kind: 'heading' },
  { key: 'net-income', label: 'Net income', kind: 'line', get: (s) => s.operating?.net_income },
  {
    key: 'depreciation',
    label: 'Depreciation',
    kind: 'line',
    get: (s) => s.operating?.depreciation,
    optional: true,
  },
  {
    key: 'receivables',
    label: 'Change in receivables',
    kind: 'line',
    get: (s) => s.operating?.receivables,
  },
  {
    key: 'inventory',
    label: 'Change in inventory',
    kind: 'line',
    get: (s) => s.operating?.inventory,
    optional: true,
  },
  { key: 'payables', label: 'Change in payables', kind: 'line', get: (s) => s.operating?.payables },
  {
    key: 'other-wc',
    label: 'Other working capital',
    kind: 'line',
    get: (s) => s.operating?.other_working_capital,
    optional: true,
  },
  {
    key: 'operating-total',
    label: 'Cash from operations',
    kind: 'subtotal',
    get: (s) => s.operating?.total,
  },
  { key: 'investing', label: 'Investing activities', kind: 'heading' },
  {
    key: 'fixed-assets',
    label: 'Fixed assets',
    kind: 'line',
    get: (s) => s.investing?.fixed_assets,
  },
  {
    key: 'investing-total',
    label: 'Cash from investing',
    kind: 'subtotal',
    get: (s) => s.investing?.total,
  },
  { key: 'financing', label: 'Financing activities', kind: 'heading' },
  { key: 'debt', label: 'Borrowing and repayments', kind: 'line', get: (s) => s.financing?.debt },
  { key: 'equity', label: 'Owner capital', kind: 'line', get: (s) => s.financing?.equity },
  {
    key: 'financing-total',
    label: 'Cash from financing',
    kind: 'subtotal',
    get: (s) => s.financing?.total,
  },
  { key: 'net-change', label: 'Net change in cash', kind: 'total', get: (s) => s.net_cash_change },
  { key: 'opening', label: 'Cash at the start', kind: 'line', get: (s) => s.opening_cash },
  { key: 'closing', label: 'Cash at the end', kind: 'total', get: (s) => s.closing_cash },
];

export function cashFlowLines(
  current: CashFlow,
  previous?: CashFlow | null,
  decimals = 2,
): StatementLine[] {
  return buildLines(CASH_FLOW, current, previous, decimals);
}

/** Subtract the same minor units that the statement displays. */
export function amountChange(line: StatementLine, decimals: number): number | null {
  if (line.current === null || line.previous === null) return null;
  const scale = 10 ** decimals;
  return (Math.round(line.current * scale) - Math.round(line.previous * scale)) / scale;
}

/** Statement lines as CSV rows: label, current, and the comparison when there is one. */
export function statementCsv(
  lines: readonly StatementLine[],
  columns: {
    readonly current: string;
    readonly previous?: string | undefined;
    readonly showAmountChange?: boolean | undefined;
  },
  /** The currency's minor-unit digits the amounts are written with. */
  decimals = 2,
): { header: string[]; rows: (string | number)[][] } {
  const withPrevious = columns.previous !== undefined;
  const header = [
    'Line',
    columns.current,
    ...(withPrevious
      ? [columns.previous ?? '', columns.showAmountChange ? 'Change amount' : 'Change %']
      : []),
  ];
  const rows = lines.map((line) => [
    line.kind === 'heading' ? line.label.toUpperCase() : line.label,
    line.current === null ? '' : line.current.toFixed(decimals),
    ...(withPrevious
      ? [
          line.previous === null ? '' : line.previous.toFixed(decimals),
          columns.showAmountChange
            ? (amountChange(line, decimals)?.toFixed(decimals) ?? '')
            : line.change === null
              ? ''
              : line.change.toFixed(1),
        ]
      : []),
  ]);
  return { header, rows };
}
