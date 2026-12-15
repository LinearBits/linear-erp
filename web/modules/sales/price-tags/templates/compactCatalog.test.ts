import { describe, expect, it } from 'vitest';
import { COMPACT_TEMPLATES } from '@linearbits/label-templates';
import { getLabelSize } from '../catalog/sizes';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { instantiateTemplate } from './instantiate';

describe('Compact promotional retail templates', () => {
  it('renders resolvable labels with Arabic product data', () => {
    const sampleProduct = {
      id: 'prod_1',
      name: 'Special Deal Item',
      nameAr: 'منتج عرض ترويجي',
      price: 4999,
      oldPrice: 9999,
    };

    for (const template of COMPACT_TEMPLATES) {
      const sizeDef = getLabelSize(template.defaultSizeId)!;
      const data = instantiateTemplate({
        template,
        themeId: template.themes[0]!.id,
        size: {
          widthMm: sizeDef.widthMm,
          heightMm: sizeDef.heightMm,
          sizeId: sizeDef.id,
        },
      });

      const resolved = resolveLabel(data, sampleProduct, {
        settings: { ...DEFAULT_SETTINGS, locale: 'ar-EG' },
        measurer: approximateMeasurer,
      });

      expect(resolved.primitives.length).toBeGreaterThan(0);
      const textPrimitives = resolved.primitives.filter((p) => p.kind === 'text');
      expect(textPrimitives.length).toBeGreaterThan(0);
    }
  });
});
