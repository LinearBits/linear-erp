import { describe, expect, it } from 'vitest';
import { TEMPLATES } from '@linearbits/label-templates';
import type { LabelData, Product } from '../lib/types';
import { makeLabelSize } from '../catalog/sizes';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { instantiateTemplate } from './instantiate';

const settings = { ...DEFAULT_SETTINGS, locale: 'en-EG' };

const regular: Product = {
  id: 'regular',
  name: 'Basmati Rice 1kg',
  nameAr: 'أرز بسمتي',
  price: 8999,
  barcode: '6221031492105',
};
const sale: Product = { ...regular, id: 'sale', oldPrice: 12999 };

/** Copy that only makes sense beside a discount, by template. */
const SALE_ONLY: Array<[template: string, element: string]> = [
  ['promo-burst', 'off'],
  ['percent-banner', 'off'],
  ['arabic-thursday-offer', 'saved'],
  ['promo-discount-tower', 'headline'],
  ['promo-discount-leaderboard', 'discount'],
  ['promo-discount-smile', 'headline'],
];

function build(templateId: string): LabelData {
  const template = TEMPLATES.find((entry) => entry.id === templateId);
  if (!template) throw new Error(`No template ${templateId}`);
  return instantiateTemplate({
    template,
    themeId: template.themes[0]!.id,
    size: makeLabelSize(template.defaultSizeId),
  });
}

const resolve = (data: LabelData, product: Product | null) =>
  resolveLabel(data, product, { settings, measurer: approximateMeasurer });

/** The words a label prints, line by line. */
function printedLines(data: LabelData, product: Product | null): string[] {
  return resolve(data, product).primitives.flatMap((primitive) =>
    primitive.kind === 'text'
      ? primitive.lines.map((line) =>
          line.runs
            .map((run) => run.text)
            .join('')
            .trim(),
        )
      : [],
  );
}

describe('discount-only template copy', () => {
  it.each(SALE_ONLY)(
    '%s prints its %s copy only for a product on sale',
    (templateId, elementId) => {
      const data = build(templateId);
      const element = data.elements.find((entry) => entry.id === elementId);
      expect(element?.showWhen).toEqual({ when: 'onSale' });

      const ids = (product: Product | null) =>
        resolve(data, product).primitives.map((p) => p.elementId);
      expect(ids(regular)).not.toContain(elementId);
      expect(ids(sale)).toContain(elementId);
      // Unbound designs keep showing every element, as the gallery does.
      expect(ids(null)).toContain(elementId);
    },
  );

  it.each(SALE_ONLY)('keeps the on-sale look of %s', (templateId) => {
    const data = build(templateId);
    const unruled: LabelData = {
      ...data,
      elements: data.elements.map(({ showWhen, ...element }) => {
        void showWhen;
        return element;
      }),
    };
    expect(resolve(data, sale).primitives).toEqual(resolve(unruled, sale).primitives);
  });

  it('leaves no discount word without its figure on any template', () => {
    const word = /^(off|save|you save|خصم|وفرت|وفر|%|٪)$/iu;
    // A literal "25" beside "% OFF" is fixed artwork, not a missing discount.
    const figure = /^[-−]?[\d٠-٩][\d٠-٩.,]*\s*[%٪]?$/u;
    const found: string[] = [];
    for (const template of TEMPLATES) {
      for (const theme of template.themes) {
        const data = instantiateTemplate({
          template,
          themeId: theme.id,
          size: makeLabelSize(template.defaultSizeId),
        });
        const lines = printedLines(data, regular);
        if (lines.some((line) => figure.test(line))) continue;
        for (const line of lines) {
          if (word.test(line)) found.push(`${template.id}:${theme.id} “${line}”`);
        }
      }
    }
    expect(found).toEqual([]);
  });
});
