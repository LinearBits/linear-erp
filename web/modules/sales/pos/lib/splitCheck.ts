import type { CartLine, CartTotals } from './cart';
import { lineTaxRate, type SaleTaxRates } from './checkout';

export interface SplitCheckItem {
  readonly name: string;
  readonly quantity: number;
  readonly unit_price: number;
  readonly tax_rate: number;
  readonly seat_number: number;
}

/**
 * The cart as `splitCheckBySeat` items whose shares add up to the sale checkout
 * books: each line goes as one unit priced at its net (after its own discount
 * and its share of the cart discount) and taxed at the rate the cart taxed it
 * (the line's own rate, else its category's, else the company's; none when the
 * customer is exempt). Null until the cart is priced.
 */
export function splitCheckItems(
  lines: readonly CartLine[],
  totals: CartTotals | null,
  taxRates: SaleTaxRates | null | undefined,
  customerExempt: boolean,
): readonly SplitCheckItem[] | null {
  if (!totals || !taxRates || totals.lines.length !== lines.length) return null;
  return lines.map((line, i) => ({
    name: line.name,
    quantity: 1,
    unit_price: totals.lines[i]?.net ?? 0,
    tax_rate: lineTaxRate(line.tax, taxRates, customerExempt),
    seat_number: line.seatNumber ?? 1,
  }));
}
