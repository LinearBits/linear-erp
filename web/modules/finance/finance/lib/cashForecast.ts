/**
 * The cash forecast (`getCashForecast`): the cash held today run forward week
 * by week with what customers owe and what is owed to suppliers.
 */

interface CashAssumptions {
  readonly weeks: number;
  readonly collection_slip_days: number;
  readonly overdue_collection_percent: number;
}

export interface CashWeek {
  /** Monday, `YYYY-MM-DD`. */
  readonly start: string;
  readonly end: string;
  readonly opening: number;
  readonly receipts: number;
  readonly payments: number;
  readonly net: number;
  readonly closing: number;
  readonly receipt_docs: number;
  readonly payment_docs: number;
}

export interface ExpectedCash {
  readonly id: string;
  readonly number: string;
  readonly party_id: string;
  readonly side: 'receipt' | 'payment';
  readonly due: string;
  /** The day the forecast counts the cash on. */
  readonly expected: string;
  readonly amount: number;
  readonly overdue: boolean;
}

export interface CashForecast {
  readonly as_of: string;
  readonly assumptions: CashAssumptions;
  readonly opening_cash: number;
  readonly weeks: readonly CashWeek[];
  readonly closing_cash: number;
  readonly lowest_cash: number;
  readonly lowest_week: string;
  /** The first week that ends below zero; empty when none does. */
  readonly shortfall_week: string;
  readonly overdue_receivables: number;
  readonly overdue_counted: number;
  readonly overdue_payables: number;
  readonly later_receipts: number;
  readonly later_payments: number;
  /** Credit customers hold, and credit held with suppliers, beyond everything owed: in no week. */
  readonly customer_credits: number;
  readonly supplier_credits: number;
  readonly largest: readonly ExpectedCash[];
}

/** How late customers pay, in days past the due day. */
export const SLIP_CHOICES = ['0', '7', '14', '30'] as const;
export type SlipChoice = (typeof SLIP_CHOICES)[number];
/** The share of overdue receivables to count on. */
export const OVERDUE_CHOICES = ['100', '75', '50', '0'] as const;
export type OverdueChoice = (typeof OVERDUE_CHOICES)[number];
export const HORIZONS = ['4', '13', '26'] as const;
export type Horizon = (typeof HORIZONS)[number];

export const SLIP_LABELS: Readonly<Record<SlipChoice, string>> = {
  '0': 'On time',
  '7': '1 week late',
  '14': '2 weeks late',
  '30': '1 month late',
};

/** What to send for the planner's choices; the defaults are left to the server. */
export function forecastPayload(
  slip: SlipChoice,
  overdue: OverdueChoice,
  horizon: Horizon = '13',
): Record<string, number> {
  return {
    ...(horizon === '13' ? {} : { weeks: Number(horizon) }),
    ...(slip === '0' ? {} : { collection_slip_days: Number(slip) }),
    ...(overdue === '100' ? {} : { overdue_collection_percent: Number(overdue) }),
  };
}

const weekFormat = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short' });

/** "31 Aug" for the Monday a week starts on. */
export function weekLabel(start: string): string {
  const date = new Date(`${start}T00:00:00`);
  return Number.isNaN(date.getTime()) ? start : weekFormat.format(date);
}

export type CashTone = 'good' | 'warn' | 'bad';

/**
 * How the forecast reads at a glance: bad when a week ends below zero, a
 * warning when the lowest point is under a quarter of today's cash.
 */
export function forecastTone(forecast: CashForecast): CashTone {
  if (forecast.shortfall_week) return 'bad';
  if (forecast.opening_cash > 0 && forecast.lowest_cash < forecast.opening_cash * 0.25)
    return 'warn';
  return 'good';
}

interface ForecastTotals {
  readonly receipts: number;
  readonly payments: number;
  /** Weeks until the first one that ends below zero; null when none does. */
  readonly weeksToShortfall: number | null;
}

export function forecastTotals(forecast: CashForecast, decimals = 2): ForecastTotals {
  let receipts = 0;
  let payments = 0;
  for (const week of forecast.weeks) {
    receipts += week.receipts;
    payments += week.payments;
  }
  const index = forecast.weeks.findIndex((week) => week.start === forecast.shortfall_week);
  const scale = 10 ** decimals;
  return {
    receipts: Math.round(receipts * scale) / scale,
    payments: Math.round(payments * scale) / scale,
    weeksToShortfall: forecast.shortfall_week && index >= 0 ? index : null,
  };
}

export const FORECAST_HEADER = [
  'As of',
  'Week starts',
  'Week ends',
  'Currency',
  'Opening',
  'Receipts',
  'Payments',
  'Net',
  'Closing',
  'Receipt documents',
  'Payment documents',
  'Collection delay (days)',
  'Overdue share (%)',
];

export function forecastExport(forecast: CashForecast, currency: string, decimals: number) {
  return forecast.weeks.map((week) => [
    forecast.as_of,
    week.start,
    week.end,
    currency,
    week.opening.toFixed(decimals),
    week.receipts.toFixed(decimals),
    week.payments.toFixed(decimals),
    week.net.toFixed(decimals),
    week.closing.toFixed(decimals),
    week.receipt_docs,
    week.payment_docs,
    forecast.assumptions.collection_slip_days,
    forecast.assumptions.overdue_collection_percent,
  ]);
}

/** The headline under the lowest point: when cash runs short, or that it does not. */
export function shortfallNote(forecast: CashForecast): string {
  const { weeksToShortfall } = forecastTotals(forecast);
  if (weeksToShortfall === null) return `Lowest in the week of ${weekLabel(forecast.lowest_week)}`;
  if (weeksToShortfall === 0) return 'Short of cash this week';
  return `Short of cash in ${weeksToShortfall} ${weeksToShortfall === 1 ? 'week' : 'weeks'}, the week of ${weekLabel(forecast.shortfall_week)}`;
}
