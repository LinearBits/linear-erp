import type {
  BarcodeElement,
  FontToken,
  Frame,
  HAlign,
  ImageElement,
  LabelBackground,
  LabelData,
  LabelElement,
  LabelNodeShape,
  LabelSize,
  LineElement,
  MultiBuy,
  PriceField,
  PriceStyle,
  Product,
  ProjectDoc,
  ProjectSettings,
  ProjectSummary,
  QrElement,
  SheetConfig,
  Stroke,
  Symbology,
  TextStyle,
  UnitOfMeasure,
  VAlign,
} from '../types';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE, makeId } from '../lib/elementFactory';
import { CURRENCIES, isValidDealQty, isVatRate } from '../lib/pricing';
import { normalizeVariables } from '../lib/projectVariables';
import { sanitizeShapeGeometry } from '../lib/shapePath';
import {
  isPrintCopies,
  MAX_PRINT_COPIES,
  MAX_START_SLOT,
  PRINT_OFFSET_LIMIT_MM,
} from '../lib/sheetMath';
import { normalizeShowWhen } from '../lib/visibility';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { removeKey, storageAvailable, writeJson } from '../lib/storage';
import { emptyDoc, makeMeta, withSampleProducts } from './defaults';
import {
  eraseCloudProject,
  flushCloudUploads,
  hydrateCloudProjects,
  summaryOf,
  unlistCloudProject,
  uploadProject,
} from './projectCloud';
import { dropReplaced, keepReplaced, readReplaced } from './replacedCopy';
import { docFromState, useProjectStore } from './projectStore';

const INDEX_KEY = 'lb.erp.price-tags.projects:v1';
const LAST_OPEN_KEY = 'lb.erp.price-tags.last-project:v1';
const SAVE_DEBOUNCE_MS = 500;

function projectKey(id: string): string {
  return `lb.erp.price-tags.project:${id}:v1`;
}

/** The saved-project index's browser key for the signed-in account (the base key for guests). */
export function projectIndexKey(accountId?: string | null): string {
  return accountLocalKey(INDEX_KEY, accountId);
}

export function lastOpenProjectKey(accountId?: string | null): string {
  return accountLocalKey(LAST_OPEN_KEY, accountId);
}

function readStored(baseKey: string, accountId?: string | null): string | null {
  return storageAvailable() ? readAccountLocalItem(window.localStorage, baseKey, accountId) : null;
}

function readStoredJson<T>(
  baseKey: string,
  normalize: (raw: unknown) => T,
  accountId?: string | null,
): T {
  let parsed: unknown;
  try {
    const raw = readStored(baseKey, accountId);
    parsed = raw === null ? undefined : JSON.parse(raw);
  } catch {
    parsed = undefined;
  }
  return normalize(parsed);
}

export function readLastOpenProjectId(): string {
  return readStoredJson(LAST_OPEN_KEY, (raw) => (typeof raw === 'string' ? raw : ''));
}

function asString(value: unknown, fallback: string): string {
  return typeof value === 'string' && value !== '' ? value : fallback;
}

const isFiniteNum = (value: unknown): value is number => Number.isFinite(value);

const PAGE_SIZE_IDS = new Set<SheetConfig['pageSizeId']>([
  'A3',
  'A4',
  'A5',
  'A6',
  'LETTER',
  'LEGAL',
  'CUSTOM',
]);
const UNIT_PRICE_BASES = new Set<ProjectSettings['unitPriceBasis']>(['kg', '100g', 'l', '100ml']);
const CHARM_ENDINGS = new Set<ProjectSettings['charmEnding']>([
  'none',
  '0.99',
  '0.95',
  '0.90',
  '0.00',
]);
const HEX_COLOR = /^#[0-9a-f]{6}$/i;

type Loose = Record<string, unknown>;

function isRecord(value: unknown): value is Loose {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function record(value: unknown): Loose {
  return isRecord(value) ? value : {};
}

const isBool = (value: unknown): value is boolean => typeof value === 'boolean';
const isString = (value: unknown): value is string => typeof value === 'string';
const isColor = (value: unknown): value is string =>
  typeof value === 'string' && value.trim() !== '';

function isMember<T extends string>(options: Record<T, true>, value: unknown): value is T {
  return typeof value === 'string' && Object.hasOwn(options, value);
}

function member<T extends string>(options: Record<T, true>, value: unknown, fallback: T): T {
  return isMember(options, value) ? value : fallback;
}

/** Drops an optional field that is present but unusable. */
function keepIf(target: Loose, key: string, valid: (value: unknown) => boolean): void {
  if (key in target && !valid(target[key])) delete target[key];
}

function finiteOr(value: unknown, fallback: number, min = 0, max = 2_000) {
  return isFiniteNum(value) ? Math.min(max, Math.max(min, value)) : fallback;
}

function normalizeSheet(raw: unknown, base: SheetConfig): SheetConfig {
  const candidate = record(raw);
  const margin = record(candidate.marginMm);
  const gutter = record(candidate.gutterMm);
  const offset = record(candidate.printOffsetMm);
  const offsetAxis = (value: unknown) =>
    finiteOr(value, 0, -PRINT_OFFSET_LIMIT_MM, PRINT_OFFSET_LIMIT_MM) || 0;
  const pageSizeId = PAGE_SIZE_IDS.has(candidate.pageSizeId as SheetConfig['pageSizeId'])
    ? (candidate.pageSizeId as SheetConfig['pageSizeId'])
    : base.pageSizeId;
  return {
    pageSizeId,
    customPageWidthMm:
      pageSizeId === 'CUSTOM' ? finiteOr(candidate.customPageWidthMm, 210, 10) : undefined,
    customPageHeightMm:
      pageSizeId === 'CUSTOM' ? finiteOr(candidate.customPageHeightMm, 297, 10) : undefined,
    orientation: candidate.orientation === 'landscape' ? 'landscape' : 'portrait',
    presetId:
      candidate.presetId === null || typeof candidate.presetId === 'string'
        ? candidate.presetId
        : base.presetId,
    marginMm: {
      top: finiteOr(margin.top, base.marginMm.top),
      right: finiteOr(margin.right, base.marginMm.right),
      bottom: finiteOr(margin.bottom, base.marginMm.bottom),
      left: finiteOr(margin.left, base.marginMm.left),
    },
    gutterMm: {
      x: finiteOr(gutter.x, base.gutterMm.x),
      y: finiteOr(gutter.y, base.gutterMm.y),
    },
    cropMarks: typeof candidate.cropMarks === 'boolean' ? candidate.cropMarks : base.cropMarks,
    cutLines: typeof candidate.cutLines === 'boolean' ? candidate.cutLines : base.cutLines,
    bleedMm: finiteOr(candidate.bleedMm, base.bleedMm, 0, 20),
    centerOnPage:
      typeof candidate.centerOnPage === 'boolean' ? candidate.centerOnPage : base.centerOnPage,
    copiesPerProduct: Math.round(
      finiteOr(candidate.copiesPerProduct, base.copiesPerProduct, 1, MAX_PRINT_COPIES),
    ),
    startSlot: Math.floor(finiteOr(candidate.startSlot, 0, 0, MAX_START_SLOT)),
    printOffsetMm: { x: offsetAxis(offset.x), y: offsetAxis(offset.y) },
  };
}

function normalizeSettings(raw: unknown, base: ProjectSettings): ProjectSettings {
  const candidate = record(raw);
  const brand = record(candidate.brandColors);
  const currency =
    typeof candidate.currency === 'string' &&
    Object.prototype.hasOwnProperty.call(CURRENCIES, candidate.currency)
      ? (candidate.currency as ProjectSettings['currency'])
      : base.currency;
  const brandColors =
    HEX_COLOR.test(String(brand.primary)) &&
    HEX_COLOR.test(String(brand.secondary)) &&
    HEX_COLOR.test(String(brand.accent))
      ? {
          primary: String(brand.primary),
          secondary: String(brand.secondary),
          accent: String(brand.accent),
        }
      : base.brandColors;
  const storeLogo =
    typeof candidate.storeLogo === 'string' &&
    /^data:image\/(?:png|jpeg|webp);base64,/i.test(candidate.storeLogo) &&
    candidate.storeLogo.length <= 2_000_000
      ? candidate.storeLogo
      : undefined;
  return {
    currency,
    locale:
      typeof candidate.locale === 'string' &&
      candidate.locale.trim() !== '' &&
      candidate.locale.length <= 64
        ? candidate.locale
        : base.locale,
    showUnitPrice:
      typeof candidate.showUnitPrice === 'boolean' ? candidate.showUnitPrice : base.showUnitPrice,
    unitPriceBasis: UNIT_PRICE_BASES.has(
      candidate.unitPriceBasis as ProjectSettings['unitPriceBasis'],
    )
      ? (candidate.unitPriceBasis as ProjectSettings['unitPriceBasis'])
      : base.unitPriceBasis,
    charmEnding: CHARM_ENDINGS.has(candidate.charmEnding as ProjectSettings['charmEnding'])
      ? (candidate.charmEnding as ProjectSettings['charmEnding'])
      : base.charmEnding,
    taxIncludedNote:
      typeof candidate.taxIncludedNote === 'string' ? candidate.taxIncludedNote : undefined,
    vatRate: isVatRate(candidate.vatRate) ? candidate.vatRate : undefined,
    storeName: typeof candidate.storeName === 'string' ? candidate.storeName : '',
    storeLogo,
    brandColors,
    variables: normalizeVariables(candidate.variables),
  };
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
const H_ALIGNS: Record<HAlign, true> = {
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

function validGradient(value: unknown): boolean {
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

function normalizeSize(raw: unknown): LabelSize | null {
  if (!isRecord(raw)) return null;
  const { widthMm, heightMm } = raw;
  if (!isFiniteNum(widthMm) || !isFiniteNum(heightMm)) return null;
  if (widthMm <= 0 || heightMm <= 0) return null;
  return {
    ...raw,
    widthMm,
    heightMm,
    sizeId: isString(raw.sizeId) ? raw.sizeId : null,
  };
}

function validPunchHole(value: unknown): boolean {
  const hole = record(value);
  return (
    isFiniteNum(hole.diameterMm) &&
    hole.diameterMm > 0 &&
    isFiniteNum(hole.offsetMm) &&
    isMember(H_ALIGNS, hole.align)
  );
}

function normalizeBackground(raw: unknown): LabelBackground {
  if (!isRecord(raw)) return { fill: '#ffffff' };
  const background: Loose = {
    ...raw,
    fill: isColor(raw.fill) ? raw.fill : '#ffffff',
  };
  keepIf(background, 'gradient', validGradient);
  keepIf(background, 'borderColor', isColor);
  keepIf(background, 'borderWidthMm', isFiniteNum);
  keepIf(background, 'radiusMm', isFiniteNum);
  return background as unknown as LabelBackground;
}

function normalizeNodes(raw: unknown[]): LabelNodeShape[] {
  const nodes: LabelNodeShape[] = [];
  const seen = new Set<string>();
  for (const entry of raw) {
    if (!isRecord(entry)) continue;
    const data = entry.data;
    if (!isRecord(data) || !Array.isArray(data.elements)) continue;
    const size = normalizeSize(data.size);
    if (!size) continue;
    let id = isString(entry.id) && entry.id !== '' ? entry.id : '';
    if (id === '' || seen.has(id)) id = makeId('label');
    seen.add(id);
    const position = record(entry.position);
    const label: Loose = {
      ...data,
      name: isString(data.name) ? data.name : 'Untitled design',
      templateId: isString(data.templateId) ? data.templateId : null,
      size,
      productId: isString(data.productId) ? data.productId : null,
      background: normalizeBackground(data.background),
      elements: normalizeElements(data.elements),
    };
    keepIf(label, 'punchHole', validPunchHole);
    keepIf(label, 'foldLine', isBool);
    keepIf(label, 'generatedFrom', isString);
    nodes.push({
      id,
      type: 'label',
      position:
        isFiniteNum(position.x) && isFiniteNum(position.y)
          ? { x: position.x, y: position.y }
          : { x: 0, y: 0 },
      data: label as LabelData,
    });
  }
  return nodes;
}

const UNITS: Record<UnitOfMeasure, true> = {
  kg: true,
  g: true,
  l: true,
  ml: true,
  pc: true,
  pack: true,
  m: true,
};
const PRODUCT_TEXT_FIELDS = [
  'nameAr',
  'sku',
  'barcode',
  'category',
  'brand',
  'origin',
  'note',
  'validFrom',
  'validUntil',
  'imageSrc',
  'catalogProductId',
];

/**
 * Repairs a stored deal rather than dropping it. isValidDealQty is stricter
 * than the check older documents were written under, so a fractional quantity
 * rounds the way the CSV importer rounds one; only a deal with no usable
 * quantity at all, or no price, goes.
 */
function normalizeMultiBuy(value: unknown): MultiBuy | null {
  const deal = record(value);
  if (!isFiniteNum(deal.price)) return null;
  const qty = isFiniteNum(deal.qty) && deal.qty > 0 ? deal.qty : null;
  if (qty === null) return null;
  const rounded = Math.max(1, Math.round(qty));
  if (!isValidDealQty(rounded)) return null;
  return isString(deal.label)
    ? { qty: rounded, price: deal.price, label: deal.label }
    : { qty: rounded, price: deal.price };
}

/** A product's id is always its key; optional fields of the wrong type go. */
function normalizeProducts(raw: Loose): ProjectDoc['products'] {
  const entries: Array<[string, Product]> = [];
  for (const [id, entry] of Object.entries(raw)) {
    if (!isRecord(entry) || !isString(entry.name) || !isFiniteNum(entry.price)) continue;
    const product: Loose = { ...entry, id };
    for (const field of PRODUCT_TEXT_FIELDS) keepIf(product, field, isString);
    keepIf(product, 'oldPrice', isFiniteNum);
    keepIf(product, 'packQty', isFiniteNum);
    keepIf(product, 'unit', (unit) => isMember(UNITS, unit));
    if ('sizes' in product) {
      if (Array.isArray(product.sizes)) product.sizes = product.sizes.filter(isString);
      else delete product.sizes;
    }
    if ('multiBuy' in product) {
      const deal = normalizeMultiBuy(product.multiBuy);
      if (deal) product.multiBuy = deal;
      else delete product.multiBuy;
    }
    keepIf(product, 'copies', isPrintCopies);
    entries.push([id, product as unknown as Product]);
  }
  return Object.fromEntries(entries);
}

/** Listed once each, only real products, and every product listed. */
function normalizeProductOrder(raw: unknown, products: ProjectDoc['products']): string[] {
  const order = new Set<string>();
  if (Array.isArray(raw)) {
    for (const id of raw) {
      if (isString(id) && Object.hasOwn(products, id)) order.add(id);
    }
  }
  for (const id of Object.keys(products)) order.add(id);
  return [...order];
}

export function normalizeDoc(raw: unknown): ProjectDoc | null {
  if (!raw || typeof raw !== 'object') return null;
  const candidate = raw as Partial<ProjectDoc>;
  if (!candidate.meta || typeof candidate.meta !== 'object') return null;

  const base = emptyDoc();
  const meta = candidate.meta as unknown as Record<string, unknown>;
  const products = isRecord(candidate.products) ? normalizeProducts(candidate.products) : {};
  return {
    meta: {
      id: asString(meta.id, base.meta.id),
      name: asString(meta.name, 'Untitled labels'),
      schemaVersion: 1,
      createdAt: asString(meta.createdAt, base.meta.createdAt),
      updatedAt: asString(meta.updatedAt, base.meta.updatedAt),
    },
    nodes: Array.isArray(candidate.nodes) ? normalizeNodes(candidate.nodes) : [],
    products,
    productOrder: normalizeProductOrder(candidate.productOrder, products),
    sheet: normalizeSheet(candidate.sheet, base.sheet),
    settings: normalizeSettings(candidate.settings, base.settings),
  };
}

function asCount(value: unknown): number {
  return isFiniteNum(value) && value > 0 ? Math.floor(value) : 0;
}

function normalizeIndex(raw: unknown): ProjectSummary[] {
  if (!Array.isArray(raw)) return [];
  const index: ProjectSummary[] = [];
  for (const entry of raw) {
    if (!isRecord(entry) || !isString(entry.id) || !isString(entry.name)) continue;
    index.push({
      id: entry.id,
      name: entry.name,
      updatedAt: isString(entry.updatedAt) ? entry.updatedAt : '',
      labelCount: asCount(entry.labelCount),
      productCount: asCount(entry.productCount),
    });
  }
  return index;
}

export function listProjects(accountId?: string | null): ProjectSummary[] {
  return readStoredJson(INDEX_KEY, normalizeIndex, accountId).sort((a, b) =>
    b.updatedAt.localeCompare(a.updatedAt),
  );
}

export function loadProject(id: string): ProjectDoc | null {
  return readStoredJson(projectKey(id), normalizeDoc);
}

interface StoredVersion {
  updatedAt: string;
  name: string;
}

/** The version of each project this tab last loaded or wrote. */
const localVersions = new Map<string, StoredVersion>();

/** Set while another tab's delete or newer save of the open project stands. */
let pausedProjectId: string | null = null;

function readRaw(key: string): string | null {
  if (!storageAvailable()) return null;
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function parseVersion(raw: string): StoredVersion | null {
  try {
    const meta = record(record(JSON.parse(raw)).meta);
    return isString(meta.updatedAt)
      ? {
          updatedAt: meta.updatedAt,
          name: isString(meta.name) ? meta.name : '',
        }
      : null;
  } catch {
    return null;
  }
}

export function saveProject(doc: ProjectDoc): boolean {
  // The other tab's stored copy wins until the user picks Reload or Keep mine,
  // so no save path may resurrect or overwrite it meanwhile.
  if (doc.meta.id === pausedProjectId) return true;
  const saved = writeJson(accountLocalKey(projectKey(doc.meta.id)), doc);
  if (!saved) return false;
  localVersions.set(doc.meta.id, {
    updatedAt: doc.meta.updatedAt,
    name: doc.meta.name,
  });

  const listed = listProjects();
  const nextIndex = [summaryOf(doc), ...listed.filter((entry) => entry.id !== doc.meta.id)];
  // Unlisted, the project would be invisible, so a full index is a failure.
  const indexed = writeJson(projectIndexKey(), nextIndex);
  writeJson(lastOpenProjectKey(), doc.meta.id);
  // Saving it again settles a clash with a cloud copy that was left unanswered.
  dropReplaced(doc.meta.id);
  const { accountId } = currentAccountSession();
  const stillListed = () => listProjects(accountId).some((entry) => entry.id === doc.meta.id);
  if (indexed) uploadProject(doc, listed, stillListed);
  return indexed;
}

/** Unlists a project and leaves its data. False when the index can't be written. */
export function forgetProject(id: string): boolean {
  const listed = listProjects();
  const ok = writeJson(
    projectIndexKey(),
    listed.filter((entry) => entry.id !== id),
  );
  if (ok) unlistCloudProject(id, listed);
  return ok;
}

/**
 * The index goes first: a project that storage won't unlist stays whole and
 * openable, rather than leaving a card whose data is already gone.
 */
export function deleteProject(id: string): boolean {
  if (!forgetProject(id)) return false;
  removeKey(accountLocalKey(projectKey(id)));
  dropReplaced(id);
  eraseCloudProject(id);
  return true;
}

/** Whether anything is stored under a project's id, readable or not. */
export function hasStoredProject(id: string): boolean {
  return readStored(projectKey(id)) !== null;
}

export function loadInitialDoc(): ProjectDoc {
  if (storageAvailable()) {
    const lastId = readLastOpenProjectId();
    if (lastId) {
      const doc = loadProject(lastId);
      // Closed before choosing between this browser's copy and a newer cloud one: back to that.
      const mine = doc && normalizeDoc(readReplaced(lastId));
      if (mine) unresolvedId = lastId;
      if (doc) return mine || doc;
    }
    const [latest] = listProjects();
    if (latest) {
      const doc = loadProject(latest.id);
      if (doc) return doc;
    }
  }
  // A first visit's sample stays unsaved until it is edited, so starting a
  // new project from it does not leave an empty project behind.
  const doc = withSampleProducts(emptyDoc());
  markScratchDoc(doc.meta.id);
  return doc;
}

let scratchDocId: string | null = null;
let unresolvedId: string | null = null;

/** The doc with this id stays unsaved until its first edit. */
export function markScratchDoc(id: string): void {
  scratchDocId = id;
}

export function isUntouchedScratch(state: { meta: { id: string }; dirty: number }): boolean {
  return state.meta.id === scratchDocId && state.dirty === 0;
}

export type TabConflictKind = 'deleted' | 'changed';

export interface TabConflict {
  projectId: string;
  kind: TabConflictKind;
}

export interface AutosaveHandle {
  stop(): void;
  flush(): void;
  conflict(): TabConflict | null;
  subscribeConflict(listener: (conflict: TabConflict | null) => void): () => void;
  /** Nothing in this tab is newer than what it last loaded or saved. */
  isClean(): boolean;
  /**
   * Loads the stored copy and resumes autosave. False when the project is
   * gone; the most recent other project, or a fresh sample, opens instead.
   */
  reloadStored(): boolean;
  /** Saves this tab's version under a new id and resumes autosave on it. */
  keepMine(name?: string): boolean;
}

function firstStoredProject(excludeId: string): ProjectDoc | null {
  for (const summary of listProjects()) {
    if (summary.id === excludeId) continue;
    const doc = loadProject(summary.id);
    if (doc) return doc;
  }
  return null;
}

function rememberOpenedDoc(meta: { id: string; name: string; updatedAt: string }): void {
  if (!hasStoredProject(meta.id)) localVersions.delete(meta.id);
  else localVersions.set(meta.id, { updatedAt: meta.updatedAt, name: meta.name });
}

/**
 * Debounced autosave driven by the store's dirty counter. It also watches
 * other tabs: storage events never reach the tab that wrote, so when one
 * arrives for the open project another tab deleted or re-saved it, and
 * saving pauses until the user resolves the clash.
 */
export function startAutosave(): AutosaveHandle {
  let timer: ReturnType<typeof setTimeout> | null = null;
  let lastSaved = useProjectStore.getState().dirty;
  let lastSavedDocId = useProjectStore.getState().meta.id;
  let trackedId = lastSavedDocId;
  let conflict: TabConflict | null = null;
  const listeners = new Set<(conflict: TabConflict | null) => void>();
  rememberOpenedDoc(useProjectStore.getState().meta);

  const isSaved = (state: { meta: { id: string }; dirty: number }): boolean =>
    isUntouchedScratch(state) || (state.meta.id === lastSavedDocId && state.dirty === lastSaved);

  const setConflict = (next: TabConflict | null, chosen = false) => {
    if (chosen && conflict) dropReplaced(conflict.projectId);
    conflict = next;
    pausedProjectId = next?.projectId ?? null;
    if (next && timer) {
      clearTimeout(timer);
      timer = null;
    }
    useProjectStore.getState().setSavePaused(next !== null);
    for (const listener of listeners) listener(next);
  };

  const save = () => {
    timer = null;
    const state = useProjectStore.getState();
    if (conflict || isSaved(state)) return;
    const ok = saveProject(docFromState(state));
    if (ok) {
      lastSavedDocId = state.meta.id;
      lastSaved = state.dirty;
    }
    useProjectStore.getState().setSaveFailed(!ok);
  };

  const schedule = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(save, SAVE_DEBOUNCE_MS);
  };

  const unsubscribe = useProjectStore.subscribe((state) => {
    if (state.meta.id !== trackedId) {
      trackedId = state.meta.id;
      if (conflict) setConflict(null);
      rememberOpenedDoc(state.meta);
    }
    if (conflict || isSaved(state)) return;
    schedule();
  });

  const onStorage = (event: StorageEvent) => {
    if (conflict) return;
    const id = useProjectStore.getState().meta.id;
    const key = accountLocalKey(projectKey(id));
    const indexKey = projectIndexKey();
    if (event.key !== null && event.key !== key && event.key !== indexKey) return;
    try {
      if (event.storageArea && event.storageArea !== window.localStorage) return;
    } catch {
      return;
    }
    const local = localVersions.get(id);
    if (!local) return;
    const raw = event.key === key ? event.newValue : readStored(projectKey(id));
    if (raw === null) {
      setConflict({ projectId: id, kind: 'deleted' });
      return;
    }
    if (event.key === indexKey) return;
    const stored = parseVersion(raw);
    if (!stored) return;
    if (
      stored.updatedAt > local.updatedAt ||
      (stored.updatedAt === local.updatedAt && stored.name !== local.name)
    ) {
      setConflict({ projectId: id, kind: 'changed' });
    } else if (stored.updatedAt < local.updatedAt) {
      // A tab that missed this tab's save wrote an older copy; put ours back.
      lastSaved = Number.NaN;
      schedule();
    }
  };

  const watching = typeof window !== 'undefined' && typeof window.addEventListener === 'function';
  if (watching) window.addEventListener('storage', onStorage);

  const resumeClash = () => {
    const { id } = useProjectStore.getState().meta;
    if (unresolvedId !== id) return;
    unresolvedId = null;
    // This tab's copy is stored only beside the newer one, so it does not count as saved.
    lastSaved = Number.NaN;
    setConflict({ projectId: id, kind: 'changed' });
  };
  resumeClash();

  // A departing account's open project must not autosave into the next one's storage.
  let departures = currentAccountSession().departureCount;
  const stopAccountWatch = subscribeAccountSession(() => {
    const { departureCount } = currentAccountSession();
    if (departureCount === departures) return;
    departures = departureCount;
    if (timer) clearTimeout(timer);
    timer = null;
    localVersions.clear();
    if (conflict) setConflict(null);
    const next = loadInitialDoc();
    rememberOpenedDoc(next.meta);
    lastSavedDocId = next.meta.id;
    lastSaved = 0;
    useProjectStore.getState().loadDoc(next);
    resumeClash();
  });

  const stopCloudHydration = hydrateCloudProjects({
    normalizeIndex,
    normalizeDoc,
    listProjects,
    load: (id, accountId) => readStoredJson(projectKey(id), normalizeDoc, accountId),
    storedAt(id, accountId) {
      const raw = readRaw(accountLocalKey(projectKey(id), accountId));
      return raw === null ? null : (parseVersion(raw)?.updatedAt ?? '');
    },
    adopt(doc, accountId) {
      const { id } = doc.meta;
      const key = accountLocalKey(projectKey(id), accountId);
      const replaced = readRaw(key);
      // The open project's copy is kept until the user has picked between the two.
      const open = replaced !== null && !conflict && useProjectStore.getState().meta.id === id;
      if (open && !keepReplaced(id, replaced ?? '', accountId)) return false;
      const written = writeJson(key, doc);
      // No storage event reaches the tab that wrote, so the open project hears of it here.
      if (written) onStorage({ key, newValue: readRaw(key), storageArea: null } as StorageEvent);
      if (open && conflict?.projectId !== id) dropReplaced(id, accountId);
      return written;
    },
    writeIndex: (entries, accountId) => void writeJson(projectIndexKey(accountId), entries),
  });

  return {
    stop() {
      unsubscribe();
      stopAccountWatch();
      stopCloudHydration();
      if (watching) window.removeEventListener('storage', onStorage);
      if (timer) clearTimeout(timer);
      if (conflict && pausedProjectId === conflict.projectId) pausedProjectId = null;
      if (conflict) useProjectStore.getState().setSavePaused(false);
      listeners.clear();
    },
    flush() {
      if (timer) clearTimeout(timer);
      save();
      flushCloudUploads();
    },
    conflict: () => conflict,
    subscribeConflict(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    isClean: () => isSaved(useProjectStore.getState()),
    reloadStored() {
      if (timer) clearTimeout(timer);
      timer = null;
      const openId = useProjectStore.getState().meta.id;
      const stored = loadProject(openId);
      const next = stored ?? firstStoredProject(openId);
      setConflict(null, true);
      if (next) {
        rememberOpenedDoc(next.meta);
        lastSavedDocId = next.meta.id;
        lastSaved = 0;
        useProjectStore.getState().loadDoc(next);
      } else {
        useProjectStore.getState().newProject();
        markScratchDoc(useProjectStore.getState().meta.id);
      }
      return stored !== null;
    },
    keepMine(name) {
      const state = useProjectStore.getState();
      const meta = makeMeta(name || state.meta.name);
      const ok = saveProject({ ...docFromState(state), meta });
      useProjectStore.getState().setSaveFailed(!ok);
      if (!ok) return false;
      if (timer) clearTimeout(timer);
      timer = null;
      lastSavedDocId = meta.id;
      lastSaved = state.dirty;
      setConflict(null, true);
      useProjectStore.setState({ meta });
      return true;
    },
  };
}

/** Saves pending edits; if some still are not stored, asks before leaving. */
export function flushOnUnload(
  autosave: AutosaveHandle,
  event: Pick<BeforeUnloadEvent, 'preventDefault' | 'returnValue'>,
): void {
  autosave.flush();
  if (autosave.isClean()) return;
  event.preventDefault();
  event.returnValue = true;
}

export function exportProjectJson(doc: ProjectDoc): string {
  return JSON.stringify({ app: 'pricetag-studio', version: 1, project: doc }, null, 2);
}

export function importProjectJson(text: string): ProjectDoc | null {
  try {
    const parsed = JSON.parse(text) as { project?: unknown } | ProjectDoc;
    const candidate = 'project' in parsed && parsed.project ? parsed.project : parsed;
    const doc = normalizeDoc(candidate);
    if (!doc) return null;
    const { id, updatedAt } = makeMeta(doc.meta.name);
    return { ...doc, meta: { ...doc.meta, id, updatedAt } };
  } catch {
    return null;
  }
}
