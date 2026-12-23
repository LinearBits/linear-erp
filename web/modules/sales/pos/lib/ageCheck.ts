import type { ErpRecord } from '@erp/kit/entity';
import type { CartLine } from './cart';

/** The buyer's age for a restricted product that names none (the server's rule). */
const DEFAULT_MINIMUM_AGE = 18;

/** The age a buyer of the product must have, or undefined for anyone. */
export function requiredAge(product: Readonly<ErpRecord>): number | undefined {
  if (product['requires_age_verification'] !== true) return undefined;
  const age = Number(product['min_age']);
  return age > 0 ? Math.floor(age) : DEFAULT_MINIMUM_AGE;
}

/** The age the order's buyer must have: the highest any of its lines needs, 0 for none. */
export function orderMinAge(lines: readonly Pick<CartLine, 'minAge'>[]): number {
  return lines.reduce((age, line) => Math.max(age, line.minAge ?? 0), 0);
}

/** The latest birth date (YYYY-MM-DD) of somebody who is `age` on `today` (YYYY-MM-DD). */
export function latestBirthDate(age: number, today: string): string {
  const [year = 0, month = 1, day = 1] = today.split('-').map(Number);
  const lastOfMonth = new Date(Date.UTC(year - age, month, 0)).getUTCDate();
  return new Date(Date.UTC(year - age, month - 1, Math.min(day, lastOfMonth)))
    .toISOString()
    .slice(0, 10);
}

/** Lines the server says need an age check the till did not know of. */
export function withMinAge(
  lines: readonly CartLine[],
  productIds: readonly string[],
  minAge: number,
): readonly CartLine[] {
  return lines.map((line) =>
    productIds.includes(line.productId)
      ? { ...line, minAge: Math.max(line.minAge ?? 0, minAge) }
      : line,
  );
}
