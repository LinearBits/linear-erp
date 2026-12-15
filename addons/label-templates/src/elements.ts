import type {
  BarcodeElement,
  Frame,
  HAlign,
  ImageElement,
  LabelElement,
  LineElement,
  Mm,
  PriceElement,
  PriceField,
  PriceStyle,
  QrElement,
  ShapeElement,
  ShapeKind,
  Symbology,
  TextElement,
  TextStyle,
} from './model.js';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './model.js';
import type { TemplateSizeContext, TemplateTheme } from './types.js';

/**
 * Points per mm that template type is sized with. Not the exact 72 / 25.4:
 * switching would change every template's font sizes.
 */
export const TEMPLATE_PT_PER_MM = 2.835;

export const rel = (
  size: TemplateSizeContext,
  x: number,
  y: number,
  w: number,
  h: number,
): Frame => ({
  xMm: size.widthMm * x,
  yMm: size.heightMm * y,
  wMm: size.widthMm * w,
  hMm: size.heightMm * h,
});

export type PtSize = (heightMm: Mm, ratio?: number) => number;

/** Approximate pt size that fills a given mm height; autoFit trims the rest. */
export const makePt =
  (minPt: number): PtSize =>
  (heightMm, ratio = 0.62) =>
    Math.max(minPt, heightMm * TEMPLATE_PT_PER_MM * ratio);

interface TypeDefaults<S> {
  pt: PtSize;
  /** The pt ratio for the frame height; pt's own default when omitted. */
  ratio?: number | undefined;
  style?: Partial<S> | undefined;
}

export const textFactory =
  ({ pt, ratio, style: defaults }: TypeDefaults<TextStyle>) =>
  (id: string, frame: Frame, content: string, style: Partial<TextStyle> = {}): TextElement => ({
    id,
    type: 'text',
    name: id,
    frame,
    content,
    style: {
      ...DEFAULT_TEXT_STYLE,
      ...defaults,
      sizePt: pt(frame.hMm, ratio),
      ...style,
    },
  });

export const priceFactory =
  ({ pt, ratio, style: defaults }: TypeDefaults<PriceStyle>) =>
  (id: string, frame: Frame, field: PriceField, style: Partial<PriceStyle> = {}): PriceElement => ({
    id,
    type: 'price',
    name: id,
    frame,
    field,
    style: {
      ...DEFAULT_PRICE_STYLE,
      ...defaults,
      sizePt: pt(frame.hMm, ratio),
      ...style,
    },
  });

/** The struck-through old price beside a sale price. */
export const wasStyle = (
  t: TemplateTheme,
  align: HAlign,
  extra: Partial<PriceStyle> = {},
): Partial<PriceStyle> => ({
  color: t.muted,
  strikethrough: true,
  centsStyle: 'inline',
  fontToken: 'inter',
  weight: 400,
  align,
  ...extra,
});

/**
 * Copy that only reads right beside a discount, such as "OFF" under the
 * percentage: printed for products on sale, and left out otherwise, as a
 * line whose discount token comes out empty already is.
 */
export const onSaleOnly = <T extends LabelElement>(element: T): T => ({
  ...element,
  showWhen: { when: 'onSale' },
});

export const shape = (
  id: string,
  frame: Frame,
  fill: string,
  kind: ShapeKind = 'rect',
  extra: Partial<ShapeElement> = {},
): ShapeElement => ({
  id,
  type: 'shape',
  name: id,
  frame,
  shape: kind,
  fill,
  ...extra,
});

export const box = (
  id: string,
  frame: Frame,
  fill: string,
  extra: Partial<ShapeElement> = {},
): ShapeElement => shape(id, frame, fill, 'rect', { radiusMm: 0, ...extra });

export const burstFactory =
  (defaultPoints: number) =>
  (id: string, frame: Frame, fill: string, points = defaultPoints) =>
    shape(id, frame, fill, 'starburst', { points });

export const ruleFactory =
  (defaultWidthMm: Mm) =>
  (id: string, frame: Frame, color: string, widthMm = defaultWidthMm): LineElement => ({
    id,
    type: 'line',
    name: id,
    frame,
    orientation: frame.wMm >= frame.hMm ? 'horizontal' : 'vertical',
    stroke: { color, widthMm, dash: 'solid' },
  });

export const photoFactory =
  (defaults: { fit: ImageElement['fit']; radiusMm: Mm; name: string }) =>
  (id: string, frame: Frame, fit = defaults.fit, radiusMm = defaults.radiusMm): ImageElement => ({
    id,
    type: 'image',
    name: defaults.name,
    frame,
    src: '',
    fit,
    radiusMm,
  });

export interface BarcodeOptions {
  color?: string | undefined;
  /**
   * EAN13 unless set, for a product's GTIN. A value too long for a GTIN,
   * such as a parcel tracking number, needs CODE128.
   */
  symbology?: Symbology | undefined;
}

/** A barcode of the product's `barcode` field; a string third argument is its colour. */
export const barcode = (
  id: string,
  frame: Frame,
  options: string | BarcodeOptions = {},
): BarcodeElement => {
  const { color = '#111418', symbology = 'EAN13' } =
    typeof options === 'string' ? { color: options } : options;
  return {
    id,
    type: 'barcode',
    name: id,
    frame,
    symbology,
    source: 'barcode',
    showText: true,
    color,
    background: '#ffffff',
    quietZone: true,
  };
};

export const qrcode = (id: string, frame: Frame, color = '#111418'): QrElement => ({
  id,
  type: 'qrcode',
  name: id,
  frame,
  source: 'barcode',
  ecLevel: 'M',
  color,
  background: '#ffffff',
  margin: 4,
});

export type ThemeRow = readonly [
  name: string,
  accent: string,
  accentInk: string,
  ink: string,
  muted: string,
  paper: string,
];

export const theme = (id: string, ...row: ThemeRow): TemplateTheme => {
  const [name, accent, accentInk, ink, muted, paper] = row;
  return { id, name, accent, accentInk, ink, muted, paper };
};

/** Themes keyed by id, one row each. */
export function defineThemes<K extends string>(
  rows: Record<K, ThemeRow>,
): Record<K, TemplateTheme> {
  const themes = {} as Record<K, TemplateTheme>;
  for (const id of Object.keys(rows) as K[]) {
    const row: ThemeRow = rows[id];
    themes[id] = theme(id, ...row);
  }
  return themes;
}
