import { countLabel as plural } from '@/lib/utils/plural';
import type { LabelElement, LabelNodeShape, Product } from '../types';
import { isoDay, isPastIsoDay } from './dates';
import { containsArabic } from './fonts';
import { chargedPrice, unitPrice } from './pricing';
import {
  designTarget,
  digitStyles,
  hasWrongCheckDigit,
  latinFontArabicElement,
  needsProduct,
  outsideElement,
  preflightScore,
  printsProductPrice,
  printsUnitPrice,
  productTarget,
  scansProductGtin,
  statusFor,
  unitPriceAdvice,
  unprintableCodeCount,
  unprintableCodes,
  usesToken,
  variableGaps,
  variablesDetail,
  verb,
  visibleElements,
  type PreflightCheck,
  type PreflightInput,
  type PreflightReport,
  type PreflightStatus,
  type PreflightTarget,
} from './preflightChecks';

export { preflightScore, unprintableCodeCount };
export type { PreflightCheck, PreflightInput, PreflightReport, PreflightStatus, PreflightTarget };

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
