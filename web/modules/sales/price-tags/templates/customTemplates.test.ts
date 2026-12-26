import { describe, expect, it } from 'vitest';
import { TEMPLATES } from '@linearbits/label-templates';
import type { LabelData, LabelElement, Product } from '../lib/types';
import { getLabelSize } from '../catalog/sizes';
import { createElement } from '../lib/elementFactory';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { normalizeDoc } from '../store/persistence';
import { instantiateTemplate } from './instantiate';
import {
  CUSTOM_TEMPLATES_KEY,
  CUSTOM_TEMPLATE_LIMIT,
  MAX_EMBEDDED_IMAGE_BYTES,
  customTemplatePreviewProduct,
  customTemplateProduct,
  dataUrlBytes,
  deleteCustomTemplate,
  findCustomTemplateByName,
  instantiateCustomTemplate,
  listCustomTemplates,
  normalizeCustomTemplates,
  saveCustomTemplate,
  stripHeavyImages,
} from './customTemplates';
import { MemoryStorage } from '../test/memoryStorage';

function base64DataUrl(bytes: number): string {
  return `data:image/png;base64,${'A'.repeat(Math.ceil(bytes / 3) * 4)}`;
}

function textElement(id: string): LabelElement {
  return {
    id,
    type: 'text',
    content: 'Hello',
    frame: { xMm: 1, yMm: 2, wMm: 10, hMm: 5 },
    style: {
      fontToken: 'inter',
      sizePt: 10,
      weight: 400,
      color: '#000000',
      align: 'left',
      valign: 'middle',
      lineHeight: 1.2,
    },
  };
}

function imageElement(id: string, src: string): LabelElement {
  return {
    id,
    type: 'image',
    src,
    fit: 'cover',
    frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 20 },
  };
}

function labelData(overrides: Partial<LabelData> = {}): LabelData {
  return {
    name: 'Shelf tag',
    templateId: 'grocery-classic:red',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: 'prod_1',
    background: { fill: '#ffffff' },
    elements: [textElement('el_1')],
    ...overrides,
  };
}

describe('dataUrlBytes', () => {
  it('measures base64 payloads and ignores plain sources', () => {
    expect(dataUrlBytes('')).toBe(0);
    expect(dataUrlBytes('https://example.com/a.png')).toBe(0);
    expect(dataUrlBytes('data:image/png;base64,AAAA')).toBe(3);
    expect(dataUrlBytes('data:image/png;base64,AAA=')).toBe(2);
    expect(dataUrlBytes('data:image/svg+xml,<svg/>')).toBe(6);
  });
});

describe('stripHeavyImages', () => {
  it('keeps small photos untouched and warns once per dropped photo', () => {
    const small = imageElement('img_small', base64DataUrl(1000));
    const heavy = imageElement('img_heavy', base64DataUrl(MAX_EMBEDDED_IMAGE_BYTES + 5000));
    const result = stripHeavyImages([textElement('el_1'), small, heavy]);
    expect(result.warnings).toHaveLength(1);
    expect(result.warnings[0]).toContain('120 KB');
    const [, keptSmall, strippedHeavy] = result.elements;
    expect(keptSmall).toEqual(small);
    expect(strippedHeavy!.type === 'image' && strippedHeavy!.src).toBe('');
    expect(heavy.type === 'image' && heavy.src).not.toBe('');
  });
});

describe('saveCustomTemplate', () => {
  it('stores a reusable copy with the product binding removed', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate('  Weekend deal  ', labelData(), storage);

    expect(saved.name).toBe('Weekend deal');
    expect(saved.data.productId).toBeNull();
    expect(saved.data.templateId).toBe(`custom:${saved.id}`);
    expect(saved.size).toEqual({
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });
    expect(listCustomTemplates(storage)).toEqual([saved]);
  });

  it('keeps a copy of the bound product so its tokens still fill in', () => {
    const storage = new MemoryStorage();
    const product: Product = {
      id: 'prod_1',
      name: 'Basmati rice',
      nameAr: 'الأرز البسمتي',
      price: 6000,
      oldPrice: 10000,
    };
    const saved = saveCustomTemplate('Deal', labelData(), storage, {
      product,
      currency: 'EGP',
    });

    expect(saved.data.productId).toBeNull();
    expect(saved.product).toEqual({
      name: 'Basmati rice',
      nameAr: 'الأرز البسمتي',
      price: 6000,
      oldPrice: 10000,
    });
    expect(saved.currency).toBe('EGP');
    expect(listCustomTemplates(storage)).toEqual([saved]);
    product.price = 1;
    expect(listCustomTemplates(storage)[0]!.product?.price).toBe(6000);
  });

  it('leaves out an oversized product photo with the photo warning', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate(
      'Photo deal',
      labelData({
        elements: [imageElement('img_1', base64DataUrl(MAX_EMBEDDED_IMAGE_BYTES + 3))],
      }),
      storage,
      {
        product: {
          id: 'prod_1',
          name: 'Jar',
          price: 100,
          imageSrc: base64DataUrl(MAX_EMBEDDED_IMAGE_BYTES + 3),
        },
        currency: 'EGP',
      },
    );

    expect(saved.product).toEqual({ name: 'Jar', price: 100 });
    expect(saved.warnings).toEqual([
      '2 photos over 120 KB were left out — the template keeps an empty photo slot instead.',
    ]);
  });

  it('keeps showWhen rules through save, reload and instantiate', () => {
    const storage = new MemoryStorage();
    const ruled: LabelElement = {
      ...textElement('el_rule'),
      showWhen: { when: 'lacks', field: 'oldPrice' },
    };
    saveCustomTemplate('Rules', labelData({ elements: [ruled] }), storage);
    const [stored] = listCustomTemplates(storage);
    expect(stored!.data.elements[0]!.showWhen).toEqual({
      when: 'lacks',
      field: 'oldPrice',
    });
    const instance = instantiateCustomTemplate(stored!);
    expect(instance.elements[0]!.showWhen).toEqual({
      when: 'lacks',
      field: 'oldPrice',
    });
    expect(instance.elements[0]!.id).not.toBe('el_rule');
  });

  it('does not alias the source design', () => {
    const storage = new MemoryStorage();
    const source = labelData();
    const saved = saveCustomTemplate('Copy', source, storage);
    source.elements[0]!.frame.xMm = 99;
    source.name = 'renamed';
    expect(saved.data.elements[0]!.frame.xMm).toBe(1);
    expect(listCustomTemplates(storage)[0]!.data.elements[0]!.frame.xMm).toBe(1);
  });

  it('keeps newest first and records the oversized-photo warning', () => {
    const storage = new MemoryStorage();
    saveCustomTemplate('First', labelData(), storage);
    const second = saveCustomTemplate(
      'Second',
      labelData({
        elements: [imageElement('img_1', base64DataUrl(MAX_EMBEDDED_IMAGE_BYTES * 2))],
      }),
      storage,
    );

    expect(second.warnings).toHaveLength(1);
    const stored = listCustomTemplates(storage);
    expect(stored.map((template) => template.name)).toEqual(['Second', 'First']);
    expect(stored[0]!.data.elements[0]).toMatchObject({ src: '' });
    expect(stored[0]!.warnings).toEqual(second.warnings);
  });

  it('falls back to a name when the user leaves the field empty', () => {
    const storage = new MemoryStorage();
    expect(saveCustomTemplate('   ', labelData(), storage).name).toBe('Untitled template');
  });

  it('throws a readable error at the cap', () => {
    const storage = new MemoryStorage();
    for (let index = 0; index < CUSTOM_TEMPLATE_LIMIT; index += 1) {
      saveCustomTemplate(`Template ${index}`, labelData(), storage);
    }
    expect(() => saveCustomTemplate('One too many', labelData(), storage)).toThrowError(
      /Delete one to make room/,
    );
    expect(listCustomTemplates(storage)).toHaveLength(CUSTOM_TEMPLATE_LIMIT);
  });

  it('throws a readable error when storage is full or unavailable', () => {
    const storage = new MemoryStorage();
    storage.failWrites = true;
    expect(() => saveCustomTemplate('Nope', labelData(), storage)).toThrowError(
      /no room left in browser storage/,
    );
    expect(() => saveCustomTemplate('Nope', labelData(), null)).toThrowError(
      /will not let PriceTag store/,
    );
  });
});

describe('templates with the same name', () => {
  it('finds a saved template by name, ignoring case and outer spaces', () => {
    const storage = new MemoryStorage();
    const promo = saveCustomTemplate('Weekend Promo', labelData(), storage);
    saveCustomTemplate('Shelf tag', labelData(), storage);

    expect(findCustomTemplateByName('  weekend promo ', storage)).toEqual(promo);
    expect(findCustomTemplateByName('Weekend', storage)).toBeNull();
    expect(findCustomTemplateByName('   ', storage)).toBeNull();
    expect(findCustomTemplateByName('Weekend Promo', null)).toBeNull();
  });

  it('replaces the named template in one write and keeps the rest', () => {
    const storage = new MemoryStorage();
    const first = saveCustomTemplate('Promo', labelData(), storage);
    const other = saveCustomTemplate('Other', labelData(), storage);

    const replaced = saveCustomTemplate(
      'Promo',
      labelData({ name: 'Promo v2' }),
      storage,
      null,
      first.id,
    );

    expect(replaced.id).not.toBe(first.id);
    expect(listCustomTemplates(storage).map((entry) => entry.id)).toEqual([replaced.id, other.id]);
  });

  it('keeps both under a numbered name when no template is replaced', () => {
    const storage = new MemoryStorage();
    saveCustomTemplate('Promo', labelData(), storage);
    const copy = saveCustomTemplate('Promo', labelData(), storage);
    expect(copy.name).toBe('Promo copy');
    expect(copy.data.name).toBe('Promo copy');
    saveCustomTemplate('  promo ', labelData(), storage);
    saveCustomTemplate('Promo copy', labelData(), storage);
    expect(listCustomTemplates(storage).map((entry) => entry.name)).toEqual([
      'Promo copy 3',
      'promo copy 2',
      'Promo copy',
      'Promo',
    ]);
  });

  it('ignores case when it keeps both', () => {
    const storage = new MemoryStorage();
    saveCustomTemplate('QA Template', labelData(), storage);
    const twin = findCustomTemplateByName('qa template', storage);
    saveCustomTemplate('qa template', labelData(), storage, null, twin!.id);
    saveCustomTemplate('QA TEMPLATE', labelData(), storage);
    const names = listCustomTemplates(storage).map((entry) => entry.name);
    expect(names).toEqual(['QA TEMPLATE copy', 'qa template']);
    expect(new Set(names.map((name) => name.toLowerCase())).size).toBe(2);
  });

  it('keeps the typed name when it replaces a template', () => {
    const storage = new MemoryStorage();
    const first = saveCustomTemplate('Weekend', labelData(), storage);
    const replaced = saveCustomTemplate('WEEKEND', labelData(), storage, null, first.id);
    expect(replaced.name).toBe('WEEKEND');
    expect(listCustomTemplates(storage)).toHaveLength(1);
  });

  it('lets a replacement through at the cap', () => {
    const storage = new MemoryStorage();
    for (let index = 0; index < CUSTOM_TEMPLATE_LIMIT; index += 1) {
      saveCustomTemplate(`Template ${index}`, labelData(), storage);
    }
    const target = findCustomTemplateByName('Template 3', storage);

    saveCustomTemplate('Template 3', labelData(), storage, null, target!.id);

    const stored = listCustomTemplates(storage);
    expect(stored).toHaveLength(CUSTOM_TEMPLATE_LIMIT);
    expect(stored.filter((entry) => entry.name === 'Template 3')).toHaveLength(1);
    expect(stored.some((entry) => entry.id === target!.id)).toBe(false);
  });
});

describe('listCustomTemplates', () => {
  it('returns an empty list for missing, malformed or unusable storage', () => {
    const storage = new MemoryStorage();
    expect(listCustomTemplates(storage)).toEqual([]);
    expect(listCustomTemplates(null)).toEqual([]);
    storage.setItem(CUSTOM_TEMPLATES_KEY, 'not json');
    expect(listCustomTemplates(storage)).toEqual([]);
  });

  it('drops broken entries, duplicate ids and anything past the cap', () => {
    const good = {
      id: 'custom_1',
      name: 'Good',
      createdAt: '2026-01-01T00:00:00.000Z',
      size: { widthMm: 60, heightMm: 40, sizeId: null },
      data: labelData(),
    };
    const overflow = Array.from({ length: CUSTOM_TEMPLATE_LIMIT + 5 }, (_, index) => ({
      ...good,
      id: `custom_${index + 2}`,
    }));
    const normalized = normalizeCustomTemplates([
      good,
      { ...good, id: 'custom_1' },
      { ...good, name: '  ' },
      { ...good, id: 'custom_bad_size', size: { widthMm: 'wide' } },
      null,
      ...overflow,
    ]);
    expect(normalized).toHaveLength(CUSTOM_TEMPLATE_LIMIT);
    expect(normalized[0]!.id).toBe('custom_1');
    expect(normalized[0]!.data.productId).toBeNull();
    expect(new Set(normalized.map((entry) => entry.id)).size).toBe(CUSTOM_TEMPLATE_LIMIT);
  });
});

describe('stale stock ids', () => {
  const retired = { widthMm: 62, heightMm: 29, sizeId: 'roll-retired-62x29' };

  it('turns a stock the catalog no longer has into a custom size', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate('Retired roll', labelData({ size: retired }), storage);
    expect(saved.size).toEqual({ ...retired, sizeId: null });
    expect(saved.data.size).toEqual(saved.size);

    storage.setItem(
      CUSTOM_TEMPLATES_KEY,
      JSON.stringify([
        {
          ...saved,
          size: retired,
          data: { ...saved.data, size: retired },
        },
      ]),
    );
    const [stored] = listCustomTemplates(storage);
    expect(stored!.size).toEqual({ ...retired, sizeId: null });
    expect(stored!.data.size).toEqual({ ...retired, sizeId: null });
  });

  it('instantiates a stale stock as a custom size of the same dimensions', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate('Shelf', labelData(), storage);
    const instance = instantiateCustomTemplate({ ...saved, size: retired });
    expect(instance.size).toEqual({ ...retired, sizeId: null });
    expect(instantiateCustomTemplate(saved).size.sizeId).toBe('shelf-60x30');
  });
});

describe('deleteCustomTemplate', () => {
  it('removes one template and leaves the rest alone', () => {
    const storage = new MemoryStorage();
    const first = saveCustomTemplate('First', labelData(), storage);
    const second = saveCustomTemplate('Second', labelData(), storage);
    deleteCustomTemplate(first.id, storage);
    expect(listCustomTemplates(storage).map((entry) => entry.id)).toEqual([second.id]);
    deleteCustomTemplate('missing', storage);
    expect(listCustomTemplates(storage)).toHaveLength(1);
  });

  it('never throws when storage refuses the write', () => {
    const storage = new MemoryStorage();
    saveCustomTemplate('First', labelData(), storage);
    storage.failWrites = true;
    expect(() => deleteCustomTemplate('anything', storage)).not.toThrow();
    expect(() => deleteCustomTemplate('anything', null)).not.toThrow();
  });
});

describe('instantiateCustomTemplate', () => {
  it('regenerates element ids and stays unbound', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate(
      'Reusable',
      labelData({ elements: [textElement('el_1'), textElement('el_2')] }),
      storage,
    );

    const first = instantiateCustomTemplate(saved);
    const second = instantiateCustomTemplate(saved);
    const ids = [...first.elements, ...second.elements].map((element) => element.id);

    expect(new Set(ids).size).toBe(4);
    expect(ids).not.toContain('el_1');
    expect(first.productId).toBeNull();
    expect(first.name).toBe('Reusable');
    expect(first.size).toEqual(saved.size);
    first.elements[0]!.frame.xMm = 42;
    expect(saved.data.elements[0]!.frame.xMm).toBe(1);
  });
});

describe('customTemplateProduct', () => {
  it('hands back a fresh copy of the saved product in the project currency', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate('Deal', labelData(), storage, {
      product: {
        id: 'prod_1',
        name: 'Rice',
        price: 6000,
        oldPrice: 10000,
        multiBuy: { qty: 2, price: 11000 },
      },
      currency: 'EGP',
    });

    const same = customTemplateProduct(saved, 'EGP');
    expect(same).toEqual(saved.product);
    if (same) same.price = 1;
    expect(saved.product?.price).toBe(6000);

    expect(customTemplateProduct(saved, 'JOD')).toMatchObject({
      price: 60000,
      oldPrice: 100000,
      multiBuy: { qty: 2, price: 110000 },
    });
    expect(customTemplatePreviewProduct(saved, 'EGP')).toEqual({
      ...saved.product,
      id: `custom:${saved.id}`,
    });
  });

  it('rounds a product saved in a three-decimal currency', () => {
    const storage = new MemoryStorage();
    const saved = saveCustomTemplate('Dates deal', labelData(), storage, {
      product: {
        id: 'prod_1',
        name: 'Dates',
        price: 8999,
        multiBuy: { qty: 3, price: 24990 },
      },
      currency: 'KWD',
    });

    expect(customTemplateProduct(saved, 'JOD')).toEqual(saved.product);
    expect(customTemplateProduct(saved, 'EGP')).toEqual({
      name: 'Dates',
      price: 900,
      multiBuy: { qty: 3, price: 2499 },
    });
  });

  it('returns nothing for unbound templates and broken stored products', () => {
    const storage = new MemoryStorage();
    const unbound = saveCustomTemplate('Plain', labelData(), storage);
    expect(customTemplateProduct(unbound, 'EGP')).toBeNull();

    storage.setItem(
      CUSTOM_TEMPLATES_KEY,
      JSON.stringify([
        { ...unbound, id: 'custom_bad', product: { name: 'No price' } },
        {
          ...unbound,
          id: 'custom_odd',
          product: { id: 'stale', name: 'Rice', price: 5 },
          currency: 'XXX',
        },
      ]),
    );
    const [bad, odd] = listCustomTemplates(storage);
    expect(bad!.product).toBeUndefined();
    expect(odd!.product).toEqual({ name: 'Rice', price: 5 });
    expect(odd!.currency).toBeUndefined();
    expect(customTemplateProduct(odd!, 'EGP')?.price).toBe(5);
  });
});

describe('custom path shapes in saved templates', () => {
  it('keeps outlines from storage and repairs broken ones', () => {
    const wedge = [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ];
    const storage = new MemoryStorage();
    storage.setItem(
      CUSTOM_TEMPLATES_KEY,
      JSON.stringify([
        {
          id: 'custom_paths',
          name: 'Paths',
          createdAt: '2026-01-01T00:00:00.000Z',
          size: { widthMm: 60, heightMm: 40, sizeId: null },
          data: labelData({
            elements: [
              {
                id: 'wedge',
                type: 'shape',
                shape: 'path',
                fill: '#ff0000',
                frame: { xMm: 0, yMm: 0, wMm: 30, hMm: 20 },
                vertices: wedge,
              },
              {
                id: 'broken',
                type: 'shape',
                shape: 'path',
                fill: '#ff0000',
                frame: { xMm: 0, yMm: 0, wMm: 30, hMm: 20 },
                vertices: [{ x: 'a', y: 0 }],
              } as unknown as LabelElement,
            ],
          }),
        },
      ]),
    );

    const [template] = listCustomTemplates(storage);
    expect(template!.data.elements[0]).toMatchObject({
      shape: 'path',
      vertices: wedge,
    });
    expect(template!.data.elements[1]).toMatchObject({ shape: 'rect' });
    expect(template!.data.elements[1]).not.toHaveProperty('vertices');
    expect(normalizeCustomTemplates([template])[0]!.data.elements[0]).toEqual(
      template!.data.elements[0],
    );
  });
});

describe('saved template element repair', () => {
  it('repairs broken elements the way a project load does', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 20, hMm: 8 };
    const elements = [
      { id: 'no-content', type: 'text', frame, style: {} },
      {
        id: 'number',
        type: 'text',
        frame,
        content: 42,
        style: { sizePt: 'x' },
      },
      { id: 'price', type: 'price', field: 'bogus', frame },
      { id: 'barcode', type: 'barcode', frame, symbology: 'QR', source: 3 },
      { id: 'qr', type: 'qrcode', frame, ecLevel: 'Z' },
      { id: 'image', type: 'image', frame, src: 5 },
      { id: 'line', type: 'line', frame, stroke: { widthMm: -1 } },
      { id: 'flat', type: 'shape', fill: '#000', frame: { ...frame, hMm: 0 } },
      { id: 'wormhole', type: 'wormhole', frame },
      'garbage',
    ] as unknown as LabelElement[];
    const storage = new MemoryStorage();
    storage.setItem(
      CUSTOM_TEMPLATES_KEY,
      JSON.stringify([
        {
          id: 'custom_broken',
          name: 'Broken',
          size: { widthMm: 60, heightMm: 40, sizeId: null },
          data: labelData({ elements }),
          product: { name: 'Rice', price: 4999 },
          currency: 'EGP',
        },
      ]),
    );

    const [template] = listCustomTemplates(storage);
    const project = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      nodes: [{ id: 'n1', data: labelData({ elements }) }],
    });

    expect(template!.data.elements).toEqual(project?.nodes[0]!.data.elements);
    expect(template!.data.elements.map((element) => element.id)).toEqual([
      'no-content',
      'number',
      'price',
      'barcode',
      'qr',
      'image',
      'line',
    ]);
    const options = {
      settings: DEFAULT_SETTINGS,
      measurer: approximateMeasurer,
    };
    const product = customTemplatePreviewProduct(template!, 'EGP');
    for (const data of [template!.data, instantiateCustomTemplate(template!)]) {
      for (const preview of [false, true]) {
        for (const bound of [null, product]) {
          expect(() => resolveLabel(data, bound, { ...options, preview })).not.toThrow();
        }
      }
    }
  });

  it('keeps valid saved designs exactly as saved', () => {
    const dims = { labelWidthMm: 60, labelHeightMm: 40 };
    const designs = [
      labelData({
        elements: (['text', 'price', 'barcode', 'qrcode', 'image', 'shape', 'line'] as const).map(
          (type) => createElement(type, dims),
        ),
      }),
      ...TEMPLATES.map((template) => {
        const size = getLabelSize(template.defaultSizeId);
        if (!size) throw new Error(`Unknown size ${template.defaultSizeId}`);
        return instantiateTemplate({
          template,
          themeId: template.themes[0]?.id,
          size: {
            widthMm: size.widthMm,
            heightMm: size.heightMm,
            sizeId: size.id,
          },
        });
      }),
    ];

    for (const design of designs) {
      const storage = new MemoryStorage();
      const saved = saveCustomTemplate(design.name, design, storage, {
        product: { id: 'prod_1', name: 'Rice', price: 6000, oldPrice: 7000 },
        currency: 'EGP',
      });
      expect(listCustomTemplates(storage), design.templateId ?? '').toStrictEqual([
        JSON.parse(JSON.stringify(saved)),
      ]);
    }
  });
});
