/**
 * Fixed-asset figures: the register by type, and a depreciation schedule
 * projected month by month. The monthly charge mirrors the server's
 * `ComputeMonthlyCharge` (assets service): straight line spreads cost less
 * salvage over the useful life; declining balance takes twice the
 * straight-line rate of the book value until straight line over the months
 * left is larger; a charge never takes the asset below salvage. Charges are
 * rounded to the decimals of the company currency, as the ledger holds them
 * (0 for JPY, 3 for KWD).
 */

/** `n` rounded to `decimals` places, half away from zero. */
const roundTo = (n: number, decimals: number) => {
  const scale = 10 ** decimals;
  return (Math.sign(n) * Math.round(Math.abs(n) * scale + Number.EPSILON * scale)) / scale;
};
/** A finite number from a record value; anything else counts as zero. */
export const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};
const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export interface MonthlyCharge {
  readonly amount: number;
  readonly fullyDepreciated: boolean;
}

/** The next month's charge, or null when the inputs cannot depreciate (the server refuses them). */
export function monthlyCharge(
  method: string,
  cost: number,
  salvage: number,
  lifeMonths: number,
  alreadyPosted: number,
  periodsPosted: number,
  decimals = 2,
): MonthlyCharge | null {
  if (!(cost > 0) || salvage < 0 || salvage > cost || !(lifeMonths >= 1)) return null;
  if (method !== 'straight_line' && method !== 'declining_balance') return null;
  const round = (n: number) => roundTo(n, decimals);
  const minorUnit = 1 / 10 ** decimals;
  const base = round(cost - salvage);
  if (cost > salvage && base === 0) return null;
  const remaining = round(base - alreadyPosted);
  if (remaining <= 0) return { amount: 0, fullyDepreciated: true };
  if (method === 'straight_line' && base / lifeMonths < minorUnit) return null;
  const remainingMonths = lifeMonths - periodsPosted;
  let charge: number;
  if (method === 'declining_balance') {
    charge = ((cost - alreadyPosted) * 2) / lifeMonths;
    if (remainingMonths > 0) charge = Math.max(charge, remaining / remainingMonths);
  } else {
    charge = remainingMonths > 0 ? remaining / remainingMonths : remaining;
  }
  charge = round(charge);
  if (charge <= 0 && remainingMonths > 1 && remaining > minorUnit) return null;
  if (charge <= 0 || remainingMonths <= 1 || charge >= remaining) charge = remaining;
  return { amount: charge, fullyDepreciated: round(alreadyPosted + charge) >= base };
}

export interface ScheduleMonth {
  /** `YYYY-MM`. */
  readonly month: string;
  readonly charge: number;
  /** Book value after the month. */
  readonly bookValue: number;
  readonly posted: boolean;
}

export interface ScheduleProjection {
  readonly months: readonly ScheduleMonth[];
  readonly depreciable: number;
  readonly posted: number;
  /** The last month with a charge, posted or projected. */
  readonly endsIn: string;
}

function addMonth(month: string, n: number): string {
  const [y = 1970, m = 1] = month.split('-').map(Number);
  const date = new Date(Date.UTC(y, m - 1 + n, 1));
  return date.toISOString().slice(0, 7);
}

/**
 * Every month of a schedule from its start: the months already posted at the
 * amounts posted, then the projected charges until the asset reaches salvage
 * (or its useful life runs out).
 */
export function projectSchedule(input: {
  readonly method: string;
  readonly cost: number;
  readonly salvage: number;
  readonly lifeMonths: number;
  readonly startDate: string;
  /** Posted entries: `period_label` (`YYYY-MM`) and amount. */
  readonly entries: readonly { readonly month: string; readonly amount: number }[];
  /** Decimals of the company currency (2 when not given). */
  readonly decimals?: number | undefined;
  /** Skip future projection once the schedule is closed or the asset is disposed. */
  readonly closed?: boolean | undefined;
}): ScheduleProjection {
  const decimals = input.decimals ?? 2;
  const round = (n: number) => roundTo(n, decimals);
  const posted = [...input.entries]
    .filter((e) => /^\d{4}-\d{2}$/.test(e.month))
    .sort((a, b) => a.month.localeCompare(b.month));
  const start = /^\d{4}-\d{2}/.test(input.startDate)
    ? input.startDate.slice(0, 7)
    : (posted[0]?.month ?? '');
  const depreciable = round(Math.max(0, input.cost - input.salvage));
  const months: ScheduleMonth[] = [];
  let total = 0;
  for (const entry of posted) {
    total = round(total + entry.amount);
    months.push({
      month: entry.month,
      charge: entry.amount,
      bookValue: round(input.cost - total),
      posted: true,
    });
  }
  const postedTotal = total;
  let month = posted.length > 0 ? addMonth(posted[posted.length - 1]?.month ?? start, 1) : start;
  if (!input.closed) {
    for (let guard = 0; start && guard < 600; guard += 1) {
      const charge = monthlyCharge(
        input.method,
        input.cost,
        input.salvage,
        input.lifeMonths,
        total,
        months.length,
        decimals,
      );
      if (!charge || charge.amount <= 0) break;
      total = round(total + charge.amount);
      months.push({
        month,
        charge: charge.amount,
        bookValue: round(input.cost - total),
        posted: false,
      });
      if (charge.fullyDepreciated) break;
      month = addMonth(month, 1);
    }
  }
  return {
    months,
    depreciable,
    posted: postedTotal,
    endsIn: months[months.length - 1]?.month ?? '',
  };
}

interface CategoryRow {
  readonly category: string;
  readonly count: number;
  readonly inUse: number;
  readonly cost: number;
  readonly bookValue: number;
  /** Book value over cost of the assets in use: how much value is left. */
  readonly remainingShare: number;
}

export interface RegisterSummary {
  readonly categories: readonly CategoryRow[];
  readonly inUse: number;
  readonly drafts: number;
  readonly disposed: number;
  readonly cost: number;
  readonly bookValue: number;
  readonly accumulated: number;
}

/**
 * The register by asset type. Cost and book value count assets in use only:
 * a draft is not capitalised and a disposed asset is off the books.
 */
export function registerSummary(
  assets: readonly Readonly<Record<string, unknown>>[] | undefined,
  decimals = 2,
): RegisterSummary {
  const round = (value: number) => roundTo(value, decimals);
  const groups = new Map<string, { count: number; inUse: number; cost: number; book: number }>();
  let inUse = 0;
  let drafts = 0;
  let disposed = 0;
  let cost = 0;
  let book = 0;
  for (const asset of assets ?? []) {
    const status = text(asset['status']).toLowerCase();
    const category = text(asset['category']) || 'other';
    const group = groups.get(category) ?? { count: 0, inUse: 0, cost: 0, book: 0 };
    group.count += 1;
    if (status === 'active') {
      const c = num(asset['purchase_cost']);
      const b =
        asset['current_value'] === undefined || asset['current_value'] === null
          ? c
          : num(asset['current_value']);
      group.inUse += 1;
      group.cost += c;
      group.book += b;
      inUse += 1;
      cost += c;
      book += b;
    } else if (status === 'disposed') disposed += 1;
    else drafts += 1;
    groups.set(category, group);
  }
  const categories = [...groups.entries()]
    .map(([category, g]) => ({
      category,
      count: g.count,
      inUse: g.inUse,
      cost: round(g.cost),
      bookValue: round(g.book),
      remainingShare: g.cost > 0 ? Math.max(0, Math.min(1, g.book / g.cost)) : 0,
    }))
    .sort(
      (a, b) =>
        b.bookValue - a.bookValue || b.count - a.count || a.category.localeCompare(b.category),
    );
  return {
    categories,
    inUse,
    drafts,
    disposed,
    cost: round(cost),
    bookValue: round(book),
    accumulated: round(cost - book),
  };
}

/** The month a period-end run defaults to: the one before `today`'s (`YYYY-MM`). */
export function previousMonth(today: string): string {
  return addMonth(today.slice(0, 7), -1);
}
