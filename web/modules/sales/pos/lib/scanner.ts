/**
 * A keyboard-wedge barcode scanner types the code as a burst of keys far
 * faster than a person, then presses Enter. The detector keeps the keys that
 * arrive within `maxGapMs` of each other and, on Enter, reports the burst as
 * a scan when it is long enough. A slower typist never trips it.
 *
 * With `slowGapMs`, keys that arrive that close are one run as well, for a
 * scanner on a slow link. People type digits that fast too, so a run counts
 * only when it cannot be an amount: it ends at scanner speed, holds a letter,
 * or is a retail barcode with the right check digit.
 */

import { latinDigits } from './checkout';

export interface WedgeOptions {
  readonly minLength?: number;
  /** The longest pause between two scanned keys. */
  readonly maxGapMs?: number;
  /** The longest pause in a run only a barcode can explain; none by default. */
  readonly slowGapMs?: number;
}

export interface WedgeDetector {
  /** Feeds one key; returns the scanned code when this key completes a scan. */
  feed(key: string, at: number): string | null;
  reset(): void;
}

export function createWedgeDetector({
  minLength = 4,
  maxGapMs = 50,
  slowGapMs = maxGapMs,
}: WedgeOptions = {}): WedgeDetector {
  let buffer = '';
  let run = '';
  let last = -Infinity;
  const clear = () => {
    buffer = '';
    run = '';
    last = -Infinity;
  };
  return {
    feed(key, at) {
      const gap = at - last;
      if (key === 'Enter') {
        const burst = gap <= maxGapMs && buffer.length >= minLength;
        const code = burst || (gap <= slowGapMs && isBarcodeOnly(run)) ? run : null;
        clear();
        return code;
      }
      if (key.length !== 1) return null;
      const typed = latinDigits(key);
      buffer = gap <= maxGapMs ? buffer + typed : typed;
      run = gap <= slowGapMs ? run + typed : typed;
      last = at;
      return null;
    },
    reset: clear,
  };
}

export type ScanMatch =
  | {
      readonly kind: 'product';
      readonly productId: string;
      readonly variantId: string | null;
      /** The code is the serial number of one unit of it. */
      readonly serial?: string | undefined;
      /** The pack whose barcode it was: the scan sells all it holds. */
      readonly pack?: { readonly name: string; readonly units: number } | undefined;
    }
  /** The serial number of a unit that is not in stock. */
  | { readonly kind: 'serial_out'; readonly serial: string; readonly status: string }
  | { readonly kind: 'customer'; readonly customerId: string; readonly label: string }
  | { readonly kind: 'sale'; readonly saleId: string; readonly label: string }
  | { readonly kind: 'invoice'; readonly invoiceId: string; readonly label: string }
  | { readonly kind: 'giftcard'; readonly code: string }
  | { readonly kind: 'coupon'; readonly code: string }
  | { readonly kind: 'none' };

export interface ScaleBarcode {
  readonly plu: string;
  /** The same label with no weight on it, as many shops store it on the product. */
  readonly blank: string;
  readonly weightKg: number;
}

/** The last digit of a retail barcode (EAN, UPC, GTIN), from the ones before it. */
function checkDigit(digits: string): string {
  const sum = [...digits].reverse().reduce((n, d, i) => n + Number(d) * (i % 2 === 0 ? 3 : 1), 0);
  return String((10 - (sum % 10)) % 10);
}

/**
 * A code nobody types as an amount: letters in it, a retail barcode with a
 * valid check digit, a leading-zero 8+ digit barcode, or an 8+ digit code
 * that is not a round whole-unit cash figure (like `10000000`).
 */
function isBarcodeOnly(code: string): boolean {
  if (code.length < 8) return false;
  if (/[a-z]/i.test(code)) return true;
  if (!/^\d+$/.test(code)) return false;
  if (/^(\d{8}|\d{12,14})$/.test(code) && code.endsWith(checkDigit(code.slice(0, -1)))) {
    return true;
  }
  if (code.startsWith('0')) return true;
  return !/^[1-9]\d{0,2}0{4,}$/.test(code);
}

/**
 * Parses a standard 13-digit EAN-13 variable-weight scale barcode (`20`–`29`
 * prefix: `2P IIIII WWWWW C`, where `IIIII` is the 5-digit PLU / scale_number
 * and `WWWWW` is the weight in grams). Returns null when the code is not one.
 */
export function parseScaleBarcode(code: string): ScaleBarcode | null {
  const digits = code.trim();
  if (!/^2[0-9]\d{11}$/.test(digits)) return null;
  const rawPlu = digits.slice(2, 7);
  const plu = String(Number(rawPlu));
  const grams = Number(digits.slice(7, 12));
  if (!Number.isFinite(grams) || grams <= 0 || plu === '0') return null;
  const unweighed = `${digits.slice(0, 7)}00000`;
  return {
    plu,
    blank: `${unweighed}${checkDigit(unweighed)}`,
    weightKg: Math.round(grams) / 1000,
  };
}

const packOf = (row: Record<string, unknown>) => {
  const units = Number(row['pack_units'] ?? 0);
  return units > 0 ? { pack: { name: String(row['pack_name'] ?? 'Pack'), units } } : {};
};

/**
 * `lookupBarcode` → what the till does with a scan: sell the product or
 * variant (the very unit when a serial number was scanned), attach the
 * customer, apply a coupon, or start a gift card payment.
 */
export function scanMatchOf(response: unknown, code: string): ScanMatch {
  const res = (response ?? {}) as Record<string, unknown>;
  const matches = Array.isArray(res['matches']) ? (res['matches'] as unknown[]) : [];
  const rows = matches.filter((m): m is Record<string, unknown> => !!m && typeof m === 'object');
  const variant = rows.find((m) => m['entityType'] === 'variant');
  if (variant && typeof variant['product_id'] === 'string') {
    return {
      kind: 'product',
      productId: variant['product_id'],
      variantId: String(variant['entityId'] ?? '') || null,
      ...packOf(variant),
    };
  }
  const product = rows.find((m) => m['entityType'] === 'product');
  if (product && typeof product['entityId'] === 'string') {
    return {
      kind: 'product',
      productId: product['entityId'],
      variantId: null,
      ...packOf(product),
    };
  }
  const unit = rows.find((m) => m['entityType'] === 'serial');
  if (unit && typeof unit['product_id'] === 'string') {
    const serial = String(unit['label'] ?? code).trim() || code;
    const status = String(unit['sublabel'] ?? '').toLowerCase();
    if (status !== 'available') return { kind: 'serial_out', serial, status };
    const variantId = typeof unit['variant_id'] === 'string' ? unit['variant_id'] : '';
    return {
      kind: 'product',
      productId: unit['product_id'],
      variantId: variantId || null,
      serial,
    };
  }
  const customer = rows.find((m) => m['entityType'] === 'customer');
  if (customer && typeof customer['entityId'] === 'string') {
    return {
      kind: 'customer',
      customerId: customer['entityId'],
      label: String(customer['label'] ?? ''),
    };
  }
  if (rows.some((m) => m['entityType'] === 'giftcard')) return { kind: 'giftcard', code };
  const coupon = rows.find((m) => m['entityType'] === 'coupon');
  if (coupon) return { kind: 'coupon', code: String(coupon['label'] ?? code).trim() || code };
  const sale = rows.find((m) => m['entityType'] === 'sale');
  if (sale && typeof sale['entityId'] === 'string') {
    return {
      kind: 'sale',
      saleId: sale['entityId'],
      label: String(sale['label'] ?? code).trim() || code,
    };
  }
  const invoice = rows.find((m) => m['entityType'] === 'invoice');
  if (invoice && typeof invoice['entityId'] === 'string') {
    return {
      kind: 'invoice',
      invoiceId: invoice['entityId'],
      label: String(invoice['label'] ?? code).trim() || code,
    };
  }
  return { kind: 'none' };
}

const SERIAL_OUT: Readonly<Record<string, string>> = {
  sold: 'was already sold',
  reserved: 'is kept for another order',
  returned: 'came back and is not for sale yet',
  in_repair: 'is out for repair',
  in_transit: 'is on its way between warehouses',
  retired: 'is retired',
  written_off: 'was written off',
};

/** Why a scanned serial number cannot be sold. */
export function serialOutText(match: { readonly serial: string; readonly status: string }): string {
  return `Serial number ${match.serial} ${SERIAL_OUT[match.status] ?? 'is not in stock'}.`;
}
