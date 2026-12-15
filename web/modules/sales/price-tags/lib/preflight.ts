import { countLabel as plural } from '@/lib/utils/plural';
import type {
  Frame,
  LabelData,
  LabelElement,
  LabelNodeShape,
  PriceField,
  Product,
  ProjectSettings,
  Symbology,
} from '../types';
import { encodeBarcode, repairCheckDigit, suggestSymbology } from './barcode';
import { BINDING_TOKENS, tokenRanges, unknownTokens, usedTokens } from './bindings';
import { isoDay, isPastIsoDay } from './dates';
import { containsArabic, getFont } from './fonts';
import { codeSourceValue, elementPrintedText, shapeOutlinePoints } from './labelRender';
import { UNIT_LABELS, chargedPrice, unitPrice } from './pricing';
import { encodeQr } from './qr';
import { isRuleHidden } from './visibility';

export type PreflightStatus = 'pass' | 'warning' | 'error';

/**
 * Where the fix for a check lives: a design, one of its elements, a product,
 * or the Brand kit.
 */
export type PreflightTarget =
  | { kind: 'design'; nodeId: string; elementId?: string | undefined }
  | { kind: 'product'; productId: string }
  | { kind: 'brand' };

export interface PreflightCheck {
  id: string;
  label: string;
  detail: string;
  status: PreflightStatus;
  count?: number | undefined;
  /** What to open to fix a failing check, in canvas or product-list order. */
  targets?: PreflightTarget[] | undefined;
}

export interface PreflightReport {
  score: number;
  ready: boolean;
  checks: PreflightCheck[];
}

export interface PreflightInput {
  nodes: LabelNodeShape[];
  products: Record<string, Product>;
  settings: ProjectSettings;
  /** Product list order for product targets; defaults to the record order. */
  productOrder?: readonly string[] | undefined;
  /** YYYY-MM-DD that offer end dates are compared with; defaults to today. */
  today?: string | undefined;
}

const STATUS_POINTS: Record<PreflightStatus, number> = {
  pass: 0,
  warning: 7,
  error: 18,
};

/**
 * Checks that overlap another check or are advisory cost less, so a bilingual
 * or master-list project is not scored as harshly as a blank price.
 */
const CHECK_WEIGHTS: Readonly<Record<string, number>> = {
  barcodes: 0.5,
  duplicates: 0.5,
  'unit-price': 0.5,
  untagged: 0.25,
  'arabic-names': 0.5,
  'arabic-font': 0.5,
  'mixed-digits': 0.5,
};

export function preflightScore(
  checks: ReadonlyArray<Pick<PreflightCheck, 'id' | 'status'>>,
): number {
  const penalty = checks.reduce(
    (total, check) => total + STATUS_POINTS[check.status] * (CHECK_WEIGHTS[check.id] ?? 1),
    0,
  );
  return Math.max(0, Math.round(100 - penalty));
}

const PRODUCT_TOKENS = new Set(
  BINDING_TOKENS.filter((token) => token.group === 'product' || token.group === 'price')
    .map((token) => token.id)
    .filter((id) => id !== 'currency'),
);

const PRODUCT_PRICE_FIELDS = new Set<PriceField>([
  'price',
  'pricePerPack',
  'saveAmount',
  'unitPrice',
]);

const PRODUCT_PRICE_TOKENS = ['price', 'save', 'pctOff', 'unitPrice', 'multiBuySave'];

/** Split from the selling price, but blank until the project has a VAT rate. */
const VAT_PRICE_FIELDS = new Set<PriceField>(['priceExVat', 'vatAmount']);
const VAT_PRICE_TOKENS = ['priceExVat', 'vatAmount'];

const GTIN_SYMBOLOGIES = new Set<Symbology>(['EAN13', 'EAN8', 'UPC', 'ITF14']);

const WESTERN_DIGIT = /[0-9]/;
const EASTERN_DIGIT = /[٠-٩۰-۹]/;
/**
 * Tokens that print product data as typed (codes, free-text offer dates), so
 * their digits do not follow the element's script.
 */
const FIXED_DIGIT_TOKENS = new Set(['barcode', 'sku', 'validFrom', 'validUntil', 'offerPeriod']);

/** The content without fixed-digit tokens, whatever modifiers they carry. */
function withoutFixedDigitTokens(content: string): string {
  let text = '';
  let at = 0;
  for (const range of tokenRanges(content)) {
    if (!FIXED_DIGIT_TOKENS.has(range.token)) continue;
    text += content.slice(at, range.start);
    at = range.end;
  }
  return text + content.slice(at);
}

/** Elements that print for this product: not hidden, and their showWhen rule holds. */
function visibleElements(
  node: LabelNodeShape,
  product: Product | null,
  settings: ProjectSettings,
): LabelElement[] {
  return node.data.elements.filter(
    (element) => !element.hidden && !isRuleHidden(element, product, settings),
  );
}

function usesToken(element: LabelElement, tokens: readonly string[]): boolean {
  return (
    element.type === 'text' && usedTokens(element.content).some((token) => tokens.includes(token))
  );
}

/** Asked of designs without a product, which show every rule-bound element. */
function needsProduct(node: LabelNodeShape, settings: ProjectSettings): boolean {
  return visibleElements(node, null, settings).some((element) => {
    if (element.type === 'price') return true;
    if (element.type === 'barcode' || element.type === 'qrcode') {
      return element.source !== 'literal';
    }
    return (
      element.type === 'text' &&
      usedTokens(element.content).some((token) => PRODUCT_TOKENS.has(token))
    );
  });
}

function printsProductPrice(
  node: LabelNodeShape,
  product: Product,
  settings: ProjectSettings,
): boolean {
  const vat = settings.vatRate !== undefined;
  return visibleElements(node, product, settings).some(
    (element) =>
      (element.type === 'price' &&
        (PRODUCT_PRICE_FIELDS.has(element.field) ||
          (vat && VAT_PRICE_FIELDS.has(element.field)))) ||
      usesToken(element, PRODUCT_PRICE_TOKENS) ||
      (vat && usesToken(element, VAT_PRICE_TOKENS)),
  );
}

function printsUnitPrice(
  node: LabelNodeShape,
  product: Product,
  settings: ProjectSettings,
): boolean {
  return visibleElements(node, product, settings).some(
    (element) =>
      (element.type === 'price' && element.field === 'unitPrice') ||
      usesToken(element, ['unitPrice']),
  );
}

/** A barcode a scanner reads as a GTIN, so a wrong check digit fails at the till. */
function scansProductGtin(
  node: LabelNodeShape,
  product: Product,
  settings: ProjectSettings,
): boolean {
  return visibleElements(node, product, settings).some(
    (element) =>
      element.type === 'barcode' &&
      element.source === 'barcode' &&
      GTIN_SYMBOLOGIES.has(element.symbology),
  );
}

function listNames(names: string[]): string {
  const shown = names.slice(0, 3).map((name) => `{${name}}`);
  if (names.length > 3) shown.push(`${names.length - 3} more`);
  return shown.length > 1
    ? `${shown.slice(0, -1).join(', ')} and ${shown[shown.length - 1]}`
    : shown[0]!;
}

interface VariableGaps {
  empty: string[];
  missing: string[];
  used: number;
  /** The first text on each design that prints an empty or unknown name. */
  targets: PreflightTarget[];
}

/** Variables used by visible text with no value, and {names} nothing defines. */
function variableGaps(
  nodes: readonly LabelNodeShape[],
  settings: ProjectSettings,
  productFor: (node: LabelNodeShape) => Product | null,
): VariableGaps {
  const variables = settings.variables ?? [];
  const values = new Map(variables.map((entry) => [entry.key, entry.value]));
  const empty = new Set<string>();
  const missing = new Set<string>();
  const used = new Set<string>();
  const targets: PreflightTarget[] = [];
  for (const node of nodes) {
    let first: LabelElement | undefined;
    for (const element of visibleElements(node, productFor(node), settings)) {
      if (element.type !== 'text') continue;
      let gap = false;
      for (const token of usedTokens(element.content, variables)) {
        const value = values.get(token);
        if (value === undefined) continue;
        used.add(token);
        if (value.trim() === '') {
          empty.add(token);
          gap = true;
        }
      }
      for (const token of unknownTokens(element.content, variables)) {
        missing.add(token);
        gap = true;
      }
      if (gap) first ??= element;
    }
    if (first) targets.push(designTarget(node, first));
  }
  return {
    empty: [...empty],
    missing: [...missing],
    used: used.size,
    targets,
  };
}

function variablesDetail(gaps: VariableGaps): string {
  const parts: string[] = [];
  if (gaps.empty.length > 0)
    parts.push(
      `${listNames(gaps.empty)} ${gaps.empty.length === 1 ? 'has' : 'have'} no value, so text using ${gaps.empty.length === 1 ? 'it' : 'them'} may print blank.`,
    );
  if (gaps.missing.length > 0)
    parts.push(
      `${listNames(gaps.missing)} ${gaps.missing.length === 1 ? 'is not a field or project variable' : 'are not fields or project variables'}, so ${gaps.missing.length === 1 ? 'it prints' : 'they print'} as typed.`,
    );
  if (parts.length > 0) return parts.join(' ');
  return gaps.used > 0
    ? 'Every project variable on the artwork has a value.'
    : 'No text uses a project variable or an unknown field.';
}

const TRIM_EPSILON_MM = 1e-6;

interface Extent {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

function frameCorners(frame: Frame): Array<{ xMm: number; yMm: number }> {
  const { xMm, yMm, wMm, hMm } = frame;
  return [
    { xMm, yMm },
    { xMm: xMm + wMm, yMm },
    { xMm: xMm + wMm, yMm: yMm + hMm },
    { xMm, yMm: yMm + hMm },
  ];
}

/**
 * The extent of what an element draws once rotated about its frame centre:
 * the outline of polygon shapes, the exact ellipse, and the frame for
 * everything else.
 */
function drawnExtent(element: LabelElement): Extent {
  const { frame } = element;
  const angle = ((frame.rotationDeg ?? 0) * Math.PI) / 180;
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;

  if (element.type === 'shape' && element.shape === 'ellipse') {
    const rx = frame.wMm / 2;
    const ry = frame.hMm / 2;
    const halfW = angle === 0 ? rx : Math.hypot(rx * cos, ry * sin);
    const halfH = angle === 0 ? ry : Math.hypot(rx * sin, ry * cos);
    return {
      minX: cx - halfW,
      minY: cy - halfH,
      maxX: cx + halfW,
      maxY: cy + halfH,
    };
  }

  const points =
    (element.type === 'shape' ? shapeOutlinePoints(element) : null) ?? frameCorners(frame);
  const extent: Extent = {
    minX: Infinity,
    minY: Infinity,
    maxX: -Infinity,
    maxY: -Infinity,
  };
  for (const point of points) {
    const dx = point.xMm - cx;
    const dy = point.yMm - cy;
    const x = angle === 0 ? point.xMm : cx + dx * cos - dy * sin;
    const y = angle === 0 ? point.yMm : cy + dx * sin + dy * cos;
    extent.minX = Math.min(extent.minX, x);
    extent.minY = Math.min(extent.minY, y);
    extent.maxX = Math.max(extent.maxX, x);
    extent.maxY = Math.max(extent.maxY, y);
  }
  return extent;
}

function outsideElement(
  node: LabelNodeShape,
  product: Product | null,
  settings: ProjectSettings,
): LabelElement | undefined {
  const { widthMm, heightMm } = node.data.size;
  return visibleElements(node, product, settings).find((element) => {
    const { minX, minY, maxX, maxY } = drawnExtent(element);
    return (
      minX < -TRIM_EPSILON_MM ||
      minY < -TRIM_EPSILON_MM ||
      maxX > widthMm + TRIM_EPSILON_MM ||
      maxY > heightMm + TRIM_EPSILON_MM
    );
  });
}

/**
 * Visible barcodes and QR codes the exports will leave blank because their
 * value is empty or cannot be encoded. Product-sourced codes on a design
 * without a product are left to the product binding checks, and codes a
 * showWhen rule drops for the product are not exported at all.
 */
function unprintableCodes(
  data: LabelData,
  product: Product | null,
  settings: ProjectSettings,
): LabelElement[] {
  return data.elements.filter((element) => {
    if (element.hidden || isRuleHidden(element, product, settings)) {
      return false;
    }
    if (element.type !== 'barcode' && element.type !== 'qrcode') return false;
    if (element.source !== 'literal' && !product) return false;
    const value = codeSourceValue(element.source, element.literal, product);
    if (!value) return true;
    return element.type === 'barcode'
      ? encodeBarcode(value, element.symbology).error !== null
      : encodeQr(value, element.ecLevel).error !== null;
  });
}

export function unprintableCodeCount(
  data: LabelData,
  product: Product | null,
  settings: ProjectSettings,
): number {
  return unprintableCodes(data, product, settings).length;
}

/**
 * The GTIN rules a product barcode must satisfy: those of the barcodes that
 * print it, or the symbology its digits suggest when none does. A 12-digit
 * value is a complete UPC-A but only the data digits of an EAN-13.
 */
function barcodeSymbologies(
  product: Product,
  barcode: string,
  designs: readonly LabelNodeShape[],
  settings: ProjectSettings,
): Symbology[] {
  const printed = designs.flatMap((node) =>
    visibleElements(node, product, settings).flatMap((element) =>
      element.type === 'barcode' && element.source === 'barcode' ? [element.symbology] : [],
    ),
  );
  const suggested = suggestSymbology(barcode);
  if (printed.length === 0) return [suggested];
  return printed.map((symbology) => (GTIN_SYMBOLOGIES.has(symbology) ? symbology : suggested));
}

function hasWrongCheckDigit(
  product: Product,
  barcode: string,
  designs: readonly LabelNodeShape[],
  settings: ProjectSettings,
): boolean {
  return barcodeSymbologies(product, barcode, designs, settings).some(
    (symbology) => repairCheckDigit(barcode, symbology) !== null,
  );
}

/** Text and price elements split by the digit systems they print. */
function digitStyles(
  node: LabelNodeShape,
  product: Product | null,
  settings: ProjectSettings,
): { western: LabelElement[]; eastern: LabelElement[] } {
  const western: LabelElement[] = [];
  const eastern: LabelElement[] = [];
  for (const element of visibleElements(node, product, settings)) {
    const printable =
      element.type === 'text'
        ? {
            ...element,
            content: withoutFixedDigitTokens(element.content),
          }
        : element;
    const text = elementPrintedText(printable, product, settings);
    if (!text) continue;
    if (WESTERN_DIGIT.test(text)) western.push(element);
    if (EASTERN_DIGIT.test(text)) eastern.push(element);
  }
  return { western, eastern };
}

function latinFontArabicElement(
  node: LabelNodeShape,
  product: Product | null,
  settings: ProjectSettings,
): LabelElement | undefined {
  return visibleElements(node, product, settings).find((element) => {
    if (element.type !== 'text' && element.type !== 'price') return false;
    if (getFont(element.style.fontToken).supportsArabic) return false;
    const text = elementPrintedText(element, product, settings);
    return text !== null && containsArabic(text);
  });
}

function verb(count: number, singular: string, pluralForm: string): string {
  return count === 1 ? singular : pluralForm;
}

const UNIT_BASIS_LABEL: Record<ProjectSettings['unitPriceBasis'], string> = {
  kg: 'kg',
  '100g': '100 g',
  l: 'litre',
  '100ml': '100 ml',
};

const BASIS_BASE: Record<ProjectSettings['unitPriceBasis'], 'mass' | 'volume'> = {
  kg: 'mass',
  '100g': 'mass',
  l: 'volume',
  '100ml': 'volume',
};

/** What a product is sold by, and the basis setting that would fit it. */
const BASE_FIX = {
  mass: { sold: 'weight', basis: 'Per kg' },
  volume: { sold: 'volume', basis: 'Per litre' },
} as const;

/** Why a unit price cannot be worked out — each wants different advice. */
type UnitPriceProblem = 'mass' | 'volume' | 'uncountable' | 'data';

function unitPriceProblem(
  product: Product,
  basis: ProjectSettings['unitPriceBasis'],
): UnitPriceProblem {
  const { packQty, unit } = product;
  const measure = unit === undefined ? undefined : UNIT_LABELS[unit];
  if (measure === undefined || packQty === undefined || !(packQty > 0)) return 'data';
  // A unit the basis already covers leaves the price itself as the problem.
  if (measure.base === BASIS_BASE[basis]) return 'data';
  return measure.base === 'mass' || measure.base === 'volume' ? measure.base : 'uncountable';
}

function unitPriceClause(problem: UnitPriceProblem, count: number, total: number): string {
  if (problem === 'data') {
    return count === total
      ? 'add a pack quantity and a matching unit'
      : `${plural(count, 'product')} ${verb(count, 'needs', 'need')} a pack quantity and a matching unit`;
  }
  const subject =
    count === total
      ? `${verb(count, 'it', 'they')} ${verb(count, 'is', 'are')}`
      : `${plural(count, 'product')} ${verb(count, 'is', 'are')}`;
  if (problem === 'uncountable') {
    return `${subject} sold by the piece, which no basis covers — take the unit price off ${verb(count, 'that tag', 'those tags')}`;
  }
  return `${subject} sold by ${BASE_FIX[problem].sold} — switch Unit price basis to ${BASE_FIX[problem].basis}`;
}

/**
 * Advice per cause, so a product that already has its pack quantity and unit
 * is not sent back to edit them when the basis is what does not fit.
 */
function unitPriceAdvice(
  failing: readonly Product[],
  basis: ProjectSettings['unitPriceBasis'],
): string {
  const counts = new Map<UnitPriceProblem, number>();
  for (const product of failing) {
    const problem = unitPriceProblem(product, basis);
    counts.set(problem, (counts.get(problem) ?? 0) + 1);
  }
  const clauses = (['mass', 'volume', 'uncountable', 'data'] as const)
    .filter((problem) => counts.has(problem))
    .map((problem) => unitPriceClause(problem, counts.get(problem) ?? 0, failing.length));
  return `${plural(failing.length, 'product')} cannot show a price per ${UNIT_BASIS_LABEL[basis]}: ${clauses.join('; ')}.`;
}

function designTarget(node: LabelNodeShape, element?: LabelElement): PreflightTarget {
  return element
    ? { kind: 'design', nodeId: node.id, elementId: element.id }
    : { kind: 'design', nodeId: node.id };
}

function productTarget(product: Product): PreflightTarget {
  return { kind: 'product', productId: product.id };
}

function statusFor(failing: number, severity: Exclude<PreflightStatus, 'pass'>): PreflightStatus {
  return failing === 0 ? 'pass' : severity;
}

export function buildPreflightReport(input: PreflightInput): PreflightReport {
  const { nodes, products, settings } = input;
  const today = input.today ?? isoDay(new Date());
  const checks: PreflightCheck[] = [];

  const productFor = (node: LabelNodeShape): Product | null =>
    node.data.productId ? (products[node.data.productId] ?? null) : null;

  const listOrder = [...new Set([...(input.productOrder ?? []), ...Object.keys(products)])];
  const orderedProducts = listOrder
    .map((id) => products[id])
    .filter((product): product is Product => Boolean(product));

  const designsByProduct = new Map<string, LabelNodeShape[]>();
  for (const node of nodes) {
    const product = productFor(node);
    if (!product) continue;
    const designs = designsByProduct.get(product.id) ?? [];
    designs.push(node);
    designsByProduct.set(product.id, designs);
  }
  const taggedProducts = orderedProducts.filter((product) => designsByProduct.has(product.id));
  const designsOf = (product: Product) => designsByProduct.get(product.id) ?? [];

  const productCheck = (
    check: Omit<PreflightCheck, 'status' | 'count' | 'targets' | 'detail'>,
    failing: Product[],
    severity: Exclude<PreflightStatus, 'pass'>,
    detail: { pass: string; fail: (count: number) => string },
  ) => {
    checks.push({
      ...check,
      detail: failing.length === 0 ? detail.pass : detail.fail(failing.length),
      status: statusFor(failing.length, severity),
      count: failing.length,
      targets: failing.map(productTarget),
    });
  };

  const designCheck = (
    check: Omit<PreflightCheck, 'status' | 'count' | 'targets' | 'detail'>,
    failing: PreflightTarget[],
    severity: Exclude<PreflightStatus, 'pass'>,
    detail: { pass: string; fail: (count: number) => string },
  ) => {
    checks.push({
      ...check,
      detail: failing.length === 0 ? detail.pass : detail.fail(failing.length),
      status: statusFor(failing.length, severity),
      count: failing.length,
      targets: failing,
    });
  };

  checks.push({
    id: 'designs',
    label: 'Campaign has artwork',
    detail:
      nodes.length > 0
        ? `${plural(nodes.length, 'design')} on canvas.`
        : 'Choose a template or add a design before export.',
    status: nodes.length > 0 ? 'pass' : 'error',
    count: nodes.length,
  });

  designCheck(
    { id: 'photos', label: 'Product photos are filled' },
    nodes.flatMap((node) => {
      const product = productFor(node);
      const slot = visibleElements(node, product, settings).find(
        (element) => element.type === 'image' && element.src === '' && !product?.imageSrc,
      );
      return slot ? [designTarget(node, slot)] : [];
    }),
    'error',
    {
      pass: 'Every visible image slot will export.',
      fail: (count) =>
        `${plural(count, 'design')} ${verb(count, 'has', 'have')} an empty image slot.`,
    },
  );

  designCheck(
    { id: 'products', label: 'Dynamic fields have products' },
    nodes
      .filter((node) => needsProduct(node, settings) && !productFor(node))
      .map((node) => designTarget(node)),
    'error',
    {
      pass: 'Product names, prices and codes can resolve.',
      fail: (count) => `${plural(count, 'design')} ${verb(count, 'needs', 'need')} a product.`,
    },
  );

  productCheck(
    { id: 'prices', label: 'Prices are above zero' },
    taggedProducts.filter(
      (product) =>
        !(product.price > 0 && chargedPrice(product, settings) > 0) &&
        designsOf(product).some((node) => printsProductPrice(node, product, settings)),
    ),
    'error',
    {
      pass: 'Every printed price is more than zero.',
      fail: (count) => `${plural(count, 'product')} would print a price of zero or less.`,
    },
  );

  productCheck(
    { id: 'pricing', label: 'Sale pricing is credible' },
    taggedProducts.filter(
      (product) =>
        product.oldPrice !== undefined && product.oldPrice <= chargedPrice(product, settings),
    ),
    'warning',
    {
      pass: 'Was prices are higher than offer prices.',
      fail: (count) =>
        `${plural(count, 'sale price')} ${verb(count, 'is', 'are')} not below the was price.`,
    },
  );

  productCheck(
    { id: 'dates', label: 'Offers have an end date' },
    taggedProducts.filter(
      (product) =>
        product.oldPrice !== undefined &&
        product.oldPrice > chargedPrice(product, settings) &&
        !product.validUntil,
    ),
    'warning',
    {
      pass: 'Discounted products include offer timing.',
      fail: (count) =>
        `${plural(count, 'discounted product')} ${verb(count, 'has', 'have')} no end date.`,
    },
  );

  productCheck(
    { id: 'expired', label: 'Offers are still running' },
    taggedProducts.filter((product) => isPastIsoDay(product.validUntil, today)),
    'error',
    {
      pass: 'No tagged offer has passed its end date.',
      fail: (count) =>
        `${plural(count, 'product')} ${verb(count, 'has', 'have')} an offer that ended before today.`,
    },
  );

  designCheck(
    { id: 'codes', label: 'Barcodes and QR codes encode' },
    nodes.flatMap((node) => {
      const [first] = unprintableCodes(node.data, productFor(node), settings);
      return first ? [designTarget(node, first)] : [];
    }),
    'error',
    {
      pass: 'Every visible barcode and QR code will print.',
      fail: (count) =>
        `${plural(count, 'design')} ${verb(count, 'has', 'have')} a barcode or QR code that is empty or invalid and will print blank.`,
    },
  );

  const wrongCheckDigits = taggedProducts.filter((product) => {
    const barcode = product.barcode?.trim() ?? '';
    return barcode !== '' && hasWrongCheckDigit(product, barcode, designsOf(product), settings);
  });
  productCheck(
    { id: 'barcodes', label: 'Product barcodes have valid check digits' },
    wrongCheckDigits,
    wrongCheckDigits.some((product) =>
      designsOf(product).some((node) => scansProductGtin(node, product, settings)),
    )
      ? 'error'
      : 'warning',
    {
      pass: 'Tagged product barcodes pass their check digit.',
      fail: (count) =>
        `${plural(count, 'product')} ${verb(count, 'has', 'have')} a barcode with a wrong check digit, so it will not scan.`,
    },
  );

  const byBarcode = new Map<string, Product[]>();
  const bySku = new Map<string, Product[]>();
  for (const product of orderedProducts) {
    const barcode = (product.barcode ?? '').replace(/[\s-]/g, '');
    const sku = (product.sku ?? '').trim().toLowerCase();
    if (barcode) byBarcode.set(barcode, [...(byBarcode.get(barcode) ?? []), product]);
    if (sku) bySku.set(sku, [...(bySku.get(sku) ?? []), product]);
  }
  const sharedBarcodes = [...byBarcode.values()].filter((group) => group.length > 1);
  const sharedSkus = [...bySku.values()].filter((group) => group.length > 1);
  const duplicated = new Set(
    [...sharedBarcodes, ...sharedSkus].flat().map((product) => product.id),
  );
  const sharedParts = [
    sharedBarcodes.length > 0 ? plural(sharedBarcodes.length, 'barcode') : '',
    sharedSkus.length > 0 ? plural(sharedSkus.length, 'SKU') : '',
  ].filter(Boolean);
  productCheck(
    { id: 'duplicates', label: 'Barcodes and SKUs are unique' },
    orderedProducts.filter((product) => duplicated.has(product.id)),
    'warning',
    {
      pass: 'No two products share a barcode or SKU.',
      fail: () =>
        `${sharedParts.join(' and ')} ${verb(sharedBarcodes.length + sharedSkus.length, 'is', 'are each')} used by more than one product.`,
    },
  );

  const unitPriceFailures = settings.showUnitPrice
    ? taggedProducts.filter(
        (product) =>
          designsOf(product).some((node) => printsUnitPrice(node, product, settings)) &&
          unitPrice(
            { ...product, price: chargedPrice(product, settings) },
            settings.unitPriceBasis,
          ) === null,
      )
    : [];
  productCheck(
    { id: 'unit-price', label: 'Unit prices can be worked out' },
    unitPriceFailures,
    'warning',
    {
      pass: settings.showUnitPrice
        ? 'Every unit-price line has a pack quantity and unit.'
        : 'Unit prices are switched off for this project.',
      fail: () => unitPriceAdvice(unitPriceFailures, settings.unitPriceBasis),
    },
  );

  productCheck(
    { id: 'untagged', label: 'Every product has a tag' },
    taggedProducts.length > 0
      ? orderedProducts.filter((product) => !designsByProduct.has(product.id))
      : [],
    'warning',
    {
      pass:
        taggedProducts.length > 0 || orderedProducts.length === 0
          ? 'Every product has a tag on the canvas.'
          : 'No design is bound to a product yet.',
      fail: (count) =>
        `${plural(count, 'product')} ${verb(count, 'has', 'have')} no tag on the canvas.`,
    },
  );

  productCheck(
    { id: 'arabic-names', label: 'Arabic names are filled in' },
    taggedProducts.filter(
      (product) =>
        !product.nameAr?.trim() &&
        !containsArabic(product.name) &&
        designsOf(product).some((node) =>
          visibleElements(node, product, settings).some((element) =>
            usesToken(element, ['nameAr']),
          ),
        ),
    ),
    'warning',
    {
      pass: 'Arabic name fields have an Arabic name to print.',
      fail: (count) =>
        `${plural(count, 'product')} ${verb(count, 'has', 'have')} no Arabic name, so the Arabic name prints in English.`,
    },
  );

  designCheck(
    { id: 'arabic-font', label: 'Arabic text uses an Arabic font' },
    nodes.flatMap((node) => {
      const element = latinFontArabicElement(node, productFor(node), settings);
      return element ? [designTarget(node, element)] : [];
    }),
    'warning',
    {
      pass: 'Arabic text is set in Cairo.',
      fail: (count) =>
        `${plural(count, 'design')} ${verb(count, 'sets', 'set')} Arabic text in a Latin-only font, so it prints in Cairo instead.`,
    },
  );

  designCheck(
    { id: 'mixed-digits', label: 'Each design uses one digit style' },
    nodes.flatMap((node) => {
      const { western, eastern } = digitStyles(node, productFor(node), settings);
      if (western.length === 0 || eastern.length === 0) return [];
      const odd = eastern.length < western.length ? eastern : western;
      const target =
        odd.find((element) => !(western.includes(element) && eastern.includes(element))) ?? odd[0];
      return [designTarget(node, target)];
    }),
    'warning',
    {
      pass: 'No design mixes Western and Eastern Arabic digits.',
      fail: (count) =>
        `${plural(count, 'design')} ${verb(count, 'mixes', 'mix')} Western (123) and Eastern Arabic (١٢٣) digits.`,
    },
  );

  designCheck(
    { id: 'bounds', label: 'Artwork stays inside trim' },
    nodes.flatMap((node) => {
      const element = outsideElement(node, productFor(node), settings);
      return element ? [designTarget(node, element)] : [];
    }),
    'warning',
    {
      pass: 'No visible element crosses the design edge.',
      fail: (count) =>
        `${plural(count, 'design')} ${verb(count, 'has', 'have')} artwork outside the trim area.`,
    },
  );

  const storeElements = nodes.flatMap((node) => {
    const element = visibleElements(node, productFor(node), settings).find((candidate) =>
      usesToken(candidate, ['store']),
    );
    return element ? [designTarget(node, element)] : [];
  });
  const missingStore = storeElements.length > 0 && !(settings.storeName ?? '').trim();
  checks.push({
    id: 'store',
    label: 'Store identity is complete',
    detail: missingStore
      ? 'Add a store name in the Brand kit so the store name text fills in.'
      : 'Store-name fields are ready.',
    status: missingStore ? 'warning' : 'pass',
    targets: missingStore ? [{ kind: 'brand' }, ...storeElements] : [],
  });

  const gaps = variableGaps(nodes, settings, productFor);
  const gapCount = gaps.empty.length + gaps.missing.length;
  checks.push({
    id: 'variables',
    label: 'Project variables are filled',
    detail: variablesDetail(gaps),
    status: gapCount > 0 ? 'warning' : 'pass',
    count: gapCount,
    targets: gaps.targets,
  });

  return {
    score: preflightScore(checks),
    ready: !checks.some((check) => check.status === 'error'),
    checks,
  };
}
