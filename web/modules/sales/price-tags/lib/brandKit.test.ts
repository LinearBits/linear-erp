import { describe, expect, it } from 'vitest';
import type { Gradient, LabelData, PriceElement, ShapeElement, TextElement } from '../types';
import { makeLabelSize } from '../catalog/sizes';
import { getTemplate } from '@linearbits/label-templates';
import { instantiateCustomTemplate } from '../templates/customTemplates';
import { instantiateTemplate } from '../templates/instantiate';
import { buildAdBlock } from './adBlocks';
import {
  applyBrandPalette,
  contrastRatio,
  customBrandPalette,
  DEFAULT_BRAND_PALETTE,
  hexMix,
  inkOn,
  paintStops,
} from './brandKit';

const design: LabelData = {
  name: 'Campaign',
  templateId: null,
  size: { widthMm: 100, heightMm: 100, sizeId: null },
  productId: null,
  background: { fill: '#ffffff' },
  elements: [
    {
      id: 'badge',
      type: 'shape',
      name: 'Discount badge',
      frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 20 },
      shape: 'starburst',
      fill: '#000000',
    },
    {
      id: 'price',
      type: 'price',
      name: 'Offer price',
      frame: { xMm: 0, yMm: 30, wMm: 40, hMm: 20 },
      field: 'price',
      style: {
        fontToken: 'archivo',
        sizePt: 20,
        weight: 700,
        color: '#000000',
        align: 'center',
        valign: 'middle',
        lineHeight: 1,
        currencyDisplay: 'symbol',
        currencyPosition: 'before',
        centsStyle: 'inline',
        centsScale: 0.5,
      },
    },
    {
      id: 'photo-mat',
      type: 'shape',
      name: 'Photo mat',
      frame: { xMm: 50, yMm: 30, wMm: 40, hMm: 40 },
      shape: 'rect',
      fill: '#f5efe3',
    },
  ],
};

describe('brand kit', () => {
  it('applies semantic campaign colours without mutating the source', () => {
    const branded = applyBrandPalette(design, {
      primary: '#112233',
      secondary: '#334455',
      accent: '#ff3366',
    });

    expect(branded).not.toBe(design);
    expect(branded.elements[0]).toMatchObject({ fill: '#ff3366' });
    expect(branded.elements[1]).toMatchObject({
      style: { color: '#ff3366' },
    });
    expect(design.elements[0]).toMatchObject({ fill: '#000000' });
    expect(branded.elements[2]).toMatchObject({ fill: '#f5efe3' });
  });

  it('paints claim seals primary and crescents with the offer colour', () => {
    const palette = {
      primary: '#112233',
      secondary: '#334455',
      accent: '#ff3366',
    };
    const shapeNamed = (name: string) => ({
      id: name,
      type: 'shape' as const,
      name,
      frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 10 },
      shape: 'rect' as const,
      fill: '#000000',
    });
    const branded = applyBrandPalette(
      {
        ...design,
        elements: [
          shapeNamed('Halal claim badge'),
          shapeNamed('Eid seal'),
          shapeNamed('Ramadan crescent'),
          shapeNamed('Sale badge'),
        ],
      },
      palette,
    );
    expect(branded.elements.map((element) => (element as { fill: string }).fill)).toEqual([
      '#112233',
      '#112233',
      '#ff3366',
      '#ff3366',
    ]);
  });

  it('treats only a changed palette as a customised kit', () => {
    expect(customBrandPalette(undefined)).toBeNull();
    expect(customBrandPalette({ ...DEFAULT_BRAND_PALETTE })).toBeNull();
    expect(
      customBrandPalette({
        primary: DEFAULT_BRAND_PALETTE.primary.toUpperCase(),
        secondary: DEFAULT_BRAND_PALETTE.secondary,
        accent: DEFAULT_BRAND_PALETTE.accent,
      }),
    ).toBeNull();
    const custom = { ...DEFAULT_BRAND_PALETTE, accent: '#00aa55' };
    expect(customBrandPalette(custom)).toBe(custom);
  });

  it('calculates WCAG contrast ratios', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 1);
    expect(contrastRatio('#ffffff', '#ffffff')).toBeCloseTo(1, 2);
  });

  it('picks an ink that reads on every fill it is given', () => {
    const inks = ['#1f2937', '#ffffff', '#111827'];
    expect(inkOn('#ffffff', inks)).toBe('#1f2937');
    expect(inkOn(['#ffffff', '#0f172a'], inks)).toBe('#1f2937');
    expect(inkOn(['#0f172a'], inks)).toBe('#ffffff');
    // Nothing reaches AA on both: the best on the worse of the two.
    expect(inkOn(['#ffffff', '#6b7280'], ['#ffffff', '#9ca3af'])).toBe('#9ca3af');
  });

  it('reads the stops a fill or gradient paints', () => {
    expect(paintStops('#AABBCC')).toEqual([{ hex: '#aabbcc', alpha: 1 }]);
    expect(paintStops('#fff')).toEqual([{ hex: '#ffffff', alpha: 1 }]);
    expect(paintStops('#000000', { from: '#ff000080', to: 'none', angleDeg: 0 })).toEqual([
      { hex: '#ff0000', alpha: 128 / 255 },
      { hex: '#000000', alpha: 0 },
    ]);
    expect(paintStops('transparent')).toEqual([{ hex: '#000000', alpha: 0 }]);
    expect(paintStops('red')).toEqual([{ hex: '#000000', alpha: 0 }]);
  });
});

const KIT = { primary: '#123456', secondary: '#222222', accent: '#ff0066' };

function shapeWith(name: string, gradient: Gradient): ShapeElement {
  return {
    id: name,
    type: 'shape',
    name,
    frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 10 },
    shape: 'starburst',
    fill: gradient.from,
    gradient,
    opacity: 0.8,
  };
}

function darkerEnd(gradient: Gradient): 'from' | 'to' {
  return contrastRatio(gradient.from, '#000000') < contrastRatio(gradient.to, '#000000')
    ? 'from'
    : 'to';
}

describe('brand kit gradients', () => {
  it('mixes hex colours channel by channel', () => {
    expect(hexMix('#ff0066', '#000000', 0)).toBe('#ff0066');
    expect(hexMix('#ff0066', '#000000', 1)).toBe('#000000');
    expect(hexMix('#000000', '#ffffff', 0.5)).toBe('#808080');
  });

  it('redraws a gradient around the brand colour with the same shading', () => {
    const [lightFirst, darkFirst, faded] = applyBrandPalette(
      {
        ...design,
        elements: [
          shapeWith('Offer burst', {
            from: '#ffd36b',
            to: '#e09b1f',
            angleDeg: 90,
          }),
          shapeWith('Offer burst', {
            from: '#e09b1f',
            to: '#ffd36b',
            angleDeg: 0,
          }),
          shapeWith('Offer burst', {
            from: '#ffd36b80',
            to: '#e09b1f',
            angleDeg: 45,
          }),
        ],
      },
      KIT,
    ).elements as ShapeElement[];

    expect(lightFirst).toMatchObject({
      fill: '#ff0066',
      opacity: 0.8,
      gradient: { from: '#ff0066', to: '#b60049', angleDeg: 90 },
    });
    expect(darkFirst!.gradient).toEqual({
      from: '#b60049',
      to: '#ff0066',
      angleDeg: 0,
    });
    expect(faded!.gradient).toEqual({
      from: '#ff006680',
      to: '#b60049',
      angleDeg: 45,
    });
  });

  it.each(['promo-wholesale-gold', 'sale-band-banner'])(
    'makes Apply colours visible on the gradient shapes of %s',
    (id) => {
      const template = getTemplate(id);
      for (const theme of template.themes) {
        const data = instantiateTemplate({
          template,
          themeId: theme.id,
          size: makeLabelSize(template.defaultSizeId),
        });
        const branded = applyBrandPalette(data, KIT);
        let redrawn = 0;
        data.elements.forEach((element, index) => {
          const next = branded.elements[index];
          if (element.type !== 'shape' || !element.gradient) return;
          if (next!.type !== 'shape' || next!.fill === element.fill) return;
          redrawn += 1;
          expect(next!.gradient).toBeDefined();
          expect(next!.gradient).not.toEqual(element.gradient);
          expect(next!.gradient?.angleDeg).toBe(element.gradient.angleDeg);
          expect([next!.gradient?.from, next!.gradient?.to]).toContain(next!.fill);
          expect(darkerEnd(next!.gradient!)).toBe(darkerEnd(element.gradient));
          expect(next!.opacity).toBe(element.opacity);
        });
        expect(redrawn).toBeGreaterThan(0);
      }
    },
  );

  it('leaves gradients on shapes the kit does not recolour', () => {
    const decoration = shapeWith('Photo mat', {
      from: '#ffffff',
      to: '#f4f4f4',
      angleDeg: 90,
    });
    const [kept] = applyBrandPalette({ ...design, elements: [decoration] }, KIT).elements;
    expect(kept).toBe(decoration);
  });
});

describe('brand kit label border', () => {
  const branded = (id: string, themeId?: string) => {
    const template = getTemplate(id);
    return applyBrandPalette(
      instantiateTemplate({
        template,
        themeId,
        size: makeLabelSize(template.defaultSizeId),
      }),
      KIT,
    );
  };

  it('moves a border with the recoloured shape that shared its colour', () => {
    for (const themeId of ['red', 'orange', 'yellow']) {
      const sale = branded('shelf-sale', themeId);
      const banner = sale.elements.find((element) => element.name === 'banner') as ShapeElement;
      expect(sale.background.borderColor).toBe(banner.fill);
      expect(sale.background.borderColor).toBe(KIT.primary);
    }
    expect(branded('ramadan-offer', 'ramadan').background.borderColor).toBe(KIT.primary);
  });

  it('follows the copy when no shape shared the border colour', () => {
    expect(branded('holiday-deal', 'xmas').background.borderColor).toBe(KIT.secondary);
    expect(branded('hangtag-minimal', 'navy').background.borderColor).toBe(KIT.secondary);
  });

  it('keeps a neutral border nothing else used', () => {
    expect(branded('shelf-classic', 'blue').background).toEqual({
      fill: '#ffffff',
      borderColor: '#d7dce3',
      borderWidthMm: 0.3,
    });
    expect(applyBrandPalette(design, KIT).background).toBe(design.background);
  });
});

describe('brand kit coloured backdrops', () => {
  const build = (id: string, themeId?: string) => {
    const template = getTemplate(id);
    return instantiateTemplate({
      template,
      themeId,
      size: makeLabelSize(template.defaultSizeId),
    });
  };
  const QA_KIT = {
    primary: '#0f766e',
    secondary: '#172033',
    accent: '#7c3aed',
  };

  it("redraws a red promo's graded backdrop around the kit colour", () => {
    for (const id of [
      'promo-discount-smile',
      'promo-discount-leaderboard',
      'promo-discount-tower',
      'promo-giant-discount',
    ]) {
      const data = build(id);
      const before = data.background.gradient!;
      const { background } = applyBrandPalette(data, QA_KIT);
      // The ornaments take the offer colour, so the backdrop takes the primary.
      expect(background.fill, id).toBe(QA_KIT.primary);
      expect(background.gradient, id).toMatchObject({
        angleDeg: before.angleDeg,
      });
      expect([background.gradient?.from, background.gradient?.to]).toContain(QA_KIT.primary);
      expect(darkerEnd(background.gradient!)).toBe(darkerEnd(before));
      expect(background.gradient).not.toEqual(before);
    }
  });

  it('recolours a flat coloured backdrop and keeps its copy legible', () => {
    for (const themeId of ['red', 'yellow']) {
      const data = build('percent-banner', themeId);
      const branded = applyBrandPalette(data, KIT);
      expect(branded.background).toEqual({
        ...data.background,
        fill: KIT.primary,
      });
      for (const element of branded.elements) {
        if (element.type !== 'text') continue;
        expect(
          contrastRatio(element.style.color, KIT.primary),
          `${themeId} ${element.id}`,
        ).toBeGreaterThanOrEqual(4.5);
      }
    }
    // White copy stays white on a dark kit colour; dark copy turns light.
    const red = applyBrandPalette(build('percent-banner', 'red'), KIT);
    const yellow = applyBrandPalette(build('percent-banner', 'yellow'), KIT);
    const sale = (data: LabelData) =>
      (data.elements.find((element) => element.id === 'sale') as TextElement).style.color;
    expect(sale(red)).toBe('#ffffff');
    expect(sale(yellow)).toBe('#ffffff');
    // On a light kit colour the white copy turns dark instead.
    const light = { ...KIT, primary: '#fde047' };
    const smile = applyBrandPalette(build('promo-discount-smile', 'red'), light);
    const headline = smile.elements.find((element) => element.id === 'headline') as TextElement;
    expect(contrastRatio(headline.style.color, '#fde047')).toBeGreaterThan(4.5);
  });

  it('leaves white, cream, kraft and near-black paper alone', () => {
    for (const [id, themeId] of [
      ['promo-discount-smile', 'white'],
      ['promo-giant-discount', 'black-yellow'],
      ['promo-broken-prices', 'dark-concrete'],
      ['grocery-hero-ad', 'market-red'],
      ['arabic-ramadan-lantern', 'ramadan-navy'],
      ['hangtag-classic', 'kraft'],
      ['promo-spice-split', 'zaatar-olive'],
    ]) {
      const data = build(id!, themeId);
      expect(applyBrandPalette(data, KIT).background, `${id} ${themeId}`).toBe(data.background);
    }
  });

  it('keeps the artwork on it visible by taking a kit colour it left free', () => {
    // The wholesale promo's rays take the primary, so the backdrop takes
    // the offer colour; the Thursday poster uses both, so it takes the ink.
    for (const themeId of ['festive-red', 'emerald-gold']) {
      expect(
        applyBrandPalette(build('promo-wholesale-gold', themeId), QA_KIT).background.fill,
      ).toBe(QA_KIT.accent);
    }
    expect(
      applyBrandPalette(build('arabic-thursday-offer', 'thursday-navy'), QA_KIT).background.fill,
    ).toBe(QA_KIT.secondary);
    expect(
      applyBrandPalette(build('promo-slanted-percent', 'lime-red'), QA_KIT).background.fill,
    ).toBe(QA_KIT.primary);
  });

  it('stays one with a band painted in its own colour', () => {
    const branded = applyBrandPalette(build('sale-band-banner', 'solid-red'), QA_KIT);
    const band = branded.elements.find((element) => element.id === 'band') as ShapeElement;
    expect(band.fill).toBe(QA_KIT.primary);
    expect(branded.background.fill).toBe(band.fill);
  });

  it('takes the shades painted on it along', () => {
    for (const [id, themeId, shaded] of [
      ['promo-wholesale-gold', 'festive-red', ['plaque', 'glow-wide-1']],
      ['promo-discount-leaderboard', 'red-gold', ['glow']],
      ['arabic-thursday-offer', 'thursday-navy', ['floor']],
    ] as const) {
      const data = build(id, themeId);
      const branded = applyBrandPalette(data, QA_KIT);
      const newHue = branded.background.fill;
      for (const shapeId of shaded) {
        const before = data.elements.find((element) => element.id === shapeId) as ShapeElement;
        const after = branded.elements.find((element) => element.id === shapeId) as ShapeElement;
        expect(after.fill, `${id} ${shapeId}`).not.toBe(before.fill);
        // Same kit hue, and still darker or lighter than the backdrop.
        for (const [was, now] of [
          [before.fill, after.fill],
          [before.gradient?.from, after.gradient?.from],
        ]) {
          if (!was || !now) continue;
          const darker =
            contrastRatio(was, '#000000') < contrastRatio(data.background.fill, '#000000');
          expect(
            contrastRatio(now, '#000000') < contrastRatio(newHue, '#000000'),
            `${id} ${shapeId}`,
          ).toBe(darker);
        }
        expect(after.opacity).toBe(before.opacity);
      }
    }
    // Shapes in other colours stay as they are.
    const wholesale = build('promo-wholesale-gold', 'festive-red');
    const confetti = wholesale.elements.find((element) => element.id === 'confetti-1');
    expect(
      applyBrandPalette(wholesale, QA_KIT).elements.find((element) => element.id === 'confetti-1'),
    ).toBe(confetti);
  });

  it("moves a border drawn in the backdrop's colour with it", () => {
    const branded = applyBrandPalette(
      {
        ...design,
        background: {
          fill: '#D92C2C',
          borderColor: '#d92c2c',
          borderWidthMm: 1,
        },
      },
      KIT,
    );
    expect(branded.background).toEqual({
      fill: KIT.primary,
      borderColor: KIT.primary,
      borderWidthMm: 1,
    });
  });
});

describe('brand kit copy on recoloured fills', () => {
  const shelfSale = (themeId: string, palette = KIT) =>
    applyBrandPalette(
      instantiateTemplate({
        template: getTemplate('shelf-sale'),
        themeId,
        size: makeLabelSize('shelf-70x38'),
      }),
      palette,
    ).elements;
  const named = (elements: LabelData['elements'], name: string) =>
    elements.find((element) => element.name === name) as TextElement;

  it('switches copy that would vanish on its new fill to a readable ink', () => {
    // Deal yellow sets its banner copy in near-black; the kit's primary is dark.
    expect(named(shelfSale('yellow'), 'banner-text').style.color).toBe('#ffffff');
  });

  it('keeps copy that still reads on its new fill', () => {
    const elements = shelfSale('red', { ...KIT, accent: '#b3003c' });
    expect(named(elements, 'banner-text').style.color).toBe('#ffffff');
    expect(named(elements, 'pct').style.color).toBe('#ffffff');
  });

  it('darkens small copy that white no longer carries on a bright fill', () => {
    // White on #ff0066 is 3.9:1, short of AA for the 11 pt percentage.
    expect(named(shelfSale('red'), 'pct').style.color).toBe('#111827');
  });

  it('leaves copy with its own highlight to the usual ink rule', () => {
    const [panel, was] = buildAdBlock('price-lockup', {
      widthMm: 100,
      heightMm: 70,
    });
    const highlighted = {
      ...was,
      background: { fill: '#ffffff', radiusMm: 1, paddingMm: 0.5 },
    } as PriceElement;
    const [, branded] = applyBrandPalette(
      { ...design, elements: [panel!, highlighted] },
      { ...KIT, accent: '#ffd21e' },
    ).elements as [ShapeElement, PriceElement];
    // Pale was-price ink is kept as light ink on its own white highlight.
    expect(branded.style.color).toBe(highlighted.style.color);
  });

  it('gives prices on a recoloured panel an ink instead of the panel colour', () => {
    const lockup = buildAdBlock('price-lockup', { widthMm: 100, heightMm: 70 });
    const yellowKit = { ...KIT, accent: '#ffd21e' };
    const [panel, was, now] = applyBrandPalette({ ...design, elements: lockup }, yellowKit)
      .elements as [ShapeElement, PriceElement, PriceElement];
    expect(panel.fill).toBe('#ffd21e');
    expect(was.style.color).toBe(KIT.secondary);
    expect(now.style.color).toBe(KIT.secondary);
  });
});

describe('brand kit roles in Arabic designs', () => {
  const build = (id: string, themeId?: string) => {
    const template = getTemplate(id);
    return instantiateTemplate({
      template,
      themeId,
      size: makeLabelSize(template.defaultSizeId),
    });
  };
  const shapes = (data: LabelData) =>
    data.elements.filter((element): element is ShapeElement => element.type === 'shape');
  const shapeNamed = (id: string, name: string, extra = {}): ShapeElement => ({
    id,
    type: 'shape',
    name,
    frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 10 },
    shape: 'rect',
    fill: '#000000',
    ...extra,
  });
  const fills = (elements: ShapeElement[]) =>
    (applyBrandPalette({ ...design, elements }, KIT).elements as ShapeElement[]).map(
      (element) => element.fill,
    );

  it("recolours the smile promo's gold ornaments, named in Arabic", () => {
    for (const theme of getTemplate('promo-discount-smile').themes) {
      const data = build('promo-discount-smile', theme.id);
      const branded = shapes(applyBrandPalette(data, KIT));
      expect(shapes(data).map((shape) => shape.name)).toContain('ابتسامة يسار');
      expect(branded.map((shape) => [shape.id, shape.fill])).toEqual(
        shapes(data).map((shape) => [shape.id, KIT.accent]),
      );
      for (const shape of branded) {
        // The gold gradients are redrawn around the offer colour.
        expect([shape.gradient?.from, shape.gradient?.to]).toContain(KIT.accent);
      }
    }
  });

  it("gives the slanted promo's wedge the offer colour and keeps its copy legible", () => {
    const data = build('promo-slanted-percent', 'lime-red');
    const branded = applyBrandPalette(data, KIT);
    const wedge = branded.elements.find((element) => element.id === 'wedge');
    expect(wedge).toMatchObject({ name: 'المثلث المائل', fill: KIT.accent });
    for (const id of ['percent-value', 'percent-sign', 'off']) {
      const copy = branded.elements.find((element) => element.id === id);
      expect(contrastRatio((copy as TextElement).style.color, KIT.accent)).toBeGreaterThanOrEqual(
        4.5,
      );
    }
  });

  it("paints the tower's ornaments and strip, and leaves its gold frame", () => {
    const data = build('promo-discount-tower', 'red-gold');
    const before = new Map(shapes(data).map((shape) => [shape.id, shape]));
    const after = new Map(shapes(applyBrandPalette(data, KIT)).map((shape) => [shape.id, shape]));
    const ornaments = [...before.keys()].filter((id) =>
      /^(fleuron|glint|divider)-|^pill$/.test(id),
    );
    // The base fleurons say "base" in both languages, and stay ornaments.
    expect(ornaments).toContain('fleuron-base-leaf-left');
    expect(ornaments.length).toBeGreaterThan(20);
    for (const id of ornaments) expect(after.get(id)?.fill, id).toBe(KIT.accent);
    expect(after.get('frame-outer')).toBe(before.get('frame-outer'));
    // The inner frame is a deeper shade of the red backdrop, so it follows
    // the backdrop to the primary; its gold line stays.
    expect(after.get('frame-inner')).toMatchObject({
      fill: hexMix(KIT.primary, '#000000', 1 - 184 / 209),
      stroke: before.get('frame-inner')?.stroke,
    });
    // An outline keeps its open middle; its line takes the colour.
    expect(before.get('pill-line')?.fill).toBe('transparent');
    expect(after.get('pill-line')).toMatchObject({
      fill: 'transparent',
      stroke: { color: KIT.accent },
    });
  });

  it('reads the Arabic layer name once a copy has its own id', () => {
    const smile = build('promo-discount-smile', 'red');
    const saved = instantiateCustomTemplate({
      id: 'custom_smile',
      name: 'My smile',
      createdAt: '2026-09-16T00:00:00.000Z',
      size: smile.size,
      data: smile,
    });
    expect(shapes(saved).every((shape) => /^shape_/.test(shape.id))).toBe(true);
    expect(shapes(applyBrandPalette(saved, KIT)).map((shape) => shape.fill)).toEqual(
      shapes(saved).map(() => KIT.accent),
    );

    expect(
      fills([
        shapeNamed('shape_1a', 'شريط الشارة'),
        shapeNamed('shape_1b', 'زخرفة القاعدة: ورقة يسرى'),
        shapeNamed('shape_1c', 'لافتة العنوان'),
        shapeNamed('shape_1d', 'خلفية التذييل'),
        shapeNamed('shape_1e', 'ختم حلال'),
        shapeNamed('shape_1f', 'توهج'),
      ]),
    ).toEqual([KIT.accent, KIT.accent, KIT.primary, KIT.secondary, KIT.primary, '#000000']);
  });

  it("prefers a template's own key to the layer name", () => {
    expect(
      fills([
        // Renamed by the user: the template key still says banner.
        shapeNamed('banner', 'Top strip'),
        // No role in the key, so the name decides.
        shapeNamed('photo-mat', 'Offer panel'),
        // An editor id never counts, whatever its serial spells.
        shapeNamed('shape_mfbandsale', 'Photo mat'),
      ]),
    ).toEqual([KIT.primary, KIT.accent, '#000000']);
  });

  it('never fills a shape that only draws its outline', () => {
    const [outline, bare] = applyBrandPalette(
      {
        ...design,
        elements: [
          shapeNamed('offer-ring', 'Offer ring', {
            fill: '#ff000000',
            stroke: { color: '#000000', widthMm: 0.5, dash: 'solid' },
          }),
          shapeNamed('offer-hole', 'Offer hole', { fill: 'transparent' }),
        ],
      },
      KIT,
    ).elements as ShapeElement[];
    expect(outline).toMatchObject({
      fill: '#ff000000',
      stroke: { color: KIT.accent },
    });
    expect(bare!.fill).toBe('transparent');
  });
});
