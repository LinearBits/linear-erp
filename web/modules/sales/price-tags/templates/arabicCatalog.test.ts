import { describe, expect, it } from 'vitest';
import { getTemplate } from '@linearbits/label-templates';
import { getLabelSize } from '../catalog/sizes';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import type { ProjectSettings, ResolvedTextPrimitive } from '../lib/types';
import { instantiateTemplate, templateSampleProduct } from './instantiate';

describe('Thursday offer poster', () => {
  const template = getTemplate('arabic-thursday-offer');
  const settings: ProjectSettings = {
    currency: 'EGP',
    locale: 'ar-EG',
    showUnitPrice: false,
    unitPriceBasis: 'kg',
    charmEnding: 'none',
  };

  function build(themeId?: string) {
    const size = getLabelSize(template.defaultSizeId);
    if (!size) throw new Error(`Unknown size ${template.defaultSizeId}`);
    return instantiateTemplate({
      template,
      themeId,
      size: { widthMm: size.widthMm, heightMm: size.heightMm, sizeId: size.id },
    });
  }

  it.each(template.themes)('prints the sample as 70 with a struck-through 75 on $name', (theme) => {
    const sample = templateSampleProduct(template, settings.currency);
    if (!sample) throw new Error('The poster needs a sample product');
    const resolved = resolveLabel(
      build(theme.id),
      { id: 'sample', ...sample },
      { settings, measurer: approximateMeasurer },
    );
    const runsOf = (id: string) =>
      resolved.primitives
        .filter(
          (primitive): primitive is ResolvedTextPrimitive =>
            primitive.kind === 'text' && primitive.elementId === id,
        )
        .flatMap((primitive) => primitive.lines.flatMap((l) => l.runs));

    expect(
      runsOf('price')
        .map((run) => run.text)
        .join(''),
    ).toBe('70');
    const oldPrice = runsOf('old-price');
    expect(oldPrice.map((run) => run.text).join('')).toBe('75');
    expect(oldPrice.every((run) => run.strikethrough)).toBe(true);
  });
  it('keeps a price with cents reading left to right', () => {
    const sample = templateSampleProduct(template, settings.currency);
    if (!sample) throw new Error('The poster needs a sample product');
    const resolved = resolveLabel(
      build(),
      { id: 'sample', ...sample, price: 7250 },
      { settings, measurer: approximateMeasurer },
    );
    const price = resolved.primitives.find(
      (primitive): primitive is ResolvedTextPrimitive =>
        primitive.kind === 'text' && primitive.elementId === 'price',
    );
    expect(price?.rtl).toBe(false);
    expect(price?.lines[0]!.runs.map((run) => run.text)).toEqual(['72', '50']);
  });
});
