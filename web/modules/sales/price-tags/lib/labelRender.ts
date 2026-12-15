import type {
  BarcodeElement,
  DropShadow,
  Frame,
  ImageElement,
  LabelData,
  LabelElement,
  LineElement,
  Mm,
  PriceElement,
  Product,
  ProjectSettings,
  QrElement,
  ResolvedLabel,
  ResolvedModulesPrimitive,
  ResolvedPrimitive,
  ResolvedTextPrimitive,
  ShapeElement,
  TextElement,
  TextLine,
  TextRun,
  TextStroke,
  TextStyle,
  UnitOfMeasure,
} from '../types';
import { SYMBOLOGY_LAYOUT } from './barcode';
import { codeSourceValue, encodeElementBarcode } from './codeSource';
import { elementDisplayName, shortName } from './elementNames';
import { encodeQr, qrModuleRects } from './qr';
import { resolveBindings, resolvePreviewBindings, type BindingContext } from './bindings';
import { containsArabic, figureHeight, resolveFontToken, resolveTextDirection } from './fonts';
import {
  CURRENCIES,
  UNIT_LABELS,
  chargedPrice,
  isMarkedDown,
  isValidDealQty,
  multiBuyEachSuffix,
  multiBuyUnitPrice,
  savingsAmount,
  splitMoneyParts,
  toArabicDigits,
  toArabicNumeric,
  unitPrice,
  vatBreakdown,
} from './pricing';
import {
  defaultMeasurer,
  fitText,
  wrapText,
  type MeasureSpec,
  type TextMeasurer,
} from './textMeasure';
import { sanitizePathVertices } from './shapePath';
import { CAPTION_TRACKING_EM } from './textLayout';
import { ptToMm } from './units';
import { isRuleHidden } from './visibility';

export { codeSourceValue } from './codeSource';

export interface RenderOptions {
  settings: ProjectSettings;
  measurer?: TextMeasurer | undefined;
  /** Substitute sample values for tokens that resolve empty (template gallery). */
  preview?: boolean | undefined;
  /**
   * Editor canvas only: still resolve elements a showWhen rule hides so they
   * can be ghosted. Exports never set this.
   */
  keepRuleHidden?: boolean | undefined;
  /** The day date tokens are resolved for; defaults to now. */
  today?: Date | undefined;
}

interface ResolveContext {
  product: Product | null;
  settings: ProjectSettings;
  preview: boolean;
  today?: Date | undefined;
}

function specFor(style: TextStyle, text: string, sizePt = style.sizePt): MeasureSpec {
  return {
    fontToken: resolveFontToken(style.fontToken, text),
    weight: style.weight,
    italic: style.italic ?? false,
    sizePt,
    letterSpacing: style.letterSpacing ?? 0,
  };
}

/**
 * Controls no face draws (XML rejects most of them and jsPDF cuts a line at
 * one), noncharacters and lone surrogates.
 */
const UNPRINTABLE =
  // eslint-disable-next-line no-control-regex -- control characters are exactly what this strips.
  /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f-\u009f\ufffe\uffff]|[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/g;

/**
 * Text as every renderer can draw it, cased as the style asks. Tabs and
 * carriage returns read as the spaces wrapping already made of them; a
 * single-line run, which is never wrapped, reads its line breaks that way too.
 */
function printedText(text: string, style: TextStyle, singleLine = false): string {
  const printable = text
    .replace(/\r\n/g, '\n')
    .replace(singleLine ? /[\t\n\r\u2028\u2029]/g : /[\t\r]/g, ' ')
    .replace(UNPRINTABLE, '');

  const textCase = style.textCase ?? (style.uppercase ? 'uppercase' : 'none');
  switch (textCase) {
    case 'uppercase':
      return printable.toLocaleUpperCase();
    case 'lowercase':
      return printable.toLocaleLowerCase();
    case 'titlecase':
      return printable.replace(
        /(?<![\p{L}\p{M}\p{N}_])\p{L}[\p{L}\p{Mn}'’-]*/gu,
        (txt) => txt.charAt(0).toLocaleUpperCase() + txt.slice(1).toLocaleLowerCase(),
      );
    default:
      return printable;
  }
}

function visibleStroke(stroke: TextStroke | undefined): TextStroke | undefined {
  if (!stroke) return undefined;
  return Number.isFinite(stroke.widthMm) && stroke.widthMm > 0 ? stroke : undefined;
}

function visibleShadow(shadow: DropShadow | undefined): DropShadow | undefined {
  if (!shadow) return undefined;
  const moved = shadow.dxMm !== 0 || shadow.dyMm !== 0 || shadow.blurMm > 0;
  return moved ? shadow : undefined;
}

/**
 * Outline width and shadow offset and blur in step with type autoFit shrank,
 * so the effect keeps its proportion to the glyphs.
 */
function fittedEffects(
  style: TextStyle,
  sizePt: number,
): Pick<ResolvedTextPrimitive, 'stroke' | 'shadow'> {
  const stroke = visibleStroke(style.stroke);
  const shadow = visibleShadow(style.shadow);
  const ratio = sizePt / style.sizePt;
  if (!(ratio > 0 && ratio < 1)) return { stroke, shadow };
  return {
    stroke: stroke && { ...stroke, widthMm: stroke.widthMm * ratio },
    shadow: shadow && {
      ...shadow,
      dxMm: shadow.dxMm * ratio,
      dyMm: shadow.dyMm * ratio,
      blurMm: shadow.blurMm * ratio,
    },
  };
}

/**
 * Whether laid-out text runs past its padded frame: a block taller than the
 * box, or a line wider than it. Autofit only leaves either at its 4 pt floor.
 */
function textOverflows(primitive: ResolvedTextPrimitive): boolean {
  const padding = primitive.background?.paddingMm ?? 0;
  const innerWidth = Math.max(1, primitive.frame.wMm - padding * 2);
  const innerHeight = Math.max(1, primitive.frame.hMm - padding * 2);
  const blockHeight = ptToMm(primitive.lines.length * primitive.sizePt * primitive.lineHeight);
  return (
    blockHeight > innerHeight + 0.01 ||
    primitive.lines.some((line) => line.widthMm > innerWidth + 0.01)
  );
}

function textPrimitive(
  elementId: string,
  frame: Frame,
  lines: TextLine[],
  style: TextStyle,
  sizePt: number,
  fontToken: TextStyle['fontToken'],
  opacity: number,
  background?: TextElement['background'],
): ResolvedTextPrimitive {
  const primitive: ResolvedTextPrimitive = {
    kind: 'text',
    elementId,
    frame,
    lines,
    fontToken,
    weight: style.weight,
    italic: style.italic ?? false,
    sizePt,
    lineHeight: style.lineHeight,
    color: style.color,
    align: style.align,
    valign: style.valign,
    letterSpacing: style.letterSpacing ?? 0,
    rtl: style.rtl ?? false,
    underline: style.underline ?? false,
    opacity,
    background,
    ...fittedEffects(style, sizePt),
  };
  return textOverflows(primitive) ? { ...primitive, overflow: true } : primitive;
}

function layoutStyleForText(style: TextStyle, text: string, forceRtl = false): TextStyle {
  const explicitRtl = forceRtl ? true : style.rtl;
  const rtl = resolveTextDirection(text, explicitRtl) === 'rtl';
  const align = rtl && style.rtl === undefined && style.align === 'left' ? 'right' : style.align;
  // Chrome leaves cursive Arabic untracked, and tracked presentation forms
  // print pulled apart, so text with any Arabic in it is set untracked by the
  // measurer and every renderer alike.
  const letterSpacing = containsArabic(text) ? 0 : style.letterSpacing;
  return { ...style, align, rtl, letterSpacing };
}

function textBindingContext(
  element: TextElement,
  product: Product | null,
  settings: ProjectSettings,
  today?: Date,
): BindingContext {
  return {
    product,
    settings,
    arabicNumerals: element.style.rtl === true || containsArabic(element.content),
    today,
  };
}

function resolveTextElement(
  element: TextElement,
  ctx: ResolveContext,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  const bindingCtx = textBindingContext(element, ctx.product, ctx.settings, ctx.today);
  const raw = ctx.preview
    ? resolvePreviewBindings(element.content, bindingCtx)
    : resolveBindings(element.content, bindingCtx);
  const text = printedText(raw, element.style).trim();
  if (text === '') return [];

  const padding = element.background?.paddingMm ?? 0;
  const innerWidth = Math.max(1, element.frame.wMm - padding * 2);
  const innerHeight = Math.max(1, element.frame.hMm - padding * 2);
  const layoutStyle = layoutStyleForText(element.style, text);
  const fontToken = resolveFontToken(layoutStyle.fontToken, text);
  const baseSpec = specFor(layoutStyle, text);

  const fitted = element.style.autoFit
    ? fitText(text, innerWidth, innerHeight, baseSpec, layoutStyle.lineHeight, measurer)
    : {
        ...wrapText(text, innerWidth, baseSpec, measurer),
        sizePt: baseSpec.sizePt,
        overflow: false,
      };

  const spec = { ...baseSpec, sizePt: fitted.sizePt };
  const lines: TextLine[] = fitted.lines.map((line) => ({
    runs: [
      {
        text: line,
        scale: 1,
        riseP: 0,
        strikethrough: element.style.strikethrough,
      },
    ],
    widthMm: measurer.widthMm(line, spec),
  }));

  return [
    textPrimitive(
      element.id,
      element.frame,
      lines,
      layoutStyle,
      fitted.sizePt,
      fontToken,
      element.opacity ?? 1,
      element.background,
    ),
  ];
}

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

function resolvePriceElement(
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

function starburstPoints(frame: Frame, points: number): Array<{ xMm: Mm; yMm: Mm }> {
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  const rx = frame.wMm / 2;
  const ry = frame.hMm / 2;
  const inner = 0.62;
  const total = Math.max(5, points) * 2;
  const result: Array<{ xMm: Mm; yMm: Mm }> = [];
  for (let i = 0; i < total; i += 1) {
    const angle = (Math.PI * 2 * i) / total - Math.PI / 2;
    const scale = i % 2 === 0 ? 1 : inner;
    result.push({
      xMm: cx + Math.cos(angle) * rx * scale,
      yMm: cy + Math.sin(angle) * ry * scale,
    });
  }
  return result;
}

function ribbonPoints(frame: Frame): Array<{ xMm: Mm; yMm: Mm }> {
  const notch = Math.min(frame.wMm * 0.12, frame.hMm / 2);
  const { xMm: x, yMm: y, wMm: w, hMm: h } = frame;
  return [
    { xMm: x, yMm: y },
    { xMm: x + w, yMm: y },
    { xMm: x + w - notch, yMm: y + h / 2 },
    { xMm: x + w, yMm: y + h },
    { xMm: x, yMm: y + h },
    { xMm: x + notch, yMm: y + h / 2 },
  ];
}

/**
 * The outline a polygon shape draws, in label millimetres before rotation;
 * null for shapes drawn as an ellipse or a rectangle.
 */
export function shapeOutlinePoints(element: ShapeElement): Array<{ xMm: Mm; yMm: Mm }> | null {
  const { frame } = element;
  const { xMm: x, yMm: y, wMm: w, hMm: h } = frame;
  switch (element.shape) {
    case 'path': {
      const vertices = sanitizePathVertices(element.vertices);
      if (!vertices) return null;
      return vertices.map((vertex) => ({
        xMm: frame.xMm + vertex.x * frame.wMm,
        yMm: frame.yMm + vertex.y * frame.hMm,
      }));
    }
    case 'starburst':
      return starburstPoints(frame, element.points ?? 12);
    case 'ribbon':
      return ribbonPoints(frame);
    case 'triangle':
      return [
        { xMm: x + w / 2, yMm: y },
        { xMm: x + w, yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    case 'hexagon':
      return [
        { xMm: x + w * 0.25, yMm: y },
        { xMm: x + w * 0.75, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.75, yMm: y + h },
        { xMm: x + w * 0.25, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'octagon':
      return [
        { xMm: x + w * 0.3, yMm: y },
        { xMm: x + w * 0.7, yMm: y },
        { xMm: x + w, yMm: y + h * 0.3 },
        { xMm: x + w, yMm: y + h * 0.7 },
        { xMm: x + w * 0.7, yMm: y + h },
        { xMm: x + w * 0.3, yMm: y + h },
        { xMm: x, yMm: y + h * 0.7 },
        { xMm: x, yMm: y + h * 0.3 },
      ];
    case 'pentagon':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.4 },
        { xMm: x + w * 0.8, yMm: y + h },
        { xMm: x + w * 0.2, yMm: y + h },
        { xMm: x, yMm: y + h * 0.4 },
      ];
    case 'chevron':
      return [
        { xMm: x, yMm: y },
        { xMm: x + w * 0.75, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.75, yMm: y + h },
        { xMm: x, yMm: y + h },
        { xMm: x + w * 0.25, yMm: y + h * 0.5 },
      ];
    case 'star':
      return starburstPoints(frame, 5);
    case 'diamond':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'rhombus':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'kite':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.35 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.35 },
      ];
    case 'cross': {
      const arm = 0.3;
      return [
        { xMm: x + w * arm, yMm: y },
        { xMm: x + w * (1 - arm), yMm: y },
        { xMm: x + w * (1 - arm), yMm: y + h * arm },
        { xMm: x + w, yMm: y + h * arm },
        { xMm: x + w, yMm: y + h * (1 - arm) },
        { xMm: x + w * (1 - arm), yMm: y + h * (1 - arm) },
        { xMm: x + w * (1 - arm), yMm: y + h },
        { xMm: x + w * arm, yMm: y + h },
        { xMm: x + w * arm, yMm: y + h * (1 - arm) },
        { xMm: x, yMm: y + h * (1 - arm) },
        { xMm: x, yMm: y + h * arm },
        { xMm: x + w * arm, yMm: y + h * arm },
      ];
    }
    case 'arrow-right': {
      const shaft = 0.25;
      return [
        { xMm: x, yMm: y + h * shaft },
        { xMm: x + w * 0.6, yMm: y + h * shaft },
        { xMm: x + w * 0.6, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.6, yMm: y + h },
        { xMm: x + w * 0.6, yMm: y + h * (1 - shaft) },
        { xMm: x, yMm: y + h * (1 - shaft) },
      ];
    }
    case 'arrow-left': {
      const shaft = 0.25;
      return [
        { xMm: x + w, yMm: y + h * shaft },
        { xMm: x + w * 0.4, yMm: y + h * shaft },
        { xMm: x + w * 0.4, yMm: y },
        { xMm: x, yMm: y + h * 0.5 },
        { xMm: x + w * 0.4, yMm: y + h },
        { xMm: x + w * 0.4, yMm: y + h * (1 - shaft) },
        { xMm: x + w, yMm: y + h * (1 - shaft) },
      ];
    }
    case 'arrow-up': {
      const shaft = 0.25;
      return [
        { xMm: x + w * shaft, yMm: y + h },
        { xMm: x + w * shaft, yMm: y + h * 0.4 },
        { xMm: x, yMm: y + h * 0.4 },
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.4 },
        { xMm: x + w * (1 - shaft), yMm: y + h * 0.4 },
        { xMm: x + w * (1 - shaft), yMm: y + h },
      ];
    }
    case 'arrow-down': {
      const shaft = 0.25;
      return [
        { xMm: x + w * shaft, yMm: y },
        { xMm: x + w * (1 - shaft), yMm: y },
        { xMm: x + w * (1 - shaft), yMm: y + h * 0.6 },
        { xMm: x + w, yMm: y + h * 0.6 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.6 },
        { xMm: x + w * shaft, yMm: y + h * 0.6 },
      ];
    }
    case 'parallelogram': {
      const skew = 0.2;
      return [
        { xMm: x + w * skew, yMm: y },
        { xMm: x + w, yMm: y },
        { xMm: x + w * (1 - skew), yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    }
    case 'trapezoid': {
      const inset = 0.2;
      return [
        { xMm: x + w * inset, yMm: y },
        { xMm: x + w * (1 - inset), yMm: y },
        { xMm: x + w, yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    }
    case 'heart': {
      // Heart drawn as 28-point polygon approximating Bézier curves
      const cx = x + w / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      const steps = 28;
      for (let i = 0; i <= steps; i++) {
        const t = (i / steps) * Math.PI * 2;
        // Parametric heart curve scaled to frame
        const hx = 16 * Math.sin(t) ** 3;
        const hy = -(
          13 * Math.cos(t) -
          5 * Math.cos(2 * t) -
          2 * Math.cos(3 * t) -
          Math.cos(4 * t)
        );
        pts.push({
          xMm: cx + (hx / 17) * (w / 2),
          yMm: y + h * 0.08 + ((hy + 14) / 30) * h * 0.88,
        });
      }
      return pts;
    }
    case 'cloud': {
      // Cloud approximated by scalloped polygon (20 pts)
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      // Bottom flat
      pts.push({ xMm: x + w * 0.2, yMm: y + h * 0.82 });
      pts.push({ xMm: x + w * 0.8, yMm: y + h * 0.82 });
      // Right bumps
      pts.push({ xMm: x + w * 0.92, yMm: y + h * 0.78 });
      pts.push({ xMm: x + w * 0.98, yMm: y + h * 0.65 });
      pts.push({ xMm: x + w * 0.95, yMm: y + h * 0.52 });
      pts.push({ xMm: x + w * 0.88, yMm: y + h * 0.42 });
      // Top bumps
      pts.push({ xMm: x + w * 0.88, yMm: y + h * 0.33 });
      pts.push({ xMm: x + w * 0.82, yMm: y + h * 0.22 });
      pts.push({ xMm: x + w * 0.72, yMm: y + h * 0.16 });
      pts.push({ xMm: x + w * 0.6, yMm: y + h * 0.18 });
      pts.push({ xMm: x + w * 0.5, yMm: y + h * 0.14 });
      pts.push({ xMm: x + w * 0.4, yMm: y + h * 0.18 });
      pts.push({ xMm: x + w * 0.28, yMm: y + h * 0.16 });
      pts.push({ xMm: x + w * 0.18, yMm: y + h * 0.22 });
      // Left bumps
      pts.push({ xMm: x + w * 0.12, yMm: y + h * 0.33 });
      pts.push({ xMm: x + w * 0.08, yMm: y + h * 0.44 });
      pts.push({ xMm: x + w * 0.05, yMm: y + h * 0.56 });
      pts.push({ xMm: x + w * 0.08, yMm: y + h * 0.68 });
      pts.push({ xMm: x + w * 0.12, yMm: y + h * 0.76 });
      return pts;
    }
    case 'speech-bubble': {
      // Rounded rectangle with a tail pointing down-left
      const r = Math.min(w, h) * 0.12;
      const tailW = w * 0.12;
      const tailX = x + w * 0.2;
      const bodyH = h * 0.78;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      // Top edge (left to right)
      pts.push({ xMm: x + r, yMm: y });
      pts.push({ xMm: x + w - r, yMm: y });
      // Top-right corner
      pts.push({ xMm: x + w, yMm: y + r });
      // Right edge
      pts.push({ xMm: x + w, yMm: y + bodyH - r });
      // Bottom-right corner
      pts.push({ xMm: x + w - r, yMm: y + bodyH });
      // Bottom edge to tail
      pts.push({ xMm: tailX + tailW, yMm: y + bodyH });
      // Tail
      pts.push({ xMm: tailX - w * 0.05, yMm: y + h });
      pts.push({ xMm: tailX, yMm: y + bodyH });
      // Bottom-left
      pts.push({ xMm: x + r, yMm: y + bodyH });
      pts.push({ xMm: x, yMm: y + bodyH - r });
      // Left edge
      pts.push({ xMm: x, yMm: y + r });
      // Top-left corner
      pts.push({ xMm: x + r, yMm: y });
      return pts;
    }
    case 'callout': {
      // Rectangular callout with bottom-centre pointer
      const ptrW = w * 0.1;
      const ptrH = h * 0.2;
      const bodyH = h - ptrH;
      return [
        { xMm: x, yMm: y },
        { xMm: x + w, yMm: y },
        { xMm: x + w, yMm: y + bodyH },
        { xMm: x + w * 0.55, yMm: y + bodyH },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x + w * 0.5 - ptrW, yMm: y + bodyH },
        { xMm: x, yMm: y + bodyH },
      ];
    }
    case 'semicircle': {
      // Top semicircle approximated with 20 polygon points
      const cx = x + w / 2;
      const cy = y + h;
      const rx = w / 2;
      const ry = h;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      const segments = 20;
      for (let i = 0; i <= segments; i++) {
        const angle = Math.PI + (Math.PI * i) / segments;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    case 'decagon': {
      const cx = x + w / 2;
      const cy = y + h / 2;
      const rx = w / 2;
      const ry = h / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      for (let i = 0; i < 10; i++) {
        const angle = (Math.PI * 2 * i) / 10 - Math.PI / 2;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    case 'heptagon': {
      const cx = x + w / 2;
      const cy = y + h / 2;
      const rx = w / 2;
      const ry = h / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      for (let i = 0; i < 7; i++) {
        const angle = (Math.PI * 2 * i) / 7 - Math.PI / 2;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    default:
      return null;
  }
}

function resolveShapeElement(element: ShapeElement): ResolvedPrimitive[] {
  const opacity = element.opacity ?? 1;
  const paint = {
    fill: element.fill,
    gradient: element.gradient,
    stroke: element.stroke,
    shadow: visibleShadow(element.shadow),
    opacity,
  };
  // Pill: a fully rounded rectangle (capsule)
  if (element.shape === 'pill') {
    return [
      {
        kind: 'rect',
        elementId: element.id,
        frame: element.frame,
        radiusMm: Math.min(element.frame.wMm, element.frame.hMm) / 2,
        ...paint,
      },
    ];
  }
  // Ring: an ellipse drawn as stroke only (fill transparent)
  if (element.shape === 'ring') {
    return [
      {
        kind: 'ellipse',
        elementId: element.id,
        frame: element.frame,
        ...paint,
        fill: undefined,
        stroke: element.stroke ?? {
          color: element.fill,
          widthMm: Math.min(element.frame.wMm, element.frame.hMm) * 0.1,
          dash: 'solid',
        },
      },
    ];
  }
  const points = shapeOutlinePoints(element);
  if (points) {
    return [
      {
        kind: 'polygon',
        elementId: element.id,
        frame: element.frame,
        points,
        ...paint,
      },
    ];
  }
  if (element.shape === 'ellipse') {
    return [
      {
        kind: 'ellipse',
        elementId: element.id,
        frame: element.frame,
        ...paint,
      },
    ];
  }
  return [
    {
      kind: 'rect',
      elementId: element.id,
      frame: element.frame,
      radiusMm: element.radiusMm ?? 0,
      ...paint,
    },
  ];
}

function resolveLineElement(element: LineElement): ResolvedPrimitive[] {
  const { xMm, yMm, wMm, hMm } = element.frame;
  const horizontal = element.orientation === 'horizontal';
  return [
    {
      kind: 'line',
      elementId: element.id,
      frame: element.frame,
      x1Mm: horizontal ? xMm : xMm + wMm / 2,
      y1Mm: horizontal ? yMm + hMm / 2 : yMm,
      x2Mm: horizontal ? xMm + wMm : xMm + wMm / 2,
      y2Mm: horizontal ? yMm + hMm / 2 : yMm + hMm,
      stroke: element.stroke,
      opacity: element.opacity ?? 1,
    },
  ];
}

function resolveImageElement(element: ImageElement, product: Product | null): ResolvedPrimitive[] {
  return [
    {
      kind: 'image',
      elementId: element.id,
      frame: element.frame,
      src: element.src || product?.imageSrc || '',
      fit: element.fit,
      radiusMm: element.radiusMm ?? 0,
      opacity: element.opacity ?? 1,
      adjust: element.adjust,
    },
  ];
}

/** The smallest barcode caption drawn; digits that need less are left out. */
export const MIN_CAPTION_PT = 4;

/**
 * The caption size that keeps `text` under the bars: the size the caption's
 * height allows, shrunk to the barcode's width, or null below the floor.
 */
export function barcodeCaptionSize(
  text: string,
  heightSizePt: number,
  widthMm: Mm,
  measurer: TextMeasurer,
): number | null {
  const width = measurer.widthMm(text, {
    fontToken: 'inter',
    weight: 400,
    italic: false,
    sizePt: heightSizePt,
    letterSpacing: CAPTION_TRACKING_EM * 1000,
  });
  const sizePt =
    width > widthMm && width > 0
      ? Math.floor(heightSizePt * (widthMm / width) * 100) / 100
      : heightSizePt;
  return sizePt >= MIN_CAPTION_PT ? sizePt : null;
}

function resolveBarcodeElement(
  element: BarcodeElement,
  product: Product | null,
  preview: boolean,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  const raw = codeSourceValue(element.source, element.literal, product);
  const value = raw || (preview ? fallbackBarcode(element.symbology) : '');
  const opacity = element.opacity ?? 1;

  const empty: ResolvedModulesPrimitive = {
    kind: 'modules',
    elementId: element.id,
    frame: element.frame,
    rects: [],
    color: element.color,
    background: element.background,
    opacity,
    error: 'No barcode value',
  };
  if (!value) return [empty];

  const { pattern, error } = encodeElementBarcode(element, value);
  if (!pattern) return [{ ...empty, error: error ?? 'Invalid barcode' }];

  const layout = SYMBOLOGY_LAYOUT[element.symbology];
  const quietLeft = element.quietZone ? layout.quietLeft : 0;
  const quietRight = element.quietZone ? layout.quietRight : 0;
  const totalModules = pattern.totalModules + quietLeft + quietRight;
  const moduleWidth = element.frame.wMm / totalModules;
  const captionHeight = element.showText ? Math.min(element.frame.hMm * 0.24, 4) : 0;
  const barHeight = Math.max(1, element.frame.hMm - captionHeight);
  const bearerMm = Math.min(layout.bearer * moduleWidth, barHeight / 4);

  const rects = pattern.bars.map((bar) => ({
    xMm: element.frame.xMm + (bar.start + quietLeft) * moduleWidth,
    yMm: element.frame.yMm + bearerMm,
    wMm: bar.width * moduleWidth,
    hMm: barHeight - bearerMm * 2,
  }));
  if (bearerMm > 0) {
    for (const yMm of [0, barHeight - bearerMm]) {
      rects.push({
        xMm: element.frame.xMm,
        yMm: element.frame.yMm + yMm,
        wMm: element.frame.wMm,
        hMm: bearerMm,
      });
    }
  }

  // The digits never run past the bars: they shrink to the barcode's width,
  // and are left out (with a warning) where that would make them unreadable.
  const captionPt = element.showText
    ? barcodeCaptionSize(
        pattern.text,
        Math.max(MIN_CAPTION_PT, captionHeight * 2.4),
        element.frame.wMm,
        measurer,
      )
    : null;

  return [
    {
      kind: 'modules',
      elementId: element.id,
      frame: element.frame,
      rects,
      color: element.color,
      background: element.background,
      opacity,
      caption:
        captionPt !== null
          ? {
              text: pattern.text,
              yMm: element.frame.yMm + barHeight,
              sizePt: captionPt,
              fontToken: 'inter',
            }
          : undefined,
      ...(element.showText && captionPt === null ? { captionHidden: true as const } : {}),
    },
  ];
}

function fallbackBarcode(symbology: BarcodeElement['symbology']): string {
  switch (symbology) {
    case 'EAN8':
      return '96385074';
    case 'UPC':
      return '036000291452';
    case 'CODE128':
      return 'PRICETAG-1042';
    case 'CODE39':
      return 'SKU1042';
    case 'ITF14':
      return '10614141543219';
    default:
      return '6221031492105';
  }
}

function resolveQrElement(
  element: QrElement,
  product: Product | null,
  preview: boolean,
): ResolvedPrimitive[] {
  const raw = codeSourceValue(element.source, element.literal, product);
  const value = raw || (preview ? 'https://linearbits.com' : '');
  const base: ResolvedModulesPrimitive = {
    kind: 'modules',
    elementId: element.id,
    frame: element.frame,
    rects: [],
    color: element.color,
    background: element.background,
    opacity: element.opacity ?? 1,
  };
  if (!value) return [{ ...base, error: 'No QR value' }];

  const { matrix, error } = encodeQr(value, element.ecLevel);
  if (!matrix) return [{ ...base, error: error ?? 'Invalid QR value' }];

  const rects = qrModuleRects(matrix, element.frame.wMm, element.frame.hMm, element.margin).map(
    (rect) => ({
      xMm: element.frame.xMm + rect.xMm,
      yMm: element.frame.yMm + rect.yMm,
      wMm: rect.wMm,
      hMm: rect.hMm,
    }),
  );

  return [{ ...base, rects }];
}

/** Ink for the editor's stand-in box; the ghost layer fades both to a wash. */
const GHOST_OUTLINE = '#6c7789';
const GHOST_FILL = '#aeb8c6';

/**
 * A rule-hidden element often prints nothing for the bound product — an empty
 * was price, a date the product lacks — and would leave the canvas with no
 * ghost to see or grab. This washed, dashed box stands in for it in edit mode
 * only: exports never ask to keep rule-hidden elements.
 */
function ghostPlaceholder(element: LabelElement): ResolvedPrimitive {
  return {
    kind: 'rect',
    elementId: element.id,
    frame: element.frame,
    radiusMm: 0.6,
    opacity: 1,
    fill: GHOST_FILL,
    stroke: { color: GHOST_OUTLINE, widthMm: 0.25, dash: 'dashed' },
  };
}

function resolveElement(
  element: LabelElement,
  ctx: ResolveContext,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  if (element.hidden) return [];
  switch (element.type) {
    case 'text':
      return resolveTextElement(element, ctx, measurer);
    case 'price':
      return resolvePriceElement(element, ctx, measurer);
    case 'shape':
      return resolveShapeElement(element);
    case 'line':
      return resolveLineElement(element);
    case 'image':
      return resolveImageElement(element, ctx.product);
    case 'barcode':
      return resolveBarcodeElement(element, ctx.product, ctx.preview, measurer);
    case 'qrcode':
      return resolveQrElement(element, ctx.product, ctx.preview);
    default:
      return [];
  }
}

export function resolveLabel(
  label: LabelData,
  product: Product | null,
  options: RenderOptions,
): ResolvedLabel {
  const measurer = options.measurer ?? defaultMeasurer();
  const ctx: ResolveContext = {
    product,
    settings: options.settings,
    preview: options.preview ?? false,
    today: options.today,
  };
  const primitives: ResolvedPrimitive[] = [];
  const warnings: string[] = [];
  const ruleHiddenIds: string[] = [];

  for (const element of label.elements) {
    const ruleHidden = isRuleHidden(element, product, options.settings, ctx.preview);
    if (ruleHidden) {
      ruleHiddenIds.push(element.id);
      if (!options.keepRuleHidden) continue;
    }
    const resolved = resolveElement(element, ctx, measurer);
    if (ruleHidden && resolved.length === 0 && !element.hidden) {
      primitives.push(ghostPlaceholder(element));
      continue;
    }
    for (const primitive of resolved) {
      if (primitive.kind === 'modules' && primitive.error && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: ${primitive.error}`);
      }
      if (primitive.kind === 'modules' && primitive.captionHidden && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: Digits don’t fit under the barcode`);
      }
      if (primitive.kind === 'text' && primitive.overflow && !ruleHidden) {
        warnings.push(`${elementDisplayName(element)}: Text doesn’t fit its box`);
      }
      primitives.push(primitive);
    }
  }

  if (
    product &&
    product.oldPrice !== undefined &&
    !isMarkedDown(product.oldPrice, chargedPrice(product, options.settings))
  ) {
    warnings.push(
      `${shortName(product.name) || 'Untitled product'}: the was price is not higher than the price.`,
    );
  }

  return {
    widthMm: label.size.widthMm,
    heightMm: label.size.heightMm,
    background: label.background,
    primitives,
    punchHole: label.punchHole,
    foldLine: label.foldLine,
    warnings,
    ...(ruleHiddenIds.length > 0 ? { ruleHiddenIds } : {}),
  };
}
