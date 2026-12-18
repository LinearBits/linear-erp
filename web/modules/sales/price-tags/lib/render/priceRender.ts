import type {
  LabelElement,
  PriceElement,
  Product,
  ProjectSettings,
  ResolvedPrimitive,
  TextElement,
  TextLine,
  TextRun,
  TextStyle,
  UnitOfMeasure,
} from '../../types';
import { resolveBindings, resolvePreviewBindings } from '../bindings';
import { figureHeight, resolveFontToken } from '../fonts';
import {
  CURRENCIES,
  UNIT_LABELS,
  chargedPrice,
  isValidDealQty,
  multiBuyEachSuffix,
  multiBuyUnitPrice,
  savingsAmount,
  splitMoneyParts,
  toArabicDigits,
  toArabicNumeric,
  unitPrice,
  vatBreakdown,
} from '../pricing';
import type { TextMeasurer } from '../textMeasure';
import { ptToMm } from '../units';
import {
  layoutStyleForText,
  printedText,
  specFor,
  textBindingContext,
  textPrimitive,
  type ResolveContext,
} from './textPrimitives';

/** Units that measure a pack's contents; a price is never per one gram. */
const PACK_SIZE_UNITS: ReadonlySet<UnitOfMeasure> = new Set(['g', 'ml']);

interface PriceAmount {
  minor: number | null;
  suffix: string;
  /** Literal headline that replaces the formatted amount, e.g. a deal name. */
  text?: string | undefined;
  /** Keeps the template gallery from inventing a sample amount. */
  noDemo?: boolean | undefined;
}

const DEMO_PRICE = 4999;
const DEMO_VAT_RATE = 15;

const DEMO_HUNDREDTHS: Partial<Record<PriceElement['field'], number>> = {
  oldPrice: 6999,
  saveAmount: 2000,
  unitPrice: 9998,
};

/** Gallery sample amounts, scaled to the currency's minor units. */
function demoAmount(field: PriceElement['field'], settings: ProjectSettings): number {
  const scale = 10 ** (CURRENCIES[settings.currency].minorUnits - 2);
  const price = Math.round(DEMO_PRICE * scale);
  if (field === 'priceExVat' || field === 'vatAmount') {
    const breakdown = vatBreakdown(price, settings.vatRate ?? DEMO_VAT_RATE);
    if (!breakdown) return price;
    return field === 'priceExVat' ? breakdown.exVat : breakdown.vat;
  }
  return Math.round((DEMO_HUNDREDTHS[field] ?? DEMO_PRICE) * scale);
}

function multiBuyAmount(element: PriceElement, product: Product | null): PriceAmount {
  const multiBuy = product?.multiBuy;
  if (!multiBuy) return { minor: null, suffix: '', noDemo: true };
  const arabic = element.style.arabicNumerals === true;
  if (element.field === 'multiBuyUnit') {
    return isValidDealQty(multiBuy.qty)
      ? {
          minor: multiBuyUnitPrice(multiBuy),
          suffix: multiBuyEachSuffix(arabic),
        }
      : { minor: null, suffix: '', noDemo: true };
  }
  if (multiBuy.label) return { minor: null, suffix: '', text: multiBuy.label };
  if (!isValidDealQty(multiBuy.qty)) return { minor: null, suffix: '', noDemo: true };
  const qty = String(multiBuy.qty);
  return {
    minor: multiBuy.price,
    suffix: `/${arabic ? toArabicDigits(qty) : qty}`,
  };
}

function priceAmount(
  element: PriceElement,
  product: Product | null,
  settings: ProjectSettings,
): PriceAmount {
  if (element.field === 'multiBuyPrice' || element.field === 'multiBuyUnit') {
    return multiBuyAmount(element, product);
  }
  if (!product) return { minor: null, suffix: '' };
  const currentPrice = chargedPrice(product, settings);
  switch (element.field) {
    case 'price':
      return { minor: currentPrice, suffix: '' };
    case 'oldPrice':
      return { minor: product.oldPrice ?? null, suffix: '' };
    case 'saveAmount':
      return {
        minor: savingsAmount(product.oldPrice, currentPrice),
        suffix: '',
      };
    case 'priceExVat':
    case 'vatAmount': {
      const breakdown = vatBreakdown(currentPrice, settings.vatRate);
      if (!breakdown) return { minor: null, suffix: '' };
      return {
        minor: element.field === 'priceExVat' ? breakdown.exVat : breakdown.vat,
        suffix: '',
      };
    }
    case 'unitPrice': {
      if (!settings.showUnitPrice) return { minor: null, suffix: '' };
      const resolved = unitPrice({ ...product, price: currentPrice }, settings.unitPriceBasis, {
        arabicNumerals: element.style.arabicNumerals,
      });
      return resolved
        ? { minor: resolved.minor, suffix: resolved.label }
        : { minor: null, suffix: '' };
    }
    case 'pricePerPack': {
      if (!product.unit) return { minor: currentPrice, suffix: '' };
      const arabic = element.style.arabicNumerals === true;
      const unit = UNIT_LABELS[product.unit];
      const qty = product.packQty;
      if (qty === undefined && PACK_SIZE_UNITS.has(product.unit)) {
        return { minor: currentPrice, suffix: '' };
      }
      if (qty === undefined || qty === 1) {
        return {
          minor: currentPrice,
          suffix: `/${arabic ? unit.shortAr : unit.short}`,
        };
      }
      return {
        minor: currentPrice,
        suffix: arabic
          ? `/${toArabicNumeric(String(qty))} ${unit.shortAr}`
          : `/${qty}${unit.short}`,
      };
    }
    default:
      return { minor: null, suffix: '' };
  }
}

/** Latin, Arabic-Indic and Extended Arabic-Indic zeros. */
const ZERO_CENTS = /^[0٠۰]+$/;

function priceRuns(element: PriceElement, ctx: ResolveContext): TextRun[] {
  const style = element.style;
  const { minor, suffix, text, noDemo } = priceAmount(element, ctx.product, ctx.settings);

  const strike = style.strikethrough || element.field === 'oldPrice';
  const runs: TextRun[] = [];
  let raised: TextRun | undefined;
  const push = (value: string, scale: number, riseP: number, role?: TextRun['role']) => {
    if (value !== '') runs.push({ text: value, scale, riseP, strikethrough: strike, role });
  };

  if (text !== undefined) {
    push(printedText(text, style, true), 1, 0);
  } else {
    const sample =
      ctx.preview && minor === null && !noDemo ? demoAmount(element.field, ctx.settings) : minor;
    if (sample === null) return [];

    const parts = splitMoneyParts(sample, ctx.settings.currency, {
      locale: ctx.settings.locale,
      arabicNumerals: style.arabicNumerals,
      display: style.currencyDisplay,
    });
    const symbol = printedText(parts.symbol, style, true);
    const symbolScale = style.centsStyle === 'superscript' ? style.centsScale : 1;
    const symbolRun = () => push(symbol, symbolScale, 0, 'currency');
    // A symbol sits tight against the amount for the price lockup, but a word
    // or an ISO code is read as a word and takes the space formatMoney and the
    // {price} token give it. The gap is a run of its own, so it stays between
    // the two in an LTR or an RTL line.
    const spacedCurrency = style.currencyDisplay === 'word' || style.currencyDisplay === 'code';
    const wordGap = () => {
      if (spacedCurrency) push(' ', symbolScale, 0);
    };

    if (symbol !== '' && style.currencyPosition === 'before') {
      symbolRun();
      wordGap();
    }

    push(parts.whole, 1, 0, 'amount');

    const showCents = !(style.hideZeroCents && ZERO_CENTS.test(parts.cents));
    if (showCents && style.centsStyle === 'inline') {
      push(parts.separator + parts.cents, 1, 0, 'amount');
    } else if (showCents && style.centsStyle === 'superscript' && parts.cents !== '') {
      push(parts.cents, style.centsScale, 0, 'amount');
      raised = runs.at(-1);
    }

    if (symbol !== '' && style.currencyPosition === 'after') {
      wordGap();
      symbolRun();
    }
  }

  if (suffix !== '') {
    push(printedText(suffix, style, true), Math.min(1, style.centsScale + 0.1), 0);
  }
  if (raised) {
    // The cents' figures top out where the whole number's do, in the face the
    // price is drawn in.
    const drawnFont = resolveFontToken(style.fontToken, runs.map((run) => run.text).join(''));
    raised.riseP = style.sizePt * (1 - style.centsScale) * figureHeight(drawnFont);
  }
  return runs;
}

export function resolvePriceElement(
  element: PriceElement,
  ctx: ResolveContext,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  const style = element.style;
  const runs = priceRuns(element, ctx);
  if (runs.length === 0) return [];

  const flatText = runs.map((run) => run.text).join('');
  const fontToken = resolveFontToken(style.fontToken, flatText);
  const padding = element.background?.paddingMm ?? 0;
  const innerWidth = Math.max(1, element.frame.wMm - padding * 2);
  const innerHeight = Math.max(1, element.frame.hMm - padding * 2);

  // Runs inherit the tracking CSS resolves on the whole price, so a scaled
  // run tracks by the price's em rather than its own.
  const { letterSpacing: tracking = 0 } = layoutStyleForText(style, flatText, style.arabicNumerals);
  const runWidth = (sizePt: number) =>
    runs.reduce(
      (total, run) =>
        total +
        measurer.widthMm(run.text, {
          ...specFor(style, run.text, sizePt * run.scale),
          letterSpacing: 0,
        }) +
        (ptToMm(sizePt) * tracking * run.text.length) / 1000,
      0,
    );

  let sizePt = style.sizePt;
  if (style.autoFit !== false) {
    // Enough steps to reach the 4pt floor from any starting size.
    const maxSteps = Math.max(60, Math.ceil(Math.log(4 / style.sizePt) / Math.log(0.96)));
    let guard = 0;
    while (
      guard < maxSteps &&
      sizePt > 4 &&
      (runWidth(sizePt) > innerWidth || ptToMm(sizePt * style.lineHeight) > innerHeight)
    ) {
      sizePt = Math.max(4, sizePt * 0.96);
      guard += 1;
    }
  }

  const scaledRuns = runs.map((run) => ({
    ...run,
    riseP: (run.riseP * sizePt) / style.sizePt,
  }));
  const lines: TextLine[] = [{ runs: scaledRuns, widthMm: runWidth(sizePt) }];

  // Eastern-Arabic prices read right-to-left, so the line is RTL for
  // before/after currency placement to keep its meaning; runOrder.ts still
  // keeps the amount's own digits left to right.
  const layoutStyle = layoutStyleForText(style, flatText, style.arabicNumerals);

  return [
    textPrimitive(
      element.id,
      element.frame,
      lines,
      layoutStyle,
      sizePt,
      fontToken,
      element.opacity ?? 1,
      element.background,
    ),
  ];
}

/**
 * What a text or price element prints for a product, before line breaking
 * and fitting; null for elements that print no text. Preflight reads it to
 * judge digits and scripts without laying anything out.
 */
export function elementPrintedText(
  element: LabelElement,
  product: Product | null,
  settings: ProjectSettings,
): string | null {
  if (element.type === 'text') {
    const ctx = textBindingContext(element, product, settings);
    return printedText(resolveBindings(element.content, ctx), element.style).trim();
  }
  if (element.type === 'price') {
    return priceRuns(element, { product, settings, preview: false })
      .map((run) => run.text)
      .join('');
  }
  return null;
}

/**
 * The alignment and direction a text or price element is drawn with, as the
 * canvas shows it: sample values stand in when no product is bound. Null
 * when the element prints nothing.
 */
export function drawnTextLayout(
  element: TextElement | PriceElement,
  product: Product | null,
  settings: ProjectSettings,
): Pick<TextStyle, 'align' | 'rtl'> | null {
  const preview = product === null;
  if (element.type === 'text') {
    const ctx = textBindingContext(element, product, settings);
    const raw = preview
      ? resolvePreviewBindings(element.content, ctx)
      : resolveBindings(element.content, ctx);
    const text = printedText(raw, element.style).trim();
    if (text === '') return null;
    const { align, rtl } = layoutStyleForText(element.style, text);
    return { align, rtl };
  }
  const runs = priceRuns(element, { product, settings, preview });
  if (runs.length === 0) return null;
  const { align, rtl } = layoutStyleForText(
    element.style,
    runs.map((run) => run.text).join(''),
    element.style.arabicNumerals,
  );
  return { align, rtl };
}
