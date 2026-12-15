import type {
  CurrencyCode,
  LabelBackground,
  LabelElement,
  Mm,
  Product,
  PunchHole,
  SizeCategory,
} from './model.js';

export type TemplateCategory =
  'ads' | 'grocery' | 'clothing' | 'sale' | 'seasonal' | 'minimal' | 'bold' | 'labels';

export interface TemplateTheme {
  id: string;
  name: string;
  /** Loud colour used for banners, bursts and highlights. */
  accent: string;
  /** Text colour on top of the accent. */
  accentInk: string;
  /** Main text colour. */
  ink: string;
  /** Softer secondary text colour. */
  muted: string;
  /** Label background. */
  paper: string;
}

export interface TemplateSizeContext {
  widthMm: Mm;
  heightMm: Mm;
}

export interface TemplateBuildResult {
  background: LabelBackground;
  elements: LabelElement[];
  punchHole?: PunchHole | undefined;
  foldLine?: boolean | undefined;
}

export interface TemplateDefaults {
  locale: string;
  currency: CurrencyCode;
  product: Omit<Product, 'id'>;
}

export interface LabelTemplate {
  id: string;
  name: string;
  category: TemplateCategory;
  description: string;
  bestFor: string;
  tags: readonly string[];
  /** Catalog size the gallery previews this template at (see STOCK_SIZES). */
  defaultSizeId: string;
  /** Size categories this layout adapts to well. */
  suitedSizes: readonly SizeCategory[];
  /** Smallest catalog stock worth offering; below it the type hits its floor. */
  minSizeMm?: { widthMm: Mm; heightMm: Mm } | undefined;
  themes: readonly TemplateTheme[];
  rtl?: boolean | undefined;
  /** Regional project and sample-product values suggested by this design. */
  defaults?: TemplateDefaults | undefined;
  /**
   * Using the template adds its sample product to the project and binds it,
   * so the design opens with its own editable prices and photo.
   */
  seedProduct?: boolean | undefined;
  build(size: TemplateSizeContext, theme: TemplateTheme): TemplateBuildResult;
}
