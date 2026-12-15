import { describe, it, expect } from 'vitest';
import type { Product } from '../types';
import {
  CURRENCIES,
  CURRENCY_OPTIONS,
  SUGGESTED_VAT_RATES,
  UNIT_LABELS,
  applyCharmEnding,
  chargedPrice,
  discountPercent,
  formatMoney,
  formatMultiBuy,
  formatUnitPrice,
  formatVatRate,
  isMarkedDown,
  isVatRate,
  multiBuySavings,
  multiBuyUnitPrice,
  parsePriceInput,
  savingsAmount,
  shiftMinorUnits,
  splitMoneyParts,
  toArabicDigits,
  toWesternDigits,
  unitPrice,
  vatBreakdown,
} from './pricing';

describe('CURRENCIES', () => {
  it('covers every option with a matching code', () => {
    expect(CURRENCY_OPTIONS).toHaveLength(12);
    expect(new Set(CURRENCY_OPTIONS).size).toBe(CURRENCY_OPTIONS.length);
    expect(Object.keys(CURRENCIES).sort()).toEqual([...CURRENCY_OPTIONS].sort());
    for (const code of CURRENCY_OPTIONS) {
      expect(CURRENCIES[code].code).toBe(code);
      expect(CURRENCIES[code].symbol.length).toBeGreaterThan(0);
      expect(CURRENCIES[code].symbolAr.length).toBeGreaterThan(0);
      expect(CURRENCIES[code].word).toMatch(/^[a-z]+$/);
      expect(CURRENCIES[code].wordAr).toMatch(/^[\u0600-\u06FF ]+$/);
    }
  });

  it('uses three minor units for the dinars', () => {
    expect(CURRENCIES.JOD.minorUnits).toBe(3);
    expect(CURRENCIES.KWD.minorUnits).toBe(3);
    expect(CURRENCIES.EGP.minorUnits).toBe(2);
    expect(CURRENCIES.EGP.defaultLocale).toBe('ar-EG');
  });

  it('adds the Qatari riyal, Bahraini dinar and Omani rial', () => {
    expect(CURRENCIES.QAR).toMatchObject({
      symbol: 'QR',
      symbolAr: 'ر.ق',
      minorUnits: 2,
      defaultLocale: 'ar-QA',
    });
    expect(CURRENCIES.BHD).toMatchObject({
      symbol: 'BD',
      symbolAr: 'د.ب',
      minorUnits: 3,
      defaultLocale: 'ar-BH',
    });
    expect(CURRENCIES.OMR).toMatchObject({
      symbol: 'OMR',
      symbolAr: 'ر.ع',
      minorUnits: 3,
      defaultLocale: 'ar-OM',
    });
  });
});

describe('digit helpers', () => {
  it('converts western digits to eastern arabic', () => {
    expect(toArabicDigits('19.99')).toBe('١٩.٩٩');
    expect(toArabicDigits('no digits')).toBe('no digits');
  });

  it('normalises eastern arabic and persian digits', () => {
    expect(toWesternDigits('١٩٫٩٩')).toBe('19٫99');
    expect(toWesternDigits('۱۲۳۴۵۶۷۸۹۰')).toBe('1234567890');
    expect(toWesternDigits('abc')).toBe('abc');
  });
});

describe('parsePriceInput', () => {
  it('parses plain decimal input', () => {
    expect(parsePriceInput('19.99', 'EGP')).toBe(1999);
    expect(parsePriceInput('19,99', 'EGP')).toBe(1999);
    expect(parsePriceInput('0', 'EGP')).toBe(0);
    expect(parsePriceInput('7', 'EGP')).toBe(700);
    expect(parsePriceInput('.5', 'EGP')).toBe(50);
  });

  it('resolves grouped input with the last separator winning', () => {
    expect(parsePriceInput('1.234,56', 'EGP')).toBe(123456);
    expect(parsePriceInput('1,234.56', 'EGP')).toBe(123456);
    expect(parsePriceInput('1.234.567,89', 'EGP')).toBe(123456789);
    expect(parsePriceInput('1,234,567.89', 'EGP')).toBe(123456789);
  });

  it("groups only on the separator that is not the locale's decimal mark", () => {
    expect(parsePriceInput('1,999', 'EGP')).toBe(199900);
    expect(parsePriceInput('1.999', 'EGP')).toBe(200);
    expect(parsePriceInput('19.995', 'EGP')).toBe(2000);
    expect(parsePriceInput('19,9', 'EGP')).toBe(1990);
    expect(parsePriceInput('0.995', 'EGP')).toBe(100);
    expect(parsePriceInput('1.999', 'EUR', 'de-DE')).toBe(199900);
    expect(parsePriceInput('1,999', 'EUR', 'de-DE')).toBe(200);
  });

  it('reads three-decimal ERP prices as decimals, not thousands', () => {
    expect(parsePriceInput('89.990', 'EGP')).toBe(8999);
    expect(parsePriceInput('1250.000', 'EGP')).toBe(125000);
    expect(parsePriceInput('10.000', 'EGP')).toBe(1000);
    expect(parsePriceInput('0.500', 'EGP')).toBe(50);
    expect(parsePriceInput('249.500', 'EGP')).toBe(24950);
    expect(parsePriceInput('105.000', 'USD')).toBe(10500);
  });

  it('bounds a grouped head to three digits', () => {
    expect(parsePriceInput('1250.000', 'EUR', 'de-DE')).toBe(125000);
    expect(parsePriceInput('250.000', 'EUR', 'de-DE')).toBe(25000000);
  });

  it('prefers the project locale over the currency default', () => {
    expect(parsePriceInput('1.500', 'EGP', 'de-DE')).toBe(150000);
    expect(parsePriceInput('1.500', 'EGP', 'en-EG')).toBe(150);
  });

  it('strips symbols, letters and exotic whitespace', () => {
    expect(parsePriceInput('E£ 19.99', 'EGP')).toBe(1999);
    expect(parsePriceInput('EGP19.99', 'EGP')).toBe(1999);
    expect(parsePriceInput('19.99 ج.م', 'EGP')).toBe(1999);
    expect(parsePriceInput('  19,99 ', 'EGP')).toBe(1999);
    expect(parsePriceInput('$1,234.56', 'USD')).toBe(123456);
  });

  it('parses eastern arabic numerals and separators', () => {
    expect(parsePriceInput('١٩٫٩٩', 'EGP')).toBe(1999);
    expect(parsePriceInput('١٬٢٣٤٫٥٦', 'EGP')).toBe(123456);
    expect(parsePriceInput('۱۹٫۹۹', 'EGP')).toBe(1999);
  });

  it('returns null for empty or non-numeric input', () => {
    expect(parsePriceInput('', 'EGP')).toBeNull();
    expect(parsePriceInput('   ', 'EGP')).toBeNull();
    expect(parsePriceInput('abc', 'EGP')).toBeNull();
    expect(parsePriceInput('E£', 'EGP')).toBeNull();
    expect(parsePriceInput('.', 'EGP')).toBeNull();
  });

  it('rejects a negative amount, since no price can be below zero', () => {
    expect(parsePriceInput('-5.50', 'EGP')).toBeNull();
    expect(parsePriceInput('E£ -5', 'EGP', 'ar-EG')).toBeNull();
    expect(parsePriceInput('-0', 'EGP')).toBe(0);
  });

  it('rejects amounts written with a typographic minus or dash', () => {
    for (const minus of ['\u2212', '\u2012', '\u2013', '\u2014', '\u2015']) {
      expect(parsePriceInput(`${minus}5`, 'EGP'), minus).toBeNull();
    }
    expect(parsePriceInput('\ufe635', 'EGP')).toBeNull();
    expect(parsePriceInput('\uff0d5,50', 'EUR', 'de-DE')).toBeNull();
    expect(parsePriceInput('E£ \u22125', 'EGP')).toBeNull();
  });

  it('reads the Arabic comma like a comma', () => {
    expect(parsePriceInput('12،50', 'EGP')).toBe(1250);
    expect(parsePriceInput('١٢،٥٠', 'EGP', 'ar-EG')).toBe(1250);
    expect(parsePriceInput('١،٢٥٠٫٥٠', 'EGP', 'ar-EG')).toBe(125050);
  });

  it('rounds half-up to the currency scale', () => {
    expect(parsePriceInput('19.9950', 'EGP')).toBe(2000);
    expect(parsePriceInput('19.9940', 'EGP')).toBe(1999);
    expect(parsePriceInput('0.005', 'EGP')).toBe(1);
  });

  it('honours three-decimal currencies', () => {
    expect(parsePriceInput('19.99', 'JOD')).toBe(19990);
    expect(parsePriceInput('19.999', 'JOD')).toBe(19999);
    expect(parsePriceInput('19.9995', 'JOD')).toBe(20000);
    expect(parsePriceInput('2,500', 'KWD')).toBe(2500000);
  });

  it('reads typed grouping the same way for every currency in a locale', () => {
    expect(parsePriceInput('1.500', 'KWD', 'de-DE')).toBe(1500000);
    expect(parsePriceInput('1.500', 'EUR', 'de-DE')).toBe(150000);
    expect(parsePriceInput('5.000', 'KWD', 'ar-MA')).toBe(5000000);
    expect(parsePriceInput('1.250', 'JOD', 'fr-FR')).toBe(1250000);
    expect(parsePriceInput('5,000', 'KWD', 'de-DE')).toBe(5000);
    expect(parsePriceInput('1.250.000', 'KWD', 'de-DE')).toBe(1250000000);
    expect(parsePriceInput('5.000', 'KWD', 'en-US')).toBe(5000);
    expect(parsePriceInput('5,000', 'KWD', 'en-US')).toBe(5000000);
  });

  it('reads Arabic number marks by role in comma-decimal locales', () => {
    expect(parsePriceInput('١٬٢٣٤', 'MAD', 'ar-MA')).toBe(123400);
    expect(parsePriceInput('١٫٢٥٠', 'MAD', 'ar-MA')).toBe(125);
    expect(parsePriceInput('١٬٥٠٠', 'KWD', 'ar-MA')).toBe(1500000);
    expect(parsePriceInput('١٬٢٣٤', 'EUR', 'de-DE')).toBe(123400);
    expect(parsePriceInput('١٫٢٥٠', 'EUR', 'de-DE')).toBe(125);
    expect(parsePriceInput('١٬٢٣٤٫٥', 'MAD', 'ar-MA')).toBe(123450);
    expect(parsePriceInput('١٬٢٣٤', 'MAD', 'ar-EG')).toBe(123400);
    expect(parsePriceInput('١٫٢٥٠', 'MAD', 'ar-EG')).toBe(125);
  });

  it('keeps the Arabic decimal sign as the decimal next to ASCII marks', () => {
    expect(parsePriceInput('1.234٫56', 'MAD', 'ar-MA')).toBe(123456);
    expect(parsePriceInput('1,234٫5', 'EGP', 'en-US')).toBe(123450);
    expect(parsePriceInput('٫٥', 'EGP', 'ar-MA')).toBe(50);
  });
});

describe('formatMoney', () => {
  it('places the symbol before by default', () => {
    expect(formatMoney(1999, 'USD')).toBe('$19.99');
    expect(formatMoney(1999, 'EGP', { locale: 'en-US' })).toBe('E£ 19.99');
  });

  it('places the symbol after when asked', () => {
    expect(formatMoney(1999, 'EUR', { position: 'after' })).toBe('19,99 €');
    expect(formatMoney(1999, 'USD', { position: 'after' })).toBe('19.99 $');
  });

  it('supports code and hidden currency display', () => {
    expect(formatMoney(1999, 'EGP', { locale: 'en-US', display: 'code' })).toBe('EGP 19.99');
    expect(formatMoney(1999, 'EGP', { locale: 'en-US', display: 'none' })).toBe('19.99');
  });

  it('uses arabic numerals and the arabic symbol', () => {
    expect(formatMoney(1999, 'EGP', { arabicNumerals: true, position: 'after' })).toBe('١٩٫٩٩ ج.م');
    expect(formatMoney(123456, 'EGP', { arabicNumerals: true, display: 'none' })).toBe('١٬٢٣٤٫٥٦');
  });

  it('groups thousands unless disabled', () => {
    expect(formatMoney(123456789, 'USD', { locale: 'en-US' })).toBe('$1,234,567.89');
    expect(formatMoney(123456789, 'USD', { locale: 'en-US', groupThousands: false })).toBe(
      '$1234567.89',
    );
  });

  it('formats three-decimal currencies', () => {
    expect(formatMoney(19990, 'JOD', { locale: 'en-US' })).toBe('JD 19.990');
  });

  it('formats the Gulf currencies with Latin numerals', () => {
    expect(formatMoney(4999, 'QAR')).toBe('QR 49.99');
    expect(formatMoney(12345, 'BHD')).toBe('BD 12.345');
    expect(formatMoney(1234500, 'OMR')).toBe('OMR 1,234.500');
    expect(formatMoney(500, 'BHD', { position: 'after' })).toBe('0.500 BD');
    expect(formatMoney(12345, 'BHD', { display: 'code' })).toBe('BHD 12.345');
  });

  it('formats the Gulf currencies with Arabic numerals and symbols', () => {
    expect(formatMoney(4999, 'QAR', { arabicNumerals: true, position: 'after' })).toBe('٤٩٫٩٩ ر.ق');
    expect(formatMoney(12345, 'BHD', { arabicNumerals: true, position: 'after' })).toBe(
      '١٢٫٣٤٥ د.ب',
    );
    expect(formatMoney(1234500, 'OMR', { arabicNumerals: true, position: 'after' })).toBe(
      '١٬٢٣٤٫٥٠٠ ر.ع',
    );
    for (const code of ['QAR', 'BHD', 'OMR'] as const) {
      const text = formatMoney(987654, code, { arabicNumerals: true });
      expect(parsePriceInput(text, code)).toBe(987654);
    }
  });

  it('writes the currency out as a word', () => {
    expect(
      formatMoney(4999, 'EGP', {
        locale: 'en-EG',
        display: 'word',
        position: 'after',
      }),
    ).toBe('49.99 pounds');
    expect(
      formatMoney(4999, 'EGP', {
        display: 'word',
        position: 'after',
        arabicNumerals: true,
      }),
    ).toBe('٤٩٫٩٩ جنيه');
    expect(
      formatMoney(2500, 'OMR', {
        display: 'word',
        position: 'after',
        arabicNumerals: true,
      }),
    ).toBe('٢٫٥٠٠ ريال');
    expect(formatMoney(1500, 'SAR', { display: 'word' })).toBe('riyals 15.00');
  });

  it('round-trips through parsePriceInput', () => {
    const text = formatMoney(123456, 'EGP', { arabicNumerals: true });
    expect(parsePriceInput(text, 'EGP')).toBe(123456);
    const moroccan = formatMoney(123456, 'MAD', {
      locale: 'ar-MA',
      arabicNumerals: true,
    });
    expect(parsePriceInput(moroccan, 'MAD', 'ar-MA')).toBe(123456);
  });

  it('keeps the arabic decimal and thousands marks in comma-decimal locales', () => {
    expect(formatMoney(123456, 'MAD', { locale: 'ar-MA', arabicNumerals: true })).toBe(
      'د.م. ١٬٢٣٤٫٥٦',
    );
    expect(formatMoney(1999, 'MAD', { locale: 'ar-MA', arabicNumerals: true })).toBe('د.م. ١٩٫٩٩');
    expect(formatMoney(123456, 'EUR', { locale: 'de-DE', arabicNumerals: true })).toBe('€١٬٢٣٤٫٥٦');
    expect(formatMoney(123456, 'EUR', { locale: 'fr-FR', arabicNumerals: true })).toBe('€١٬٢٣٤٫٥٦');
  });
});

describe('splitMoneyParts', () => {
  it('splits the supermarket layout', () => {
    expect(splitMoneyParts(1999, 'USD', { locale: 'en-US' })).toEqual({
      symbol: '$',
      whole: '19',
      separator: '.',
      cents: '99',
    });
  });

  it('keeps locale grouping in the whole part', () => {
    expect(splitMoneyParts(123456, 'EUR', { locale: 'de-DE' })).toEqual({
      symbol: '€',
      whole: '1.234',
      separator: ',',
      cents: '56',
    });
  });

  it('splits three-decimal currencies and arabic numerals', () => {
    expect(splitMoneyParts(19990, 'JOD', { locale: 'en-US' })).toEqual({
      symbol: 'JD',
      whole: '19',
      separator: '.',
      cents: '990',
    });
    expect(splitMoneyParts(1999, 'EGP', { arabicNumerals: true })).toEqual({
      symbol: 'ج.م',
      whole: '١٩',
      separator: '٫',
      cents: '٩٩',
    });
  });

  it('splits three-decimal Gulf prices and the currency word', () => {
    expect(splitMoneyParts(12345, 'BHD', { arabicNumerals: true })).toEqual({
      symbol: 'د.ب',
      whole: '١٢',
      separator: '٫',
      cents: '٣٤٥',
    });
    expect(splitMoneyParts(1234500, 'OMR', { display: 'word', locale: 'en-US' })).toEqual({
      symbol: 'rials',
      whole: '1,234',
      separator: '.',
      cents: '500',
    });
    expect(splitMoneyParts(4999, 'QAR', { display: 'word', arabicNumerals: true }).symbol).toBe(
      'ريال',
    );
  });

  it('maps arabic marks by role in comma-decimal locales', () => {
    expect(splitMoneyParts(123456, 'MAD', { locale: 'ar-MA', arabicNumerals: true })).toEqual({
      symbol: 'د.م.',
      whole: '١٬٢٣٤',
      separator: '٫',
      cents: '٥٦',
    });
    expect(splitMoneyParts(123456, 'EUR', { locale: 'fr-FR', arabicNumerals: true })).toEqual({
      symbol: '€',
      whole: '١٬٢٣٤',
      separator: '٫',
      cents: '٥٦',
    });
  });
});

describe('discountPercent / savingsAmount', () => {
  it('floors the percent off so a label never promises more than the real cut', () => {
    expect(discountPercent(2000, 1500)).toBe(25);
    expect(discountPercent(2999, 1999)).toBe(33);
    expect(discountPercent(10000, 40)).toBe(99);
    expect(discountPercent(10000, 8725)).toBe(12);
    expect(discountPercent(1e9, 1)).toBe(99);
  });

  it('keeps a true whole percent despite float noise', () => {
    expect(discountPercent(100, 71)).toBe(29);
    expect(discountPercent(0.3, 0.225)).toBe(25);
    expect(discountPercent(1, 0.749999999)).toBe(25);
    expect(discountPercent(1, 0.750000001)).toBe(25);
    expect(discountPercent(10000, 7501)).toBe(24);
  });

  it('prints no percent for a cut under 1% but still counts it as marked down', () => {
    expect(discountPercent(2000, 1995)).toBeNull();
    expect(isMarkedDown(2000, 1995)).toBe(true);
    expect(isMarkedDown(2000, 2000)).toBe(false);
    expect(isMarkedDown(0, -5)).toBe(false);
  });

  it('never reports more than 100% off', () => {
    expect(discountPercent(1000, 0)).toBe(100);
    expect(discountPercent(1000, -500)).toBe(100);
  });

  it('returns null when there is no discount', () => {
    expect(discountPercent(1500, 1500)).toBeNull();
    expect(discountPercent(1000, 1200)).toBeNull();
    expect(discountPercent(0, 100)).toBeNull();
    expect(discountPercent(-100, 50)).toBeNull();
  });

  it('computes savings', () => {
    expect(savingsAmount(2000, 1500)).toBe(500);
    expect(savingsAmount(undefined, 1500)).toBeNull();
    expect(savingsAmount(1500, 1500)).toBeNull();
    expect(savingsAmount(1000, 1200)).toBeNull();
  });
});

describe('UNIT_LABELS', () => {
  it('classifies every unit', () => {
    expect(UNIT_LABELS.kg.base).toBe('mass');
    expect(UNIT_LABELS.g.base).toBe('mass');
    expect(UNIT_LABELS.l.base).toBe('volume');
    expect(UNIT_LABELS.ml.base).toBe('volume');
    expect(UNIT_LABELS.pc.base).toBe('count');
    expect(UNIT_LABELS.pack.base).toBe('count');
    expect(UNIT_LABELS.m.base).toBe('length');
  });
});

describe('unitPrice', () => {
  it('scales mass to the basis', () => {
    expect(unitPrice({ price: 1999, packQty: 500, unit: 'g' }, 'kg')).toEqual({
      minor: 3998,
      label: '/kg',
    });
    expect(unitPrice({ price: 1999, packQty: 500, unit: 'g' }, '100g')).toEqual({
      minor: 400,
      label: '/100 g',
    });
    expect(unitPrice({ price: 4000, packQty: 2, unit: 'kg' }, 'kg')).toEqual({
      minor: 2000,
      label: '/kg',
    });
  });

  it('scales volume to the basis', () => {
    expect(unitPrice({ price: 4500, packQty: 1.5, unit: 'l' }, 'l')).toEqual({
      minor: 3000,
      label: '/l',
    });
    expect(unitPrice({ price: 4500, packQty: 1.5, unit: 'l' }, '100ml')).toEqual({
      minor: 300,
      label: '/100 ml',
    });
    expect(unitPrice({ price: 1250, packQty: 330, unit: 'ml' }, 'l')).toEqual({
      minor: 3788,
      label: '/l',
    });
  });

  it('returns null when the unit does not fit the basis', () => {
    expect(unitPrice({ price: 1000, packQty: 6, unit: 'pc' }, 'kg')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: 1, unit: 'pack' }, 'l')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: 2, unit: 'm' }, 'kg')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: 500, unit: 'g' }, 'l')).toBeNull();
  });

  it('returns null for missing or invalid quantities', () => {
    expect(unitPrice({ price: 1000, unit: 'g' }, 'kg')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: 500 }, 'kg')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: 0, unit: 'g' }, 'kg')).toBeNull();
    expect(unitPrice({ price: 1000, packQty: -2, unit: 'g' }, 'kg')).toBeNull();
  });
});

describe('formatUnitPrice', () => {
  it('appends the basis label', () => {
    expect(
      formatUnitPrice(
        { price: 1999, packQty: 500, unit: 'g' },
        { unitPriceBasis: 'kg', currency: 'EGP', locale: 'en-US' },
      ),
    ).toBe('E£ 39.98/kg');
  });

  it('writes Arabic numerals, symbol and basis together', () => {
    expect(
      formatUnitPrice(
        { price: 1999, packQty: 500, unit: 'g' },
        { unitPriceBasis: '100g', currency: 'EGP', locale: 'en-US' },
        { arabicNumerals: true },
      ),
    ).toBe('٤٫٠٠ ج.م/١٠٠ جم');
  });

  it('returns null when no unit price applies', () => {
    expect(
      formatUnitPrice(
        { price: 1999, packQty: 6, unit: 'pc' },
        { unitPriceBasis: 'kg', currency: 'EGP', locale: 'en-US' },
      ),
    ).toBeNull();
  });
});

describe('applyCharmEnding', () => {
  it('rewrites the fractional part', () => {
    expect(applyCharmEnding(1234, '0.99', 'EGP')).toBe(1299);
    expect(applyCharmEnding(1234, '0.95', 'EGP')).toBe(1295);
    expect(applyCharmEnding(1234, '0.90', 'EGP')).toBe(1290);
    expect(applyCharmEnding(1234, '0.00', 'EGP')).toBe(1200);
  });

  it('leaves the amount alone for none', () => {
    expect(applyCharmEnding(1234, 'none', 'EGP')).toBe(1234);
  });

  it('never returns a negative amount', () => {
    expect(applyCharmEnding(-500, '0.99', 'EGP')).toBe(99);
    expect(applyCharmEnding(-500, '0.00', 'EGP')).toBe(0);
    expect(applyCharmEnding(50, '0.99', 'EGP')).toBe(99);
  });

  it('scales to three-decimal currencies', () => {
    expect(applyCharmEnding(12345, '0.99', 'JOD')).toBe(12990);
    expect(applyCharmEnding(12345, '0.00', 'KWD')).toBe(12000);
  });
});

describe('chargedPrice', () => {
  it('returns the charm-adjusted price the label actually prints', () => {
    const product: Product = { id: 'p', name: 'Coffee', price: 9000 };
    expect(chargedPrice(product, { charmEnding: '0.99', currency: 'EGP' })).toBe(9099);
    expect(chargedPrice(product, { charmEnding: 'none', currency: 'EGP' })).toBe(9000);
  });

  it('agrees with the charmed price when it rises above the was price', () => {
    const product: Product = { id: 'p', name: 'Coffee', price: 9000 };
    const charged = chargedPrice(product, {
      charmEnding: '0.99',
      currency: 'EGP',
    });
    expect(charged).toBeGreaterThan(9050);
    expect(discountPercent(9050, charged)).toBeNull();
    expect(discountPercent(9050, product.price)).toBeNull();
    expect(isMarkedDown(9050, product.price)).toBe(true);
  });
});

describe('multiBuyUnitPrice', () => {
  it('divides the deal price by the quantity, rounding half up', () => {
    expect(multiBuyUnitPrice({ qty: 2, price: 9000 })).toBe(4500);
    expect(multiBuyUnitPrice({ qty: 3, price: 10000 })).toBe(3333);
    expect(multiBuyUnitPrice({ qty: 3, price: 5000 })).toBe(1667);
  });

  it('returns an integer number of minor units', () => {
    expect(Number.isInteger(multiBuyUnitPrice({ qty: 7, price: 9999 }))).toBe(true);
  });

  it('guards a missing or nonsense quantity', () => {
    expect(multiBuyUnitPrice({ qty: 0, price: 9000 })).toBe(0);
    expect(multiBuyUnitPrice({ qty: -2, price: 9000 })).toBe(0);
    expect(multiBuyUnitPrice({ qty: 2.5, price: 9000 })).toBe(0);
    expect(multiBuyUnitPrice({ qty: Number.NaN, price: 9000 })).toBe(0);
  });
});

describe('multiBuySavings', () => {
  const base: Product = { id: 'p1', name: 'Juice 1L', price: 5000 };

  it('compares the deal with buying the units separately', () => {
    expect(multiBuySavings({ ...base, multiBuy: { qty: 2, price: 9000 } })).toBe(1000);
  });

  it('returns null without a deal or without a saving', () => {
    expect(multiBuySavings(base)).toBeNull();
    expect(multiBuySavings({ ...base, multiBuy: { qty: 2, price: 10000 } })).toBeNull();
    expect(multiBuySavings({ ...base, multiBuy: { qty: 2, price: 12000 } })).toBeNull();
    expect(multiBuySavings({ ...base, multiBuy: { qty: 0, price: 9000 } })).toBeNull();
  });
});

describe('formatMultiBuy', () => {
  const settings = { currency: 'EGP' as const, locale: 'en-EG' };
  const base: Product = { id: 'p1', name: 'Juice 1L', price: 5000 };

  it('writes the deal with the project currency', () => {
    expect(formatMultiBuy({ ...base, multiBuy: { qty: 2, price: 10000 } }, settings)).toBe(
      '2 for E£ 100.00',
    );
  });

  it('prefers an explicit label', () => {
    expect(
      formatMultiBuy(
        {
          ...base,
          multiBuy: { qty: 2, price: 5000, label: 'Buy 1 Get 1 Free' },
        },
        settings,
      ),
    ).toBe('Buy 1 Get 1 Free');
    expect(
      formatMultiBuy({ ...base, multiBuy: { qty: 2, price: 10000, label: '   ' } }, settings),
    ).toBe('2 for E£ 100.00');
  });

  it('writes the whole deal in Arabic on request', () => {
    const out = formatMultiBuy(
      { ...base, multiBuy: { qty: 2, price: 10000 } },
      { currency: 'EGP', locale: 'ar-EG' },
      { arabicNumerals: true },
    );
    expect(out).toBe('٢ بـ ١٠٠٫٠٠ ج.م');
  });

  it('returns null without a usable deal', () => {
    expect(formatMultiBuy(base, settings)).toBeNull();
    expect(formatMultiBuy({ ...base, multiBuy: { qty: 0, price: 9000 } }, settings)).toBeNull();
    expect(formatMultiBuy({ ...base, multiBuy: { qty: 1.5, price: 9000 } }, settings)).toBeNull();
  });
});

describe('shiftMinorUnits', () => {
  const product: Product = {
    id: 'p1',
    name: 'Rice',
    price: 8999,
    oldPrice: 10999,
    multiBuy: { qty: 2, price: 15000, label: '2 for 150' },
  };

  it('re-expresses every amount for a currency with more decimals', () => {
    expect(shiftMinorUnits(product, 'EGP', 'KWD')).toEqual({
      ...product,
      price: 89990,
      oldPrice: 109990,
      multiBuy: { qty: 2, price: 150000, label: '2 for 150' },
    });
    expect(product.price).toBe(8999);
    expect(product.multiBuy?.price).toBe(15000);
  });

  it('rounds amounts the currency with fewer decimals cannot hold', () => {
    expect(shiftMinorUnits({ price: 8999, oldPrice: 8994 }, 'KWD', 'EGP')).toEqual({
      price: 900,
      oldPrice: 899,
    });
  });

  it('moves prices between the Egyptian pound and the Gulf dinars', () => {
    expect(shiftMinorUnits(product, 'EGP', 'BHD')).toMatchObject({
      price: 89990,
      oldPrice: 109990,
      multiBuy: { price: 150000 },
    });
    expect(shiftMinorUnits({ price: 12345 }, 'OMR', 'QAR')).toEqual({
      price: 1235,
    });
    expect(shiftMinorUnits({ price: 12345 }, 'BHD', 'OMR')).toEqual({
      price: 12345,
    });
  });

  it('leaves amounts alone between currencies with the same decimals', () => {
    expect(shiftMinorUnits(product, 'KWD', 'JOD')).toBe(product);
    expect(shiftMinorUnits({ price: 500 }, 'EGP', 'JOD')).toEqual({
      price: 5000,
    });
  });
});

describe('parsePriceInput for the Gulf currencies', () => {
  it('reads three decimals for the Bahraini dinar and Omani rial', () => {
    expect(parsePriceInput('12.345', 'BHD')).toBe(12345);
    expect(parsePriceInput('BD 12.345', 'BHD')).toBe(12345);
    expect(parsePriceInput('1,250.500', 'OMR')).toBe(1250500);
    expect(parsePriceInput('1.250', 'OMR')).toBe(1250);
    expect(parsePriceInput('12.3456', 'BHD')).toBe(12346);
    expect(parsePriceInput('٢٫٥٠٠ ر.ع', 'OMR')).toBe(2500);
  });

  it('ignores the dots inside an Arabic symbol written before the amount', () => {
    expect(parsePriceInput('د.ب ١٢٫٣٤٥', 'BHD')).toBe(12345);
    expect(parsePriceInput('د.ك ٩٨٧٫٦٥٤', 'KWD')).toBe(987654);
    expect(parsePriceInput('ج.م ٤٩٫٩٩', 'EGP')).toBe(4999);
    expect(parsePriceInput('د.م. ١٬٢٣٤٫٥٦', 'MAD', 'ar-MA')).toBe(123456);
    expect(parsePriceInput('.5', 'EGP')).toBe(50);
  });

  it('reads two decimals for the Qatari riyal', () => {
    expect(parsePriceInput('49.99', 'QAR')).toBe(4999);
    expect(parsePriceInput('٤٩٫٩٩ ر.ق', 'QAR')).toBe(4999);
    expect(parsePriceInput('1,250', 'QAR')).toBe(125000);
  });
});

describe('vatBreakdown', () => {
  it('splits a VAT-inclusive price into net and tax', () => {
    expect(vatBreakdown(11500, 15)).toEqual({ exVat: 10000, vat: 1500 });
    expect(vatBreakdown(4999, 15)).toEqual({ exVat: 4347, vat: 652 });
    expect(vatBreakdown(4999, 14)).toEqual({ exVat: 4385, vat: 614 });
    expect(vatBreakdown(10500, 5)).toEqual({ exVat: 10000, vat: 500 });
  });

  it('returns the whole price as net at 0%', () => {
    expect(vatBreakdown(4999, 0)).toEqual({ exVat: 4999, vat: 0 });
    expect(vatBreakdown(0, 15)).toEqual({ exVat: 0, vat: 0 });
  });

  it('rounds the net half up and gives the remainder to the tax', () => {
    expect(vatBreakdown(5, 100)).toEqual({ exVat: 3, vat: 2 });
    expect(vatBreakdown(1, 15)).toEqual({ exVat: 1, vat: 0 });
    expect(vatBreakdown(3, 50)).toEqual({ exVat: 2, vat: 1 });
    expect(vatBreakdown(10750, 7.5)).toEqual({ exVat: 10000, vat: 750 });
    expect(vatBreakdown(-11500, 15)).toEqual({ exVat: -10000, vat: -1500 });
  });

  it('works in the minor units of three-decimal currencies', () => {
    expect(vatBreakdown(11000, 10)).toEqual({ exVat: 10000, vat: 1000 });
    expect(vatBreakdown(12345, 10)).toEqual({ exVat: 11223, vat: 1122 });
    expect(vatBreakdown(1250, 5)).toEqual({ exVat: 1190, vat: 60 });
  });

  it('always sums back to the inclusive price', () => {
    for (const rate of [0, 5, 7.5, 10, 14, 15, 16, 20, 33.3, 100]) {
      for (let inclusive = 0; inclusive <= 3000; inclusive += 7) {
        const split = vatBreakdown(inclusive, rate);
        expect(split).not.toBeNull();
        if (!split) continue;
        expect(split.exVat + split.vat).toBe(inclusive);
        expect(Number.isInteger(split.exVat)).toBe(true);
        expect(Math.abs(split.exVat - inclusive / (1 + rate / 100))).toBeLessThanOrEqual(
          0.5 + 1e-9,
        );
      }
    }
  });

  it('stays exact for amounts past float precision', () => {
    const inclusive = 987_654_321_098_765;
    const split = vatBreakdown(inclusive, 15);
    const expected = Number((BigInt(inclusive) * 20_000n + 11_500n) / 23_000n);
    expect(split?.exVat).toBe(expected);
    expect(split && split.exVat + split.vat).toBe(inclusive);
  });

  it('is off without a usable rate', () => {
    expect(vatBreakdown(4999, undefined)).toBeNull();
    expect(vatBreakdown(4999, -1)).toBeNull();
    expect(vatBreakdown(4999, 101)).toBeNull();
    expect(vatBreakdown(4999, Number.NaN)).toBeNull();
    expect(vatBreakdown(Number.NaN, 15)).toBeNull();
  });
});

describe('isVatRate', () => {
  it('accepts finite percents from 0 to 100', () => {
    expect(isVatRate(0)).toBe(true);
    expect(isVatRate(15)).toBe(true);
    expect(isVatRate(100)).toBe(true);
    expect(isVatRate(100.1)).toBe(false);
    expect(isVatRate('15')).toBe(false);
    expect(isVatRate(Number.POSITIVE_INFINITY)).toBe(false);
    expect(isVatRate(null)).toBe(false);
  });
});

describe('formatVatRate', () => {
  it('prints the percent with Latin or Arabic numerals', () => {
    expect(formatVatRate(15)).toBe('15%');
    expect(formatVatRate(7.5)).toBe('7.5%');
    expect(formatVatRate(15, { arabicNumerals: true })).toBe('١٥٪');
    expect(formatVatRate(7.5, { arabicNumerals: true })).toBe('٧٫٥٪');
  });

  it("uses the locale's decimal mark", () => {
    expect(formatVatRate(7.5, { locale: 'de-DE' })).toBe('7,5%');
    expect(formatVatRate(7.5, { locale: 'ar-SA' })).toBe('7.5%');
  });
});

describe('SUGGESTED_VAT_RATES', () => {
  it('suggests the standard Gulf and Egyptian rates', () => {
    expect(SUGGESTED_VAT_RATES).toMatchObject({
      EGP: 14,
      SAR: 15,
      AED: 5,
      BHD: 10,
      OMR: 5,
    });
    expect(SUGGESTED_VAT_RATES.QAR).toBeUndefined();
  });
});
