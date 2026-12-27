import { currencyMinorUnits } from '@erp/kit/format';

/** A stored price as an amount to edit: 1250 USD is "12.50", 1250 JPY is "1250". */
export function priceText(minor: number, currency: string): string {
  const digits = currencyMinorUnits(currency);
  const text = String(Math.trunc(minor)).padStart(digits + 1, '0');
  return digits ? `${text.slice(0, -digits)}.${text.slice(-digits)}` : text;
}

/** The typed amount in the currency's smallest unit, or null when it is not one. */
export function priceMinor(text: string, currency: string): number | null {
  const match = /^(\d+)(?:\.(\d*))?$/.exec(text.trim());
  if (!match) return null;
  const digits = currencyMinorUnits(currency);
  const fraction = match[2] ?? '';
  if (fraction.length > digits) return null;
  const minor = Number(match[1]! + fraction.padEnd(digits, '0'));
  return Number.isSafeInteger(minor) ? minor : null;
}
