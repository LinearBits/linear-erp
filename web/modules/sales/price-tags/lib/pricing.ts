import type {
  CurrencyCode,
  Minor,
  MultiBuy,
  Product,
  ProjectSettings,
  UnitOfMeasure,
} from '../types';

export interface CurrencyDef {
  code: CurrencyCode;
  symbol: string;
  symbolAr: string;
  /** The currency written out, for currencyDisplay "word". */
  word: string;
  wordAr: string;
  name: string;
  minorUnits: number;
  defaultLocale: string;
}

export const CURRENCIES: Record<CurrencyCode, CurrencyDef> = {
  EGP: {
    code: 'EGP',
    symbol: 'E£',
    symbolAr: 'ج.م',
    word: 'pounds',
    wordAr: 'جنيه',
    name: 'Egyptian Pound',
    minorUnits: 2,
    defaultLocale: 'ar-EG',
  },
  USD: {
    code: 'USD',
    symbol: '$',
    symbolAr: '$',
    word: 'dollars',
    wordAr: 'دولار',
    name: 'US Dollar',
    minorUnits: 2,
    defaultLocale: 'en-US',
  },
  EUR: {
    code: 'EUR',
    symbol: '€',
    symbolAr: '€',
    word: 'euros',
    wordAr: 'يورو',
    name: 'Euro',
    minorUnits: 2,
    defaultLocale: 'de-DE',
  },
  GBP: {
    code: 'GBP',
    symbol: '£',
    symbolAr: '£',
    word: 'pounds',
    wordAr: 'جنيه إسترليني',
    name: 'British Pound',
    minorUnits: 2,
    defaultLocale: 'en-GB',
  },
  SAR: {
    code: 'SAR',
    symbol: 'SR',
    symbolAr: 'ر.س',
    word: 'riyals',
    wordAr: 'ريال',
    name: 'Saudi Riyal',
    minorUnits: 2,
    defaultLocale: 'ar-SA',
  },
  AED: {
    code: 'AED',
    symbol: 'AED',
    symbolAr: 'د.إ',
    word: 'dirhams',
    wordAr: 'درهم',
    name: 'UAE Dirham',
    minorUnits: 2,
    defaultLocale: 'ar-AE',
  },
  MAD: {
    code: 'MAD',
    symbol: 'DH',
    symbolAr: 'د.م.',
    word: 'dirhams',
    wordAr: 'درهم',
    name: 'Moroccan Dirham',
    minorUnits: 2,
    defaultLocale: 'ar-MA',
  },
  JOD: {
    code: 'JOD',
    symbol: 'JD',
    symbolAr: 'د.ا',
    word: 'dinars',
    wordAr: 'دينار',
    name: 'Jordanian Dinar',
    minorUnits: 3,
    defaultLocale: 'ar-JO',
  },
  KWD: {
    code: 'KWD',
    symbol: 'KD',
    symbolAr: 'د.ك',
    word: 'dinars',
    wordAr: 'دينار',
    name: 'Kuwaiti Dinar',
    minorUnits: 3,
    defaultLocale: 'ar-KW',
  },
  QAR: {
    code: 'QAR',
    symbol: 'QR',
    symbolAr: 'ر.ق',
    word: 'riyals',
    wordAr: 'ريال',
    name: 'Qatari Riyal',
    minorUnits: 2,
    defaultLocale: 'ar-QA',
  },
  BHD: {
    code: 'BHD',
    symbol: 'BD',
    symbolAr: 'د.ب',
    word: 'dinars',
    wordAr: 'دينار',
    name: 'Bahraini Dinar',
    minorUnits: 3,
    defaultLocale: 'ar-BH',
  },
  OMR: {
    code: 'OMR',
    symbol: 'OMR',
    symbolAr: 'ر.ع',
    word: 'rials',
    wordAr: 'ريال',
    name: 'Omani Rial',
    minorUnits: 3,
    defaultLocale: 'ar-OM',
  },
};

export const CURRENCY_OPTIONS: readonly CurrencyCode[] = [
  'EGP',
  'USD',
  'EUR',
  'GBP',
  'SAR',
  'AED',
  'MAD',
  'JOD',
  'KWD',
  'QAR',
  'BHD',
  'OMR',
];

const ARABIC_INDIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';
export const ARABIC_DECIMAL = '٫';
export const ARABIC_THOUSANDS = '٬';
const ARABIC_COMMA = '،';
const ARABIC_DECIMAL_RE = new RegExp(ARABIC_DECIMAL, 'g');
const ARABIC_THOUSANDS_RE = new RegExp(ARABIC_THOUSANDS, 'g');
const ARABIC_COMMA_RE = new RegExp(ARABIC_COMMA, 'g');
const NON_NUMERIC_INPUT_RE = new RegExp(`[^0-9.,${ARABIC_DECIMAL}-]`, 'g');
const TRAILING_MARK_RE = new RegExp(`[.,${ARABIC_DECIMAL}](?!\\d)`, 'g');

export function toArabicDigits(s: string): string {
  return s.replace(/[0-9]/g, (d) => ARABIC_INDIC_DIGITS[Number(d)]!);
}

export function toWesternDigits(s: string): string {
  return s.replace(/[٠-٩۰-۹]/g, (ch) => {
    const code = ch.charCodeAt(0);
    const base = code >= 0x06f0 ? 0x06f0 : 0x0660;
    return String(code - base);
  });
}

/** Latin digits with Arabic decimal and thousands separators made Latin too. */
export function toLatinNumeric(s: string): string {
  return toWesternDigits(s).replace(ARABIC_DECIMAL_RE, '.').replace(ARABIC_THOUSANDS_RE, ',');
}

/**
 * Eastern digits with "." as the decimal and "," as grouping, for plain
 * numbers such as a pack size. Formatted money goes through numberPartText.
 */
export function toArabicNumeric(s: string): string {
  return toArabicDigits(s).replace(/\./g, ARABIC_DECIMAL).replace(/,/g, ARABIC_THOUSANDS);
}

/**
 * Intl output with the characters several label faces lack swapped for ones
 * they all have: thin and narrow no-break spaces (the French thousands
 * separator) become `space`, and the modifier-letter apostrophes of names
 * such as "Rabiʻ II" become quotation marks. The canvas would draw the
 * originals from a fallback font; the PDF has none to fall back on.
 */
export function tidyFormatted(text: string, space = '\u00a0'): string {
  return text
    .replace(/[\u2009\u202f]/g, space)
    .replace(/\u02bb/g, '\u2018')
    .replace(/\u02bc/g, '\u2019');
}

/** Maps by part role, not by character: comma-decimal locales emit "1.234,56". */
function numberPartText(part: Intl.NumberFormatPart, arabicNumerals: boolean | undefined): string {
  if (!arabicNumerals) return tidyFormatted(part.value);
  if (part.type === 'decimal') return ARABIC_DECIMAL;
  if (part.type === 'group') return ARABIC_THOUSANDS;
  return tidyFormatted(toArabicDigits(part.value));
}

function roundHalfUp(value: number): number {
  return value >= 0 ? Math.round(value) : -Math.round(-value);
}

function pow10(n: number): number {
  return 10 ** n;
}

const MINUS_SIGNS = /[\u2012-\u2015\u2212\ufe63\uff0d]/g;

export interface NumberInputParts {
  negative: boolean;
  intPart: string;
  fracPart: string;
}

/** The index of the ASCII decimal mark in a string of digits, "." and ",", or -1. */
function asciiDecimalIndex(s: string, locale: string): number {
  const lastDot = s.lastIndexOf('.');
  const lastComma = s.lastIndexOf(',');
  if (lastDot < 0 && lastComma < 0) return -1;
  const at = Math.max(lastDot, lastComma);
  if (lastDot >= 0 && lastComma >= 0) return at;
  const sep = s[at];
  if (s.indexOf(sep!) !== at) return -1;
  // Only the separator that is NOT the locale's decimal mark can be grouping,
  // and a grouped number's first group is at most 3 digits (1.250.000, never
  // 1250.000) — so a 3-decimal price such as 89.990 stays a decimal.
  const groupsThousands =
    sep !== decimalSeparatorFor(locale) &&
    /^\d{3}$/.test(s.slice(at + 1)) &&
    /^[1-9]\d{0,2}$/.test(s.slice(0, at));
  return groupsThousands ? -1 : at;
}

/**
 * Reads the sign, whole digits and fraction digits of a typed or imported
 * number. The Arabic decimal sign is the decimal and the Arabic thousands sign
 * is grouping in every locale; the ASCII "." and "," are decided by the locale
 * and the shape of the number.
 */
export function splitNumberInput(raw: string, locale: string): NumberInputParts | null {
  let s = toWesternDigits(raw)
    .replace(MINUS_SIGNS, '-')
    .replace(ARABIC_THOUSANDS_RE, '')
    .replace(ARABIC_COMMA_RE, ',')
    // The dots inside a symbol such as "د.ب" or "د.م." are not number marks.
    .replace(/(?<=\p{L})[.,]|[.,](?=\p{L})/gu, '')
    .replace(NON_NUMERIC_INPUT_RE, '');
  const negative = s.startsWith('-');
  s = s.replace(/-/g, '').replace(TRAILING_MARK_RE, '');
  if (!/\d/.test(s)) return null;

  const arabicDecimal = s.lastIndexOf(ARABIC_DECIMAL);
  const at = arabicDecimal >= 0 ? arabicDecimal : asciiDecimalIndex(s, locale);
  const digits = (part: string): string => part.replace(/\D/g, '');
  return at < 0
    ? { negative, intPart: digits(s), fracPart: '' }
    : {
        negative,
        intPart: digits(s.slice(0, at)),
        fracPart: digits(s.slice(at + 1)),
      };
}

export function parsePriceInput(
  raw: string,
  currency: CurrencyCode,
  locale: string = CURRENCIES[currency].defaultLocale,
): Minor | null {
  if (typeof raw !== 'string') return null;
  const parts = splitNumberInput(raw, locale);
  if (!parts) return null;

  const minorUnits = CURRENCIES[currency].minorUnits;
  const padded = (parts.fracPart + '0'.repeat(minorUnits + 1)).slice(0, minorUnits + 1);
  const keep = padded.slice(0, minorUnits);
  const next = Number(padded.slice(minorUnits, minorUnits + 1) || '0');

  let minor = Number(parts.intPart || '0') * pow10(minorUnits) + Number(keep || '0');
  if (next >= 5) minor += 1;
  if (!Number.isFinite(minor)) return null;

  return parts.negative && minor > 0 ? null : minor;
}

export interface MoneyFormatOptions {
  locale?: string | undefined;
  display?: 'symbol' | 'code' | 'word' | 'none' | undefined;
  position?: 'before' | 'after' | undefined;
  arabicNumerals?: boolean | undefined;
  groupThousands?: boolean | undefined;
}

const formatterCache = new Map<string, Intl.NumberFormat>();

function latinLocale(locale: string): string {
  const base = locale.split('-u-')[0];
  return `${base || 'en-US'}-u-nu-latn`;
}

const decimalSeparatorCache = new Map<string, string>();

export function decimalSeparatorFor(locale: string): string {
  const cached = decimalSeparatorCache.get(locale);
  if (cached !== undefined) return cached;
  let separator = '.';
  try {
    const parts = new Intl.NumberFormat(latinLocale(locale)).formatToParts(1.1);
    separator = parts.find((part) => part.type === 'decimal')?.value ?? '.';
  } catch {
    separator = '.';
  }
  decimalSeparatorCache.set(locale, separator);
  return separator;
}

function getFormatter(currency: CurrencyCode, locale: string, group: boolean): Intl.NumberFormat {
  const minorUnits = CURRENCIES[currency].minorUnits;
  const tag = latinLocale(locale);
  const key = `${tag}|${minorUnits}|${group}`;
  const cached = formatterCache.get(key);
  if (cached) return cached;
  const options: Intl.NumberFormatOptions = {
    style: 'decimal',
    minimumFractionDigits: minorUnits,
    maximumFractionDigits: minorUnits,
    useGrouping: group,
  };
  let fmt: Intl.NumberFormat;
  try {
    fmt = new Intl.NumberFormat(tag, options);
  } catch {
    fmt = new Intl.NumberFormat('en-US-u-nu-latn', options);
  }
  formatterCache.set(key, fmt);
  return fmt;
}

function symbolFor(currency: CurrencyCode, opts: MoneyFormatOptions): string {
  const def = CURRENCIES[currency];
  const display = opts.display ?? 'symbol';
  if (display === 'none') return '';
  if (display === 'code') return def.code;
  if (display === 'word') return opts.arabicNumerals ? def.wordAr : def.word;
  return opts.arabicNumerals ? def.symbolAr : def.symbol;
}

function composeMoney(symbol: string, number: string, position: 'before' | 'after'): string {
  if (!symbol) return number;
  if (position === 'after') return `${number} ${symbol}`;
  return symbol.length > 1 ? `${symbol} ${number}` : `${symbol}${number}`;
}

export function formatMoney(
  minor: Minor,
  currency: CurrencyCode,
  opts: MoneyFormatOptions = {},
): string {
  const def = CURRENCIES[currency];
  const locale = opts.locale ?? def.defaultLocale;
  const fmt = getFormatter(currency, locale, opts.groupThousands ?? true);
  const value = (Number.isFinite(minor) ? minor : 0) / pow10(def.minorUnits);
  const number = fmt
    .formatToParts(value)
    .map((part) => numberPartText(part, opts.arabicNumerals))
    .join('');
  return composeMoney(symbolFor(currency, opts), number, opts.position ?? 'before');
}

export function splitMoneyParts(
  minor: Minor,
  currency: CurrencyCode,
  opts: MoneyFormatOptions = {},
): { symbol: string; whole: string; separator: string; cents: string } {
  const def = CURRENCIES[currency];
  const locale = opts.locale ?? def.defaultLocale;
  const fmt = getFormatter(currency, locale, opts.groupThousands ?? true);
  const value = (Number.isFinite(minor) ? minor : 0) / pow10(def.minorUnits);
  const parts = fmt.formatToParts(value);

  let whole = '';
  let separator = '';
  let cents = '';
  let seenDecimal = false;
  for (const part of parts) {
    const text = numberPartText(part, opts.arabicNumerals);
    if (part.type === 'decimal') {
      separator = text;
      seenDecimal = true;
    } else if (part.type === 'fraction') {
      cents += text;
    } else if (!seenDecimal) {
      whole += text;
    }
  }

  return { symbol: symbolFor(currency, opts), whole, separator, cents };
}

export { discountPercent, isMarkedDown } from './discount';

export function savingsAmount(oldPrice: Minor | undefined, price: Minor): Minor | null {
  if (oldPrice === undefined || !Number.isFinite(oldPrice) || !Number.isFinite(price)) return null;
  if (oldPrice <= price) return null;
  return oldPrice - price;
}

/** A deal is for a whole number of items; anything else is not a deal. */
export function isValidDealQty(qty: unknown): qty is number {
  return Number.isInteger(qty) && (qty as number) >= 1;
}

/** The smallest multi-buy the editor and the CSV import take: "2 for …". */
export const MIN_DEAL_QTY = 2;

export function multiBuyEachSuffix(arabic: boolean | undefined): string {
  return arabic ? ' للقطعة' : ' each';
}

export function multiBuyUnitPrice(multiBuy: MultiBuy): Minor {
  const { qty, price } = multiBuy;
  if (!isValidDealQty(qty) || !Number.isFinite(price)) return 0;
  return roundHalfUp(price / qty);
}

export function multiBuySavings(product: Product): Minor | null {
  const multiBuy = product.multiBuy;
  if (!multiBuy) return null;
  const { qty, price } = multiBuy;
  if (!isValidDealQty(qty) || !Number.isFinite(price)) return null;
  if (!Number.isFinite(product.price)) return null;
  const saved = roundHalfUp(product.price * qty) - price;
  return saved > 0 ? saved : null;
}

export function formatMultiBuy(
  product: Product,
  settings: Pick<ProjectSettings, 'currency' | 'locale'>,
  opts: { arabicNumerals?: boolean | undefined } = {},
): string | null {
  const multiBuy = product.multiBuy;
  if (!multiBuy) return null;
  const label = multiBuy.label?.trim();
  if (label) return label;
  if (!isValidDealQty(multiBuy.qty)) return null;

  const money = formatMoney(multiBuy.price, settings.currency, {
    locale: settings.locale,
    arabicNumerals: opts.arabicNumerals,
    position: opts.arabicNumerals ? 'after' : undefined,
  });
  const qty = String(multiBuy.qty);
  return opts.arabicNumerals ? `${toArabicDigits(qty)} بـ ${money}` : `${qty} for ${money}`;
}

export const UNIT_LABELS: Record<
  UnitOfMeasure,
  {
    short: string;
    shortAr: string;
    base: 'mass' | 'volume' | 'count' | 'length';
  }
> = {
  kg: { short: 'kg', shortAr: 'كجم', base: 'mass' },
  g: { short: 'g', shortAr: 'جم', base: 'mass' },
  l: { short: 'l', shortAr: 'لتر', base: 'volume' },
  ml: { short: 'ml', shortAr: 'مل', base: 'volume' },
  pc: { short: 'pc', shortAr: 'قطعة', base: 'count' },
  pack: { short: 'pack', shortAr: 'عبوة', base: 'count' },
  m: { short: 'm', shortAr: 'متر', base: 'length' },
};

type UnitPriceBasis = ProjectSettings['unitPriceBasis'];

const BASIS_DEFS: Record<
  UnitPriceBasis,
  { base: 'mass' | 'volume'; canonical: number; label: string; labelAr: string }
> = {
  kg: { base: 'mass', canonical: 1000, label: '/kg', labelAr: '/كجم' },
  '100g': {
    base: 'mass',
    canonical: 100,
    label: '/100 g',
    labelAr: '/١٠٠ جم',
  },
  l: { base: 'volume', canonical: 1000, label: '/l', labelAr: '/لتر' },
  '100ml': {
    base: 'volume',
    canonical: 100,
    label: '/100 ml',
    labelAr: '/١٠٠ مل',
  },
};

/** Canonical amounts are grams for mass and millilitres for volume. */
const UNIT_CANONICAL: Partial<Record<UnitOfMeasure, number>> = {
  kg: 1000,
  g: 1,
  l: 1000,
  ml: 1,
};

export function unitPrice(
  product: Pick<Product, 'price' | 'packQty' | 'unit'>,
  basis: UnitPriceBasis,
  opts: { arabicNumerals?: boolean | undefined } = {},
): { minor: Minor; label: string } | null {
  const { price, packQty, unit } = product;
  if (unit === undefined || packQty === undefined) return null;
  if (!Number.isFinite(price) || !Number.isFinite(packQty) || packQty <= 0) return null;

  const basisDef = BASIS_DEFS[basis];
  const unitDef = UNIT_LABELS[unit];
  if (!basisDef || !unitDef || unitDef.base !== basisDef.base) return null;

  const canonicalPerUnit = UNIT_CANONICAL[unit];
  if (canonicalPerUnit === undefined) return null;

  const qtyInBasis = (packQty * canonicalPerUnit) / basisDef.canonical;
  if (!Number.isFinite(qtyInBasis) || qtyInBasis <= 0) return null;

  return {
    minor: roundHalfUp(price / qtyInBasis),
    label: opts.arabicNumerals ? basisDef.labelAr : basisDef.label,
  };
}

export function formatUnitPrice(
  product: Pick<Product, 'price' | 'packQty' | 'unit'>,
  settings: Pick<ProjectSettings, 'unitPriceBasis' | 'currency' | 'locale'>,
  opts: { arabicNumerals?: boolean | undefined } = {},
): string | null {
  const result = unitPrice(product, settings.unitPriceBasis, opts);
  if (!result) return null;
  const money = formatMoney(result.minor, settings.currency, {
    locale: settings.locale,
    arabicNumerals: opts.arabicNumerals,
    position: opts.arabicNumerals ? 'after' : undefined,
  });
  return `${money}${result.label}`;
}

/**
 * Re-expresses a product's amounts for a currency with other minor units, so
 * E£ 89.99 (8999) becomes KD 89.990 (89990) rather than KD 8.999. Returns the
 * product itself when both currencies use the same minor units.
 */
export function shiftMinorUnits<T extends Pick<Product, 'price' | 'oldPrice' | 'multiBuy'>>(
  product: T,
  from: CurrencyCode,
  to: CurrencyCode,
): T {
  const shift = CURRENCIES[to].minorUnits - CURRENCIES[from].minorUnits;
  if (shift === 0) return product;
  const convert = (minor: Minor): Minor => Math.round(minor * pow10(shift));
  return {
    ...product,
    price: convert(product.price),
    ...(product.oldPrice === undefined ? {} : { oldPrice: convert(product.oldPrice) }),
    ...(product.multiBuy
      ? {
          multiBuy: {
            ...product.multiBuy,
            price: convert(product.multiBuy.price),
          },
        }
      : {}),
  };
}

export function applyCharmEnding(
  minor: Minor,
  ending: ProjectSettings['charmEnding'],
  currency: CurrencyCode,
): Minor {
  if (ending === 'none') return minor;
  if (!Number.isFinite(minor)) return 0;
  const scale = pow10(CURRENCIES[currency].minorUnits);
  const whole = Math.max(0, Math.floor(minor / scale));
  const fraction = Math.round(Number(ending) * scale);
  return Math.max(0, whole * scale + fraction);
}

/**
 * The price the label actually charges. Every consumer that compares against a
 * product price must use this, not `product.price`, or the charm ending makes
 * the comparison disagree with the printed number.
 */
export function chargedPrice(
  product: Pick<Product, 'price'>,
  settings: Pick<ProjectSettings, 'charmEnding' | 'currency'>,
): Minor {
  return applyCharmEnding(product.price, settings.charmEnding, settings.currency);
}

/**
 * Splits a VAT-inclusive amount into its net price and tax. The rate is taken
 * to the basis point and the division is done in integers, rounding the net
 * half-up; the tax is the remainder, so net + tax is always the inclusive
 * amount. Null when there is no usable rate.
 */
export function vatBreakdown(
  inclusive: Minor,
  ratePercent: number | undefined,
): { exVat: Minor; vat: Minor } | null {
  if (!isVatRate(ratePercent) || !Number.isFinite(inclusive)) return null;
  const total = Math.round(inclusive);
  const denominator = BigInt(10_000 + Math.round(ratePercent * 100));
  const numerator = BigInt(Math.abs(total)) * 10_000n;
  const net = Number((numerator * 2n + denominator) / (denominator * 2n));
  const exVat = total < 0 ? -net : net;
  return { exVat, vat: total - exVat };
}

export function isVatRate(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 100;
}

/** "15%", "7.5%", or "١٥٪" with Eastern Arabic numerals. */
export function formatVatRate(
  ratePercent: number,
  opts: { locale?: string | undefined; arabicNumerals?: boolean | undefined } = {},
): string {
  const rounded = String(Math.round(ratePercent * 100) / 100);
  if (opts.arabicNumerals) {
    return `${toArabicDigits(rounded.replace('.', ARABIC_DECIMAL))}٪`;
  }
  const decimal = opts.locale ? decimalSeparatorFor(opts.locale) : '.';
  return `${rounded.replace('.', decimal)}%`;
}

/** Standard VAT rates suggested when VAT is switched on for a currency. */
export const SUGGESTED_VAT_RATES: Partial<Record<CurrencyCode, number>> = {
  EGP: 14,
  SAR: 15,
  AED: 5,
  BHD: 10,
  OMR: 5,
  JOD: 16,
  MAD: 20,
  GBP: 20,
};
