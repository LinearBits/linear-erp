import type { CurrencyCode, ProjectSettings, UnitOfMeasure } from '../types';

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

export type UnitPriceBasis = ProjectSettings['unitPriceBasis'];

export const BASIS_DEFS: Record<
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
export const UNIT_CANONICAL: Partial<Record<UnitOfMeasure, number>> = {
  kg: 1000,
  g: 1,
  l: 1000,
  ml: 1,
};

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
