import type {
  DropShadow,
  Frame,
  Product,
  ProjectSettings,
  ResolvedPrimitive,
  ResolvedTextPrimitive,
  TextElement,
  TextLine,
  TextStroke,
  TextStyle,
} from '../../types';
import { resolveBindings, resolvePreviewBindings, type BindingContext } from '../bindings';
import { containsArabic, resolveFontToken, resolveTextDirection } from '../fonts';
import { fitText, wrapText, type MeasureSpec, type TextMeasurer } from '../textMeasure';
import { ptToMm } from '../units';

export interface ResolveContext {
  product: Product | null;
  settings: ProjectSettings;
  preview: boolean;
  today?: Date | undefined;
}

export function specFor(style: TextStyle, text: string, sizePt = style.sizePt): MeasureSpec {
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
export function printedText(text: string, style: TextStyle, singleLine = false): string {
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

export function visibleShadow(shadow: DropShadow | undefined): DropShadow | undefined {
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

export function textPrimitive(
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

export function layoutStyleForText(style: TextStyle, text: string, forceRtl = false): TextStyle {
  const explicitRtl = forceRtl ? true : style.rtl;
  const rtl = resolveTextDirection(text, explicitRtl) === 'rtl';
  const align = rtl && style.rtl === undefined && style.align === 'left' ? 'right' : style.align;
  // Chrome leaves cursive Arabic untracked, and tracked presentation forms
  // print pulled apart, so text with any Arabic in it is set untracked by the
  // measurer and every renderer alike.
  const letterSpacing = containsArabic(text) ? 0 : style.letterSpacing;
  return { ...style, align, rtl, letterSpacing };
}

export function textBindingContext(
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

export function resolveTextElement(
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
