/**
 * The label document schema the templates are written in, shared with
 * PriceTag Studio (Linear Pad), which renders, edits, prints and stores it.
 *
 * Two invariants hold everywhere:
 *  - Geometry is millimetres. Pixels only exist at the rendering edge.
 *  - Money is an integer count of minor units (piastres/cents). Never a float.
 */

export type Mm = number;
export type Pt = number;
/** Integer minor units, e.g. 1999 === 19.99 */
export type Minor = number;

export interface Frame {
  xMm: Mm;
  yMm: Mm;
  wMm: Mm;
  hMm: Mm;
  rotationDeg?: number | undefined;
}

export type FontToken = 'inter' | 'archivo' | 'oswald' | 'cairo';
export type FontWeight = 400 | 700;
export type HAlign = 'left' | 'center' | 'right';
export type VAlign = 'top' | 'middle' | 'bottom';

/** Outline drawn around glyphs, for price callouts over photography. */
export interface TextStroke {
  color: string;
  widthMm: Mm;
}

/** Offset shadow behind glyphs or a shape. */
export interface DropShadow {
  dxMm: Mm;
  dyMm: Mm;
  blurMm: Mm;
  color: string;
}

export interface TextStyle {
  fontToken: FontToken;
  sizePt: Pt;
  weight: FontWeight;
  color: string;
  align: HAlign;
  valign: VAlign;
  lineHeight: number;
  uppercase?: boolean | undefined;
  /** Text capitalization. If set, it overrides the legacy uppercase boolean. */
  textCase?: 'none' | 'uppercase' | 'lowercase' | 'titlecase' | undefined;
  /** Tracking in thousandths of an em, like a design tool. */
  letterSpacing?: number | undefined;
  italic?: boolean | undefined;
  strikethrough?: boolean | undefined;
  underline?: boolean | undefined;
  rtl?: boolean | undefined;
  /** Shrink the type until the run fits its frame. */
  autoFit?: boolean | undefined;
  stroke?: TextStroke | undefined;
  shadow?: DropShadow | undefined;
}

/** Two-stop linear gradient. angleDeg 0 points right, 90 points down. */
export interface Gradient {
  from: string;
  to: string;
  angleDeg: number;
}

/** Non-destructive photo tweaks. 1 is unchanged for the multiplier fields. */
export interface ImageAdjust {
  brightness: number;
  contrast: number;
  saturation: number;
  /** 0..1 */
  grayscale: number;
  flipH?: boolean | undefined;
  flipV?: boolean | undefined;
}

/** Multi-buy deal: qty units for price, e.g. 2 for E£100. */
export interface MultiBuy {
  qty: number;
  price: Minor;
  /** Override for the headline, e.g. 'Buy 1 Get 1 Free'. */
  label?: string | undefined;
}

export interface Stroke {
  color: string;
  widthMm: Mm;
  dash?: 'solid' | 'dashed' | 'dotted' | undefined;
}

export type PriceField =
  | 'price'
  | 'oldPrice'
  | 'unitPrice'
  | 'saveAmount'
  | 'pricePerPack'
  | 'multiBuyPrice'
  | 'multiBuyUnit'
  /** The selling price split by settings.vatRate into net and tax. */
  | 'priceExVat'
  | 'vatAmount';

export interface PriceStyle extends TextStyle {
  /** How the currency is written next to the number: E£, EGP, pounds/جنيه. */
  currencyDisplay: 'symbol' | 'code' | 'word' | 'none';
  currencyPosition: 'before' | 'after';
  /** Raise the decimals like a supermarket price. */
  centsStyle: 'inline' | 'superscript' | 'hidden';
  centsScale: number;
  /** Drop the cents when they are all zeros, so 70.00 reads as 70. */
  hideZeroCents?: boolean | undefined;
  /** Force Eastern Arabic numerals (٠١٢٣) regardless of locale. */
  arabicNumerals?: boolean | undefined;
}

export type ShapeKind =
  | 'rect'
  | 'ellipse'
  | 'starburst'
  | 'ribbon'
  | 'triangle'
  | 'path'
  | 'hexagon'
  | 'octagon'
  | 'pentagon'
  | 'chevron'
  | 'star'
  | 'diamond'
  | 'cross'
  | 'arrow-right'
  | 'arrow-left'
  | 'arrow-up'
  | 'arrow-down'
  | 'parallelogram'
  | 'trapezoid'
  | 'heart'
  | 'cloud'
  | 'speech-bubble'
  | 'pill'
  | 'ring'
  | 'semicircle'
  | 'callout'
  | 'kite'
  | 'rhombus'
  | 'decagon'
  | 'heptagon';
export type Symbology = 'EAN13' | 'EAN8' | 'UPC' | 'CODE128' | 'CODE39' | 'ITF14';

export type ShowWhenField =
  | 'oldPrice'
  | 'multiBuy'
  | 'validFrom'
  | 'validUntil'
  | 'note'
  | 'nameAr'
  | 'brand'
  | 'origin'
  | 'sizes'
  | 'imageSrc'
  | 'barcode'
  | 'sku'
  | 'category'
  | 'unitPrice';

/** Draws the element only for bound products that meet the rule. */
export interface ShowWhen {
  when: 'onSale' | 'has' | 'lacks';
  /** The product field `has` and `lacks` test; `onSale` has none. */
  field?: ShowWhenField | undefined;
}

interface ElementBase {
  id: string;
  frame: Frame;
  locked?: boolean | undefined;
  hidden?: boolean | undefined;
  /** Keep width:height on resize; absent uses the type default (images and QR codes lock). */
  lockAspect?: boolean | undefined;
  opacity?: number | undefined;
  name?: string | undefined;
  showWhen?: ShowWhen | undefined;
}

export interface TextElement extends ElementBase {
  type: 'text';
  /** Template string with {tokens}; literal text has no tokens. */
  content: string;
  style: TextStyle;
  background?: { fill: string; radiusMm: Mm; paddingMm: Mm } | undefined;
}

export interface PriceElement extends ElementBase {
  type: 'price';
  field: PriceField;
  style: PriceStyle;
  background?: { fill: string; radiusMm: Mm; paddingMm: Mm } | undefined;
}

export interface BarcodeElement extends ElementBase {
  type: 'barcode';
  symbology: Symbology;
  /** 'barcode' | 'sku' read from the product; otherwise a literal value. */
  source: 'barcode' | 'sku' | 'literal';
  literal?: string | undefined;
  showText: boolean;
  color: string;
  background: string;
  quietZone: boolean;
}

export interface QrElement extends ElementBase {
  type: 'qrcode';
  source: 'barcode' | 'sku' | 'literal';
  literal?: string | undefined;
  ecLevel: 'L' | 'M' | 'Q' | 'H';
  color: string;
  background: string;
  margin: number;
}

export interface ImageElement extends ElementBase {
  type: 'image';
  /** data: URL. Capped on import — see lib/imageImport.ts */
  src: string;
  fit: 'contain' | 'cover' | 'fill';
  radiusMm?: Mm | undefined;
  adjust?: ImageAdjust | undefined;
}

export interface ShapeElement extends ElementBase {
  type: 'shape';
  shape: ShapeKind;
  fill: string;
  /** Overrides fill when set. */
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  radiusMm?: Mm | undefined;
  /** Points for the starburst. */
  points?: number | undefined;
  /** Outline of a "path" shape, normalised 0..1 to the frame. */
  vertices?: Array<{ x: number; y: number }> | undefined;
  shadow?: DropShadow | undefined;
}

export interface LineElement extends ElementBase {
  type: 'line';
  stroke: Stroke;
  orientation: 'horizontal' | 'vertical';
}

export type LabelElement =
  | TextElement
  | PriceElement
  | BarcodeElement
  | QrElement
  | ImageElement
  | ShapeElement
  | LineElement;

export type ElementType = LabelElement['type'];

export interface LabelBackground {
  fill: string;
  /** Overrides fill when set. */
  gradient?: Gradient | undefined;
  borderColor?: string | undefined;
  borderWidthMm?: Mm | undefined;
  radiusMm?: Mm | undefined;
}

export interface PunchHole {
  diameterMm: Mm;
  /** Distance from the top edge to the hole centre. */
  offsetMm: Mm;
  align: 'left' | 'center' | 'right';
}

export type SizeCategory = 'grocery' | 'clothing' | 'sheet' | 'roll' | 'sign' | 'social' | 'custom';

export type CurrencyCode =
  'EGP' | 'USD' | 'EUR' | 'GBP' | 'SAR' | 'AED' | 'MAD' | 'JOD' | 'KWD' | 'QAR' | 'BHD' | 'OMR';

export type UnitOfMeasure = 'kg' | 'g' | 'l' | 'ml' | 'pc' | 'pack' | 'm';

export interface Product {
  id: string;
  name: string;
  nameAr?: string | undefined;
  price: Minor;
  oldPrice?: Minor | undefined;
  /** Package content used for the unit price, e.g. 500 with unit 'g'. */
  packQty?: number | undefined;
  unit?: UnitOfMeasure | undefined;
  sku?: string | undefined;
  barcode?: string | undefined;
  category?: string | undefined;
  /** Clothing size run: ['S','M','L']. */
  sizes?: string[] | undefined;
  brand?: string | undefined;
  origin?: string | undefined;
  note?: string | undefined;
  /** First day of the offer, ISO yyyy-mm-dd. */
  validFrom?: string | undefined;
  /** Last day of the offer: ISO yyyy-mm-dd, or legacy free text. */
  validUntil?: string | undefined;
  imageSrc?: string | undefined;
  multiBuy?: MultiBuy | undefined;
  /** Tags to print, 1–999; replaces the sheet's default copies. Unset = the default. */
  copies?: number | undefined;
  /** The ERP Catalog product a variant row was imported from. */
  catalogProductId?: string | undefined;
}

/** The text style an element starts from; templates and new elements override it. */
export const DEFAULT_TEXT_STYLE: TextStyle = {
  fontToken: 'inter',
  sizePt: 10,
  weight: 400,
  color: '#111418',
  align: 'left',
  valign: 'middle',
  lineHeight: 1.15,
  letterSpacing: 0,
  autoFit: true,
};

export const DEFAULT_PRICE_STYLE: PriceStyle = {
  ...DEFAULT_TEXT_STYLE,
  fontToken: 'archivo',
  sizePt: 28,
  weight: 700,
  align: 'center',
  currencyDisplay: 'symbol',
  currencyPosition: 'before',
  centsStyle: 'superscript',
  centsScale: 0.55,
};

/** Plenty for a torn brush edge; stops a pasted project from ballooning. */
export const MAX_PATH_VERTICES = 512;
