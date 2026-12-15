/**
 * Core document model for PriceTag Studio.
 *
 * The label schema (frames, styles, elements, backgrounds and products) comes
 * from @linearbits/label-templates, the package the built-in templates are
 * written in. The project, sheet and render types below build on it.
 *
 * Two invariants hold everywhere:
 *  - Geometry is millimetres. Pixels only exist at the rendering edge (units.ts).
 *  - Money is an integer count of minor units (piastres/cents). Never a float.
 */
import type {
  CurrencyCode,
  DropShadow,
  FontToken,
  FontWeight,
  Frame,
  Gradient,
  HAlign,
  ImageAdjust,
  LabelBackground,
  LabelElement,
  Mm,
  Product,
  Pt,
  PunchHole,
  SizeCategory,
  Stroke,
  TextStroke,
  VAlign,
} from '@linearbits/label-templates';

export type {
  BarcodeElement,
  CurrencyCode,
  DropShadow,
  ElementType,
  FontToken,
  FontWeight,
  Frame,
  Gradient,
  HAlign,
  ImageAdjust,
  ImageElement,
  LabelBackground,
  LabelElement,
  LineElement,
  Minor,
  Mm,
  MultiBuy,
  PriceElement,
  PriceField,
  PriceStyle,
  Product,
  Pt,
  PunchHole,
  QrElement,
  ShapeElement,
  ShapeKind,
  ShowWhen,
  ShowWhenField,
  SizeCategory,
  Stroke,
  Symbology,
  TextElement,
  TextStroke,
  TextStyle,
  UnitOfMeasure,
  VAlign,
} from '@linearbits/label-templates';

export interface LabelSize {
  widthMm: Mm;
  heightMm: Mm;
  /** Catalog id, or null for a custom size. */
  sizeId: string | null;
}

export interface LabelData extends Record<string, unknown> {
  name: string;
  templateId: string | null;
  size: LabelSize;
  /** Product bound to this label, or null for a standalone design. */
  productId: string | null;
  background: LabelBackground;
  /** Array order is z-order: last element paints on top. */
  elements: LabelElement[];
  punchHole?: PunchHole | undefined;
  foldLine?: boolean | undefined;
  /** Id of the design this tag was generated from; replacing tags removes only these. */
  generatedFrom?: string | undefined;
}

export interface LabelNodeShape {
  id: string;
  type: 'label';
  position: { x: number; y: number };
  data: LabelData;
  selected?: boolean | undefined;
  dragging?: boolean | undefined;
  measured?: { width: number; height: number } | undefined;
}

export interface SizeDef {
  id: string;
  name: string;
  category: SizeCategory;
  widthMm: Mm;
  heightMm: Mm;
  description: string;
  punchHole?: PunchHole | undefined;
  foldLine?: boolean | undefined;
  /** Sheet preset that this stock is designed to be printed on. */
  sheetPresetId?: string | undefined;
  /** Label printer roll this size is cut to (catalog/labelPrinters.ts). */
  labelStockId?: string | undefined;
  /** Sub-heading inside the category in size pickers. */
  group?: string | undefined;
}

export type PageSizeId = 'A3' | 'A4' | 'A5' | 'A6' | 'LETTER' | 'LEGAL' | 'CUSTOM';

export interface SheetPreset {
  id: string;
  name: string;
  pageSizeId: PageSizeId;
  orientation: 'portrait' | 'landscape';
  labelWidthMm: Mm;
  labelHeightMm: Mm;
  columns: number;
  rows: number;
  marginTopMm: Mm;
  marginLeftMm: Mm;
  gutterXMm: Mm;
  gutterYMm: Mm;
  description: string;
}

export interface SheetConfig {
  pageSizeId: PageSizeId;
  customPageWidthMm?: Mm | undefined;
  customPageHeightMm?: Mm | undefined;
  orientation: 'portrait' | 'landscape';
  /** null = auto-fit as many as the page holds with the given gutters. */
  presetId: string | null;
  marginMm: { top: Mm; right: Mm; bottom: Mm; left: Mm };
  gutterMm: { x: Mm; y: Mm };
  cropMarks: boolean;
  cutLines: boolean;
  bleedMm: Mm;
  centerOnPage: boolean;
  /** Default copies of each design; a product's own `copies` replaces it. */
  copiesPerProduct: number;
  /** Labels left blank at the start of page one, for a partly used sheet. */
  startSlot?: number | undefined;
  /** Printer calibration: shifts everything on the page; positive is right/down. */
  printOffsetMm?: { x: Mm; y: Mm } | undefined;
}

/** A project-wide value that text binds as {key}; see lib/projectVariables.ts. */
export interface ProjectVariable {
  key: string;
  value: string;
}

export interface ProjectSettings {
  currency: CurrencyCode;
  locale: string;
  /** Show a per-kg / per-litre line derived from packQty + unit. */
  showUnitPrice: boolean;
  unitPriceBasis: 'kg' | '100g' | 'l' | '100ml';
  /** Rounding applied by the charm-pricing helper. */
  charmEnding: 'none' | '0.99' | '0.95' | '0.90' | '0.00';
  /** Printed by {vatNote}, e.g. "Prices include VAT". */
  taxIncludedNote?: string | undefined;
  /**
   * VAT percent (0-100) contained in every product price. Undefined turns the
   * ex-VAT and VAT-amount fields off.
   */
  vatRate?: number | undefined;
  storeName?: string | undefined;
  storeLogo?: string | undefined;
  /** Reusable campaign colours surfaced by the compact brand kit. */
  brandColors?:
    | {
        primary: string;
        secondary: string;
        accent: string;
      }
    | undefined;
  /** Ordered custom tokens; keys are unique ignoring case and never built-in. */
  variables?: ProjectVariable[] | undefined;
}

export interface ProjectMeta {
  id: string;
  name: string;
  schemaVersion: 1;
  createdAt: string;
  updatedAt: string;
}

export interface ProjectDoc {
  meta: ProjectMeta;
  nodes: LabelNodeShape[];
  products: Record<string, Product>;
  productOrder: string[];
  sheet: SheetConfig;
  settings: ProjectSettings;
}

export interface ProjectSummary {
  id: string;
  name: string;
  updatedAt: string;
  labelCount: number;
  productCount: number;
}

/* ------------------------------------------------------------------ *
 * Resolved primitives — the hand-off between the model and renderers.
 * Screen (DOM), PDF (jsPDF) and PNG (canvas) all consume this and only
 * this, which is what keeps preview and print identical.
 * ------------------------------------------------------------------ */

export interface TextRun {
  text: string;
  /** Multiplier on the run's font size, for superscript cents. */
  scale: number;
  /** Baseline shift in pt, positive raises. */
  riseP: number;
  strikethrough?: boolean | undefined;
  /**
   * Price runs only: an amount's digits stay left to right and a currency
   * symbol keeps its own script's order, even in an RTL line (runOrder.ts).
   */
  role?: 'amount' | 'currency' | undefined;
}

export interface TextLine {
  runs: TextRun[];
  widthMm: Mm;
}

export interface ResolvedTextPrimitive {
  kind: 'text';
  elementId: string;
  frame: Frame;
  lines: TextLine[];
  fontToken: FontToken;
  weight: FontWeight;
  italic: boolean;
  sizePt: Pt;
  lineHeight: number;
  color: string;
  align: HAlign;
  valign: VAlign;
  letterSpacing: number;
  rtl: boolean;
  underline: boolean;
  opacity: number;
  background?: { fill: string; radiusMm: Mm; paddingMm: Mm } | undefined;
  stroke?: TextStroke | undefined;
  shadow?: DropShadow | undefined;
  /** The laid-out lines run past the padded frame, even after any autofit. */
  overflow?: true | undefined;
}

export interface ResolvedRectPrimitive {
  kind: 'rect';
  elementId: string;
  frame: Frame;
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  radiusMm: Mm;
  opacity: number;
  shadow?: DropShadow | undefined;
}

export interface ResolvedEllipsePrimitive {
  kind: 'ellipse';
  elementId: string;
  frame: Frame;
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  opacity: number;
  shadow?: DropShadow | undefined;
}

export interface ResolvedPolygonPrimitive {
  kind: 'polygon';
  elementId: string;
  frame: Frame;
  /** Absolute mm points inside the label. */
  points: Array<{ xMm: Mm; yMm: Mm }>;
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  opacity: number;
  shadow?: DropShadow | undefined;
}

export interface ResolvedLinePrimitive {
  kind: 'line';
  elementId: string;
  frame: Frame;
  x1Mm: Mm;
  y1Mm: Mm;
  x2Mm: Mm;
  y2Mm: Mm;
  stroke: Stroke;
  opacity: number;
}

export interface ResolvedImagePrimitive {
  kind: 'image';
  elementId: string;
  frame: Frame;
  src: string;
  fit: 'contain' | 'cover' | 'fill';
  radiusMm: Mm;
  opacity: number;
  adjust?: ImageAdjust | undefined;
}

/** Barcode/QR reduce to a set of solid bars/modules in mm — vector everywhere. */
export interface ResolvedModulesPrimitive {
  kind: 'modules';
  elementId: string;
  frame: Frame;
  rects: Array<{ xMm: Mm; yMm: Mm; wMm: Mm; hMm: Mm }>;
  color: string;
  background?: string | undefined;
  opacity: number;
  /** Human-readable digits under a barcode. */
  caption?:
    | {
        text: string;
        yMm: Mm;
        sizePt: Pt;
        fontToken: FontToken;
      }
    | undefined;
  /** The digits asked for don't fit under the bars even at the smallest size. */
  captionHidden?: true | undefined;
  error?: string | undefined;
}

export type ResolvedPrimitive =
  | ResolvedTextPrimitive
  | ResolvedRectPrimitive
  | ResolvedEllipsePrimitive
  | ResolvedPolygonPrimitive
  | ResolvedLinePrimitive
  | ResolvedImagePrimitive
  | ResolvedModulesPrimitive;

export interface ResolvedLabel {
  widthMm: Mm;
  heightMm: Mm;
  background: LabelBackground;
  primitives: ResolvedPrimitive[];
  punchHole?: PunchHole | undefined;
  foldLine?: boolean | undefined;
  warnings: string[];
  /**
   * Elements a showWhen rule hides for the bound product. Their primitives are
   * only present when RenderOptions.keepRuleHidden asked for editor ghosts.
   */
  ruleHiddenIds?: string[] | undefined;
}
