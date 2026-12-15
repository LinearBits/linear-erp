import type { Minor } from '../types';

const FLOAT_NOISE = 1e6;

/** The price really sits below a positive was price. */
export function isMarkedDown(oldPrice: Minor, price: Minor): boolean {
  return Number.isFinite(oldPrice) && Number.isFinite(price) && oldPrice > 0 && oldPrice > price;
}

/**
 * Whole percent off, floored so a label never promises more than the real cut:
 * 99.6% prints 99 and only a free item prints 100. Float noise is rounded away
 * first so a true 25% never floors to 24. A cut under 1% has no honest whole
 * percent, so it is null even though the item is still marked down.
 */
export function discountPercent(oldPrice: Minor, price: Minor): number | null {
  if (!isMarkedDown(oldPrice, price)) return null;
  if (price <= 0) return 100;
  const exact = ((oldPrice - price) * 100) / oldPrice;
  const whole = Math.min(99, Math.floor(Math.round(exact * FLOAT_NOISE) / FLOAT_NOISE));
  return whole >= 1 ? whole : null;
}
