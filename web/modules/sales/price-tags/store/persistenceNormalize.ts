import type {
  LabelBackground,
  LabelData,
  LabelNodeShape,
  LabelSize,
  MultiBuy,
  Product,
  ProjectDoc,
  ProjectSettings,
  ProjectSummary,
  SheetConfig,
  UnitOfMeasure,
} from '../lib/types';
import { makeId } from '../lib/elementFactory';
import { CURRENCIES, isValidDealQty, isVatRate } from '../lib/pricing';
import { normalizeVariables } from '../lib/projectVariables';
import {
  isPrintCopies,
  MAX_PRINT_COPIES,
  MAX_START_SLOT,
  PRINT_OFFSET_LIMIT_MM,
} from '../lib/sheetMath';
import { emptyDoc } from './defaults';
import {
  asString,
  finiteOr,
  H_ALIGNS,
  isBool,
  isColor,
  isFiniteNum,
  isMember,
  isRecord,
  isString,
  keepIf,
  normalizeElements,
  record,
  validGradient,
  type Loose,
} from './persistenceElements';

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

export function normalizeIndex(raw: unknown): ProjectSummary[] {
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
