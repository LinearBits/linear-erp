import { allocateMinor, fromMinor, toMinor, type CartLine, type CartTotals } from './cart';
import { currencyDecimals, lineTaxRate, type SaleTaxRates } from './checkout';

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
 * customer is exempt). A service charge falls on each seat in proportion to
 * what it ordered. Null until the cart is priced.
 */
export function splitCheckItems(
  lines: readonly CartLine[],
  totals: CartTotals | null,
  taxRates: SaleTaxRates | null | undefined,
  customerExempt: boolean,
): readonly SplitCheckItem[] | null {
  if (!totals || !taxRates || totals.lines.length !== lines.length) return null;
  const items = lines.map((line, i) => ({
    name: line.name,
    quantity: 1,
    unit_price: totals.lines[i]?.net ?? 0,
    tax_rate: lineTaxRate(line.tax, taxRates, customerExempt),
    seat_number: line.seatNumber ?? 1,
  }));
  return [...items, ...serviceChargeShares(lines, totals, taxRates)];
}

/**
 * The service charge by seat. Its tax is shared out too, and each share sent at
 * the rate that gives exactly that tax: at the charge's own rate every seat's
 * tax would be rounded by itself, and the seats miss the sale total by a cent.
 */
function serviceChargeShares(
  lines: readonly CartLine[],
  totals: CartTotals,
  taxRates: SaleTaxRates,
): readonly SplitCheckItem[] {
  const charge = totals.serviceCharge;
  if (!charge) return [];
  const decimals = currencyDecimals(taxRates.currency);
  const goods = new Map<number, number>();
  lines.forEach((line, i) => {
    if (line.giftCard) return;
    const seat = line.seatNumber ?? 1;
    goods.set(seat, (goods.get(seat) ?? 0) + toMinor(totals.lines[i]?.net ?? 0, decimals));
  });
  const seats = [...goods.keys()];
  const amounts = allocateMinor(toMinor(charge.amount, decimals), [...goods.values()]);
  const taxes = allocateMinor(toMinor(charge.tax, decimals), amounts);
  return seats.flatMap((seat, i) => {
    const amount = amounts[i] ?? 0;
    const tax = taxes[i] ?? 0;
    if (amount <= 0) return [];
    return [
      {
        name: 'Service charge',
        quantity: 1,
        unit_price: fromMinor(amount, decimals),
        tax_rate: (100 * tax) / (taxRates.pricesIncludeTax ? amount - tax : amount),
        seat_number: seat,
      },
    ];
  });
}
