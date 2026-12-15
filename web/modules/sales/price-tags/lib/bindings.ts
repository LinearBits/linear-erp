import type { Product, ProjectSettings, ProjectVariable } from '../types';
import {
  CURRENCIES,
  UNIT_LABELS,
  chargedPrice,
  discountPercent,
  formatMoney,
  formatMultiBuy,
  formatUnitPrice,
  formatVatRate,
  isVatRate,
  multiBuyEachSuffix,
  multiBuySavings,
  multiBuyUnitPrice,
  savingsAmount,
  shiftMinorUnits,
  toArabicDigits,
  toArabicNumeric,
  vatBreakdown,
} from './pricing';
import {
  addDays,
  daysUntil,
  formatHijriDate,
  formatOfferDate,
  formatOfferPeriod,
  formatToday,
} from './dates';
import {
  applyModifiers,
  dayShift,
  modifierProblem,
  parseModifiers,
  type TokenModifier,
} from './tokenModifiers';

export interface BindingContext {
  product: Product | null;
  settings: ProjectSettings;
  arabicNumerals?: boolean | undefined;
  /** The day date tokens count from; defaults to now. */
  today?: Date | undefined;
}

export interface BindingToken {
  id: string;
  label: string;
  example: string;
  group: 'product' | 'price' | 'store' | 'variable';
}

export const BINDING_TOKENS: readonly BindingToken[] = [
  {
    id: 'name',
    label: 'Product name',
    example: 'Basmati Rice 1kg',
    group: 'product',
  },
  {
    id: 'nameAr',
    label: 'Arabic name',
    example: 'أرز بسمتي',
    group: 'product',
  },
  { id: 'brand', label: 'Brand', example: 'Sunrise', group: 'product' },
  { id: 'category', label: 'Category', example: 'Pantry', group: 'product' },
  {
    id: 'sku',
    label: 'SKU / item code',
    example: 'SKU-1042',
    group: 'product',
  },
  {
    id: 'barcode',
    label: 'Barcode digits',
    example: '6221031492105',
    group: 'product',
  },
  {
    id: 'origin',
    label: 'Country of origin',
    example: 'Egypt',
    group: 'product',
  },
  {
    id: 'sizes',
    label: 'Size run',
    example: 'S / M / L / XL',
    group: 'product',
  },
  {
    id: 'note',
    label: 'Note',
    example: 'Limit 4 per customer',
    group: 'product',
  },
  {
    id: 'validFrom',
    label: 'Offer valid from',
    example: '25 Aug',
    group: 'product',
  },
  {
    id: 'validUntil',
    label: 'Offer valid until',
    example: '31 Aug',
    group: 'product',
  },
  {
    id: 'offerPeriod',
    label: 'Offer period',
    example: '25–31 Aug',
    group: 'product',
  },
  {
    id: 'daysLeft',
    label: 'Days left in offer',
    example: '3',
    group: 'product',
  },
  {
    id: 'validUntilHijri',
    label: 'Offer valid until (Hijri)',
    example: '18 Rabiʻ I 1448 AH',
    group: 'product',
  },
  { id: 'packQty', label: 'Pack quantity', example: '500', group: 'product' },
  { id: 'unit', label: 'Unit', example: 'g', group: 'product' },
  { id: 'price', label: 'Price', example: 'E£ 49.99', group: 'price' },
  { id: 'oldPrice', label: 'Was price', example: 'E£ 69.99', group: 'price' },
  { id: 'pctOff', label: 'Percent off', example: '28', group: 'price' },
  { id: 'save', label: 'You save', example: 'E£ 20.00', group: 'price' },
  {
    id: 'unitPrice',
    label: 'Unit price',
    example: 'E£ 99.98/kg',
    group: 'price',
  },
  {
    id: 'multiBuy',
    label: 'Multi-buy deal',
    example: '2 for E£ 80.00',
    group: 'price',
  },
  {
    id: 'multiBuyUnit',
    label: 'Multi-buy each',
    example: 'E£ 40.00 each',
    group: 'price',
  },
  {
    id: 'multiBuySave',
    label: 'Multi-buy saving',
    example: 'Save E£ 19.98',
    group: 'price',
  },
  {
    id: 'priceExVat',
    label: 'Price before VAT',
    example: 'E£ 43.47',
    group: 'price',
  },
  { id: 'vatAmount', label: 'VAT amount', example: 'E£ 6.52', group: 'price' },
  { id: 'currency', label: 'Currency symbol', example: 'E£', group: 'price' },
  { id: 'store', label: 'Store name', example: 'Nile Market', group: 'store' },
  {
    id: 'vatNote',
    label: 'VAT note',
    example: 'Prices include VAT',
    group: 'store',
  },
  { id: 'vatRate', label: 'VAT rate', example: '15%', group: 'store' },
  { id: 'date', label: "Today's date", example: '27 Jul 2026', group: 'store' },
];

/**
 * {token} or {token|modifier|modifier:argument}; see tokenModifiers.ts.
 * A modifier argument may not hold braces, but a braced run inside one is
 * still swallowed by the token, so {name|default:{brand}} stays one token
 * whose modifier is reported as ignored instead of tearing in half — the
 * halves used to leave {brand} alone in the text and blank the whole line.
 */
const TOKEN_PATTERN = /\{([A-Za-z][A-Za-z0-9_]*)((?:\|(?:[^|{}\n]|\{[^{}\n]*\})*)*)\}/g;

const BUILT_IN_IDS = new Set(BINDING_TOKENS.map((token) => token.id));

type Variables = readonly ProjectVariable[] | undefined;

/** A project variable by its exact key; built-in tokens always win. */
function findVariable(token: string, variables: Variables): ProjectVariable | undefined {
  if (BUILT_IN_IDS.has(token)) return undefined;
  return variables?.find((variable) => variable.key === token);
}

/** One picker entry per project variable, its value as the example. */
export function variableTokens(variables: Variables): BindingToken[] {
  return (variables ?? []).map((variable) => ({
    id: variable.key,
    label: variable.key,
    example: variable.value,
    group: 'variable',
  }));
}

const DATE_TOKENS = new Set([
  'date',
  'validFrom',
  'validUntil',
  'offerPeriod',
  'daysLeft',
  'validUntilHijri',
]);

function formatSizes(sizes: string[] | undefined): string {
  if (!sizes || sizes.length === 0) return '';
  return sizes.join(' / ');
}

export function tokenValue(token: string, ctx: BindingContext): string {
  const { product, settings } = ctx;
  const dates = { arabic: ctx.arabicNumerals === true, today: ctx.today };
  const money = (minor: number) =>
    formatMoney(minor, settings.currency, {
      locale: settings.locale,
      arabicNumerals: ctx.arabicNumerals,
      position: ctx.arabicNumerals ? 'after' : undefined,
    });

  switch (token) {
    case 'currency':
      return ctx.arabicNumerals
        ? CURRENCIES[settings.currency].symbolAr
        : CURRENCIES[settings.currency].symbol;
    case 'store':
      return settings.storeName ?? '';
    case 'date':
      return formatToday(settings.locale, dates);
    case 'vatNote':
      return settings.taxIncludedNote?.trim() ?? '';
    case 'vatRate':
      return isVatRate(settings.vatRate)
        ? formatVatRate(settings.vatRate, {
            locale: settings.locale,
            arabicNumerals: ctx.arabicNumerals,
          })
        : '';
    default:
      break;
  }

  const variable = findVariable(token, settings.variables);
  if (variable) return variable.value;
  if (!product) return '';
  const currentPrice = chargedPrice(product, settings);

  switch (token) {
    case 'name':
      return product.name;
    case 'nameAr':
      return product.nameAr?.trim() || product.name;
    case 'brand':
      return product.brand ?? '';
    case 'category':
      return product.category ?? '';
    case 'sku':
      return product.sku ?? '';
    case 'barcode':
      return product.barcode ?? '';
    case 'origin':
      return product.origin ?? '';
    case 'note':
      return product.note ?? '';
    case 'validFrom':
      return formatOfferDate(product.validFrom, settings.locale, dates);
    case 'validUntil':
      return formatOfferDate(product.validUntil, settings.locale, dates);
    case 'offerPeriod':
      return formatOfferPeriod(product.validFrom, product.validUntil, settings.locale, dates);
    case 'daysLeft': {
      const days = daysUntil(product.validUntil, ctx.today);
      if (days === null) return '';
      const count = String(Math.max(0, days));
      return ctx.arabicNumerals ? toArabicDigits(count) : count;
    }
    case 'validUntilHijri':
      return formatHijriDate(product.validUntil, settings.locale, dates);
    case 'sizes':
      return formatSizes(product.sizes);
    case 'packQty':
      if (product.packQty === undefined) return '';
      return ctx.arabicNumerals
        ? toArabicNumeric(String(product.packQty))
        : String(product.packQty);
    case 'unit':
      if (!product.unit) return '';
      return ctx.arabicNumerals
        ? UNIT_LABELS[product.unit].shortAr
        : UNIT_LABELS[product.unit].short;
    case 'price':
      return money(currentPrice);
    case 'oldPrice':
      return product.oldPrice === undefined ? '' : money(product.oldPrice);
    case 'pctOff': {
      if (product.oldPrice === undefined) return '';
      const percent = discountPercent(product.oldPrice, currentPrice);
      if (percent === null) return '';
      return ctx.arabicNumerals ? toArabicDigits(String(percent)) : String(percent);
    }
    case 'save': {
      const saved = savingsAmount(product.oldPrice, currentPrice);
      return saved === null ? '' : money(saved);
    }
    case 'priceExVat':
    case 'vatAmount': {
      const breakdown = vatBreakdown(currentPrice, settings.vatRate);
      if (!breakdown) return '';
      return money(token === 'priceExVat' ? breakdown.exVat : breakdown.vat);
    }
    case 'multiBuy':
      return (
        formatMultiBuy(product, settings, {
          arabicNumerals: ctx.arabicNumerals,
        }) ?? ''
      );
    case 'multiBuyUnit': {
      if (!product.multiBuy) return '';
      const each = multiBuyUnitPrice(product.multiBuy);
      return each > 0 ? `${money(each)}${multiBuyEachSuffix(ctx.arabicNumerals)}` : '';
    }
    case 'multiBuySave': {
      const saved = multiBuySavings({ ...product, price: currentPrice });
      if (saved === null) return '';
      return ctx.arabicNumerals ? `وفّر ${money(saved)}` : `Save ${money(saved)}`;
    }
    case 'unitPrice':
      if (!settings.showUnitPrice) return '';
      return (
        formatUnitPrice({ ...product, price: currentPrice }, settings, {
          arabicNumerals: ctx.arabicNumerals,
        }) ?? ''
      );
    default:
      return '';
  }
}

function isKnownToken(token: string, variables: Variables): boolean {
  return BUILT_IN_IDS.has(token) || findVariable(token, variables) !== undefined;
}

function shiftedContext(token: string, ctx: BindingContext, days: number): BindingContext {
  if (days === 0 || !DATE_TOKENS.has(token)) return ctx;
  if (token === 'date') {
    const today = new Date(ctx.today ?? Date.now());
    today.setDate(today.getDate() + days);
    return { ...ctx, today };
  }
  if (!ctx.product) return ctx;
  return {
    ...ctx,
    product: {
      ...ctx.product,
      validFrom: addDays(ctx.product.validFrom, days),
      validUntil: addDays(ctx.product.validUntil, days),
    },
  };
}

interface Substitution {
  text: string;
  known: number;
  /** Tokens that print something once their modifiers ran. */
  filled: number;
  /** Tokens whose own value is not empty, before any default. */
  valued: number;
}

function substitute(content: string, ctx: BindingContext, sampled: boolean): Substitution {
  const result: Substitution = { text: '', known: 0, filled: 0, valued: 0 };
  result.text = String(content ?? '').replace(
    TOKEN_PATTERN,
    (match, token: string, chain: string) => {
      const entry = BINDING_TOKENS.find((candidate) => candidate.id === token);
      const variable = entry ? undefined : findVariable(token, ctx.settings.variables);
      if (!entry && !variable) return match;
      const modifiers = parseModifiers(chain);
      const days = dayShift(modifiers);
      let value = tokenValue(token, shiftedContext(token, ctx, days));
      if (value.trim() !== '') result.valued += 1;
      else if (sampled) value = entry ? sampleValue(entry, ctx, days) : (variable?.key ?? '');
      const out = applyModifiers(value, modifiers, ctx.settings.locale);
      result.known += 1;
      if (out.trim() !== '') result.filled += 1;
      return out;
    },
  );
  return result;
}

/**
 * Replaces {tokens} in a literal string, running any |modifiers. Unknown
 * tokens are left untouched. When every known token comes out empty the whole
 * text is blank, so "Offer ends {validUntil}" never prints a dangling
 * "Offer ends"; a token filled by |default counts as printed.
 */
export function resolveBindings(content: string, ctx: BindingContext): string {
  const text = String(content ?? '');
  if (!text.includes('{')) return text;
  const { text: resolved, known, filled } = substitute(text, ctx, false);
  return known > 0 && filled === 0 ? '' : resolved;
}

/** Known tokens in the content, project variables included when given. */
export function usedTokens(content: string, variables?: Variables): string[] {
  const found = new Set<string>();
  for (const match of String(content ?? '').matchAll(TOKEN_PATTERN)) {
    if (isKnownToken(match[1]!, variables)) found.add(match[1]!);
  }
  return [...found];
}

/** {names} that are neither built-in tokens nor project variables. */
export function unknownTokens(content: string, variables?: Variables): string[] {
  const found = new Set<string>();
  for (const match of String(content ?? '').matchAll(TOKEN_PATTERN)) {
    if (!isKnownToken(match[1]!, variables)) found.add(match[1]!);
  }
  return [...found];
}

/** Renames every {from} to {to}, keeping each use's modifiers. */
export function renameToken(content: string, from: string, to: string): string {
  const text = String(content ?? '');
  if (!text.includes(`{${from}`)) return text;
  return text.replace(TOKEN_PATTERN, (match, token: string, chain: string) =>
    token === from ? `{${to}${chain}}` : match,
  );
}

export interface TokenRange {
  token: string;
  start: number;
  /** Index just past the closing brace. */
  end: number;
  modifiers: TokenModifier[];
}

/** Where each known token, modifiers included, sits in the content. */
export function tokenRanges(content: string, variables?: Variables): TokenRange[] {
  const ranges: TokenRange[] = [];
  for (const match of String(content ?? '').matchAll(TOKEN_PATTERN)) {
    if (!isKnownToken(match[1]!, variables) || match.index === undefined) continue;
    ranges.push({
      token: match[1]!,
      start: match.index,
      end: match.index + match[0].length,
      modifiers: parseModifiers(match[2]!),
    });
  }
  return ranges;
}

/** Plain-language notes for modifiers that are ignored, without repeats. */
export function modifierIssues(content: string, variables?: Variables): string[] {
  const issues = new Set<string>();
  for (const range of tokenRanges(content, variables)) {
    for (const modifier of range.modifiers) {
      const problem = modifierProblem(modifier, DATE_TOKENS.has(range.token));
      if (problem) issues.add(problem);
    }
  }
  return [...issues];
}

/** The amounts behind the price examples, in EGP minor units. */
const SAMPLE_PRICES: Product = {
  id: 'sample',
  name: '',
  price: 4999,
  oldPrice: 6999,
  packQty: 500,
  unit: 'g',
  multiBuy: { qty: 2, price: 8000 },
};

const VOLUME_SAMPLE_PRICES: Product = { ...SAMPLE_PRICES, unit: 'ml' };

/** The rate VAT samples use until the project sets one, as price elements do. */
const SAMPLE_VAT_RATE = 15;

/** Date tokens whose sample comes from a sample offer, not the example. */
const DATE_SAMPLE_TOKENS = new Set(
  [...DATE_TOKENS].filter((token) => token !== 'date' && token !== 'daysLeft'),
);

function sampleValue(entry: BindingToken, ctx: BindingContext, days = 0): string {
  if (entry.id === 'daysLeft') {
    const count = String(Math.max(0, Number(entry.example) + days));
    return ctx.arabicNumerals ? toArabicDigits(count) : count;
  }
  if (DATE_SAMPLE_TOKENS.has(entry.id)) {
    const year = (ctx.today ?? new Date()).getFullYear();
    const sampled = tokenValue(entry.id, {
      ...ctx,
      product: {
        id: 'sample',
        name: '',
        price: 0,
        validFrom: addDays(`${year}-08-25`, days),
        validUntil: addDays(`${year}-08-31`, days),
      },
    });
    return sampled !== '' ? sampled : entry.example;
  }
  if (entry.group !== 'price') return entry.example;
  const { settings } = ctx;
  const volume = settings.unitPriceBasis === 'l' || settings.unitPriceBasis === '100ml';
  const sampled = tokenValue(entry.id, {
    ...ctx,
    product: shiftMinorUnits(
      volume ? VOLUME_SAMPLE_PRICES : SAMPLE_PRICES,
      'EGP',
      settings.currency,
    ),
    settings: {
      ...settings,
      showUnitPrice: true,
      vatRate: settings.vatRate ?? SAMPLE_VAT_RATE,
    },
  });
  return sampled !== '' ? sampled : entry.example;
}

/**
 * What the field picker prints after a token's name: the value this design
 * really prints, so the list never quotes a price the tag will not carry.
 * A bound product with nothing for the field gives "", for the picker to word
 * as it likes; the generic sample only stands in while nothing is bound.
 */
export function tokenExample(token: BindingToken, ctx: BindingContext): string {
  const live = tokenValue(token.id, ctx);
  if (live.trim() !== '') return live;
  // Store, date and variable fields read the project rather than the product,
  // so an empty one is the honest answer. Product and price fields fall back
  // to the sample only while no product is bound to speak for them.
  const ofProduct = token.group === 'product' || token.group === 'price';
  return ofProduct && !ctx.product ? sampleValue(token, ctx) : '';
}

/** Sample text for template previews, before any real product is bound. */
export function previewBindings(content: string, ctx: BindingContext): string {
  return substitute(content, ctx, true).text;
}

/**
 * The live text once any token has a value of its own, sample text otherwise,
 * so a |default alone does not hide the samples in a preview.
 */
export function resolvePreviewBindings(content: string, ctx: BindingContext): string {
  const live = substitute(content, ctx, false);
  if (live.valued > 0 || live.known === 0) return live.text;
  return previewBindings(content, ctx);
}
