export const ARABIC = /[؀-ۿﭐ-﷿ﹰ-﻿]/;

export const ARABIC_DIGITS = '٠١٢٣٤٥٦٧٨٩';

export const ARABIC_DECIMAL = '٫';

export const ARABIC_THOUSANDS = '٬';

export const CURRENCIES = {
  EGP: { symbol: 'E£', symbolAr: 'ج.م', word: 'pounds', wordAr: 'جنيه', minor: 2 },
  USD: { symbol: '$', symbolAr: '$', word: 'dollars', wordAr: 'دولار', minor: 2 },
  EUR: { symbol: '€', symbolAr: '€', word: 'euros', wordAr: 'يورو', minor: 2 },
  GBP: { symbol: '£', symbolAr: '£', word: 'pounds', wordAr: 'جنيه إسترليني', minor: 2 },
  SAR: { symbol: 'SR', symbolAr: 'ر.س', word: 'riyals', wordAr: 'ريال', minor: 2 },
  AED: { symbol: 'AED', symbolAr: 'د.إ', word: 'dirhams', wordAr: 'درهم', minor: 2 },
  MAD: { symbol: 'DH', symbolAr: 'د.م.', word: 'dirhams', wordAr: 'درهم', minor: 2 },
  JOD: { symbol: 'JD', symbolAr: 'د.ا', word: 'dinars', wordAr: 'دينار', minor: 3 },
  KWD: { symbol: 'KD', symbolAr: 'د.ك', word: 'dinars', wordAr: 'دينار', minor: 3 },
  QAR: { symbol: 'QR', symbolAr: 'ر.ق', word: 'riyals', wordAr: 'ريال', minor: 2 },
  BHD: { symbol: 'BD', symbolAr: 'د.ب', word: 'dinars', wordAr: 'دينار', minor: 3 },
  OMR: { symbol: 'OMR', symbolAr: 'ر.ع', word: 'rials', wordAr: 'ريال', minor: 3 },
};

export const UNITS = {
  kg: { short: 'kg', shortAr: 'كجم', grams: 1000, base: 'mass' },
  g: { short: 'g', shortAr: 'جم', grams: 1, base: 'mass' },
  l: { short: 'l', shortAr: 'لتر', grams: 1000, base: 'volume' },
  ml: { short: 'ml', shortAr: 'مل', grams: 1, base: 'volume' },
  pc: { short: 'pc', shortAr: 'قطعة', base: 'count' },
  pack: { short: 'pack', shortAr: 'عبوة', base: 'count' },
  m: { short: 'm', shortAr: 'متر', base: 'length' },
};

export const DEFAULT_SETTINGS = { currency: 'EGP', locale: 'en-EG', showUnitPrice: true, storeName: '' };

export function isoDay(date) {
  return date.toISOString().slice(0, 10);
}

export function sampleOffer(today) {
  const until = new Date(today);
  until.setDate(until.getDate() + 6);
  const yearEnd = `${today.getFullYear()}-12-31`;
  const validUntil = isoDay(until) < yearEnd ? isoDay(until) : yearEnd;
  return { validFrom: isoDay(today), validUntil };
}

export const SAMPLE_PRODUCT = {
  id: 'sample',
  name: 'Roasted Coffee 250g',
  nameAr: 'قهوة محمصة ٢٥٠ جم',
  price: 18500,
  oldPrice: 21000,
  packQty: 250,
  unit: 'g',
  sku: 'SKU-1042',
  barcode: '6221031492105',
  category: 'Beverages',
  sizes: ['S', 'M', 'L', 'XL'],
  brand: 'Sunrise',
  origin: 'Egypt',
};

export const CLOTHING_SAMPLE = {
  ...SAMPLE_PRODUCT,
  name: 'Classic Cotton T-Shirt',
  nameAr: 'تي شيرت قطن كلاسيك',
  price: 34900,
  oldPrice: 49900,
  packQty: undefined,
  unit: undefined,
  sku: 'TS-1042',
  barcode: '2000000010427',
  brand: 'Linea',
};

export const TOKEN_EXAMPLES = {
  name: 'Basmati Rice 1kg',
  nameAr: 'أرز بسمتي',
  brand: 'Sunrise',
  category: 'Pantry',
  sku: 'SKU-1042',
  barcode: '6221031492105',
  origin: 'Egypt',
  sizes: 'S / M / L / XL',
  note: 'Limit 4 per customer',
  packQty: '500',
  unit: 'g',
  store: 'Nile Market',
};

export const PRICE_TOKENS = new Set(['price', 'oldPrice', 'pctOff', 'save', 'unitPrice', 'currency']);

export const DATE_TOKENS = new Set(['validFrom', 'validUntil']);

export const KNOWN_TOKENS = new Set([...Object.keys(TOKEN_EXAMPLES), ...PRICE_TOKENS, ...DATE_TOKENS]);

export function sampleContext(template, today = new Date()) {
  const clothing =
    template.category === 'clothing' ||
    template.tags.includes('fashion') ||
    template.tags.includes('clothing');
  if (template.defaults) {
    return {
      product: { id: `sample:${template.id}`, ...template.defaults.product },
      settings: {
        ...DEFAULT_SETTINGS,
        locale: template.defaults.locale,
        currency: template.defaults.currency,
      },
      today,
    };
  }
  return {
    product: { ...(clothing ? CLOTHING_SAMPLE : SAMPLE_PRODUCT), ...sampleOffer(today) },
    settings: DEFAULT_SETTINGS,
    today,
  };
}

export const toArabicDigits = (text) => text.replace(/[0-9]/g, (digit) => ARABIC_DIGITS[Number(digit)]);

export const containsArabic = (text) => ARABIC.test(text);

export function moneyParts(minor, currency, { locale, arabic, display = 'symbol' }) {
  const def = CURRENCIES[currency];
  const base = locale.split('-u-')[0] || 'en-US';
  let format;
  try {
    format = new Intl.NumberFormat(`${base}-u-nu-latn`, {
      minimumFractionDigits: def.minor,
      maximumFractionDigits: def.minor,
    });
  } catch {
    format = new Intl.NumberFormat('en-US', {
      minimumFractionDigits: def.minor,
      maximumFractionDigits: def.minor,
    });
  }
  let whole = '';
  let separator = '';
  let cents = '';
  for (const part of format.formatToParts(minor / 10 ** def.minor)) {
    let text = part.value.replace(/[  ]/g, ' ');
    if (arabic) {
      if (part.type === 'decimal') text = ARABIC_DECIMAL;
      else if (part.type === 'group') text = ARABIC_THOUSANDS;
      else text = toArabicDigits(text);
    }
    if (part.type === 'decimal') separator = text;
    else if (part.type === 'fraction') cents += text;
    else if (!separator) whole += text;
  }
  const symbol =
    display === 'none'
      ? ''
      : display === 'code'
        ? currency
        : display === 'word'
          ? arabic
            ? def.wordAr
            : def.word
          : arabic
            ? def.symbolAr
            : def.symbol;
  return { symbol, whole, separator, cents };
}

export function formatMoney(minor, settings, arabic) {
  const { symbol, whole, separator, cents } = moneyParts(minor, settings.currency, {
    locale: settings.locale,
    arabic,
  });
  const number = `${whole}${separator}${cents}`;
  if (arabic) return `${number} ${symbol}`;
  return symbol.length > 1 ? `${symbol} ${number}` : `${symbol}${number}`;
}

export function discountPercent(oldPrice, price) {
  if (!(oldPrice > 0) || oldPrice <= price) return null;
  return Math.min(100, Math.max(1, Math.round(((oldPrice - price) / oldPrice) * 100)));
}

export function unitPriceMinor(product) {
  const unit = UNITS[product.unit];
  if (!unit?.grams || !(product.packQty > 0)) return null;
  const perBasis = (product.packQty * unit.grams) / 1000;
  return { minor: Math.round(product.price / perBasis), label: unit.base === 'mass' ? 'kg' : 'l' };
}

export function formatDate(value, locale, arabic, today) {
  const raw = value?.trim() ?? '';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(raw)) return raw;
  const day = new Date(`${raw}T00:00:00Z`);
  const { language, region } = new Intl.Locale(locale);
  const script = arabic ? 'ar' : language === 'ar' ? 'en' : language;
  const tag = `${region ? `${script}-${region}` : script}-u-nu-${arabic ? 'arab' : 'latn'}`;
  const options = { timeZone: 'UTC', day: 'numeric', month: 'short' };
  if (day.getUTCFullYear() !== today.getFullYear()) options.year = 'numeric';
  return new Intl.DateTimeFormat(tag, options).format(day);
}

export function tokenValue(token, product, settings, arabic, today) {
  const money = (minor) => formatMoney(minor, settings, arabic);
  const digits = (text) => (arabic ? toArabicDigits(text) : text);
  switch (token) {
    case 'store':
      return settings.storeName ?? '';
    case 'currency':
      return arabic ? CURRENCIES[settings.currency].symbolAr : CURRENCIES[settings.currency].symbol;
    case 'name':
      return product.name;
    case 'nameAr':
      return product.nameAr?.trim() || product.name;
    case 'sizes':
      return (product.sizes ?? []).join(' / ');
    case 'packQty':
      return product.packQty === undefined ? '' : digits(String(product.packQty));
    case 'unit':
      return product.unit ? UNITS[product.unit][arabic ? 'shortAr' : 'short'] : '';
    case 'price':
      return money(product.price);
    case 'oldPrice':
      return product.oldPrice === undefined ? '' : money(product.oldPrice);
    case 'pctOff': {
      const percent = discountPercent(product.oldPrice, product.price);
      return percent === null ? '' : digits(String(percent));
    }
    case 'save':
      return product.oldPrice > product.price ? money(product.oldPrice - product.price) : '';
    case 'unitPrice': {
      if (!settings.showUnitPrice) return '';
      const unit = unitPriceMinor(product);
      if (!unit) return '';
      const label = arabic ? (unit.label === 'kg' ? '/كجم' : '/لتر') : `/${unit.label}`;
      return `${money(unit.minor)}${label}`;
    }
    case 'validFrom':
    case 'validUntil':
      return formatDate(product[token], settings.locale, arabic, today);
    default:
      return product[token] ?? '';
  }
}

export function bindText(content, { product, settings, today }, arabic) {
  const tokens = /\{([A-Za-z][A-Za-z0-9_]*)\}/g;
  let valued = 0;
  let known = 0;
  const live = content.replace(tokens, (match, token) => {
    if (!KNOWN_TOKENS.has(token)) return match;
    known += 1;
    const value = tokenValue(token, product, settings, arabic, today);
    if (value.trim() !== '') valued += 1;
    return value;
  });
  if (valued > 0 || known === 0) return live;
  const sampleProduct = {
    id: 'sample',
    name: '',
    price: Math.round(4999 * 10 ** (CURRENCIES[settings.currency].minor - 2)),
    oldPrice: Math.round(6999 * 10 ** (CURRENCIES[settings.currency].minor - 2)),
    packQty: 500,
    unit: 'g',
    validFrom: `${today.getFullYear()}-08-25`,
    validUntil: `${today.getFullYear()}-08-31`,
  };
  return content.replace(tokens, (match, token) => {
    if (!KNOWN_TOKENS.has(token)) return match;
    if (PRICE_TOKENS.has(token) || DATE_TOKENS.has(token)) {
      return tokenValue(token, sampleProduct, { ...settings, showUnitPrice: true }, arabic, today);
    }
    const example = TOKEN_EXAMPLES[token];
    return arabic && /^\d+$/.test(example) ? toArabicDigits(example) : example;
  });
}

export function isRtl(explicit, text) {
  if (explicit !== undefined) return explicit;
  for (const char of text) {
    if (ARABIC.test(char)) return true;
    if (/\p{L}/u.test(char)) return false;
  }
  return false;
}
