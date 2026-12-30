import type { ErpRecord } from '@erp/kit/entity';

/**
 * The sale a till books, computed the way checkout reconciles it (sales
 * `reconcileSaleTotals`, mirrored by linear-erp's `posCartTotalsPolicy`): each
 * line is quantity × the server's price, rounded; each line's tax is rounded on
 * its own; the total is the subtotal plus the tax unless prices include it.
 * The server reprices and retaxes every line and refuses a subtotal or total
 * that differs, so a wrong figure here is refused, never booked.
 */

/** ISO 4217 minor units that are not 2 (backend `pkg/money`). */
const MINOR_UNITS: Readonly<Record<string, number>> = {
  BIF: 0,
  CLP: 0,
  DJF: 0,
  GNF: 0,
  ISK: 0,
  JPY: 0,
  KMF: 0,
  KRW: 0,
  PYG: 0,
  RWF: 0,
  UGX: 0,
  VND: 0,
  VUV: 0,
  XAF: 0,
  XOF: 0,
  XPF: 0,
  BHD: 3,
  IQD: 3,
  JOD: 3,
  KWD: 3,
  LYD: 3,
  OMR: 3,
  TND: 3,
  CLF: 4,
  UYW: 4,
};

export function currencyDecimals(currency: string | undefined): number {
  return MINOR_UNITS[(currency ?? '').trim().toUpperCase()] ?? 2;
}

function scaled(value: number, decimals: number): number {
  const text = String(Math.abs(value));
  // Shifting the decimal text is exact (1.005 → 100.5); multiplying is not (100.49999…).
  return text.includes('e') ? Math.abs(value) * 10 ** decimals : Number(`${text}e${decimals}`);
}

/** Half away from zero on the value's shortest decimal form, as the server rounds. */
export function roundMoney(value: number, decimals: number): number {
  if (!Number.isFinite(value)) return value;
  const sign = value < 0 ? -1 : 1;
  return (sign * Math.round(scaled(value, decimals))) / 10 ** decimals;
}

export function toMinor(value: number, decimals: number): number {
  return (value < 0 ? -1 : 1) * Math.round(scaled(value, decimals));
}

export interface SaleTaxRates {
  readonly defaultRate: number;
  readonly categoryRates: Readonly<Record<string, number>>;
  readonly pricesIncludeTax: boolean;
  readonly currency: string;
}

function rate(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) && n >= 0 ? n : null;
}

/** `getSaleTaxRates` → rates, or null when the response is not one. */
export function parseSaleTaxRates(raw: unknown): SaleTaxRates | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  const defaultRate = row['default_rate'] === null ? 0 : rate(row['default_rate']);
  if (defaultRate === null) return null;
  const categoryRates: Record<string, number> = {};
  const categories = row['category_rates'];
  if (categories && typeof categories === 'object') {
    for (const [name, value] of Object.entries(categories as Record<string, unknown>)) {
      const r = rate(value);
      if (r === null) return null;
      categoryRates[name] = r;
    }
  }
  return {
    defaultRate,
    categoryRates,
    pricesIncludeTax: row['prices_include_tax'] === true,
    currency: typeof row['currency'] === 'string' ? row['currency'].trim().toUpperCase() : '',
  };
}

export interface TaxSettings {
  readonly rate: number | null;
  readonly category: string;
}

/** A product's or variant's own tax settings (`docpricing.TaxSettingsFromRow`); null when it has none. */
export function taxSettingsOf(row: ErpRecord | null | undefined): TaxSettings | null {
  if (!row) return null;
  const own = row['tax_rate'];
  const parsed = own === null || own === undefined || own === '' ? null : Number(own);
  const ownRate = parsed !== null && Number.isFinite(parsed) ? parsed : null;
  const category = typeof row['tax_category'] === 'string' ? row['tax_category'].trim() : '';
  return ownRate === null && category === '' ? null : { rate: ownRate, category };
}

const EXEMPT = 'exempt';

/** The percent a line is taxed at: exempt category, then its own rate, then the company's rules. */
export function lineTaxRate(
  settings: TaxSettings | null,
  rates: SaleTaxRates,
  customerExempt: boolean,
): number {
  if (customerExempt) return 0;
  const category = settings?.category ?? '';
  if (category.toLowerCase() === EXEMPT) return 0;
  if (settings?.rate !== null && settings?.rate !== undefined) return Math.max(0, settings.rate);
  const match = Object.entries(rates.categoryRates).find(
    ([name]) => name.toLowerCase() === category.toLowerCase(),
  );
  return match ? match[1] : rates.defaultRate;
}

export interface PricedLine {
  readonly quantity: number;
  /** The server's unit price (`resolveBulkPrices` final_price). */
  readonly unitPrice: number;
  readonly taxRate: number;
}

export interface SaleTotals {
  readonly lines: readonly { readonly gross: number; readonly tax: number }[];
  readonly subtotal: number;
  readonly tax: number;
  readonly total: number;
}

export function saleTotals(
  lines: readonly PricedLine[],
  pricing: { readonly decimals: number; readonly pricesIncludeTax: boolean },
): SaleTotals {
  const { decimals, pricesIncludeTax } = pricing;
  let subtotalMinor = 0;
  let taxMinor = 0;
  const out = lines.map((line) => {
    const gross = roundMoney(line.quantity * line.unitPrice, decimals);
    const base = pricesIncludeTax ? 100 + line.taxRate : 100;
    const tax =
      line.taxRate > 0 ? roundMoney(Math.max(0, gross * (line.taxRate / base)), decimals) : 0;
    subtotalMinor += toMinor(gross, decimals);
    taxMinor += toMinor(tax, decimals);
    return { gross, tax };
  });
  const totalMinor = subtotalMinor + (pricesIncludeTax ? 0 : taxMinor);
  const unit = 10 ** decimals;
  return {
    lines: out,
    subtotal: subtotalMinor / unit,
    tax: taxMinor / unit,
    total: totalMinor / unit,
  };
}

export type Tender =
  | { readonly method: 'cash'; readonly received: number }
  | { readonly method: 'card'; readonly reference: string };

export interface SaleLineInput {
  readonly productId: string;
  readonly variantId?: string | undefined;
  readonly name: string;
  readonly quantity: number;
  readonly unitPrice: number;
}

/** The `processSaleTransaction` request: one tender, no discount or tip. */
export function buildSalePayload(input: {
  readonly session: ErpRecord;
  readonly customer: { readonly id: string; readonly name: string } | null;
  readonly lines: readonly SaleLineInput[];
  readonly totals: SaleTotals;
  readonly currency: string;
  readonly decimals: number;
  readonly tender: Tender;
  readonly notes?: string | undefined;
  readonly idempotencyKey: string;
}): Record<string, unknown> {
  const { totals, decimals, tender } = input;
  const received = tender.method === 'cash' ? roundMoney(tender.received, decimals) : totals.total;
  return {
    register_id: input.session['register_id'],
    session_id: input.session.id,
    ...(input.customer ? { customer_id: input.customer.id } : {}),
    customer_name: input.customer?.name ?? 'Walk-in customer',
    items: input.lines.map((line, i) => ({
      product_id: line.productId,
      ...(line.variantId ? { variant_id: line.variantId } : {}),
      product_name: line.name,
      quantity: line.quantity,
      unit_price: line.unitPrice,
      discount_total: 0,
      tax_total: totals.lines[i]?.tax ?? 0,
      line_total: totals.lines[i]?.gross ?? 0,
    })),
    subtotal: totals.subtotal,
    discount: 0,
    tax: totals.tax,
    total: totals.total,
    tip_amount: 0,
    currency: input.currency,
    payment_method: tender.method,
    amount_received: received,
    change_given: tender.method === 'cash' ? roundMoney(received - totals.total, decimals) : 0,
    amount_to_account: 0,
    payment_details:
      tender.method === 'card'
        ? { card_references: [{ amount: totals.total, reference: tender.reference.trim() }] }
        : {},
    ...(input.notes?.trim() ? { notes: input.notes.trim() } : {}),
    idempotency_key: input.idempotencyKey,
  };
}

/** Arabic-Indic and Persian digits (٠–٩, ۰–۹) as 0–9; every other character stays. */
export function latinDigits(text: string): string {
  return text.replace(/[٠-٩۰-۹]/g, (digit) => String((digit.codePointAt(0) ?? 0) & 0xf));
}

/** A typed amount (`12.5`, `12,50`, `١٢٫٥`) as a number with the currency's decimals, or null. */
export function parseAmount(text: string, decimals: number): number | null {
  const cleaned = latinDigits(text).replace(/\s/g, '').replace(/[,٫]/, '.');
  if (!/^\d+(\.\d+)?$/.test(cleaned)) return null;
  const [, fraction = ''] = cleaned.split('.');
  if (fraction.length > decimals) return null;
  const n = Number(cleaned);
  return Number.isFinite(n) ? n : null;
}

export function newIdempotencyKey(prefix: string): string {
  const random =
    typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
  return `${prefix}-${random}`;
}
