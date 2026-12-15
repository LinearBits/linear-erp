import { currencyMinorUnits, formatMoney } from '@erp/kit/format';

/**
 * Money from documents in more than one currency. An invoice or credit note
 * keeps its own `currency` and, once posted in a foreign one, the
 * `exchange_rate` finance booked it at (company currency per unit). Till
 * sales and returns are always in the company currency.
 */

type Row = Readonly<Record<string, unknown>>;

export interface CurrencyAmount {
  readonly currency: string;
  readonly amount: number;
}

/** A total in the company currency, and what could not be converted to it, per currency. */
export interface MoneyMix {
  readonly base: number;
  readonly other: readonly CurrencyAmount[];
}

const codeOf = (value: unknown) => (typeof value === 'string' ? value.trim().toUpperCase() : '');

/** `value` rounded to the currency's decimals (3 for KWD, 0 for JPY). */
export function roundMoney(value: number, currency: string | undefined): number {
  const scale = 10 ** currencyMinorUnits(currency);
  return Math.round((value + Math.sign(value) * Number.EPSILON) * scale) / scale;
}

/**
 * What one unit of the document's currency is worth in the company currency:
 * 1 when the document is in the company currency or names none, its booked
 * rate when it is foreign, and null when a foreign document has no rate on
 * record. Without a company currency nothing is converted, as on the server.
 */
export function companyRate(row: Row, currency: string | undefined): number | null {
  const own = codeOf(row['currency']);
  const base = codeOf(currency);
  if (!own || !base || own === base) return 1;
  const rate = Number(row['exchange_rate']);
  return Number.isFinite(rate) && rate > 0 ? rate : null;
}

function settle(amounts: ReadonlyMap<string, number>): readonly CurrencyAmount[] {
  return [...amounts]
    .map(([code, amount]) => ({ currency: code, amount: roundMoney(amount, code) }))
    .filter((part) => part.amount !== 0)
    .sort((a, b) => a.currency.localeCompare(b.currency));
}

/**
 * `amountOf` every row, added up in the company currency; a row that cannot
 * be converted is added up with the others in its own currency instead.
 */
export function sumMoney<T extends Row>(
  rows: readonly T[],
  amountOf: (row: T) => number,
  currency: string | undefined,
): MoneyMix {
  let base = 0;
  const other = new Map<string, number>();
  for (const row of rows) {
    const amount = amountOf(row);
    const rate = companyRate(row, currency);
    if (rate === null) {
      const code = codeOf(row['currency']);
      other.set(code, (other.get(code) ?? 0) + amount);
    } else {
      base += rate === 1 ? amount : roundMoney(amount * rate, currency);
    }
  }
  return { base, other: settle(other) };
}

/** `a` plus `b` (minus it with `sign` -1), currency by currency. */
export function addMoney(a: MoneyMix, b: MoneyMix, sign: 1 | -1 = 1): MoneyMix {
  const other = new Map(a.other.map((part) => [part.currency, part.amount]));
  for (const part of b.other) {
    other.set(part.currency, (other.get(part.currency) ?? 0) + sign * part.amount);
  }
  return { base: a.base + sign * b.base, other: settle(other) };
}

/** Whether any part of the mix is above zero. */
export function moneyAboveZero(mix: MoneyMix): boolean {
  return mix.base > 0 || mix.other.some((part) => part.amount > 0);
}

/**
 * The mix as text: the company-currency figure, then each currency that
 * could not be converted ("KWD 1,200.000 + $300.00"). The company figure is
 * left out when it is zero and another currency is not.
 */
export function formatMoneyMix(
  mix: MoneyMix,
  currency: string | undefined,
  compact = false,
): string {
  const parts: readonly { readonly currency: string | undefined; readonly amount: number }[] = [
    ...(mix.base !== 0 || mix.other.length === 0 ? [{ currency, amount: mix.base }] : []),
    ...mix.other,
  ];
  return parts
    .map((part, i) => {
      if (i === 0) return formatMoney(part.amount, part.currency, compact);
      const shown = formatMoney(Math.abs(part.amount), part.currency, compact);
      return `${part.amount < 0 ? '−' : '+'} ${shown}`;
    })
    .join(' ');
}
