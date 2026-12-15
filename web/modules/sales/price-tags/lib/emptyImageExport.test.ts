import { describe, expect, it } from 'vitest';
import type { LabelData, Product, ProjectSettings } from '../types';
import { resolveLabel } from './labelRender';
import { labelToSvg } from './svgExport';

const settings: ProjectSettings = {
  currency: 'USD',
  locale: 'en-US',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

describe('empty image placeholders', () => {
  it('keeps the slot available to the editor but omits it from exported art', () => {
    const label: LabelData = {
      name: 'Photo ad',
      templateId: null,
      size: { widthMm: 210, heightMm: 297, sizeId: 'sign-a4' },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [
        {
          id: 'photo',
          type: 'image',
          name: 'Product photo',
          frame: { xMm: 20, yMm: 20, wMm: 170, hMm: 140 },
          src: '',
          fit: 'cover',
        },
      ],
    };

    const resolved = resolveLabel(label, null, { settings, preview: true });
    expect(
      resolved.primitives.some((primitive) => primitive.kind === 'image' && primitive.src === ''),
    ).toBe(true);
    expect(labelToSvg(resolved)).not.toContain('<image');
  });

  it('fills a blank photo slot from each bound product', () => {
    const label: LabelData = {
      name: 'Product campaign',
      templateId: null,
      size: { widthMm: 210, heightMm: 297, sizeId: 'sign-a4' },
      productId: 'product-a',
      background: { fill: '#ffffff' },
      elements: [
        {
          id: 'photo',
          type: 'image',
          name: 'Product photo',
          frame: { xMm: 20, yMm: 20, wMm: 170, hMm: 140 },
          src: '',
          fit: 'cover',
        },
      ],
    };
    const productA: Product = {
      id: 'product-a',
      name: 'Olive oil',
      price: 1299,
      imageSrc: 'data:image/png;base64,AAAA',
    };
    const productB: Product = {
      id: 'product-b',
      name: 'Pasta',
      price: 499,
      imageSrc: 'data:image/png;base64,BBBB',
    };

    const imageSource = (product: Product) => {
      const resolved = resolveLabel(label, product, {
        settings,
        preview: true,
      });
      const image = resolved.primitives.find((primitive) => primitive.kind === 'image');
      return image?.kind === 'image' ? image.src : null;
    };

    expect(imageSource(productA)).toBe(productA.imageSrc);
    expect(imageSource(productB)).toBe(productB.imageSrc);
  });
});
