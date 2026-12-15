import { describe, expect, it } from 'vitest';
import type {
  LabelData,
  LabelElement,
  PriceElement,
  Product,
  ProjectSettings,
  ResolvedTextPrimitive,
  TextElement,
} from '../types';
import { makeLabelSize } from '../catalog/sizes';
import { templatePreviewContext } from '../components/label/TemplatePreview';
import { templateSizeOptions } from '../gallery/galleryState';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { TEMPLATES } from '@linearbits/label-templates';
import { instantiateTemplate, templateSampleProduct } from '../templates/instantiate';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';
import { resolveLabel } from './labelRender';
import { approximateMeasurer } from './textMeasure';

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const product: Product = {
  id: 'p1',
  name: 'Extra virgin olive oil, cold pressed, family size bottle',
  price: 1234599,
};

function label(elements: LabelElement[]): LabelData {
  return {
    name: 'Overflow fixture',
    templateId: null,
    size: { widthMm: 80, heightMm: 50, sizeId: null },
    productId: product.id,
    background: { fill: '#ffffff' },
    elements,
  };
}

function text(patch: Partial<TextElement> = {}): TextElement {
  return {
    id: 'name',
    type: 'text',
    name: 'Product name',
    frame: { xMm: 5, yMm: 5, wMm: 70, hMm: 12 },
    content: '{name}',
    style: { ...DEFAULT_TEXT_STYLE, sizePt: 12 },
    ...patch,
  };
}

function price(patch: Partial<PriceElement> = {}): PriceElement {
  return {
    id: 'price',
    type: 'price',
    name: 'Price',
    field: 'price',
    frame: { xMm: 5, yMm: 20, wMm: 70, hMm: 25 },
    style: { ...DEFAULT_PRICE_STYLE },
    ...patch,
  };
}

function resolve(elements: LabelElement[], bound: Product | null = product) {
  return resolveLabel(label(elements), bound, {
    settings,
    measurer: approximateMeasurer,
  });
}

function textPrimitive(resolved: ReturnType<typeof resolve>): ResolvedTextPrimitive {
  const primitive = resolved.primitives[0];
  if (primitive?.kind !== 'text') throw new Error('No text primitive');
  return primitive;
}

describe("text that doesn't fit its box", () => {
  it('leaves text that fits unflagged and unwarned', () => {
    const resolved = resolve([text(), price()]);
    expect(resolved.primitives.every((p) => !('overflow' in p))).toBe(true);
    expect(resolved.warnings).toEqual([]);
  });

  it('flags fixed-size text that wraps past the bottom of its box', () => {
    const resolved = resolve([
      text({
        frame: { xMm: 5, yMm: 5, wMm: 30, hMm: 8 },
        style: { ...DEFAULT_TEXT_STYLE, sizePt: 14, autoFit: false },
      }),
    ]);
    const primitive = textPrimitive(resolved);
    expect(primitive.sizePt).toBe(14);
    expect(primitive.lines.length).toBeGreaterThan(1);
    expect(primitive.overflow).toBe(true);
    expect(resolved.warnings).toEqual(['Product name: Text doesn’t fit its box']);
  });

  it('flags fixed-size text with a glyph wider than its box', () => {
    const resolved = resolve([
      text({
        content: 'W',
        frame: { xMm: 5, yMm: 5, wMm: 3, hMm: 40 },
        style: { ...DEFAULT_TEXT_STYLE, sizePt: 40, autoFit: false },
      }),
    ]);
    const primitive = textPrimitive(resolved);
    expect(primitive.lines[0]!.widthMm).toBeGreaterThan(3);
    expect(primitive.overflow).toBe(true);
  });

  it('counts the text box padding against the room', () => {
    const style = { ...DEFAULT_TEXT_STYLE, sizePt: 12, autoFit: false };
    const frame = { xMm: 5, yMm: 5, wMm: 70, hMm: 6 };
    const content = 'Olive oil';
    expect(resolve([text({ content, frame, style })]).warnings).toEqual([]);
    expect(
      resolve([
        text({
          content,
          frame,
          style,
          background: { fill: '#ffd400', radiusMm: 1, paddingMm: 1.5 },
        }),
      ]).warnings,
    ).toEqual(['Product name: Text doesn’t fit its box']);
  });

  it('keeps quiet while autofit can still shrink the text into its box', () => {
    const resolved = resolve([
      text({ style: { ...DEFAULT_TEXT_STYLE, sizePt: 40, autoFit: true } }),
    ]);
    const primitive = textPrimitive(resolved);
    expect(primitive.sizePt).toBeLessThan(40);
    expect(primitive.sizePt).toBeGreaterThan(4);
    expect(primitive.overflow).toBeUndefined();
    expect(resolved.warnings).toEqual([]);
  });

  it('flags autofit text still too big at the 4 pt floor', () => {
    const resolved = resolve([
      text({
        frame: { xMm: 5, yMm: 5, wMm: 12, hMm: 3 },
        style: { ...DEFAULT_TEXT_STYLE, sizePt: 12, autoFit: true },
      }),
    ]);
    const primitive = textPrimitive(resolved);
    expect(primitive.sizePt).toBe(4);
    expect(primitive.overflow).toBe(true);
    expect(resolved.warnings).toEqual(['Product name: Text doesn’t fit its box']);
  });

  it('flags a price wider than its box at the 4 pt floor', () => {
    const resolved = resolve([price({ frame: { xMm: 5, yMm: 20, wMm: 6, hMm: 25 } })]);
    const primitive = textPrimitive(resolved);
    expect(primitive.sizePt).toBe(4);
    expect(primitive.lines[0]!.widthMm).toBeGreaterThan(6);
    expect(primitive.overflow).toBe(true);
    expect(resolved.warnings).toEqual(['Price: Text doesn’t fit its box']);
  });

  it('flags a price shorter than its line at the 4 pt floor', () => {
    const resolved = resolve([price({ frame: { xMm: 5, yMm: 20, wMm: 70, hMm: 1.2 } })]);
    expect(textPrimitive(resolved).sizePt).toBe(4);
    expect(resolved.warnings).toEqual(['Price: Text doesn’t fit its box']);
  });

  it('flags a fixed-size price that runs past its box', () => {
    const style = { ...DEFAULT_PRICE_STYLE, sizePt: 48, autoFit: false };
    const narrow = { xMm: 5, yMm: 20, wMm: 20, hMm: 25 };
    const resolved = resolve([price({ frame: narrow, style })]);
    expect(textPrimitive(resolved).sizePt).toBe(48);
    expect(resolved.warnings).toEqual(['Price: Text doesn’t fit its box']);
    expect(
      resolve([price({ frame: narrow, style: { ...style, autoFit: true } })]).warnings,
    ).toEqual([]);
  });

  it('names elements as the Layers panel does', () => {
    const narrow = { xMm: 5, yMm: 5, wMm: 12, hMm: 3 };
    // An unnamed text goes by its copy, a template slug reads as words.
    expect(resolve([text({ name: undefined, frame: narrow })]).warnings).toEqual([
      '{name}: Text doesn’t fit its box',
    ]);
    expect(resolve([text({ name: 'name', frame: narrow })]).warnings).toEqual([
      'Name: Text doesn’t fit its box',
    ]);
    expect(resolve([text({ name: 'header-text', frame: narrow })]).warnings).toEqual([
      'Header text: Text doesn’t fit its box',
    ]);
    expect(resolve([price({ name: undefined, frame: { ...narrow, wMm: 6 } })]).warnings).toEqual([
      'Price: Text doesn’t fit its box',
    ]);
  });

  it('warns on an unbound design from the sample values it shows', () => {
    const resolved = resolveLabel(
      label([
        text({
          frame: { xMm: 5, yMm: 5, wMm: 12, hMm: 3 },
          style: { ...DEFAULT_TEXT_STYLE, sizePt: 12, autoFit: true },
        }),
      ]),
      null,
      { settings, measurer: approximateMeasurer, preview: true },
    );
    expect(resolved.warnings).toEqual(['Product name: Text doesn’t fit its box']);
  });

  it('does not warn for an element its showWhen rule hides', () => {
    const hidden = text({
      frame: { xMm: 5, yMm: 5, wMm: 12, hMm: 3 },
      showWhen: { when: 'onSale' },
    });
    const regular: Product = { ...product, oldPrice: undefined };
    const printed = resolve([hidden], regular);
    expect(printed.primitives).toEqual([]);
    expect(printed.warnings).toEqual([]);

    const editing = resolveLabel(label([hidden]), regular, {
      settings,
      measurer: approximateMeasurer,
      keepRuleHidden: true,
    });
    expect(textPrimitive(editing).overflow).toBe(true);
    expect(editing.warnings).toEqual([]);
  });

  it('does not warn for a hidden element', () => {
    const resolved = resolve([text({ hidden: true, frame: { xMm: 5, yMm: 5, wMm: 12, hMm: 3 } })]);
    expect(resolved.warnings).toEqual([]);
  });
});

describe('template text fit', () => {
  it.each(TEMPLATES)(
    'fits every text of $id at each offered size with its sample data',
    (template) => {
      const gallery = templatePreviewContext(template, DEFAULT_SETTINGS);
      const seeded = template.seedProduct
        ? templateSampleProduct(template, gallery.settings.currency)
        : null;
      const warned: string[] = [];
      for (const theme of template.themes) {
        for (const size of templateSizeOptions(template)) {
          const data = instantiateTemplate({
            template,
            themeId: theme.id,
            size: makeLabelSize(size.id),
          });
          const runs: Array<[string, Product | null, boolean]> = [
            ['gallery', gallery.product, true],
            ['unbound', null, true],
          ];
          if (seeded) runs.push(['seeded', { id: 'seed', ...seeded }, false]);
          for (const [mode, bound, preview] of runs) {
            const { warnings } = resolveLabel(data, bound, {
              settings: gallery.settings,
              measurer: approximateMeasurer,
              preview,
            });
            for (const warning of warnings) {
              if (warning.endsWith('Text doesn’t fit its box')) {
                warned.push(`${mode} ${theme.id} ${size.id}: ${warning}`);
              }
            }
          }
        }
      }
      expect(warned).toEqual([]);
    },
  );
});
