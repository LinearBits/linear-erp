import type { ErpRecord } from '@erp/kit/entity';
import { sortRowsBy } from '@erp/kit/sort';

/**
 * Commission leaderboard and payout totals from the entries (linear-erp
 * `registerCommissionsDashboard`). Clawbacks are stored as their own entries
 * (`void_clawback`, `return_clawback`, `credit_clawback`), so a salesperson's net is earned plus
 * adjustments less clawbacks; voided entries count for nothing.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const CLAWBACKS = new Set(['void_clawback', 'return_clawback', 'credit_clawback']);
const isClawback = (type: string) => CLAWBACKS.has(type);

/**
 * Adds amounts to four decimals, so 10.1 + 20.2 is 30.3 and entries that
 * cancel out leave exactly 0 (never -0, which would read as "-$0.00").
 */
const addAmount = (sum: number, amount: number): number =>
  Math.round((sum + amount) * 1e4) / 1e4 + 0;

export interface SellerRow {
  readonly employeeId: string;
  /** Commission on sales. */
  readonly earned: number;
  /** Taken back by voids, returns and credit notes (a positive size). */
  readonly clawedBack: number;
  readonly adjusted: number;
  readonly net: number;
  /** Sales value the commission was worked out on. */
  readonly base: number;
  /** Till sales and invoices that earned. */
  readonly sales: number;
  readonly pending: number;
  readonly approved: number;
  readonly paid: number;
}

/** One row per employee, highest net first. */
export function leaderboard(entries: readonly ErpRecord[]): readonly SellerRow[] {
  const rows = new Map<string, { -readonly [K in keyof SellerRow]: SellerRow[K] }>();
  for (const entry of entries) {
    const status = String(entry['status'] ?? '').toLowerCase();
    if (status === 'voided') continue;
    const employeeId = String(entry['employee_id'] ?? '');
    if (!employeeId) continue;
    const row = rows.get(employeeId) ?? {
      employeeId,
      earned: 0,
      clawedBack: 0,
      adjusted: 0,
      net: 0,
      base: 0,
      sales: 0,
      pending: 0,
      approved: 0,
      paid: 0,
    };
    const type = String(entry['entry_type'] ?? 'sale').toLowerCase();
    const amount = num(entry['commission_amount']);
    // Amounts are signed: a clawback is negative, except the void clawback
    // that gives back a clawback already paid when its sale or credit note is
    // voided.
    if (isClawback(type)) row.clawedBack = addAmount(row.clawedBack, -amount);
    else if (type === 'manual') row.adjusted = addAmount(row.adjusted, amount);
    else {
      row.earned = addAmount(row.earned, amount);
      row.base = addAmount(row.base, num(entry['commission_base']));
      row.sales += 1;
    }
    row.net = addAmount(row.net, amount);
    if (status === 'pending') row.pending = addAmount(row.pending, amount);
    if (status === 'approved') row.approved = addAmount(row.approved, amount);
    if (status === 'paid') row.paid = addAmount(row.paid, amount);
    rows.set(employeeId, row);
  }
  return [...rows.values()].sort(
    (a, b) => b.net - a.net || a.employeeId.localeCompare(b.employeeId),
  );
}

/** Everyone on the board added up, as one row (no employee). */
export function boardTotals(rows: readonly SellerRow[]): SellerRow {
  const total = {
    employeeId: '',
    earned: 0,
    clawedBack: 0,
    adjusted: 0,
    net: 0,
    base: 0,
    sales: 0,
    pending: 0,
    approved: 0,
    paid: 0,
  };
  for (const row of rows) {
    total.earned = addAmount(total.earned, row.earned);
    total.clawedBack = addAmount(total.clawedBack, row.clawedBack);
    total.adjusted = addAmount(total.adjusted, row.adjusted);
    total.net = addAmount(total.net, row.net);
    total.base = addAmount(total.base, row.base);
    total.sales += row.sales;
    total.pending = addAmount(total.pending, row.pending);
    total.approved = addAmount(total.approved, row.approved);
    total.paid = addAmount(total.paid, row.paid);
  }
  return total;
}

/**
 * What paying an employee's approved commission out comes to. A negative
 * balance (adjustments taking back more than is approved) pays nothing: it
 * waits to come off a later payout, never a negative payment, as the server
 * refuses to settle it (`markCommissionEntriesPaid`).
 */
export const payoutDue = (row: SellerRow): number => Math.max(0, row.approved);

/** Approved commission to pay out across everyone; one employee's negative balance lowers no one else's. */
export function totalPayoutDue(rows: readonly SellerRow[]): number {
  return rows.reduce((sum, row) => addAmount(sum, payoutDue(row)), 0);
}

interface PayoutTotals {
  readonly pending: number;
  readonly approved: number;
  readonly paid: number;
  readonly clawedBack: number;
  readonly net: number;
  readonly counts: Readonly<Record<'pending' | 'approved' | 'paid' | 'voided', number>>;
}

/** What is waiting for approval, approved but unpaid, and paid out, across everyone. */
export function payoutTotals(
  rows: readonly SellerRow[],
  entries: readonly ErpRecord[],
): PayoutTotals {
  const counts = { pending: 0, approved: 0, paid: 0, voided: 0 };
  for (const entry of entries) {
    const status = String(entry['status'] ?? '').toLowerCase();
    if (status in counts) counts[status as keyof typeof counts] += 1;
  }
  const { pending, approved, paid, clawedBack, net } = boardTotals(rows);
  return { pending, approved, paid, clawedBack, net, counts };
}

/** The commission rate earned on sales, as a percent of their base; null without a base. */
export function effectiveRate(row: SellerRow): number | null {
  return row.base > 0 ? (row.earned / row.base) * 100 : null;
}

/** The breakdown table's figure columns, each as the amount it shows for a row. */
export const BOARD_FIGURES = {
  earned: (row: SellerRow) => row.earned,
  clawedBack: (row: SellerRow) => 0 - row.clawedBack,
  adjusted: (row: SellerRow) => row.adjusted,
  net: (row: SellerRow) => row.net,
  pending: (row: SellerRow) => row.pending,
  approved: (row: SellerRow) => row.approved,
  paid: (row: SellerRow) => row.paid,
} as const;

export type BoardFigure = keyof typeof BOARD_FIGURES;
type BoardSortKey = 'employee' | 'sales' | 'rate' | BoardFigure;

const SORT_KEYS: readonly BoardSortKey[] = [
  'employee',
  'sales',
  'rate',
  ...(Object.keys(BOARD_FIGURES) as BoardFigure[]),
];

/** Every way the breakdown table sorts: `key` ascending, `-key` descending. */
export const BOARD_SORTS: readonly string[] = SORT_KEYS.flatMap((key) => [key, `-${key}`]);

/**
 * The board in the table's order: `key` ascending or `-key` descending, by
 * name, sales, rate, or a figure column. Ties keep the ranking order, a row
 * without a rate goes last, and an unknown key leaves the ranking as it is.
 */
export function sortLeaderboard(
  rows: readonly SellerRow[],
  sort: string,
  nameOf: (employeeId: string) => string,
): readonly SellerRow[] {
  return sortRowsBy(rows, sort, {
    employee: (row) => nameOf(row.employeeId),
    sales: (row) => row.sales,
    rate: effectiveRate,
    ...BOARD_FIGURES,
  } satisfies Record<BoardSortKey, (row: SellerRow) => string | number | null>);
}

export const LEADERBOARD_CSV_HEADER = [
  'Employee',
  'Sales',
  'Sales base',
  'Rate %',
  'Earned',
  'Clawed back',
  'Adjusted',
  'Net',
  'Pending',
  'Approved',
  'Paid',
] as const;

/** The leaderboard as CSV cells, one row per employee in rank order. */
export function leaderboardCsvRows(
  rows: readonly SellerRow[],
  nameOf: (employeeId: string) => string,
): readonly (readonly (string | number)[])[] {
  return rows.map((row) => {
    const rate = effectiveRate(row);
    return [
      nameOf(row.employeeId),
      row.sales,
      row.base,
      rate === null ? '' : Number(rate.toFixed(2)),
      row.earned,
      row.clawedBack,
      row.adjusted,
      row.net,
      row.pending,
      row.approved,
      row.paid,
    ];
  });
}
