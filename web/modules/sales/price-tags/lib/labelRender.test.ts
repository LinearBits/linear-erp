import { describe, expect, it } from 'vitest';
import type {
  LabelData,
  LabelElement,
  PriceElement,
  PriceStyle,
  Product,
  ProjectSettings,
  ResolvedEllipsePrimitive,
  ResolvedImagePrimitive,
  ResolvedLinePrimitive,
  ResolvedModulesPrimitive,
  ResolvedPolygonPrimitive,
  ResolvedRectPrimitive,
  ResolvedTextPrimitive,
  ShapeElement,
  Symbology,
} from '../types';
import { createElement, DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import {
  barcodeCaptionSize,
  drawnTextLayout,
  elementPrintedText,
  MIN_CAPTION_PT,
  resolveLabel,
  shapeOutlinePoints,
} from './labelRender';
import { figureHeight } from './fonts';
import { formatMoney } from './pricing';
import { visualRuns } from './runOrder';
import { approximateMeasurer } from './textMeasure';
import { ptToMm } from './units';

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const product: Product = { id: 'p1', name: 'Denim Jeans', price: 129999 };

function priceLabel(frameWMm: number): LabelData {
  const element: PriceElement = {
    id: 'price1',
    type: 'price',
    field: 'price',
    frame: { xMm: 0, yMm: 0, wMm: frameWMm, hMm: 30 },
    style: { ...DEFAULT_PRICE_STYLE },
  };
  return {
    name: 'Test label',
    templateId: null,
    size: { widthMm: 80, heightMm: 50, sizeId: null },
    productId: product.id,
    background: { fill: '#ffffff' },
    elements: [element],
  };
}

function resolvePrice(frameWMm: number): {
  sizePt: number;
  riseP: number;
} {
  const resolved = resolveLabel(priceLabel(frameWMm), product, {
    settings,
    measurer: approximateMeasurer,
  });
  const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
  const cents = primitive.lines[0]!.runs.find((run) => run.riseP > 0);
  expect(cents).toBeDefined();
  return { sizePt: primitive.sizePt, riseP: cents?.riseP ?? 0 };
}

describe('resolvePriceElement superscript rise', () => {
  const riseFactor =
    (1 - DEFAULT_PRICE_STYLE.centsScale) * figureHeight(DEFAULT_PRICE_STYLE.fontToken);

  it('computes the rise from the style size when the price fits', () => {
    const { sizePt, riseP } = resolvePrice(200);
    expect(sizePt).toBe(DEFAULT_PRICE_STYLE.sizePt);
    expect(riseP).toBeCloseTo(sizePt * riseFactor, 6);
  });

  it('scales the rise with the auto-fitted size when the price shrinks', () => {
    const { sizePt, riseP } = resolvePrice(20);
    expect(sizePt).toBeLessThan(DEFAULT_PRICE_STYLE.sizePt);
    expect(riseP).toBeCloseTo(sizePt * riseFactor, 6);
  });
});

describe('resolvePriceElement autoFit', () => {
  it('shrinks large type all the way into a small frame', () => {
    const label = priceLabel(20);
    const [element] = label.elements as [PriceElement];
    const resolved = resolveLabel(
      {
        ...label,
        elements: [
          {
            ...element,
            frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 6 },
            style: { ...element.style, sizePt: 200 },
          },
        ],
      },
      product,
      { settings, measurer: approximateMeasurer },
    );
    const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
    expect(primitive.lines[0]!.widthMm).toBeLessThanOrEqual(20);
    expect(ptToMm(primitive.sizePt * primitive.lineHeight)).toBeLessThanOrEqual(6);
  });
});

describe('price letter-spacing', () => {
  function trackedLine(letterSpacing: number) {
    const label = priceLabel(200);
    const [element] = label.elements as [PriceElement];
    const resolved = resolveLabel(
      {
        ...label,
        elements: [{ ...element, style: { ...element.style, letterSpacing } }],
      },
      product,
      { settings, measurer: approximateMeasurer },
    );
    return (resolved.primitives[0] as ResolvedTextPrimitive).lines[0];
  }

  it("tracks raised cents by the price's em, as the canvas and SVG inherit it", () => {
    const tracked = trackedLine(120);
    const untracked = trackedLine(0);
    expect(tracked!.runs.some((run) => run.scale !== 1)).toBe(true);
    const characters = tracked!.runs.reduce((count, run) => count + run.text.length, 0);
    expect(tracked!.widthMm - untracked!.widthMm).toBeCloseTo(
      ptToMm(DEFAULT_PRICE_STYLE.sizePt) * 0.12 * characters,
      6,
    );
  });
});

describe('project price presentation settings', () => {
  it('applies charm endings to primary price elements', () => {
    const resolved = resolveLabel(priceLabel(200), product, {
      settings: { ...settings, charmEnding: '0.95' },
      measurer: approximateMeasurer,
    });
    const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
    expect(primitive.lines[0]!.runs.map((run) => run.text).join('')).toContain('1,299');
    expect(primitive.lines[0]!.runs.at(-1)?.text).toBe('95');
  });

  it('suppresses unit-price elements when the setting is off', () => {
    const label = priceLabel(200);
    const element = label.elements[0] as PriceElement;
    element.field = 'unitPrice';
    const resolved = resolveLabel(
      label,
      { ...product, packQty: 1, unit: 'kg' },
      { settings, measurer: approximateMeasurer },
    );
    expect(resolved.primitives).toHaveLength(0);
  });
});

describe('price cents that are all zeros', () => {
  function priceRuns(price: number, style: Partial<PriceElement['style']>): string[] {
    const label = priceLabel(200);
    const element = label.elements[0] as PriceElement;
    element.style = {
      ...element.style,
      currencyDisplay: 'none',
      hideZeroCents: true,
      ...style,
    };
    const resolved = resolveLabel(
      label,
      { ...product, price },
      { settings, measurer: approximateMeasurer },
    );
    const primitive = resolved.primitives[0] as ResolvedTextPrimitive;
    return primitive.lines[0]!.runs.map((run) => run.text);
  }

  it('drops .00 in both the raised and inline styles', () => {
    expect(priceRuns(7000, {})).toEqual(['70']);
    expect(priceRuns(7000, { centsStyle: 'inline' })).toEqual(['70']);
  });

  it('keeps real cents so a price is never rounded away', () => {
    expect(priceRuns(7250, {})).toEqual(['72', '50']);
    expect(priceRuns(7250, { centsStyle: 'inline' })).toEqual(['72', '.50']);
  });

  it('recognises Arabic-Indic zeros', () => {
    expect(priceRuns(7000, { arabicNumerals: true })).toEqual(['٧٠']);
  });

  it('still shows .00 when the option is off', () => {
    expect(priceRuns(7000, { hideZeroCents: false })).toEqual(['70', '00']);
  });
});

function labelWith(elements: LabelElement[]): LabelData {
  return {
    name: 'Effects fixture',
    templateId: null,
    size: { widthMm: 80, heightMm: 50, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements,
  };
}

function resolveOne(
  elements: LabelElement[],
  product: Product | null = null,
  override: Partial<ProjectSettings> = {},
) {
  return resolveLabel(labelWith(elements), product, {
    settings: { ...settings, ...override },
    measurer: approximateMeasurer,
  }).primitives;
}

describe('style effects reach the resolved primitives', () => {
  it('carries a text outline and drop shadow through to the text primitive', () => {
    const [primitive] = resolveOne([
      {
        id: 'headline',
        type: 'text',
        content: 'Half price',
        frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 20 },
        style: {
          ...DEFAULT_TEXT_STYLE,
          stroke: { color: '#ffffff', widthMm: 0.6 },
          shadow: {
            dxMm: 0.5,
            dyMm: 0.8,
            blurMm: 1.2,
            color: 'rgba(0,0,0,0.4)',
          },
        },
      },
    ]) as [ResolvedTextPrimitive];

    expect(primitive.stroke).toEqual({ color: '#ffffff', widthMm: 0.6 });
    expect(primitive.shadow).toEqual({
      dxMm: 0.5,
      dyMm: 0.8,
      blurMm: 1.2,
      color: 'rgba(0,0,0,0.4)',
    });
  });

  it('drops an outline with no width and a shadow with no offset or blur', () => {
    const [primitive] = resolveOne([
      {
        id: 'headline',
        type: 'text',
        content: 'Half price',
        frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 20 },
        style: {
          ...DEFAULT_TEXT_STYLE,
          stroke: { color: '#ffffff', widthMm: 0 },
          shadow: { dxMm: 0, dyMm: 0, blurMm: 0, color: '#000000' },
        },
      },
    ]) as [ResolvedTextPrimitive];

    expect(primitive.stroke).toBeUndefined();
    expect(primitive.shadow).toBeUndefined();
  });

  it('carries an outline and shadow set on a price style', () => {
    const [primitive] = resolveOne(
      [
        {
          id: 'price',
          type: 'price',
          field: 'price',
          frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 20 },
          style: {
            ...DEFAULT_PRICE_STYLE,
            stroke: { color: '#111418', widthMm: 0.35 },
            shadow: { dxMm: 0, dyMm: 1, blurMm: 0, color: '#00000055' },
          },
        },
      ],
      product,
    ) as [ResolvedTextPrimitive];

    expect(primitive.stroke?.widthMm).toBe(0.35);
    expect(primitive.shadow?.dyMm).toBe(1);
  });

  it('scales a text outline and shadow with the size autoFit shrinks to', () => {
    const stroke = { color: '#ffffff', widthMm: 0.6 };
    const shadow = { dxMm: 0.5, dyMm: 0.8, blurMm: 1.2, color: '#00000066' };
    const style = {
      ...DEFAULT_TEXT_STYLE,
      sizePt: 40,
      autoFit: true,
      stroke,
      shadow,
    };
    const [shrunk, roomy] = resolveOne([
      {
        id: 'shrunk',
        type: 'text',
        content: 'Everything must go this weekend',
        frame: { xMm: 0, yMm: 0, wMm: 30, hMm: 10 },
        style,
      },
      {
        id: 'roomy',
        type: 'text',
        content: 'Sale',
        frame: { xMm: 0, yMm: 20, wMm: 80, hMm: 30 },
        style,
      },
    ]) as [ResolvedTextPrimitive, ResolvedTextPrimitive];

    const ratio = shrunk.sizePt / 40;
    expect(ratio).toBeLessThan(0.5);
    expect(shrunk.stroke?.color).toBe('#ffffff');
    expect(shrunk.stroke?.widthMm).toBeCloseTo(0.6 * ratio);
    expect(shrunk.shadow?.color).toBe('#00000066');
    expect(shrunk.shadow?.dxMm).toBeCloseTo(0.5 * ratio);
    expect(shrunk.shadow?.dyMm).toBeCloseTo(0.8 * ratio);
    expect(shrunk.shadow?.blurMm).toBeCloseTo(1.2 * ratio);

    expect(roomy.sizePt).toBe(40);
    expect(roomy.stroke).toEqual(stroke);
    expect(roomy.shadow).toEqual(shadow);
  });

  it('scales a price outline and shadow with the size autoFit shrinks to', () => {
    const [primitive] = resolveOne(
      [
        {
          id: 'price',
          type: 'price',
          field: 'price',
          frame: { xMm: 0, yMm: 0, wMm: 12, hMm: 20 },
          style: {
            ...DEFAULT_PRICE_STYLE,
            stroke: { color: '#111418', widthMm: 0.35 },
            shadow: { dxMm: 0, dyMm: 1, blurMm: 0, color: '#00000055' },
          },
        },
      ],
      product,
    ) as [ResolvedTextPrimitive];

    const ratio = primitive.sizePt / DEFAULT_PRICE_STYLE.sizePt;
    expect(ratio).toBeLessThan(1);
    expect(primitive.stroke?.widthMm).toBeCloseTo(0.35 * ratio);
    expect(primitive.shadow?.dxMm).toBe(0);
    expect(primitive.shadow?.dyMm).toBeCloseTo(ratio);
  });

  it('carries shape gradients and shadows onto rect and ellipse primitives', () => {
    const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 45 };
    const shadow = { dxMm: 1, dyMm: 1, blurMm: 2, color: '#00000033' };
    const [rect, ellipse] = resolveOne([
      {
        id: 'panel',
        type: 'shape',
        shape: 'rect',
        fill: '#ffffff',
        gradient,
        shadow,
        frame: { xMm: 2, yMm: 2, wMm: 30, hMm: 20 },
      },
      {
        id: 'badge',
        type: 'shape',
        shape: 'ellipse',
        fill: '#ffffff',
        gradient,
        shadow,
        frame: { xMm: 40, yMm: 2, wMm: 20, hMm: 20 },
      },
    ]) as [ResolvedRectPrimitive, ResolvedEllipsePrimitive];

    expect(rect.gradient).toEqual(gradient);
    expect(rect.shadow).toEqual(shadow);
    expect(ellipse.gradient).toEqual(gradient);
    expect(ellipse.shadow).toEqual(shadow);
  });

  it('carries image adjustments onto the image primitive', () => {
    const adjust = {
      brightness: 1.2,
      contrast: 0.9,
      saturation: 0,
      grayscale: 1,
      flipH: true,
    };
    const [image] = resolveOne([
      {
        id: 'photo',
        type: 'image',
        src: 'data:image/png;base64,AAAA',
        fit: 'cover',
        adjust,
        frame: { xMm: 0, yMm: 0, wMm: 40, hMm: 30 },
      },
    ]) as [ResolvedImagePrimitive];

    expect(image.adjust).toEqual(adjust);
  });
});

describe('multi-buy price fields', () => {
  const deal: Product = {
    ...product,
    multiBuy: { qty: 3, price: 10000 },
  };

  function multiBuyText(field: PriceElement['field'], withProduct: Product | null): string {
    const primitives = resolveOne(
      [
        {
          id: 'deal',
          type: 'price',
          field,
          frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
          style: { ...DEFAULT_PRICE_STYLE, centsStyle: 'inline' },
        },
      ],
      withProduct,
    );
    if (primitives.length === 0) return '';
    const primitive = primitives[0] as ResolvedTextPrimitive;
    return primitive.lines[0]!.runs.map((run) => run.text).join('');
  }

  it('renders the deal price with the quantity as a suffix', () => {
    expect(multiBuyText('multiBuyPrice', deal)).toBe('E£100.00/3');
  });

  it('renders the per-unit deal price with an each suffix', () => {
    expect(multiBuyText('multiBuyUnit', deal)).toBe('E£33.33 each');
  });

  it('prefers the deal label over the formatted amount', () => {
    const labelled: Product = {
      ...product,
      multiBuy: { qty: 2, price: 5000, label: 'Buy 1 Get 1 Free' },
    };
    expect(multiBuyText('multiBuyPrice', labelled)).toBe('Buy 1 Get 1 Free');
  });

  it('renders nothing when the product has no multi-buy', () => {
    expect(multiBuyText('multiBuyPrice', product)).toBe('');
    expect(multiBuyText('multiBuyUnit', product)).toBe('');
    expect(multiBuyText('multiBuyPrice', null)).toBe('');
  });
});

describe('price element suffixes and invalid deals', () => {
  function priceText(
    field: PriceElement['field'],
    item: Product | null,
    style: Partial<PriceStyle> = {},
    override: Partial<ProjectSettings> = {},
    preview = false,
  ): string {
    const [primitive] = resolveLabel(
      labelWith([
        {
          id: 'amount',
          type: 'price',
          field,
          frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
          style: { ...DEFAULT_PRICE_STYLE, centsStyle: 'inline', ...style },
        },
      ]),
      item,
      {
        settings: { ...settings, ...override },
        measurer: approximateMeasurer,
        preview,
      },
    ).primitives as ResolvedTextPrimitive[];
    return primitive ? primitive.lines[0]!.runs.map((run) => run.text).join('') : '';
  }

  const pack: Product = { ...product, price: 4999, packQty: 500, unit: 'g' };
  const arabicStyle: Partial<PriceStyle> = {
    arabicNumerals: true,
    currencyPosition: 'after',
  };

  it("keeps the pack size suffix in the price's own numerals", () => {
    expect(priceText('pricePerPack', pack)).toBe('E£49.99/500g');
    expect(priceText('pricePerPack', pack, arabicStyle)).toBe('٤٩٫٩٩ج.م/٥٠٠ جم');
    expect(priceText('pricePerPack', { ...pack, packQty: 1.5, unit: 'kg' }, arabicStyle)).toBe(
      '٤٩٫٩٩ج.م/١٫٥ كجم',
    );
  });

  it("reads a pack of one or an unknown pack size as the unit's price", () => {
    expect(priceText('pricePerPack', { ...pack, packQty: undefined, unit: 'kg' })).toBe(
      'E£49.99/kg',
    );
    expect(priceText('pricePerPack', { ...pack, packQty: 1, unit: 'kg' }, arabicStyle)).toBe(
      '٤٩٫٩٩ج.م/كجم',
    );
  });

  it('prints no per-gram price when a gram or ml pack has no size', () => {
    for (const unit of ['g', 'ml'] as const) {
      const unsized = { ...pack, packQty: undefined, unit };
      expect(priceText('pricePerPack', unsized), unit).toBe('E£49.99');
      expect(priceText('pricePerPack', unsized, arabicStyle), unit).toBe('٤٩٫٩٩ج.م');
    }
    expect(priceText('pricePerPack', { ...pack, packQty: undefined, unit: 'pc' })).toBe(
      'E£49.99/pc',
    );
  });

  it("writes the unit-price basis in the price's own numerals", () => {
    const shown = { showUnitPrice: true, unitPriceBasis: '100g' as const };
    expect(priceText('unitPrice', pack, {}, shown)).toBe('E£10.00/100 g');
    expect(priceText('unitPrice', pack, arabicStyle, shown)).toBe('١٠٫٠٠ج.م/١٠٠ جم');
  });

  it('prints nothing for a deal without a usable quantity', () => {
    for (const qty of [0, -2, 2.5, Number.NaN]) {
      const broken: Product = { ...product, multiBuy: { qty, price: 9000 } };
      expect(priceText('multiBuyUnit', broken), String(qty)).toBe('');
      expect(priceText('multiBuyPrice', broken), String(qty)).toBe('');
      expect(priceText('multiBuyPrice', broken, {}, {}, true), String(qty)).toBe('');
    }
  });

  it("scales the gallery sample to the currency's minor units", () => {
    expect(priceText('price', null, {}, {}, true)).toBe('E£49.99');
    expect(priceText('price', null, {}, { currency: 'KWD', locale: 'en-KW' }, true)).toBe(
      'KD49.990',
    );
    expect(priceText('oldPrice', null, {}, { currency: 'JOD', locale: 'en-JO' }, true)).toBe(
      'JD69.990',
    );
  });
});

describe('resolveLineElement rotation', () => {
  function lineLabel(rotationDeg?: number): LabelData {
    const element: LabelElement = {
      id: 'rule',
      type: 'line',
      orientation: 'horizontal',
      stroke: { color: '#111418', widthMm: 0.4, dash: 'solid' },
      frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 2, rotationDeg },
    };
    return {
      name: 'Rule label',
      templateId: null,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [element],
    };
  }

  function resolveLine(rotationDeg?: number): ResolvedLinePrimitive {
    const resolved = resolveLabel(lineLabel(rotationDeg), null, {
      settings,
      measurer: approximateMeasurer,
    });
    return resolved.primitives[0] as ResolvedLinePrimitive;
  }

  it('carries the element frame so renderers can rotate the rule', () => {
    const primitive = resolveLine(45);
    expect(primitive.kind).toBe('line');
    expect(primitive.frame).toEqual({
      xMm: 10,
      yMm: 20,
      wMm: 40,
      hMm: 2,
      rotationDeg: 45,
    });
  });

  it('keeps the drawing geometry independent of the rotation', () => {
    expect(resolveLine(45).x1Mm).toBe(resolveLine().x1Mm);
    expect(resolveLine(45).y1Mm).toBe(resolveLine().y1Mm);
    expect(resolveLine().frame.rotationDeg).toBeUndefined();
  });

  it('draws a vertical rule straight down the middle of its frame', () => {
    const label = lineLabel();
    label.elements = [{ ...label.elements[0]!, orientation: 'vertical' } as LabelElement];
    const resolved = resolveLabel(label, null, { settings, measurer: approximateMeasurer });
    expect(resolved.primitives[0]).toMatchObject({ x1Mm: 30, y1Mm: 20, x2Mm: 30, y2Mm: 22 });
  });
});

describe('title case', () => {
  const titled = (content: string): LabelElement => ({
    id: 'titled',
    type: 'text',
    frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
    content,
    style: { ...DEFAULT_TEXT_STYLE, textCase: 'titlecase' },
  });

  it('capitalises the first letter of a word, accented or not', () => {
    expect(elementPrintedText(titled('äpfel und öl'), null, settings)).toBe('Äpfel Und Öl');
    expect(elementPrintedText(titled('ÉCLAIR au chocolat, 1kg'), null, settings)).toBe(
      'Éclair Au Chocolat, 1kg',
    );
  });
});

describe('RTL price run order', () => {
  const oil: Product = {
    id: 'oil',
    name: 'Olive oil',
    price: 7250,
    multiBuy: { qty: 3, price: 10000 },
  };

  function priceLine(style: Partial<PriceStyle>, field: PriceElement['field'] = 'price') {
    const [primitive] = resolveOne(
      [
        {
          id: 'price',
          type: 'price',
          field,
          frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
          style: { ...DEFAULT_PRICE_STYLE, ...style },
        },
      ],
      oil,
    ) as [ResolvedTextPrimitive];
    const { runs } = primitive.lines[0]!;
    const ordered = visualRuns(runs, primitive.rtl);
    return {
      rtl: primitive.rtl,
      logical: runs.map((run) => run.text),
      visual: ordered.map(({ run }) => run.text),
      shaping: ordered.map(({ rtl }) => (rtl ? 'rtl' : 'ltr')),
    };
  }

  it('keeps Western cents right of the whole in an RTL price', () => {
    expect(
      priceLine({
        rtl: true,
        arabicNumerals: false,
        centsStyle: 'superscript',
        currencyDisplay: 'none',
      }),
    ).toMatchObject({
      rtl: true,
      logical: ['72', '50'],
      visual: ['72', '50'],
    });
  });

  it('mirrors the currency and suffix around the amount only in RTL', () => {
    expect(priceLine({ rtl: true, currencyPosition: 'before' }).visual).toEqual(['72', '50', 'E£']);
    expect(priceLine({ rtl: true, currencyPosition: 'after' }).visual).toEqual(['E£', '72', '50']);
    expect(priceLine({ rtl: true }, 'multiBuyPrice').visual).toEqual(['/3', '100', '00', 'E£']);
    expect(priceLine({}, 'multiBuyPrice').visual).toEqual(['E£', '100', '00', '/3']);
  });

  it('shapes the amount LTR, a symbol in its own script and a suffix with the line', () => {
    expect(priceLine({ rtl: true }, 'multiBuyPrice').shaping).toEqual(['rtl', 'ltr', 'ltr', 'ltr']);
  });

  it('keeps Eastern Arabic digits left to right with the affixes on their left', () => {
    expect(priceLine({ arabicNumerals: true, currencyPosition: 'after' })).toMatchObject({
      rtl: true,
      logical: ['٧٢', '٥٠', 'ج.م'],
      visual: ['ج.م', '٧٢', '٥٠'],
    });

    const each = priceLine(
      { arabicNumerals: true, currencyPosition: 'after', centsStyle: 'inline' },
      'multiBuyUnit',
    );
    expect(each.visual).toEqual([' للقطعة', 'ج.م', '٣٣', '٫٣٣']);
    expect(each.shaping).toEqual(['rtl', 'rtl', 'ltr', 'ltr']);
  });
});

describe('custom path shapes', () => {
  const pathShape = (overrides: Partial<ShapeElement> = {}): ShapeElement => ({
    id: 'wedge',
    type: 'shape',
    shape: 'path',
    fill: '#ff3131',
    frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 20, rotationDeg: 30 },
    vertices: [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ],
    ...overrides,
  });

  const resolveShapes = (elements: LabelElement[]) =>
    resolveLabel(
      {
        name: 'Paths',
        templateId: null,
        size: { widthMm: 80, heightMm: 60, sizeId: null },
        productId: null,
        background: { fill: '#ffffff' },
        elements,
      },
      null,
      { settings, measurer: approximateMeasurer },
    ).primitives;

  it('maps normalised vertices onto the frame as a painted polygon', () => {
    const gradient = { from: '#ff0000', to: '#0000ff', angleDeg: 90 };
    const stroke = { color: '#111418', widthMm: 0.5, dash: 'solid' as const };
    const shadow = { dxMm: 0, dyMm: 1, blurMm: 0, color: '#00000055' };
    const [polygon] = resolveShapes([pathShape({ gradient, stroke, shadow, opacity: 0.6 })]) as [
      ResolvedPolygonPrimitive,
    ];

    expect(polygon).toMatchObject({
      kind: 'polygon',
      elementId: 'wedge',
      gradient,
      stroke,
      shadow,
      opacity: 0.6,
      frame: { rotationDeg: 30 },
    });
    expect(polygon.points).toEqual([
      { xMm: 10, yMm: 20 },
      { xMm: 50, yMm: 20 },
      { xMm: 10, yMm: 40 },
    ]);
  });

  it('clamps stray vertices and draws a rectangle without an outline', () => {
    const [clamped, missing, short] = resolveShapes([
      pathShape({
        id: 'clamped',
        vertices: [
          { x: -1, y: 0 },
          { x: 2, y: 0.5 },
          { x: 0.5, y: Number.NaN },
          { x: 0.5, y: 1 },
        ],
      }),
      pathShape({ id: 'missing', vertices: undefined, radiusMm: 2 }),
      pathShape({
        id: 'short',
        vertices: [
          { x: 0, y: 0 },
          { x: 1, y: 1 },
        ],
      }),
    ]);

    expect((clamped as ResolvedPolygonPrimitive).points).toEqual([
      { xMm: 10, yMm: 20 },
      { xMm: 50, yMm: 30 },
      { xMm: 30, yMm: 40 },
    ]);
    expect(missing).toMatchObject({ kind: 'rect', radiusMm: 2 });
    expect(short!.kind).toBe('rect');
  });
});

describe('showWhen rules', () => {
  const regular: Product = { id: 'p1', name: 'Denim Jeans', price: 129999 };
  const sale: Product = { ...regular, oldPrice: 159999 };

  function rulesLabel(): LabelData {
    const burst: ShapeElement = {
      id: 'burst',
      type: 'shape',
      shape: 'starburst',
      fill: '#e11d48',
      frame: { xMm: 40, yMm: 2, wMm: 20, hMm: 20 },
      showWhen: { when: 'onSale' },
    };
    const was: PriceElement = {
      id: 'was',
      type: 'price',
      field: 'oldPrice',
      frame: { xMm: 2, yMm: 30, wMm: 40, hMm: 12 },
      style: { ...DEFAULT_PRICE_STYLE },
      showWhen: { when: 'has', field: 'oldPrice' },
    };
    const regularNote: LabelElement = {
      id: 'everyday',
      type: 'text',
      content: 'Everyday low price',
      frame: { xMm: 2, yMm: 2, wMm: 36, hMm: 8 },
      style: { ...DEFAULT_TEXT_STYLE },
      showWhen: { when: 'lacks', field: 'oldPrice' },
    };
    const code: LabelElement = {
      id: 'code',
      type: 'barcode',
      symbology: 'EAN13',
      source: 'barcode',
      showText: true,
      quietZone: true,
      color: '#000000',
      background: '#ffffff',
      frame: { xMm: 44, yMm: 30, wMm: 30, hMm: 15 },
      showWhen: { when: 'has', field: 'sku' },
    };
    const name: LabelElement = {
      id: 'name',
      type: 'text',
      content: '{name}',
      frame: { xMm: 2, yMm: 12, wMm: 36, hMm: 8 },
      style: { ...DEFAULT_TEXT_STYLE },
    };
    return {
      ...priceLabel(40),
      elements: [burst, was, regularNote, code, name],
    };
  }

  const ids = (resolved: ReturnType<typeof resolveLabel>) =>
    resolved.primitives.map((primitive) => primitive.elementId);

  it('drops elements whose rule fails for the bound product', () => {
    const resolved = resolveLabel(rulesLabel(), regular, {
      settings,
      measurer: approximateMeasurer,
    });
    expect(ids(resolved)).toEqual(['everyday', 'name']);
    expect(resolved.ruleHiddenIds).toEqual(['burst', 'was', 'code']);
  });

  it('keeps the elements whose rule holds, shapes and text alike', () => {
    const resolved = resolveLabel(rulesLabel(), sale, {
      settings,
      measurer: approximateMeasurer,
    });
    expect(ids(resolved)).toEqual(['burst', 'was', 'name']);
    expect(resolved.ruleHiddenIds).toEqual(['everyday', 'code']);
  });

  it('shows every element on an unbound design', () => {
    const resolved = resolveLabel(rulesLabel(), null, {
      settings,
      measurer: approximateMeasurer,
      preview: true,
    });
    expect(ids(resolved)).toEqual(['burst', 'was', 'everyday', 'code', 'name']);
    expect(resolved.ruleHiddenIds).toBeUndefined();
  });

  it('shows every element in a template preview with a sample product', () => {
    const resolved = resolveLabel(rulesLabel(), regular, {
      settings,
      measurer: approximateMeasurer,
      preview: true,
    });
    expect(ids(resolved)).toEqual(['burst', 'was', 'everyday', 'code', 'name']);
  });

  it('leaves ruleHiddenIds off a label with nothing hidden by rule', () => {
    const resolved = resolveLabel(priceLabel(60), regular, {
      settings,
      measurer: approximateMeasurer,
    });
    expect(resolved).not.toHaveProperty('ruleHiddenIds');
  });

  it('still resolves rule-hidden elements for editor ghosts, without their warnings', () => {
    const resolved = resolveLabel(rulesLabel(), regular, {
      settings,
      measurer: approximateMeasurer,
      keepRuleHidden: true,
    });
    expect(ids(resolved)).toEqual(['burst', 'was', 'everyday', 'code', 'name']);
    expect(resolved.ruleHiddenIds).toEqual(['burst', 'was', 'code']);
    expect(resolved.warnings).toEqual([]);
  });

  it('outlines a rule-hidden element that prints nothing, so it still ghosts', () => {
    const data = rulesLabel();
    const was = data.elements.find((element) => element.id === 'was');
    if (!was) throw new Error('No was-price element');
    const resolved = resolveLabel(data, regular, {
      settings,
      measurer: approximateMeasurer,
      keepRuleHidden: true,
    });
    // The bound product has no was-price, so the element resolves to no text.
    const ghost = resolved.primitives.find((primitive) => primitive.elementId === 'was');
    expect(ghost).toMatchObject({
      kind: 'rect',
      frame: was.frame,
      stroke: { dash: 'dashed' },
    });
    expect(resolved.ruleHiddenIds).toContain('was');
  });

  it('keeps the stand-in outline out of the print path', () => {
    const printed = resolveLabel(rulesLabel(), regular, {
      settings,
      measurer: approximateMeasurer,
    });
    expect(ids(printed)).toEqual(['everyday', 'name']);
    expect(printed.primitives.every((primitive) => primitive.kind === 'text')).toBe(true);
  });

  it('never lists a manually hidden element as rule-hidden', () => {
    const data = rulesLabel();
    data.elements[0] = { ...data.elements[0]!, hidden: true };
    const resolved = resolveLabel(data, regular, {
      settings,
      measurer: approximateMeasurer,
      keepRuleHidden: true,
    });
    expect(ids(resolved)).not.toContain('burst');
    expect(resolved.ruleHiddenIds).toEqual(['was', 'code']);
  });
});

describe('barcode geometry', () => {
  function resolveCode(element: LabelElement, frame = { xMm: 0, yMm: 0, wMm: 50, hMm: 20 }) {
    const label: LabelData = {
      name: 'Codes',
      templateId: null,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [{ ...element, frame } as LabelElement],
    };
    const resolved = resolveLabel(label, null, {
      settings,
      measurer: approximateMeasurer,
    });
    return resolved.primitives[0] as ResolvedModulesPrimitive;
  }

  const barcode = (symbology: Symbology, literal: string): LabelElement => ({
    id: 'code',
    type: 'barcode',
    frame: { xMm: 0, yMm: 0, wMm: 50, hMm: 20 },
    symbology,
    source: 'literal',
    literal,
    showText: false,
    quietZone: true,
    color: '#000000',
    background: '#ffffff',
  });

  it('gives EAN-13 an 11-module left and 7-module right quiet zone', () => {
    const p = resolveCode(barcode('EAN13', '4006381333931'));
    const moduleMm = 50 / (95 + 11 + 7);
    const first = p.rects[0];
    const last = p.rects[p.rects.length - 1];
    expect(first!.xMm / moduleMm).toBeCloseTo(11, 6);
    expect((50 - last!.xMm - last!.wMm) / moduleMm).toBeCloseTo(7, 6);
  });

  it('frames ITF-14 bars with bearer bars above and below', () => {
    const p = resolveCode(barcode('ITF14', '15400141288763'));
    const full = p.rects.filter((rect) => Math.abs(rect.wMm - 50) < 1e-9);
    expect(full).toHaveLength(2);
    const [top, bottom] = [...full].sort((a, b) => a.yMm - b.yMm);
    const data = p.rects.filter((rect) => !full.includes(rect));
    const moduleMm = data[0]!.wMm;
    expect(top!.yMm).toBe(0);
    expect(top!.hMm).toBeCloseTo(2 * moduleMm, 6);
    expect(bottom!.yMm + bottom!.hMm).toBeCloseTo(20, 6);
    for (const rect of data) {
      expect(rect.yMm).toBeCloseTo(top!.hMm, 6);
      expect(rect.yMm + rect.hMm).toBeCloseTo(bottom!.yMm, 6);
    }
  });

  it('adds no bearer bars to other symbologies', () => {
    const p = resolveCode(barcode('CODE128', 'SKU-1042'));
    expect(p.rects.every((rect) => rect.hMm === 20)).toBe(true);
  });

  it('creates QR codes with the 4-module quiet zone ISO/IEC 18004 asks for', () => {
    const element = createElement('qrcode', {
      labelWidthMm: 80,
      labelHeightMm: 50,
    });
    expect(element).toMatchObject({ type: 'qrcode', margin: 4 });
    const p = resolveCode(element, { xMm: 0, yMm: 0, wMm: 20, hMm: 20 });
    const moduleMm = p.rects[0]!.hMm;
    expect(p.rects[0]!.xMm / moduleMm).toBeCloseTo(4, 6);
    expect(p.rects[0]!.yMm / moduleMm).toBeCloseTo(4, 6);
  });
});

describe('barcode captions under narrow bars', () => {
  const product: Product = {
    id: 'rice',
    name: 'Basmati Rice 1kg',
    price: 9500,
    barcode: '6221031492105',
  };
  const ean = (wMm: number, hMm = 16): LabelData => ({
    name: 'Codes',
    templateId: null,
    size: { widthMm: 80, heightMm: 50, sizeId: null },
    productId: product.id,
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'code',
        name: 'shelf-code',
        type: 'barcode',
        frame: { xMm: 10, yMm: 10, wMm, hMm },
        symbology: 'EAN13',
        source: 'barcode',
        showText: true,
        quietZone: true,
        color: '#000000',
        background: '#ffffff',
      },
    ],
  });
  const resolveEan = (wMm: number, hMm?: number, preview = false) =>
    resolveLabel(ean(wMm, hMm), preview ? null : product, {
      settings,
      measurer: approximateMeasurer,
      preview,
    });
  const code = (resolved: ReturnType<typeof resolveLabel>) =>
    resolved.primitives[0] as ResolvedModulesPrimitive;
  /** What the caption takes up, trailing tracking included, in mm. */
  const captionWidth = (p: ResolvedModulesPrimitive) =>
    approximateMeasurer.widthMm(p.caption!.text, {
      fontToken: 'inter',
      weight: 400,
      italic: false,
      sizePt: p.caption!.sizePt,
      letterSpacing: 120,
    });

  it('keeps the size the caption band allows while the digits fit', () => {
    const p = code(resolveEan(50));
    expect(p.caption?.sizePt).toBeCloseTo(3.84 * 2.4, 9);
    expect(captionWidth(p)).toBeLessThanOrEqual(50);
  });

  it("shrinks the digits to the barcode's width instead of spilling", () => {
    const wide = code(resolveEan(50)).caption!;
    const p = code(resolveEan(15));
    expect(p.caption!.sizePt).toBeLessThan(wide.sizePt);
    expect(p.caption!.sizePt).toBeGreaterThanOrEqual(MIN_CAPTION_PT);
    expect(captionWidth(p)).toBeLessThanOrEqual(15);
    expect(captionWidth(p)).toBeGreaterThan(15 * 0.97);
    // Same band, same place: only the size changes.
    expect(p.caption!.yMm).toBe(wide.yMm);
    expect(p.caption!.text).toBe('6221031492105');
    expect(p.captionHidden).toBeUndefined();
    expect(resolveEan(15).warnings).toEqual([]);
  });

  it('leaves digits out, with a warning, below the smallest size', () => {
    const resolved = resolveEan(10);
    const p = code(resolved);
    expect(p.caption).toBeUndefined();
    expect(p.captionHidden).toBe(true);
    expect(p.rects.length).toBeGreaterThan(0);
    expect(resolved.warnings).toEqual(['Shelf code: Digits don’t fit under the barcode']);
    // An unbound design warns from the sample code it shows.
    expect(resolveEan(10, 16, true).warnings).toEqual(resolved.warnings);
  });

  it("stays quiet about digits the design doesn't show", () => {
    const data = ean(10);
    data.elements = data.elements.map((element) =>
      element.type === 'barcode' ? { ...element, showText: false } : element,
    );
    const resolved = resolveLabel(data, product, {
      settings,
      measurer: approximateMeasurer,
    });
    expect(code(resolved).captionHidden).toBeUndefined();
    expect(resolved.warnings).toEqual([]);
  });

  it('sizes from the caption height, then the width, down to the floor', () => {
    const measurer = {
      widthMm: (text: string, spec: { sizePt: number }) => text.length * spec.sizePt * 0.25,
    };
    // 13 × 8 × 0.25 = 26 mm at 8 pt.
    expect(barcodeCaptionSize('1234567890123', 8, 30, measurer)).toBe(8);
    expect(barcodeCaptionSize('1234567890123', 8, 26, measurer)).toBe(8);
    expect(barcodeCaptionSize('1234567890123', 8, 13, measurer)).toBe(4);
    expect(barcodeCaptionSize('1234567890123', 8, 12.9, measurer)).toBeNull();
    // Rounded down, so the digits never outgrow the bars by a hair.
    expect(barcodeCaptionSize('1234567890123', 8, 20, measurer)).toBe(6.15);
  });
});

describe('elementPrintedText', () => {
  const arabicPrice: LabelElement = {
    id: 'ar-price',
    type: 'price',
    field: 'price',
    frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
    style: {
      ...DEFAULT_PRICE_STYLE,
      arabicNumerals: true,
      centsStyle: 'superscript',
      currencyPosition: 'after',
    },
  };
  const arabicText: LabelElement = {
    id: 'ar-text',
    type: 'text',
    frame: { xMm: 0, yMm: 25, wMm: 70, hMm: 20 },
    content: 'السعر {price}',
    style: { ...DEFAULT_TEXT_STYLE, uppercase: true },
  };

  it('matches the characters the renderers draw', () => {
    const deal: Product = { ...product, multiBuy: { qty: 3, price: 10000 } };
    const elements: LabelElement[] = [
      arabicPrice,
      arabicText,
      { ...arabicPrice, id: 'deal', field: 'multiBuyUnit' },
    ];
    const primitives = resolveOne(elements, deal) as ResolvedTextPrimitive[];
    for (const element of elements) {
      const drawn = primitives
        .filter((primitive) => primitive.elementId === element.id)
        .flatMap((primitive) => primitive.lines)
        .map((line) => line.runs.map((run) => run.text).join(''))
        .join(' ');
      expect(elementPrintedText(element, deal, settings)).toBe(drawn);
    }
  });

  it('prints nothing for empty fields and no text for artwork', () => {
    expect(elementPrintedText(arabicPrice, null, settings)).toBe('');
    expect(
      elementPrintedText(
        createElement('shape', { labelWidthMm: 50, labelHeightMm: 30 }),
        product,
        settings,
      ),
    ).toBeNull();
  });
});

describe('Eastern digits in price suffixes', () => {
  const perGram: Partial<ProjectSettings> = {
    locale: 'ar-EG',
    showUnitPrice: true,
    unitPriceBasis: '100g',
  };
  const grams: Product = { ...product, price: 1250, packQty: 500, unit: 'g' };
  const priced = (
    id: string,
    field: PriceElement['field'],
    arabicNumerals: boolean,
  ): PriceElement => ({
    id,
    type: 'price',
    field,
    frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
    style: { ...DEFAULT_PRICE_STYLE, arabicNumerals, centsStyle: 'inline' },
  });
  const drawnText = (elements: LabelElement[]) =>
    (resolveOne(elements, grams, perGram) as ResolvedTextPrimitive[]).map((primitive) =>
      primitive.lines.map((line) => line.runs.map((run) => run.text).join('')).join(' '),
    );

  it("prints the unit-price basis and pack quantity in the price's digits", () => {
    const [unitAr, packAr, unitEn, packEn] = drawnText([
      priced('unit-ar', 'unitPrice', true),
      priced('pack-ar', 'pricePerPack', true),
      priced('unit-en', 'unitPrice', false),
      priced('pack-en', 'pricePerPack', false),
    ]);
    expect(unitAr!.endsWith('/١٠٠ جم')).toBe(true);
    expect(packAr!.endsWith('/٥٠٠ جم')).toBe(true);
    for (const text of [unitAr, packAr]) expect(text).not.toMatch(/[0-9]/);
    expect(unitEn!.endsWith('/100 g')).toBe(true);
    expect(packEn!.endsWith('/500g')).toBe(true);
    expect(`${unitEn}${packEn}`).not.toMatch(/[٠-٩]/);
  });

  it('prints the {unitPrice} token in Arabic text without Western digits', () => {
    const line: LabelElement = {
      id: 'line',
      type: 'text',
      frame: { xMm: 0, yMm: 25, wMm: 70, hMm: 20 },
      content: 'السعر {unitPrice}',
      style: { ...DEFAULT_TEXT_STYLE },
    };
    const [drawn] = drawnText([line]);
    expect(drawn).toContain('/١٠٠ جم');
    expect(drawn).not.toMatch(/[0-9]/);
    expect(elementPrintedText(line, grams, { ...settings, ...perGram })).toBe(drawn);
  });
});

describe('shapeOutlinePoints', () => {
  it('is the outline every polygon shape resolves to, and null otherwise', () => {
    const frame = { xMm: 4, yMm: 6, wMm: 30, hMm: 18, rotationDeg: 20 };
    const shapes: ShapeElement[] = (
      ['rect', 'ellipse', 'starburst', 'ribbon', 'triangle', 'path'] as const
    ).map((kind) => ({
      id: kind,
      type: 'shape',
      shape: kind,
      fill: '#ff0000',
      frame,
      points: kind === 'starburst' ? 7 : undefined,
      vertices:
        kind === 'path'
          ? [
              { x: 0.1, y: 0 },
              { x: 1, y: 0.4 },
              { x: 0.2, y: 1 },
            ]
          : undefined,
    }));
    const primitives = resolveOne(shapes);
    for (const shape of shapes) {
      const primitive = primitives.find((entry) => entry.elementId === shape.id);
      const outline = shapeOutlinePoints(shape);
      if (primitive?.kind === 'polygon') {
        expect(outline).toEqual(primitive.points);
      } else {
        expect(outline).toBeNull();
      }
    }
    expect(shapeOutlinePoints({ ...shapes[5]!, vertices: [{ x: 0, y: 0 }] })).toBeNull();
  });
});

describe('drawnTextLayout', () => {
  it('reports the alignment and direction the text primitive is drawn with', () => {
    const elements: Array<Extract<LabelElement, { type: 'text' | 'price' }>> = [
      {
        id: 'auto-ar',
        type: 'text',
        frame: { xMm: 2, yMm: 0, wMm: 40, hMm: 10 },
        content: 'عرض خاص',
        style: { ...DEFAULT_TEXT_STYLE, align: 'left' },
      },
      {
        id: 'latin',
        type: 'text',
        frame: { xMm: 2, yMm: 12, wMm: 40, hMm: 10 },
        content: '{name}',
        style: { ...DEFAULT_TEXT_STYLE, align: 'left' },
      },
      {
        id: 'eastern',
        type: 'price',
        field: 'price',
        frame: { xMm: 2, yMm: 24, wMm: 40, hMm: 14 },
        style: { ...DEFAULT_PRICE_STYLE, align: 'left', arabicNumerals: true },
      },
    ];
    for (const bound of [product, null]) {
      const primitives = resolveLabel(labelWith(elements), bound, {
        settings,
        measurer: approximateMeasurer,
        preview: bound === null,
      }).primitives as ResolvedTextPrimitive[];
      for (const element of elements) {
        const primitive = primitives.find((entry) => entry.elementId === element.id);
        expect(drawnTextLayout(element, bound, settings)).toEqual({
          align: primitive?.align,
          rtl: primitive?.rtl,
        });
      }
    }
    const latin = elements[1] as Extract<LabelElement, { type: 'text' }>;
    expect(drawnTextLayout({ ...latin, content: '' }, product, settings)).toBeNull();
  });
});

describe('VAT price fields', () => {
  const water: Product = { id: 'water', name: 'Water', price: 11500 };

  function vatRuns(
    field: PriceElement['field'],
    item: Product | null,
    override: Partial<ProjectSettings> = {},
    style: Partial<PriceStyle> = {},
    preview = false,
  ) {
    const resolved = resolveLabel(
      labelWith([
        {
          id: 'vat',
          type: 'price',
          field,
          frame: { xMm: 0, yMm: 0, wMm: 70, hMm: 20 },
          style: { ...DEFAULT_PRICE_STYLE, ...style },
        },
      ]),
      item,
      {
        settings: { ...settings, ...override },
        measurer: approximateMeasurer,
        preview,
      },
    ).primitives;
    if (resolved.length === 0) return null;
    return (resolved[0] as ResolvedTextPrimitive).lines[0]!.runs;
  }

  it('prints the price before VAT and the VAT amount as money runs', () => {
    const exVat = vatRuns('priceExVat', water, { vatRate: 15 });
    expect(exVat?.map((run) => [run.text, run.role])).toEqual([
      ['E£', 'currency'],
      ['100', 'amount'],
      ['00', 'amount'],
    ]);
    const vat = vatRuns('vatAmount', water, { vatRate: 15 });
    expect(vat?.map((run) => run.text)).toEqual(['E£', '15', '00']);
    expect(vat?.[2]!.riseP).toBeGreaterThan(0);
  });

  it('splits three-decimal prices', () => {
    const item = { ...water, price: 12345 };
    const override = { currency: 'BHD' as const, vatRate: 10 };
    const inline = { centsStyle: 'inline' as const };
    const text = (field: PriceElement['field']) =>
      vatRuns(field, item, override, inline)
        ?.map((run) => run.text)
        .join('');
    expect(text('priceExVat')).toBe('BD11.223');
    expect(text('vatAmount')).toBe('BD1.122');
    expect(text('price')).toBe('BD12.345');
  });

  it('renders nothing without a VAT rate and a zero tax at 0%', () => {
    expect(vatRuns('priceExVat', water)).toBeNull();
    expect(vatRuns('vatAmount', water)).toBeNull();
    expect(vatRuns('vatAmount', null, { vatRate: 15 })).toBeNull();
    expect(vatRuns('vatAmount', water, { vatRate: 0 })?.map((run) => run.text)).toEqual([
      'E£',
      '0',
      '00',
    ]);
  });

  it('previews a sample split at the project rate or 15%', () => {
    const text = (field: PriceElement['field'], override: Partial<ProjectSettings>) =>
      vatRuns(field, null, override, { centsStyle: 'inline' }, true)
        ?.map((run) => run.text)
        .join('');
    expect(text('priceExVat', {})).toBe('E£43.47');
    expect(text('vatAmount', {})).toBe('E£6.52');
    expect(text('priceExVat', { vatRate: 5 })).toBe('E£47.61');
    expect(text('vatAmount', { vatRate: 5 })).toBe('E£2.38');
  });

  it('keeps the RTL order of an Arabic-numeral VAT amount', () => {
    const runs = vatRuns(
      'vatAmount',
      water,
      { currency: 'SAR', vatRate: 15 },
      { arabicNumerals: true, currencyPosition: 'after' },
    );
    expect(runs?.map((run) => run.text)).toEqual(['١٥', '٠٠', 'ر.س']);
    expect(visualRuns(runs ?? [], true).map(({ run }) => run.text)).toEqual(['ر.س', '١٥', '٠٠']);
  });
});

describe('currency written as a word', () => {
  const bread: Product = { id: 'bread', name: 'Bread', price: 4999 };

  function wordLine(style: Partial<PriceStyle>, override: Partial<ProjectSettings> = {}) {
    const [primitive] = resolveOne(
      [
        {
          id: 'word',
          type: 'price',
          field: 'price',
          frame: { xMm: 0, yMm: 0, wMm: 80, hMm: 20 },
          style: {
            ...DEFAULT_PRICE_STYLE,
            currencyDisplay: 'word',
            currencyPosition: 'after',
            ...style,
          },
        },
      ],
      bread,
      override,
    ) as [ResolvedTextPrimitive];
    const { runs } = primitive.lines[0]!;
    return {
      primitive,
      runs,
      logical: runs.map((run) => run.text),
      visual: visualRuns(runs, primitive.rtl).map(({ run }) => run.text),
    };
  }

  it('prints the English word after the amount with a space', () => {
    const line = wordLine({});
    expect(line.logical).toEqual(['49', '99', ' ', 'pounds']);
    expect(line.visual).toEqual(['49', '99', ' ', 'pounds']);
    expect(line.runs[3]!.role).toBe('currency');
    expect(line.runs[2]!.role).toBeUndefined();
    expect(line.primitive.rtl).toBe(false);
  });

  it('keeps the space between the word and the amount before it', () => {
    expect(wordLine({ currencyPosition: 'before', centsStyle: 'inline' }).visual).toEqual([
      'pounds',
      ' ',
      '49',
      '.99',
    ]);
  });

  it('prints the Arabic word on the left of Eastern Arabic digits', () => {
    const line = wordLine({ arabicNumerals: true, centsStyle: 'inline' });
    expect(line.primitive.rtl).toBe(true);
    expect(line.primitive.fontToken).toBe('cairo');
    expect(line.logical).toEqual(['٤٩', '٫٩٩', ' ', 'جنيه']);
    expect(line.visual).toEqual(['جنيه', ' ', '٤٩', '٫٩٩']);
    expect(
      wordLine({
        arabicNumerals: true,
        centsStyle: 'inline',
        currencyPosition: 'before',
      }).visual,
    ).toEqual(['٤٩', '٫٩٩', ' ', 'جنيه']);
  });

  it("uses each currency's own word and scales it with raised cents", () => {
    const line = wordLine({ arabicNumerals: true }, { currency: 'OMR' });
    expect(line.logical).toEqual(['٤', '٩٩٩', ' ', 'ريال']);
    expect(line.runs[3]!.scale).toBe(DEFAULT_PRICE_STYLE.centsScale);
    expect(line.runs[2]!.scale).toBe(DEFAULT_PRICE_STYLE.centsScale);
    expect(wordLine({}, { currency: 'QAR' }).logical.at(-1)).toBe('riyals');
  });

  it('adds no space for a symbol, which keeps the price lockup tight', () => {
    expect(wordLine({ currencyDisplay: 'symbol' }).logical).toEqual(['49', '99', 'E£']);
    expect(wordLine({ currencyDisplay: 'symbol', currencyPosition: 'before' }).logical).toEqual([
      'E£',
      '49',
      '99',
    ]);
    expect(wordLine({ currencyDisplay: 'none' }).logical).toEqual(['49', '99']);
  });

  it('spaces an ISO code off the amount, as formatMoney and {price} do', () => {
    expect(wordLine({ currencyDisplay: 'code' }).logical).toEqual(['49', '99', ' ', 'EGP']);
    expect(wordLine({ currencyDisplay: 'code', currencyPosition: 'before' }).logical).toEqual([
      'EGP',
      ' ',
      '49',
      '99',
    ]);

    // The runs spell the amount the way the rest of the app writes it.
    const flat = (position: 'before' | 'after') =>
      wordLine({
        currencyDisplay: 'code',
        centsStyle: 'inline',
        currencyPosition: position,
      }).logical.join('');
    const money = (position: 'before' | 'after') =>
      formatMoney(4999, settings.currency, {
        locale: settings.locale,
        display: 'code',
        position,
      });
    expect(flat('before')).toBe(money('before'));
    expect(flat('after')).toBe(money('after'));
  });

  it('raises the code with superscript cents but keeps the gap', () => {
    const line = wordLine({
      currencyDisplay: 'code',
      currencyPosition: 'before',
      centsStyle: 'superscript',
    });
    expect(line.logical).toEqual(['EGP', ' ', '49', '99']);
    expect(line.runs[0]!.scale).toBe(DEFAULT_PRICE_STYLE.centsScale);
    expect(line.runs[1]!.scale).toBe(DEFAULT_PRICE_STYLE.centsScale);
  });
});

describe('resolve warnings', () => {
  it('calls a was price that is not above the price by its studio name', () => {
    const resolved = resolveLabel(
      priceLabel(60),
      { ...product, oldPrice: product.price },
      { settings, measurer: approximateMeasurer },
    );
    expect(resolved.warnings).toContain('Denim Jeans: the was price is not higher than the price.');
    expect(resolved.warnings.join('\n')).not.toMatch(/was-price|old price/i);
  });

  it('keeps a long or missing product name short in the warning', () => {
    const resolve = (name: string) =>
      resolveLabel(
        priceLabel(60),
        { ...product, name, oldPrice: product.price },
        { settings, measurer: approximateMeasurer },
      ).warnings[0];
    const long = `Extra virgin olive oil, cold pressed ${'family size '.repeat(30)}`;
    expect(resolve(long)).toBe(
      'Extra virgin olive oil, cold pr…: the was price is not higher than the price.',
    );
    expect(resolve('  ')).toBe('Untitled product: the was price is not higher than the price.');
  });

  it('names elements the way the Layers panel does', () => {
    const resolved = resolveLabel(
      {
        ...priceLabel(60),
        elements: [
          {
            id: 'code',
            name: 'shelf-code',
            type: 'barcode',
            frame: { xMm: 2, yMm: 2, wMm: 30, hMm: 10 },
            symbology: 'EAN13',
            source: 'literal',
            literal: '',
            showText: false,
            quietZone: true,
            color: '#000000',
            background: '#ffffff',
          },
          {
            id: 'qr',
            type: 'qrcode',
            frame: { xMm: 40, yMm: 2, wMm: 10, hMm: 10 },
            source: 'literal',
            literal: '',
            ecLevel: 'M',
            margin: 1,
            color: '#000000',
            background: '#ffffff',
          },
        ],
      },
      product,
      { settings, measurer: approximateMeasurer },
    );
    expect(resolved.warnings).toEqual(['Shelf code: No barcode value', 'QR code: No QR value']);
  });
});
