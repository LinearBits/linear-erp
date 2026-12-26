import type {
  BarcodeElement,
  FontToken,
  Frame,
  HAlign,
  ImageElement,
  LabelElement,
  LineElement,
  PriceField,
  PriceStyle,
  QrElement,
  Stroke,
  Symbology,
  TextStyle,
  VAlign,
} from '../lib/types';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE, makeId } from '../lib/elementFactory';
import { sanitizeShapeGeometry } from '../lib/shapePath';
import { normalizeShowWhen } from '../lib/visibility';

export type Loose = Record<string, unknown>;

export function asString(value: unknown, fallback: string): string {
  return typeof value === 'string' && value !== '' ? value : fallback;
}

export const isFiniteNum = (value: unknown): value is number => Number.isFinite(value);

export function isRecord(value: unknown): value is Loose {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

export function record(value: unknown): Loose {
  return isRecord(value) ? value : {};
}

export const isBool = (value: unknown): value is boolean => typeof value === 'boolean';
export const isString = (value: unknown): value is string => typeof value === 'string';
export const isColor = (value: unknown): value is string =>
  typeof value === 'string' && value.trim() !== '';

export function isMember<T extends string>(options: Record<T, true>, value: unknown): value is T {
  return typeof value === 'string' && Object.hasOwn(options, value);
}

export function member<T extends string>(options: Record<T, true>, value: unknown, fallback: T): T {
  return isMember(options, value) ? value : fallback;
}

/** Drops an optional field that is present but unusable. */
export function keepIf(target: Loose, key: string, valid: (value: unknown) => boolean): void {
  if (key in target && !valid(target[key])) delete target[key];
}

export function finiteOr(value: unknown, fallback: number, min = 0, max = 2_000) {
  return isFiniteNum(value) ? Math.min(max, Math.max(min, value)) : fallback;
}

const ELEMENT_TYPES = new Set(['text', 'price', 'barcode', 'qrcode', 'image', 'shape', 'line']);

const MIN_SIZE_PT = 1;
const MAX_SIZE_PT = 2_000;

const FONT_TOKENS: Record<FontToken, true> = {
  inter: true,
  archivo: true,
  oswald: true,
  cairo: true,
};
export const H_ALIGNS: Record<HAlign, true> = {
  left: true,
  center: true,
  right: true,
};
const V_ALIGNS: Record<VAlign, true> = {
  top: true,
  middle: true,
  bottom: true,
};
const TEXT_FLAGS = ['uppercase', 'italic', 'strikethrough', 'underline', 'rtl', 'autoFit'];
const PRICE_FIELDS: Record<PriceField, true> = {
  price: true,
  oldPrice: true,
  unitPrice: true,
  saveAmount: true,
  pricePerPack: true,
  multiBuyPrice: true,
  multiBuyUnit: true,
  priceExVat: true,
  vatAmount: true,
};
const CURRENCY_DISPLAYS: Record<PriceStyle['currencyDisplay'], true> = {
  symbol: true,
  code: true,
  word: true,
  none: true,
};
const CURRENCY_POSITIONS: Record<PriceStyle['currencyPosition'], true> = {
  before: true,
  after: true,
};
const CENTS_STYLES: Record<PriceStyle['centsStyle'], true> = {
  inline: true,
  superscript: true,
  hidden: true,
};
const SYMBOLOGIES: Record<Symbology, true> = {
  EAN13: true,
  EAN8: true,
  UPC: true,
  CODE128: true,
  CODE39: true,
  ITF14: true,
};
const CODE_SOURCES: Record<BarcodeElement['source'], true> = {
  barcode: true,
  sku: true,
  literal: true,
};
const EC_LEVELS: Record<QrElement['ecLevel'], true> = {
  L: true,
  M: true,
  Q: true,
  H: true,
};
const IMAGE_FITS: Record<ImageElement['fit'], true> = {
  contain: true,
  cover: true,
  fill: true,
};
const ORIENTATIONS: Record<LineElement['orientation'], true> = {
  horizontal: true,
  vertical: true,
};
const DASHES: Record<NonNullable<Stroke['dash']>, true> = {
  solid: true,
  dashed: true,
  dotted: true,
};

function validStroke(value: unknown): boolean {
  const stroke = record(value);
  return (
    isColor(stroke.color) &&
    isFiniteNum(stroke.widthMm) &&
    stroke.widthMm >= 0 &&
    (stroke.dash === undefined || isMember(DASHES, stroke.dash))
  );
}

function validShadow(value: unknown): boolean {
  const shadow = record(value);
  return (
    isFiniteNum(shadow.dxMm) &&
    isFiniteNum(shadow.dyMm) &&
    isFiniteNum(shadow.blurMm) &&
    isColor(shadow.color)
  );
}

export function validGradient(value: unknown): boolean {
  const gradient = record(value);
  return isColor(gradient.from) && isColor(gradient.to) && isFiniteNum(gradient.angleDeg);
}

function validBoxBackground(value: unknown): boolean {
  const box = record(value);
  return isColor(box.fill) && isFiniteNum(box.radiusMm) && isFiniteNum(box.paddingMm);
}

function validAdjust(value: unknown): boolean {
  const adjust = record(value);
  return (
    isFiniteNum(adjust.brightness) &&
    isFiniteNum(adjust.contrast) &&
    isFiniteNum(adjust.saturation) &&
    isFiniteNum(adjust.grayscale) &&
    (adjust.flipH === undefined || isBool(adjust.flipH)) &&
    (adjust.flipV === undefined || isBool(adjust.flipV))
  );
}

function repairStroke(value: unknown): Stroke {
  const stroke: Loose = { ...record(value) };
  stroke.color = isColor(stroke.color) ? stroke.color : '#111418';
  stroke.widthMm = isFiniteNum(stroke.widthMm) && stroke.widthMm >= 0 ? stroke.widthMm : 0.4;
  keepIf(stroke, 'dash', (dash) => isMember(DASHES, dash));
  return stroke as unknown as Stroke;
}

function normalizeTextStyle(raw: unknown, defaults: TextStyle): Loose {
  if (!isRecord(raw)) return { ...defaults };
  const style: Loose = { ...raw };
  style.fontToken = member(FONT_TOKENS, style.fontToken, defaults.fontToken);
  style.sizePt =
    isFiniteNum(style.sizePt) && style.sizePt > 0
      ? Math.min(MAX_SIZE_PT, Math.max(MIN_SIZE_PT, style.sizePt))
      : defaults.sizePt;
  style.weight =
    style.weight === 400 || style.weight === 700
      ? style.weight
      : isFiniteNum(style.weight)
        ? style.weight >= 550
          ? 700
          : 400
        : defaults.weight;
  style.color = isColor(style.color) ? style.color : defaults.color;
  style.align = member(H_ALIGNS, style.align, defaults.align);
  style.valign = member(V_ALIGNS, style.valign, defaults.valign);
  style.lineHeight =
    isFiniteNum(style.lineHeight) && style.lineHeight > 0
      ? Math.min(5, Math.max(0.5, style.lineHeight))
      : defaults.lineHeight;
  for (const flag of TEXT_FLAGS) keepIf(style, flag, isBool);
  keepIf(
    style,
    'textCase',
    (tc) => tc === 'none' || tc === 'uppercase' || tc === 'lowercase' || tc === 'titlecase',
  );
  keepIf(style, 'letterSpacing', isFiniteNum);
  keepIf(style, 'stroke', validStroke);
  keepIf(style, 'shadow', validShadow);
  return style;
}

function normalizePriceStyle(raw: unknown): Loose {
  const defaults = DEFAULT_PRICE_STYLE;
  const style = normalizeTextStyle(raw, defaults);
  style.currencyDisplay = member(
    CURRENCY_DISPLAYS,
    style.currencyDisplay,
    defaults.currencyDisplay,
  );
  style.currencyPosition = member(
    CURRENCY_POSITIONS,
    style.currencyPosition,
    defaults.currencyPosition,
  );
  style.centsStyle = member(CENTS_STYLES, style.centsStyle, defaults.centsStyle);
  style.centsScale = finiteOr(style.centsScale, defaults.centsScale, 0.2, 1);
  keepIf(style, 'hideZeroCents', isBool);
  keepIf(style, 'arabicNumerals', isBool);
  return style;
}

function textContent(value: unknown): string {
  if (typeof value === 'string') return value;
  return typeof value === 'number' || typeof value === 'boolean' ? String(value) : '';
}

/** Null when the element could not be placed: w/h must be positive. */
function normalizeFrame(raw: unknown): Frame | null {
  if (!isRecord(raw)) return null;
  const { xMm, yMm, wMm, hMm } = raw;
  if (!isFiniteNum(xMm) || !isFiniteNum(yMm)) return null;
  if (!isFiniteNum(wMm) || !isFiniteNum(hMm) || wMm <= 0 || hMm <= 0) return null;
  const frame: Loose = { ...raw };
  keepIf(frame, 'rotationDeg', isFiniteNum);
  return frame as unknown as Frame;
}

/**
 * Repairs one stored element so every renderer can trust its shape: missing
 * or invalid fields fall back to the element factory's defaults, and valid
 * values (plus any unknown extras) pass through untouched.
 */
function normalizeElement(raw: unknown): LabelElement | null {
  if (!isRecord(raw)) return null;
  const type = raw.type;
  if (typeof type !== 'string' || !ELEMENT_TYPES.has(type)) return null;
  const frame = normalizeFrame(raw.frame);
  if (!frame) return null;

  const element: Loose = { ...raw, frame };
  if (!isString(element.id) || element.id === '') element.id = makeId(type);
  keepIf(element, 'locked', isBool);
  keepIf(element, 'hidden', isBool);
  keepIf(element, 'lockAspect', isBool);
  keepIf(element, 'name', isString);
  if ('showWhen' in element) {
    const rule = normalizeShowWhen(element.showWhen);
    if (rule) element.showWhen = rule;
    else delete element.showWhen;
  }
  if ('opacity' in element) {
    if (isFiniteNum(element.opacity)) element.opacity = Math.min(1, Math.max(0, element.opacity));
    else delete element.opacity;
  }

  switch (type) {
    case 'text':
      element.content = textContent(element.content);
      element.style = normalizeTextStyle(element.style, DEFAULT_TEXT_STYLE);
      keepIf(element, 'background', validBoxBackground);
      break;
    case 'price':
      element.field = member(PRICE_FIELDS, element.field, 'price');
      element.style = normalizePriceStyle(element.style);
      keepIf(element, 'background', validBoxBackground);
      break;
    case 'barcode':
    case 'qrcode':
      element.source = member(
        CODE_SOURCES,
        element.source,
        type === 'barcode' ? 'barcode' : 'literal',
      );
      keepIf(element, 'literal', isString);
      element.color = isColor(element.color) ? element.color : '#000000';
      element.background = isColor(element.background) ? element.background : '#ffffff';
      if (type === 'barcode') {
        element.symbology = member(SYMBOLOGIES, element.symbology, 'EAN13');
        element.showText = isBool(element.showText) ? element.showText : true;
        element.quietZone = isBool(element.quietZone) ? element.quietZone : true;
      } else {
        element.ecLevel = member(EC_LEVELS, element.ecLevel, 'M');
        element.margin = finiteOr(element.margin, 4, 0, 20);
      }
      break;
    case 'image':
      element.src = isString(element.src) ? element.src : '';
      element.fit = member(IMAGE_FITS, element.fit, 'contain');
      keepIf(element, 'radiusMm', isFiniteNum);
      keepIf(element, 'adjust', validAdjust);
      break;
    case 'line':
      element.stroke = repairStroke(element.stroke);
      element.orientation = member(ORIENTATIONS, element.orientation, 'horizontal');
      break;
    default:
      element.fill = isColor(element.fill) ? element.fill : 'transparent';
      keepIf(element, 'gradient', validGradient);
      keepIf(element, 'stroke', validStroke);
      keepIf(element, 'shadow', validShadow);
      keepIf(element, 'radiusMm', isFiniteNum);
      if ('points' in element) {
        if (isFiniteNum(element.points))
          element.points = Math.min(100, Math.max(3, element.points));
        else delete element.points;
      }
  }
  return sanitizeShapeGeometry(element) as unknown as LabelElement;
}

export function normalizeElements(raw: unknown): LabelElement[] {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const elements: LabelElement[] = [];
  for (const entry of raw) {
    const element = normalizeElement(entry);
    if (!element) continue;
    if (seen.has(element.id)) element.id = makeId(element.type);
    seen.add(element.id);
    elements.push(element);
  }
  return elements;
}
