import { describe, expect, it } from 'vitest';
import { getTemplate } from '@linearbits/label-templates';
import { LABEL_SIZES, makeLabelSize } from '../catalog/sizes';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import { ptToMm } from '../lib/units';
import type {
  Product,
  ProjectSettings,
  ResolvedPolygonPrimitive,
  ResolvedTextPrimitive,
} from '../lib/types';
import { templatePreviewContext } from '../components/label/TemplatePreview';
import { templateSizeOptions } from '../gallery/galleryState';
import { instantiateTemplate } from './instantiate';

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const SIZES = [
  { widthMm: 210, heightMm: 297 },
  { widthMm: 297, heightMm: 210 },
  { widthMm: 70, heightMm: 38 },
  { widthMm: 320, heightMm: 90 },
];

/** The template's first theme with the gallery sample, or `product`. */
function resolveTemplate(
  id: string,
  size: { widthMm: number; heightMm: number },
  product?: Product,
) {
  const template = getTemplate(id);
  const preview = templatePreviewContext(template, settings);
  const data = instantiateTemplate({
    template,
    themeId: template.themes[0]!.id,
    size: makeLabelSize(null, size.widthMm, size.heightMm),
  });
  return resolveLabel(data, product ?? preview.product, {
    settings: preview.settings,
    measurer: approximateMeasurer,
  }).primitives;
}

function textPrimitive(
  primitives: ReturnType<typeof resolveTemplate>,
  elementId: string,
): ResolvedTextPrimitive {
  const found = primitives.find(
    (primitive): primitive is ResolvedTextPrimitive =>
      primitive.kind === 'text' && primitive.elementId === elementId,
  );
  if (!found) throw new Error(`no text ${elementId}`);
  return found;
}

/** Left and right of the widest line as it is aligned in its frame. */
function lineSpan(primitive: ResolvedTextPrimitive): [number, number] {
  const width = Math.max(...primitive.lines.map((line) => line.widthMm));
  const { xMm, wMm } = primitive.frame;
  const left =
    primitive.align === 'left'
      ? xMm
      : primitive.align === 'right'
        ? xMm + wMm - width
        : xMm + (wMm - width) / 2;
  return [left, left + width];
}

const DEEP_DISCOUNT: Product = {
  id: 'deep-discount',
  name: 'Roasted Coffee 250g',
  price: 100,
  oldPrice: 10000,
};

/** The discount copy must read `lines` and sit inside its starburst. */
function expectInsideBurst(
  id: string,
  size: { widthMm: number; heightMm: number },
  copyId: string,
  burstId: string,
  lines: string[],
) {
  const primitives = resolveTemplate(id, size, DEEP_DISCOUNT);
  const copy = textPrimitive(primitives, copyId);
  const burst = primitives.find(
    (primitive): primitive is ResolvedPolygonPrimitive =>
      primitive.kind === 'polygon' && primitive.elementId === burstId,
  );
  if (!burst) throw new Error('no starburst');
  expect(
    copy.lines.map((line) => line.runs.map((run) => run.text).join('')),
    `${size.widthMm}x${size.heightMm}`,
  ).toEqual(lines);

  // A starburst holds the ellipse through its inner points entirely.
  const rx = burst.frame.wMm / 2;
  const ry = burst.frame.hMm / 2;
  const cx = burst.frame.xMm + rx;
  const cy = burst.frame.yMm + ry;
  const inner = Math.hypot((burst.points[1]!.xMm - cx) / rx, (burst.points[1]!.yMm - cy) / ry);
  const [left, right] = lineSpan(copy);
  const blockMm = ptToMm(copy.sizePt * copy.lineHeight * copy.lines.length);
  const top = copy.frame.yMm + (copy.frame.hMm - blockMm) / 2;
  for (const x of [left, right]) {
    for (const y of [top, top + blockMm]) {
      expect(
        ((x - cx) / (rx * inner)) ** 2 + ((y - cy) / (ry * inner)) ** 2,
        `${size.widthMm}x${size.heightMm}`,
      ).toBeLessThanOrEqual(1);
    }
  }
}

describe('sale price lockups', () => {
  it.each(['grocery-hero-ad', 'shelf-sale'])(
    'keeps a gap between the %s was price and its price',
    (id) => {
      for (const size of SIZES) {
        const primitives = resolveTemplate(id, size);
        const wasRight = lineSpan(textPrimitive(primitives, 'was'))[1];
        const priceLeft = lineSpan(textPrimitive(primitives, 'price'))[0];
        expect(priceLeft - wasRight, `${size.widthMm}x${size.heightMm}`).toBeGreaterThanOrEqual(
          size.widthMm * 0.015,
        );
      }
    },
  );

  it('sets the grocery hero discount inside its starburst', () => {
    for (const size of SIZES) {
      expectInsideBurst('grocery-hero-ad', size, 'discount', 'discount-burst', ['-99%', 'OFF']);
    }
  });

  it('keeps the aisle deal saving amount on one line inside its starburst', () => {
    const sizes = templateSizeOptions(getTemplate('grocery-landscape-ad'));
    expect(sizes.some((size) => size.heightMm > size.widthMm)).toBe(true);
    for (const size of sizes) {
      expectInsideBurst('grocery-landscape-ad', size, 'discount-copy', 'discount', [
        'SAVE',
        'E£ 99.00',
      ]);
    }
  });

  it('keeps the fashion sale was price clear of a five-digit hero price', () => {
    for (const size of templateSizeOptions(getTemplate('fashion-sale-ad'))) {
      for (const price of [18500, 185000, 1850000]) {
        const primitives = resolveTemplate('fashion-sale-ad', size, {
          ...DEEP_DISCOUNT,
          price,
          oldPrice: Math.round(price * 1.35),
        });
        const wasRight = lineSpan(textPrimitive(primitives, 'was'))[1];
        const priceLeft = lineSpan(textPrimitive(primitives, 'price'))[0];
        expect(
          priceLeft - wasRight,
          `${size.widthMm}x${size.heightMm} ${price}`,
        ).toBeGreaterThanOrEqual(size.widthMm * 0.015);
      }
    }
  });

  it('keeps the price-first ONLY label clear of the hero price', () => {
    const signs = LABEL_SIZES.filter((size) => size.category === 'sign');
    for (const size of [...SIZES, ...signs]) {
      for (const price of [18500, 185000, 1850000]) {
        const primitives = resolveTemplate('price-first-ad', size, {
          ...DEEP_DISCOUNT,
          price,
        });
        const onlyRight = lineSpan(textPrimitive(primitives, 'only'))[1];
        const priceLeft = lineSpan(textPrimitive(primitives, 'price'))[0];
        expect(
          priceLeft - onlyRight,
          `${size.widthMm}x${size.heightMm} ${price}`,
        ).toBeGreaterThanOrEqual(size.widthMm * 0.015);
      }
    }
  });

  it('sets the shelf sale discount inside its starburst at every label size', () => {
    for (const size of [...SIZES, ...LABEL_SIZES]) {
      expectInsideBurst('shelf-sale', size, 'pct', 'burst', ['-99%']);
    }
  });
});
