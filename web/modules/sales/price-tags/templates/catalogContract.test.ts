import { describe, expect, it } from 'vitest';
import { ALL_TEMPLATES, STOCK_SIZES } from '@linearbits/label-templates';
import { getLabelSize } from '../catalog/sizes';
import { sanitizeShapeGeometry } from '../lib/shapePath';
import type { LabelElement } from '../lib/types';

describe('built-in template package', () => {
  it('opens every template on stock from the size catalog', () => {
    for (const template of ALL_TEMPLATES) {
      expect(getLabelSize(template.defaultSizeId), template.id).not.toBeNull();
    }
  });

  it('records each stock at the size the catalog gives it', () => {
    for (const [id, size] of Object.entries(STOCK_SIZES)) {
      const stock = getLabelSize(id);
      expect(stock && { widthMm: stock.widthMm, heightMm: stock.heightMm }, id).toEqual(size);
    }
  });

  it('builds shapes a saved design keeps when it loads', () => {
    for (const template of ALL_TEMPLATES) {
      const sizes = [
        STOCK_SIZES[template.defaultSizeId]!,
        { widthMm: 90, heightMm: 160 },
        { widthMm: 320, heightMm: 90 },
      ];
      for (const theme of template.themes) {
        for (const size of sizes) {
          for (const element of template.build(size, theme).elements) {
            if (element.type !== 'shape') continue;
            const stored = JSON.parse(JSON.stringify(element)) as LabelElement;
            expect(sanitizeShapeGeometry(stored), `${template.id}/${element.id}`).toEqual(stored);
          }
        }
      }
    }
  });
});
