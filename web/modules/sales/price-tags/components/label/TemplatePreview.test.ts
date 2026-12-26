import { describe, expect, it } from 'vitest';
import { resolveBindings } from '../../lib/bindings';
import { isoDay, isPastIsoDay } from '../../lib/dates';
import type { LabelTemplate } from '@linearbits/label-templates';
import type { Product, ProjectSettings } from '../../lib/types';
import {
  TEMPLATE_SAMPLE_PRODUCT,
  sampleOfferDays,
  templatePreviewContext,
} from './TemplatePreview';

const settings: ProjectSettings = {
  currency: 'USD',
  locale: 'en-US',
  showUnitPrice: true,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const template: LabelTemplate = {
  id: 'arabic-grocery',
  name: 'عرض البقالة',
  category: 'grocery',
  description: 'Arabic grocery offer',
  bestFor: 'Grocery',
  tags: ['arabic', 'rtl'],
  defaultSizeId: 'shelf-70x38',
  suitedSizes: ['grocery'],
  themes: [
    {
      id: 'default',
      name: 'Default',
      accent: '#ff0000',
      accentInk: '#ffffff',
      ink: '#111111',
      muted: '#666666',
      paper: '#ffffff',
    },
  ],
  rtl: true,
  defaults: {
    locale: 'ar-SA',
    currency: 'SAR',
    product: {
      name: 'Arabic coffee',
      nameAr: 'قهوة عربية',
      price: 2499,
    },
  },
  build: () => ({ background: { fill: '#ffffff' }, elements: [] }),
};

describe('templatePreviewContext', () => {
  it('uses regional template defaults with a stable preview product id', () => {
    const preview = templatePreviewContext(template, settings);

    expect(preview.product).toMatchObject({
      id: 'template-preview:arabic-grocery',
      nameAr: 'قهوة عربية',
      price: 2499,
    });
    expect(preview.settings).toMatchObject({
      locale: 'ar-SA',
      currency: 'SAR',
    });
    expect(preview.settings.showUnitPrice).toBe(true);
  });

  it('gives the sample offer real days, so previews print localised dates', () => {
    const { product } = templatePreviewContext({ ...template, defaults: undefined }, settings);
    expect(product).toBe(TEMPLATE_SAMPLE_PRODUCT);
    const ctx = {
      product: { ...product, ...sampleOfferDays(new Date(2026, 8, 15)) },
      settings,
      today: new Date(2026, 8, 15),
    };
    expect(resolveBindings('Ends {validUntil}', ctx)).toBe('Ends Sep 21');
    expect(
      resolveBindings('العرض ساري حتى {validUntil}', {
        ...ctx,
        arabicNumerals: true,
      }),
    ).toMatch(/^العرض ساري حتى ٢١ سبتمبر/);
  });

  it('keeps the sample offer running from today for a week', () => {
    const today = isoDay(new Date());
    expect(TEMPLATE_SAMPLE_PRODUCT.validFrom).toBe(today);
    expect(isPastIsoDay(TEMPLATE_SAMPLE_PRODUCT.validUntil, today)).toBe(false);
    expect(sampleOfferDays(new Date(2026, 8, 15))).toEqual({
      validFrom: '2026-09-15',
      validUntil: '2026-09-21',
    });
  });

  it("ends the sample offer by New Year's Eve so no year is printed", () => {
    expect(sampleOfferDays(new Date(2026, 11, 28))).toEqual({
      validFrom: '2026-12-28',
      validUntil: '2026-12-31',
    });
    expect(sampleOfferDays(new Date(2026, 11, 31))).toEqual({
      validFrom: '2026-12-31',
      validUntil: '2026-12-31',
    });
  });

  it('keeps an explicitly supplied product ahead of template defaults', () => {
    const product: Product = {
      id: 'selected-product',
      name: 'Chosen product',
      nameAr: 'منتج مختار',
      price: 8900,
    };

    expect(templatePreviewContext(template, settings, product).product).toBe(product);
  });
});
