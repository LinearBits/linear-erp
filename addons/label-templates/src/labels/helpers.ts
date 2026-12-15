import type { PriceStyle } from '../model.js';
import type { TemplateDefaults, TemplateTheme } from '../types.js';
import { makePt, priceFactory, ruleFactory, textFactory } from '../elements.js';

export const pt = makePt(5);

export const text = textFactory({ pt });

export const price = priceFactory({ pt, ratio: 0.72 });

export const rule = ruleFactory(0.3);

export const defaults = (
  locale: string,
  currency: TemplateDefaults['currency'],
  product: TemplateDefaults['product'],
): TemplateDefaults => ({ locale, currency, product });

export const wasStyle = (t: TemplateTheme, extra: Partial<PriceStyle> = {}): Partial<PriceStyle> => ({
  color: t.muted,
  strikethrough: true,
  centsStyle: 'inline',
  weight: 400,
  ...extra,
});

export const ARABIC_RTL = {
  fontToken: 'cairo',
  align: 'right',
  rtl: true,
  autoFit: true,
} as const;

export const arabicText = textFactory({ pt, style: ARABIC_RTL });

export const arabicPrice = priceFactory({
  pt,
  ratio: 0.72,
  style: { ...ARABIC_RTL, arabicNumerals: true, currencyPosition: 'after' },
});

export const arabicWasStyle = (
  t: TemplateTheme,
  extra: Partial<PriceStyle> = {},
): Partial<PriceStyle> => ({
  color: t.muted,
  strikethrough: true,
  weight: 400,
  ...extra,
});
