import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  resetAccountCloudStorageForTests,
  setAccountCloudSyncTestMode,
} from '@/lib/persistence/accountCloudStorage';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import { getLabelSize } from '../catalog/sizes';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from '../lib/elementFactory';
import { resolveLabel } from '../lib/labelRender';
import { buildPreflightReport } from '../lib/preflight';
import { approximateMeasurer } from '../lib/textMeasure';
import { ALL_TEMPLATES } from '@linearbits/label-templates';
import { instantiateTemplate, templateSampleProduct } from '../templates/instantiate';
import type { ProjectDoc } from '../lib/types';
import { emptyDoc } from './defaults';
import { dismissLocalOnly, localOnlyReason } from './projectCloud';
import { docFromState, useProjectStore } from './projectStore';
import {
  deleteProject,
  exportProjectJson,
  flushOnUnload,
  forgetProject,
  hasStoredProject,
  importProjectJson,
  isUntouchedScratch,
  listProjects,
  loadInitialDoc,
  loadProject,
  markScratchDoc,
  normalizeDoc,
  saveProject,
  startAutosave,
} from './persistence';
import type { AutosaveHandle, TabConflict } from './persistence';
import { MemoryStorage } from '../test/memoryStorage';

const memory = new MemoryStorage();
const listeners = new Map<string, Set<(event: Event) => void>>();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
    addEventListener: (type: string, listener: (event: Event) => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)?.add(listener);
    },
    removeEventListener: (type: string, listener: (event: Event) => void) => {
      listeners.get(type)?.delete(listener);
    },
  };
});

/** Writes like another tab would: the change lands, then a StorageEvent. */
function otherTabWrites(key: string, value: string | null): void {
  if (value === null) memory.removeItem(key);
  else memory.setItem(key, value);
  const event = Object.assign(new Event('storage'), {
    key,
    newValue: value,
    oldValue: null,
    storageArea: memory,
    url: 'http://localhost/',
  });
  listeners.get('storage')?.forEach((listener) => listener(event));
}

beforeEach(() => {
  memory.failWrites = false;
  memory.failKey = null;
  memory.clear();
  listeners.clear();
  useProjectStore.getState().loadDoc(emptyDoc('Persistence test'));
  useProjectStore.getState().setSaveFailed(false);
});

function validDoc(name = 'Doc'): ProjectDoc {
  return emptyDoc(name);
}

describe('normalizeDoc', () => {
  it('rejects non-objects and docs without meta', () => {
    expect(normalizeDoc(null)).toBeNull();
    expect(normalizeDoc('nope')).toBeNull();
    expect(normalizeDoc({ nodes: [] })).toBeNull();
  });

  it('defaults a missing node position to the origin', () => {
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            background: { fill: '#fff' },
            elements: [],
          },
        },
      ],
    };
    const doc = normalizeDoc(raw);
    expect(doc?.nodes).toHaveLength(1);
    expect(doc?.nodes[0]!.position).toEqual({ x: 0, y: 0 });
  });

  it('drops nodes without a valid data.size', () => {
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          position: { x: 1, y: 2 },
          data: { name: 'L', background: { fill: '#fff' }, elements: [] },
        },
        {
          id: 'n2',
          position: { x: 1, y: 2 },
          data: {
            name: 'L',
            size: { widthMm: 'wide', heightMm: 30 },
            background: { fill: '#fff' },
            elements: [],
          },
        },
      ],
    };
    expect(normalizeDoc(raw)?.nodes).toHaveLength(0);
  });

  it('drops elements without a type or frame and repairs the rest', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 10, hMm: 5 };
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          position: { x: 0, y: 0 },
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            background: { fill: '#fff' },
            elements: [
              { id: 'keep', type: 'shape', shape: 'rect', fill: '#000', frame },
              { id: 'no-frame', type: 'shape', shape: 'rect', fill: '#000' },
              { id: 'bad-type', type: 'wormhole', frame },
              { id: 'no-style', type: 'text', content: 'hi', frame },
              'garbage',
              null,
            ],
          },
        },
      ],
    };
    const elements = normalizeDoc(raw)?.nodes[0]!.data.elements ?? [];
    expect(elements.map((element) => element.id)).toEqual(['keep', 'no-style']);
    expect(elements[1]).toMatchObject({
      content: 'hi',
      style: DEFAULT_TEXT_STYLE,
    });
  });

  it('keeps a valid showWhen, repairs a stray field and drops unusable rules', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 10, hMm: 5 };
    const shape = (id: string, showWhen?: unknown) => ({
      id,
      type: 'shape',
      shape: 'rect',
      fill: '#000000',
      frame,
      ...(showWhen === undefined ? {} : { showWhen }),
    });
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          position: { x: 0, y: 0 },
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            background: { fill: '#fff' },
            elements: [
              shape('sale', { when: 'onSale' }),
              shape('has', { when: 'has', field: 'barcode' }),
              shape('lacks', { when: 'lacks', field: 'multiBuy' }),
              shape('stray', { when: 'onSale', field: 'sku' }),
              shape('unknown-kind', { when: 'sometimes' }),
              shape('unknown-field', { when: 'has', field: 'colour' }),
              shape('no-field', { when: 'lacks' }),
              shape('not-object', 'onSale'),
              shape('legacy'),
            ],
          },
        },
      ],
    };
    const elements = normalizeDoc(raw)?.nodes[0]!.data.elements ?? [];
    const rules = Object.fromEntries(elements.map((element) => [element.id, element.showWhen]));
    expect(rules).toEqual({
      sale: { when: 'onSale' },
      has: { when: 'has', field: 'barcode' },
      lacks: { when: 'lacks', field: 'multiBuy' },
      stray: { when: 'onSale' },
      'unknown-kind': undefined,
      'unknown-field': undefined,
      'no-field': undefined,
      'not-object': undefined,
      legacy: undefined,
    });
    for (const element of elements.slice(4)) {
      expect(element).not.toHaveProperty('showWhen');
    }
  });

  it('round-trips showWhen through project JSON export and import', () => {
    const doc = emptyDoc('Rules');
    doc.nodes = [
      {
        id: 'n1',
        type: 'label',
        position: { x: 0, y: 0 },
        data: {
          name: 'L',
          templateId: null,
          size: { widthMm: 60, heightMm: 30, sizeId: null },
          productId: null,
          background: { fill: '#ffffff' },
          elements: [
            {
              id: 'burst',
              type: 'shape',
              shape: 'starburst',
              fill: '#e11d48',
              frame: { xMm: 1, yMm: 1, wMm: 10, hMm: 10 },
              showWhen: { when: 'has', field: 'validUntil' },
            },
          ],
        },
      },
    ];
    const imported = importProjectJson(exportProjectJson(doc));
    expect(imported?.nodes[0]!.data.elements[0]!.showWhen).toEqual({
      when: 'has',
      field: 'validUntil',
    });
  });

  it('keeps a boolean aspect lock and drops anything else', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 10, hMm: 5 };
    const shape = { type: 'shape', shape: 'rect', fill: '#000', frame };
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          position: { x: 0, y: 0 },
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            background: { fill: '#fff' },
            elements: [
              { ...shape, id: 'on', lockAspect: true },
              { ...shape, id: 'off', lockAspect: false },
              { ...shape, id: 'junk', lockAspect: 'yes' },
              { ...shape, id: 'legacy' },
            ],
          },
        },
      ],
    };
    const elements = normalizeDoc(raw)?.nodes[0]!.data.elements ?? [];
    expect(elements.map((element) => [element.id, element.lockAspect])).toEqual([
      ['on', true],
      ['off', false],
      ['junk', undefined],
      ['legacy', undefined],
    ]);
    expect(
      elements.filter((element) => 'lockAspect' in element).map((element) => element.id),
    ).toEqual(['on', 'off']);
  });

  it('repairs a missing node background', () => {
    const raw = {
      meta: { id: 'p1', name: 'P' },
      nodes: [
        {
          id: 'n1',
          position: { x: 0, y: 0 },
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            elements: [],
          },
        },
      ],
    };
    expect(normalizeDoc(raw)?.nodes[0]!.data.background).toEqual({
      fill: '#ffffff',
    });
  });

  it('keeps a string generatedFrom marker and drops anything else', () => {
    const node = (id: string, generatedFrom?: unknown) => ({
      id,
      position: { x: 0, y: 0 },
      data: {
        name: 'L',
        size: { widthMm: 60, heightMm: 30, sizeId: null },
        elements: [],
        ...(generatedFrom === undefined ? {} : { generatedFrom }),
      },
    });
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      nodes: [node('a'), node('b', 'a'), node('c', 42), node('d', null)],
    });
    expect(doc?.nodes.map((entry) => entry.data.generatedFrom)).toEqual([
      undefined,
      'a',
      undefined,
      undefined,
    ]);
    expect(doc?.nodes.map((entry) => 'generatedFrom' in entry.data)).toEqual([
      false,
      true,
      false,
      false,
    ]);
  });

  it('drops products without a string name and finite price', () => {
    const raw = {
      meta: { id: 'p1', name: 'P' },
      products: {
        ok: { id: 'ok', name: 'Rice', price: 899 },
        stringy: 'not a product',
        noPrice: { id: 'noPrice', name: 'Oil' },
        badPrice: { id: 'badPrice', name: 'Juice', price: 'cheap' },
      },
    };
    expect(Object.keys(normalizeDoc(raw)?.products ?? {})).toEqual(['ok']);
  });

  it('keeps offer dates only as strings and loads documents without them', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: {
        window: {
          name: 'Rice',
          price: 899,
          validFrom: '2026-09-12',
          validUntil: '2026-09-18',
        },
        legacy: { name: 'Tea', price: 500, validUntil: 'نهاية الأسبوع' },
        broken: {
          name: 'Oil',
          price: 700,
          validFrom: 20260912,
          validUntil: {},
        },
      },
    });
    const dates = Object.fromEntries(
      Object.entries(doc?.products ?? {}).map(([id, item]) => [
        id,
        [item.validFrom, item.validUntil],
      ]),
    );
    expect(dates).toEqual({
      window: ['2026-09-12', '2026-09-18'],
      legacy: [undefined, 'نهاية الأسبوع'],
      broken: [undefined, undefined],
    });
    expect('validFrom' in (doc?.products.broken ?? {})).toBe(false);
  });

  it('rounds a multi-buy quantity rather than losing the deal', () => {
    const deal = (qty: unknown) => ({
      name: 'Rice',
      price: 899,
      multiBuy: { qty, price: 1500 },
    });
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: {
        one: deal(1),
        three: deal(3),
        fraction: deal(2.5),
        sliver: deal(0.4),
        zero: deal(0),
        negative: deal(-2),
        text: deal('2'),
        nan: deal(Number.NaN),
        infinite: deal(Number.POSITIVE_INFINITY),
      },
    });
    const kept = Object.fromEntries(
      Object.entries(doc?.products ?? {}).map(([id, item]) => [id, item.multiBuy?.qty]),
    );
    expect(kept).toEqual({
      one: 1,
      three: 3,
      // A document written before the whole-count rule keeps its deal.
      fraction: 3,
      sliver: 1,
      // No quantity a deal could be built from.
      zero: undefined,
      negative: undefined,
      text: undefined,
      nan: undefined,
      infinite: undefined,
    });
  });

  it("keeps a repaired deal's price and label", () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: {
        rice: {
          name: 'Rice',
          price: 899,
          multiBuy: { qty: 2.2, price: 1500, label: '2 for 15' },
        },
        oats: {
          name: 'Oats',
          price: 500,
          multiBuy: { qty: 2, price: '1500' },
        },
      },
    });
    expect(doc?.products.rice!.multiBuy).toEqual({
      qty: 2,
      price: 1500,
      label: '2 for 15',
    });
    // A deal with no usable price is not a deal.
    expect(doc?.products.oats!.multiBuy).toBeUndefined();
  });

  it('loads documents saved before project variables existed', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      settings: { currency: 'USD', locale: 'en-US', storeName: 'Shop' },
    });
    expect(doc?.settings.variables).toBeUndefined();
    expect(doc?.settings.currency).toBe('USD');
    expect(doc?.settings.storeName).toBe('Shop');
  });

  it('keeps valid project variables and drops broken ones', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      settings: {
        variables: [
          { key: 'campaign', value: 'Ramadan' },
          { key: 'Campaign', value: 'duplicate' },
          { key: 'date', value: 'built-in' },
          { key: '9lives', value: 'bad' },
          { key: 'hotline', value: 19999 },
          { key: 'note_2' },
        ],
      },
    });
    expect(doc?.settings.variables).toEqual([
      { key: 'campaign', value: 'Ramadan' },
      { key: 'hotline', value: '19999' },
      { key: 'note_2', value: '' },
    ]);
    expect(
      normalizeDoc({
        meta: { id: 'p1', name: 'P' },
        settings: { variables: 'campaign=Ramadan' },
      })?.settings.variables,
    ).toBeUndefined();
  });

  it('carries project variables through JSON export, import and storage', () => {
    const doc = validDoc('Variables');
    doc.settings = {
      ...doc.settings,
      variables: [
        { key: 'campaign', value: 'عروض رمضان' },
        { key: 'hotline', value: '19999' },
      ],
    };
    const imported = importProjectJson(exportProjectJson(doc));
    expect(imported?.settings.variables).toEqual(doc.settings.variables);
    expect(saveProject(doc)).toBe(true);
    expect(loadProject(doc.meta.id)?.settings.variables).toEqual(doc.settings.variables);
  });

  it('keeps whole print copies from 1 to 999 and drops anything else', () => {
    const copies: Record<string, unknown> = {
      one: 1,
      three: 3,
      max: 999,
      zero: 0,
      negative: -2,
      fraction: 2.5,
      tooMany: 1000,
      text: '3',
      nan: Number.NaN,
      nothing: null,
    };
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: Object.fromEntries(
        Object.entries(copies).map(([id, value]) => [
          id,
          { id, name: id, price: 100, copies: value },
        ]),
      ),
    });
    const kept = Object.fromEntries(
      Object.values(doc?.products ?? {})
        .filter((product) => 'copies' in product)
        .map((product) => [product.id, product.copies]),
    );
    expect(kept).toEqual({ one: 1, three: 3, max: 999 });
    expect(Object.keys(doc?.products ?? {})).toHaveLength(10);
  });

  it('loads products saved before print copies existed', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: { rice: { id: 'rice', name: 'Rice', price: 899 } },
      sheet: { copiesPerProduct: 4 },
    });
    expect(doc?.products.rice).toEqual({
      id: 'rice',
      name: 'Rice',
      price: 899,
    });
    expect(doc?.sheet.copiesPerProduct).toBe(4);
  });

  it('round-trips print copies through a saved project file', () => {
    const doc = emptyDoc('Copies');
    doc.products = {
      milk: { id: 'milk', name: 'Milk', price: 3850, copies: 6 },
      salt: { id: 'salt', name: 'Salt', price: 900 },
    };
    doc.productOrder = ['milk', 'salt'];
    const loaded = importProjectJson(exportProjectJson(doc));
    expect(loaded?.products.milk!.copies).toBe(6);
    expect(loaded?.products.salt).not.toHaveProperty('copies');
  });

  it('repairs invalid nested sheet and settings values', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      settings: {
        currency: 'INVALID',
        unitPriceBasis: 'crate',
        charmEnding: '0.42',
        brandColors: { primary: 'red', secondary: null, accent: 12 },
      },
      sheet: {
        pageSizeId: 'WALL',
        orientation: 'sideways',
        marginMm: { top: -4, left: 'wide' },
        gutterMm: null,
        copiesPerProduct: 0,
      },
    });
    expect(doc?.settings.currency).toBe('EGP');
    expect(doc?.settings.unitPriceBasis).toBe('kg');
    expect(doc?.settings.brandColors?.primary).toBe('#0b57d0');
    expect(doc?.sheet.pageSizeId).toBe('A4');
    expect(doc?.sheet.marginMm).toEqual({
      top: 0,
      right: 8,
      bottom: 10,
      left: 8,
    });
    expect(doc?.sheet.copiesPerProduct).toBe(1);
    expect(
      normalizeDoc({
        meta: { id: 'p1', name: 'P' },
        sheet: { copiesPerProduct: 5000 },
      })?.sheet.copiesPerProduct,
    ).toBe(999);
  });

  it('loads an old sheet without a start slot or nudge at their defaults', () => {
    const legacy = emptyDoc('Legacy');
    const { startSlot, printOffsetMm, ...oldSheet } = legacy.sheet;
    expect([startSlot, printOffsetMm]).toEqual([0, { x: 0, y: 0 }]);
    const doc = normalizeDoc({ ...legacy, sheet: oldSheet });
    expect(doc?.sheet.startSlot).toBe(0);
    expect(doc?.sheet.printOffsetMm).toEqual({ x: 0, y: 0 });
    expect(doc?.sheet).toEqual(legacy.sheet);
  });

  it('keeps a valid start slot and nudge and repairs broken ones', () => {
    const sheet = (raw: Record<string, unknown>) =>
      normalizeDoc({ meta: { id: 'p1', name: 'P' }, sheet: raw })?.sheet;

    expect(sheet({ startSlot: 7, printOffsetMm: { x: 1.5, y: -0.5 } })).toMatchObject({
      startSlot: 7,
      printOffsetMm: { x: 1.5, y: -0.5 },
    });
    expect(sheet({ startSlot: -4 })?.startSlot).toBe(0);
    expect(sheet({ startSlot: Number.NaN })?.startSlot).toBe(0);
    expect(sheet({ startSlot: '5' })?.startSlot).toBe(0);
    expect(sheet({ startSlot: 3.9 })?.startSlot).toBe(3);
    expect(sheet({ startSlot: 1e9 })?.startSlot).toBe(9_999);
    expect(sheet({ printOffsetMm: { x: 30, y: -12 } })?.printOffsetMm).toEqual({
      x: 10,
      y: -10,
    });
    expect(sheet({ printOffsetMm: { x: 'left', y: null } })?.printOffsetMm).toEqual({ x: 0, y: 0 });
    expect(sheet({ printOffsetMm: 4 })?.printOffsetMm).toEqual({ x: 0, y: 0 });
  });

  it('round-trips the start slot and nudge through export and import', () => {
    const doc = emptyDoc('Label run');
    doc.sheet = {
      ...doc.sheet,
      startSlot: 11,
      printOffsetMm: { x: -2, y: 0.5 },
    };
    const restored = normalizeDoc(JSON.parse(JSON.stringify(doc)));
    expect(restored?.sheet.startSlot).toBe(11);
    expect(restored?.sheet.printOffsetMm).toEqual({ x: -2, y: 0.5 });
  });

  it('repairs elements so rendering and preflight cannot throw', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 20, hMm: 8 };
    const shape = { type: 'shape', shape: 'rect', fill: '#000' };
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: {
        rice: {
          id: 'rice',
          name: 'Rice',
          price: 4999,
          sizes: 'S,M',
          unit: 'crate',
          nameAr: 7,
          multiBuy: { qty: 2, price: 9000, label: 3 },
        },
      },
      nodes: [
        {
          id: 'n1',
          data: {
            name: 12,
            size: { widthMm: 60, heightMm: 40 },
            productId: 'rice',
            background: { fill: 3 },
            elements: [
              { id: 'no-content', type: 'text', frame, style: {} },
              {
                id: 'number',
                type: 'text',
                frame,
                content: 42,
                style: {
                  sizePt: 'big',
                  align: 'middle',
                  lineHeight: 0,
                  autoFit: 'yes',
                  stroke: { color: '#000' },
                },
              },
              {
                id: 'huge',
                type: 'text',
                frame,
                content: '{name} {validUntil}',
                style: { sizePt: 1e9, weight: 600 },
              },
              {
                id: 'price',
                type: 'price',
                field: 'bogus',
                frame,
                style: { centsScale: 'x', currencyDisplay: 'emoji' },
              },
              {
                id: 'barcode',
                type: 'barcode',
                frame,
                symbology: 'QR',
                source: 3,
              },
              { id: 'qr', type: 'qrcode', frame, ecLevel: 'Z', margin: 'wide' },
              {
                id: 'image',
                type: 'image',
                frame,
                src: 5,
                fit: 'stretch',
                adjust: { brightness: 'x' },
              },
              {
                id: 'line',
                type: 'line',
                frame,
                stroke: { widthMm: -1 },
                orientation: 'diagonal',
              },
              { id: 'shape', type: 'shape', frame, points: 1e9, stroke: 'red' },
              { id: 'flat', ...shape, frame: { ...frame, hMm: 0 } },
              { id: 'negative', ...shape, frame: { ...frame, wMm: -4 } },
              {
                id: 'endless',
                ...shape,
                frame: { ...frame, wMm: Number.POSITIVE_INFINITY },
              },
            ],
          },
        },
      ],
    });
    if (!doc) throw new Error('The doc should normalise');
    const [node] = doc.nodes;
    const byId = Object.fromEntries(node!.data.elements.map((element) => [element.id, element]));

    expect(Object.keys(byId)).toEqual([
      'no-content',
      'number',
      'huge',
      'price',
      'barcode',
      'qr',
      'image',
      'line',
      'shape',
    ]);
    expect(byId['no-content']).toMatchObject({
      content: '',
      style: {
        fontToken: 'inter',
        sizePt: DEFAULT_TEXT_STYLE.sizePt,
        weight: 400,
        color: DEFAULT_TEXT_STYLE.color,
        align: 'left',
        valign: 'middle',
        lineHeight: DEFAULT_TEXT_STYLE.lineHeight,
      },
    });
    expect(byId.number).toMatchObject({
      content: '42',
      style: { sizePt: DEFAULT_TEXT_STYLE.sizePt, align: 'left' },
    });
    expect(byId.number).not.toHaveProperty('style.autoFit');
    expect(byId.number).not.toHaveProperty('style.stroke');
    expect(byId.huge).toMatchObject({ style: { sizePt: 2000, weight: 700 } });
    expect(byId.price).toMatchObject({
      field: 'price',
      style: {
        centsScale: DEFAULT_PRICE_STYLE.centsScale,
        currencyDisplay: 'symbol',
        fontToken: DEFAULT_PRICE_STYLE.fontToken,
      },
    });
    expect(byId.barcode).toMatchObject({
      symbology: 'EAN13',
      source: 'barcode',
      showText: true,
      quietZone: true,
    });
    expect(byId.qr).toMatchObject({
      ecLevel: 'M',
      source: 'literal',
      margin: 4,
    });
    expect(byId.image).toMatchObject({ src: '', fit: 'contain' });
    expect(byId.image).not.toHaveProperty('adjust');
    expect(byId.line).toMatchObject({
      orientation: 'horizontal',
      stroke: { color: '#111418', widthMm: 0.4 },
    });
    expect(byId.shape).toMatchObject({
      shape: 'rect',
      fill: 'transparent',
      points: 100,
    });
    expect(byId.shape).not.toHaveProperty('stroke');
    expect(node!.data).toMatchObject({
      name: 'Untitled design',
      templateId: null,
      productId: 'rice',
      background: { fill: '#ffffff' },
    });
    expect(doc.products.rice).toEqual({
      id: 'rice',
      name: 'Rice',
      price: 4999,
      // The unusable label goes; the deal it belonged to is still the user's.
      multiBuy: { qty: 2, price: 9000 },
    });

    const { settings } = doc;
    for (const product of [null, doc.products.rice]) {
      for (const preview of [false, true]) {
        expect(() =>
          resolveLabel(node!.data, product!, {
            settings,
            measurer: approximateMeasurer,
            preview,
          }),
        ).not.toThrow();
      }
    }
    expect(() =>
      buildPreflightReport({
        nodes: doc.nodes,
        products: doc.products,
        settings,
      }),
    ).not.toThrow();
  });

  it('leaves every catalog design exactly as built', () => {
    let checked = 0;
    for (const template of ALL_TEMPLATES) {
      const size = getLabelSize(template.defaultSizeId);
      if (!size) throw new Error(`Unknown size ${template.defaultSizeId}`);
      for (const theme of template.themes) {
        const label = `${template.id}:${theme.id}`;
        const doc = emptyDoc(template.name);
        const data = instantiateTemplate({
          template,
          themeId: theme.id,
          size: {
            widthMm: size.widthMm,
            heightMm: size.heightMm,
            sizeId: size.id,
          },
        });
        const sample = templateSampleProduct(template, doc.settings.currency);
        if (sample) {
          doc.products = { prod_sample: { ...sample, id: 'prod_sample' } };
          doc.productOrder = ['prod_sample'];
          data.productId = 'prod_sample';
        }
        doc.nodes = [
          {
            id: `label_${checked}`,
            type: 'label',
            position: { x: 10, y: 20 },
            data,
          },
        ];

        expect(normalizeDoc(doc), label).toEqual(doc);
        const stored = JSON.parse(JSON.stringify(doc)) as ProjectDoc;
        const loaded = normalizeDoc(stored);
        expect(loaded?.nodes, label).toStrictEqual(stored.nodes);
        expect(loaded?.products, label).toStrictEqual(stored.products);
        expect(loaded?.productOrder, label).toStrictEqual(stored.productOrder);
        checked += 1;
      }
    }
    expect(checked).toBeGreaterThan(100);
  });

  it('lists each product once, under its own key', () => {
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      products: {
        a: { id: 'a', name: 'A', price: 1 },
        b: { id: 'zzz', name: 'B', price: 2 },
        c: { id: 'c', name: 'C', price: 3 },
      },
      productOrder: ['b', 'a', 'b', 'ghost', 7, 'a'],
    });
    expect(doc?.productOrder).toEqual(['b', 'a', 'c']);
    expect(doc?.products.b!.id).toBe('b');
  });

  it('re-ids duplicate designs and elements and skips designs without area', () => {
    const frame = { xMm: 1, yMm: 1, wMm: 5, hMm: 5 };
    const label = (widthMm: number, heightMm: number) => ({
      name: 'L',
      size: { widthMm, heightMm, sizeId: null },
      background: { fill: '#fff' },
      elements: [
        { id: 'e1', type: 'shape', shape: 'rect', fill: '#000', frame },
        { id: 'e1', type: 'shape', shape: 'ellipse', fill: '#000', frame },
      ],
    });
    const doc = normalizeDoc({
      meta: { id: 'p1', name: 'P' },
      nodes: [
        { id: 'n1', data: label(60, 30) },
        { id: 'n1', data: label(40, 20) },
        { id: 'flat', data: label(60, 0) },
        { id: 'negative', data: label(-5, 30) },
        { data: label(30, 30) },
      ],
    });
    const ids = doc?.nodes.map((node) => node.id) ?? [];
    expect(ids).toHaveLength(3);
    expect(ids[0]).toBe('n1');
    expect(ids[1]).toMatch(/^label_/);
    expect(new Set(ids).size).toBe(3);
    expect(doc?.nodes[1]!.data.size.widthMm).toBe(40);
    const elementIds = doc?.nodes[0]!.data.elements.map((e) => e.id) ?? [];
    expect(elementIds[0]).toBe('e1');
    expect(elementIds[1]).toMatch(/^shape_/);
  });
});

describe('Gulf pricing in saved documents', () => {
  function priceNode(field: unknown, currencyDisplay: unknown) {
    return {
      id: 'n1',
      type: 'label',
      position: { x: 0, y: 0 },
      data: {
        name: 'Tag',
        templateId: null,
        size: { widthMm: 60, heightMm: 40, sizeId: null },
        productId: null,
        background: { fill: '#ffffff' },
        elements: [
          {
            id: 'price',
            type: 'price',
            field,
            frame: { xMm: 0, yMm: 0, wMm: 40, hMm: 20 },
            style: { ...DEFAULT_PRICE_STYLE, currencyDisplay },
          },
        ],
      },
    };
  }

  function priceElement(doc: ProjectDoc | null) {
    const element = doc?.nodes[0]?.data.elements[0];
    return element?.type === 'price' ? element : null;
  }

  it('keeps a valid VAT rate and note', () => {
    const doc = normalizeDoc({
      ...validDoc(),
      settings: {
        ...validDoc().settings,
        vatRate: 15,
        taxIncludedNote: 'شامل ضريبة القيمة المضافة',
      },
    });
    expect(doc?.settings.vatRate).toBe(15);
    expect(doc?.settings.taxIncludedNote).toBe('شامل ضريبة القيمة المضافة');
    for (const rate of [0, 7.5, 100]) {
      expect(normalizeDoc({ ...validDoc(), settings: { vatRate: rate } })?.settings.vatRate).toBe(
        rate,
      );
    }
  });

  it('drops VAT rates that are out of range or not numbers', () => {
    for (const rate of [150, -1, '15', null, Number.NaN, Infinity, {}]) {
      const doc = normalizeDoc({ ...validDoc(), settings: { vatRate: rate } });
      expect(doc?.settings.vatRate).toBeUndefined();
    }
  });

  it('loads an older document without VAT fields with VAT off', () => {
    const legacy = JSON.parse(JSON.stringify(validDoc('Legacy')));
    delete legacy.settings.vatRate;
    delete legacy.settings.taxIncludedNote;
    const doc = normalizeDoc(legacy);
    expect(doc?.meta.name).toBe('Legacy');
    expect(doc?.settings.vatRate).toBeUndefined();
    expect(doc?.settings.taxIncludedNote).toBeUndefined();
  });

  it('keeps the Qatari, Bahraini and Omani currencies', () => {
    for (const currency of ['QAR', 'BHD', 'OMR']) {
      const doc = normalizeDoc({ ...validDoc(), settings: { currency } });
      expect(doc?.settings.currency).toBe(currency);
    }
  });

  it('keeps the VAT price fields and the word currency display', () => {
    for (const field of ['priceExVat', 'vatAmount']) {
      const element = priceElement(
        normalizeDoc({ ...validDoc(), nodes: [priceNode(field, 'word')] }),
      );
      expect(element?.field).toBe(field);
      expect(element?.style.currencyDisplay).toBe('word');
    }
    const unknown = priceElement(
      normalizeDoc({ ...validDoc(), nodes: [priceNode('vat', 'words')] }),
    );
    expect(unknown?.field).toBe('price');
    expect(unknown?.style.currencyDisplay).toBe('symbol');
  });

  it('round-trips the VAT settings through storage', () => {
    const doc = validDoc('Muscat');
    doc.settings = {
      ...doc.settings,
      currency: 'OMR',
      locale: 'ar-OM',
      vatRate: 5,
      taxIncludedNote: 'Prices include VAT',
    };
    expect(saveProject(doc)).toBe(true);
    expect(loadProject(doc.meta.id)?.settings).toMatchObject({
      currency: 'OMR',
      locale: 'ar-OM',
      vatRate: 5,
      taxIncludedNote: 'Prices include VAT',
    });
    expect(importProjectJson(exportProjectJson(doc))?.settings.vatRate).toBe(5);
  });
});

describe('saveProject index', () => {
  it('keeps every project loadable past 100 projects', () => {
    const ids: string[] = [];
    for (let i = 0; i < 120; i += 1) {
      const doc = validDoc(`Project ${i}`);
      doc.meta.updatedAt = new Date(Date.UTC(2026, 0, 1, 0, 0, i)).toISOString();
      expect(saveProject(doc)).toBe(true);
      ids.push(doc.meta.id);
    }
    const index = listProjects();
    expect(index).toHaveLength(120);
    expect(index[0]!.id).toBe(ids[119]);
    for (const id of ids) expect(loadProject(id)?.meta.id).toBe(id);
  });

  it('reports a failed save when the index cannot be written', () => {
    memory.failKey = 'lb.erp.price-tags.projects:v1';
    expect(saveProject(validDoc('Unlisted'))).toBe(false);
  });

  it('still lists and loads saved projects once the origin is full', () => {
    const doc = validDoc('Ramadan offers');
    expect(saveProject(doc)).toBe(true);
    memory.failWrites = true;

    // A full quota blocks writes only. Treating it as "no storage" made the
    // dashboard show the new-user empty state over projects that were there.
    expect(listProjects().map((entry) => entry.name)).toEqual(['Ramadan offers']);
    expect(loadProject(doc.meta.id)?.meta.name).toBe('Ramadan offers');
    expect(loadInitialDoc().meta.id).toBe(doc.meta.id);
    expect(saveProject(validDoc('Cannot land'))).toBe(false);
  });

  it('repairs index entries from older or tampered indexes', () => {
    const listed = validDoc('Listed');
    saveProject(listed);
    memory.setItem(
      'lb.erp.price-tags.projects:v1',
      JSON.stringify([
        { id: 'bare', name: 'Bare' },
        { id: 'odd', name: 'Odd', updatedAt: 7, labelCount: '3' },
        ...listProjects(),
        { name: 'No id' },
      ]),
    );
    memory.removeItem('lb.erp.price-tags.last-project:v1');

    expect(listProjects()).toEqual([
      expect.objectContaining({ id: listed.meta.id }),
      {
        id: 'bare',
        name: 'Bare',
        updatedAt: '',
        labelCount: 0,
        productCount: 0,
      },
      { id: 'odd', name: 'Odd', updatedAt: '', labelCount: 0, productCount: 0 },
    ]);
    expect(loadInitialDoc().meta.id).toBe(listed.meta.id);
  });
});

describe('per-account project storage', () => {
  const INDEX = 'lb.erp.price-tags.projects:v1';
  const signIn = (id: string) => publishAccountSession({ id, anonymous: false });
  const names = () => listProjects().map((summary) => summary.name);

  beforeEach(() => resetAccountSessionForTests());
  afterEach(() => resetAccountSessionForTests());

  /** Stands in for the account's cloud storage: `rows` is what it holds. */
  function stubCloud(
    rows: Map<string, unknown>,
    options: {
      refuse?: Set<string>;
      hold?: Promise<void>;
      holdOnly?: string;
      holdPut?: Promise<void>;
      /** Statuses answered to the next PUTs of a project document, in turn. */
      fail?: number[];
    } = {},
  ) {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      const path = new URL(url, 'http://localhost').pathname.split('/');
      const key = decodeURIComponent(path[4] ?? '');
      const method = init?.method ?? 'GET';
      if (method === 'GET') {
        if (key === '')
          return { ok: true, status: 200, json: async () => ({ keys: [...rows.keys()] }) };
        const held = key.startsWith('project.') && (options.holdOnly ?? key) === key;
        if (held) await options.hold;
        const value = rows.get(key) ?? null;
        const version = value === null ? '"absent"' : `"${JSON.stringify(value).length}"`;
        return {
          ok: true,
          status: 200,
          headers: new Headers({ ETag: version }),
          json: async () => ({ value }),
        };
      }
      if (method === 'PUT' && options.refuse?.has(key)) return { ok: false, status: 409 };
      if (method === 'PUT' && key.startsWith('project.')) {
        await options.holdPut;
        const status = options.fail?.shift();
        if (status !== undefined) return { ok: false, status };
      }
      if (method === 'PUT') {
        const expected = new Headers(init?.headers).get('If-Match');
        const version = rows.has(key) ? `"${JSON.stringify(rows.get(key)).length}"` : '"absent"';
        if (expected && expected !== version) return { ok: false, status: 412 };
        rows.set(key, (JSON.parse(String(init?.body)) as { value: unknown }).value);
      }
      if (method === 'DELETE') rows.delete(key);
      return { ok: true, status: 204 };
    });
    vi.stubGlobal('fetch', fetchMock);
    setAccountCloudSyncTestMode(true);
    return fetchMock;
  }

  /** The requests that count against the host's write allowance. */
  const writesOf = (fetchMock: ReturnType<typeof stubCloud>) =>
    fetchMock.mock.calls
      .filter(([, init]) => init?.method === 'PUT' || init?.method === 'DELETE')
      .map(([url, init]) => `${init?.method} ${decodeURIComponent(url.split('/').pop()!)}`);

  const cloudNames = (cloud: Map<string, unknown>) =>
    (cloud.get('projects.index.v1') as Array<{ name: string }>).map((entry) => entry.name);

  /** A project as the cloud holds it, joined from its parts when it is stored in them. */
  const cloudDoc = (cloud: Map<string, unknown>, id: string): unknown => {
    const head = cloud.get(`project.${id}`) as { lbCloudChunks?: number; from?: number };
    if (!head.lbCloudChunks) return head;
    const parts = Array.from({ length: head.lbCloudChunks }, (_, index) => {
      const key = `project.${id}:chunk:${(head.from ?? 0) + index}`;
      return (cloud.get(key) as { data: string }).data;
    });
    return JSON.parse(parts.join(''));
  };

  it("never lists or loads another account's projects", () => {
    signIn('account-a');
    const mine = validDoc('A private');
    expect(saveProject(mine)).toBe(true);

    signIn('account-b');
    expect(listProjects()).toEqual([]);
    expect(loadProject(mine.meta.id)).toBeNull();
    expect(hasStoredProject(mine.meta.id)).toBe(false);
    expect(saveProject(validDoc('B private'))).toBe(true);
    expect(names()).toEqual(['B private']);

    signIn('account-a');
    expect(names()).toEqual(['A private']);
    expect(memory.getItem(INDEX)).toBeNull();
  });

  it('carries guest projects into the first sign-in, then keeps writes under the account', () => {
    const guest = validDoc('Guest work');
    guest.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(guest)).toBe(true);

    signIn('account-a');
    expect(names()).toEqual(['Guest work']);
    expect(loadProject(guest.meta.id)?.meta.name).toBe('Guest work');
    expect(saveProject(validDoc('Signed in'))).toBe(true);
    expect(names()).toEqual(['Signed in', 'Guest work']);
    expect(JSON.parse(memory.getItem(INDEX)!)).toHaveLength(1);
    expect(JSON.parse(memory.getItem(`${INDEX}@account-a`)!)).toHaveLength(2);
  });

  it('keeps a project that is newer here than the copy the cloud still holds', async () => {
    signIn('account-a');
    const mine = validDoc('Edited here');
    mine.meta.updatedAt = '2026-02-01T00:00:00.000Z';
    const fresh = validDoc('Only in the cloud');
    fresh.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(mine)).toBe(true);
    // The index was uploaded for a later save whose doc was too big to follow it.
    const cloud = new Map<string, unknown>([
      [
        'projects.index.v1',
        [mine, fresh].map((doc) => ({
          id: doc.meta.id,
          name: doc.meta.name,
          updatedAt: '2026-03-01T00:00:00.000Z',
          labelCount: 0,
          productCount: 0,
        })),
      ],
      [
        `project.${mine.meta.id}`,
        { ...mine, meta: { ...mine.meta, name: 'First upload', updatedAt: fresh.meta.updatedAt } },
      ],
      [`project.${fresh.meta.id}`, fresh],
    ]);
    const fetchMock = stubCloud(cloud);
    const autosave = startAutosave();
    try {
      await vi.waitFor(() => expect(loadProject(fresh.meta.id)?.meta.name).toBe(fresh.meta.name));
      expect(fetchMock).toHaveBeenCalledTimes(3);
      expect(loadProject(mine.meta.id)?.meta).toEqual(mine.meta);
      await vi.waitFor(() => expect(names()).toEqual(['Edited here', 'Only in the cloud']));
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it('lists a project in the cloud only once its document is stored there', async () => {
    signIn('account-a');
    const fits = validDoc('Fits');
    const refused = validDoc('Refused');
    const cloud = new Map<string, unknown>();
    stubCloud(cloud, { refuse: new Set([`project.${refused.meta.id}`]) });
    vi.useFakeTimers();
    try {
      expect(saveProject(fits)).toBe(true);
      expect(saveProject(refused)).toBe(true);
      await vi.advanceTimersByTimeAsync(3_000);

      expect(names()).toEqual(expect.arrayContaining(['Fits', 'Refused']));
      expect(cloud.has(`project.${fits.meta.id}`)).toBe(true);
      expect(cloudNames(cloud)).toEqual(['Fits']);
      expect(localOnlyReason(refused.meta.id)).toBe('full');
      expect(localOnlyReason(fits.meta.id)).toBeNull();

      forgetProject(fits.meta.id);
      await vi.advanceTimersByTimeAsync(1_000);
      expect(cloud.get('projects.index.v1')).toEqual([]);
    } finally {
      vi.useRealTimers();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  /** Runs `body` against a stubbed cloud on fake timers, and cleans up after it. */
  async function withCloud(
    options: Parameters<typeof stubCloud>[1],
    body: (cloud: Map<string, unknown>, fetchMock: ReturnType<typeof stubCloud>) => Promise<void>,
    rows: Array<[string, unknown]> = [],
  ): Promise<void> {
    signIn('account-a');
    const cloud = new Map<string, unknown>(rows);
    const fetchMock = stubCloud(cloud, options);
    vi.useFakeTimers();
    try {
      await body(cloud, fetchMock);
    } finally {
      vi.useRealTimers();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  }

  const edited = (doc: ProjectDoc, name = doc.meta.name): ProjectDoc => ({
    ...doc,
    meta: { ...doc.meta, name, updatedAt: new Date(Date.now()).toISOString() },
  });

  it.each(['finish', 'switch account', 'stop'])(
    'limits concurrent project reads and preserves project order on %s',
    async (mode) => {
      const docs = Array.from({ length: 11 }, (_, i) => {
        const doc = validDoc(`Remote ${i}`);
        doc.meta.updatedAt = new Date(Date.UTC(2026, 0, 12 - i)).toISOString();
        return doc;
      });
      let release!: () => void;
      const hold = new Promise<void>((resolve) => {
        release = resolve;
      });
      await withCloud(
        { hold },
        async (cloud, fetchMock) => {
          const reads = () =>
            fetchMock.mock.calls.filter(([url]) => url.includes('/project.')).length;
          const autosave = startAutosave();
          try {
            await vi.advanceTimersByTimeAsync(1);
            expect(reads()).toBe(4);
            if (mode === 'switch account') {
              cloud.set('projects.index.v1', []);
              signIn('account-b');
            }
            if (mode === 'stop') autosave.stop();
            release();
            await vi.advanceTimersByTimeAsync(10);
            expect(reads()).toBe(mode === 'finish' ? docs.length : 4);
            expect(names()).toEqual(mode === 'finish' ? docs.map((doc) => doc.meta.name) : []);
          } finally {
            release();
            if (mode !== 'stop') autosave.stop();
          }
        },
        [
          ['projects.index.v1', docs.map((doc) => doc.meta)],
          ...docs.map((doc): [string, unknown] => [`project.${doc.meta.id}`, doc]),
        ],
      );
    },
  );

  it('skips a mismatched project document and still adopts the next project', async () => {
    const missing = validDoc('Missing');
    const other = validDoc('Different project');
    const good = validDoc('Available');
    await withCloud(
      {},
      async () => {
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(10);
          expect(names()).toEqual(['Available']);
          expect(loadProject(other.meta.id)).toBeNull();
        } finally {
          autosave.stop();
        }
      },
      [
        ['projects.index.v1', [missing.meta, good.meta]],
        [`project.${missing.meta.id}`, other],
        [`project.${good.meta.id}`, good],
      ],
    );
  });

  it('does not bring back a project deleted while its upload was waiting', async () => {
    await withCloud({}, async (cloud) => {
      const doomed = validDoc('Doomed');
      expect(saveProject(validDoc('Kept'))).toBe(true);
      await vi.advanceTimersByTimeAsync(3_000);
      expect(saveProject(doomed)).toBe(true);
      await vi.advanceTimersByTimeAsync(100);
      expect(deleteProject(doomed.meta.id)).toBe(true);
      await vi.advanceTimersByTimeAsync(30_000);

      expect(cloud.has(`project.${doomed.meta.id}`)).toBe(false);
      expect(cloudNames(cloud)).toEqual(['Kept']);
    });
  });

  it('does not bring back a project deleted while its upload was under way', async () => {
    let finishUpload!: () => void;
    const holdPut = new Promise<void>((resolve) => {
      finishUpload = resolve;
    });
    await withCloud({ holdPut }, async (cloud) => {
      const doomed = validDoc('Doomed');
      expect(saveProject(doomed)).toBe(true);
      await vi.advanceTimersByTimeAsync(3_000);
      expect(deleteProject(doomed.meta.id)).toBe(true);
      finishUpload();
      await vi.advanceTimersByTimeAsync(30_000);

      expect(cloud.has(`project.${doomed.meta.id}`)).toBe(false);
      expect(cloud.get('projects.index.v1')).toEqual([]);
    });
  });

  it('takes back an upload that lands after another tab deleted the project', async () => {
    let finishUpload!: () => void;
    const holdPut = new Promise<void>((resolve) => {
      finishUpload = resolve;
    });
    await withCloud({ holdPut }, async (cloud) => {
      const doomed = validDoc('Doomed');
      expect(saveProject(doomed)).toBe(true);
      await vi.advanceTimersByTimeAsync(3_000);
      // The other tab's own delete reached the cloud before this upload did.
      memory.setItem(`${INDEX}@account-a`, '[]');
      finishUpload();
      await vi.advanceTimersByTimeAsync(30_000);

      expect(cloud.has(`project.${doomed.meta.id}`)).toBe(false);
      expect(cloud.has('projects.index.v1')).toBe(false);
    });
  });

  it('spaces the uploads of a project that is edited again and again', async () => {
    await withCloud({}, async (cloud, fetchMock) => {
      const doc = validDoc('Busy');
      let last = doc;
      for (let save = 0; save < 12; save += 1) {
        last = edited(doc);
        expect(saveProject(last)).toBe(true);
        await vi.advanceTimersByTimeAsync(5_000);
      }
      await vi.advanceTimersByTimeAsync(10_000);

      const writes = writesOf(fetchMock);
      const uploads = writes.filter((write) => write === `PUT project.${doc.meta.id}`);
      expect(uploads.length).toBeGreaterThan(1);
      expect(uploads.length).toBeLessThanOrEqual(7);
      expect(writes.filter((write) => write === 'PUT last-project.v1')).toHaveLength(1);
      expect(writes.filter((write) => write === 'PUT projects.index.v1')).toHaveLength(
        uploads.length,
      );
      expect(cloud.get(`project.${doc.meta.id}`)).toEqual(last);
    });
  });

  it('keeps a large project well inside the writes the host allows a session', async () => {
    await withCloud({}, async (cloud, fetchMock) => {
      const doc = validDoc('Large');
      for (let index = 0; index < 1_500; index += 1) {
        const id = `prod_${index}`;
        doc.products[id] = { id, name: `Product ${index} ${'n'.repeat(120)}`, price: 1999 };
        doc.productOrder.push(id);
      }
      expect(JSON.stringify(doc).length).toBeGreaterThan(200 * 1024);
      let last = doc;
      for (let save = 0; save < 24; save += 1) {
        last = edited(doc);
        expect(saveProject(last)).toBe(true);
        await vi.advanceTimersByTimeAsync(5_000);
      }

      // Two minutes of an edit every five seconds; the host gives back 120 writes a minute.
      expect(writesOf(fetchMock).length).toBeLessThan(120);
      await vi.advanceTimersByTimeAsync(120_000);
      expect(cloudDoc(cloud, doc.meta.id)).toEqual(last);
    });
  });

  it('sends a failed upload again without waiting for another edit', async () => {
    await withCloud({ fail: [503] }, async (cloud) => {
      const doc = validDoc('Retried');
      expect(saveProject(doc)).toBe(true);
      await vi.advanceTimersByTimeAsync(3_000);
      expect(cloud.has(`project.${doc.meta.id}`)).toBe(false);

      await vi.advanceTimersByTimeAsync(15_000);
      expect(cloud.get(`project.${doc.meta.id}`)).toEqual(doc);
      expect(cloudNames(cloud)).toEqual(['Retried']);
    });
  });

  it('uploads what is waiting when the page is left', async () => {
    await withCloud({}, async (cloud) => {
      const doc = validDoc('Left open');
      expect(saveProject(doc)).toBe(true);
      useProjectStore.getState().loadDoc(doc);
      const autosave = startAutosave();
      try {
        await vi.advanceTimersByTimeAsync(3_000);
        useProjectStore.getState().renameProject('Renamed before leaving');
        await vi.advanceTimersByTimeAsync(1_000);
        expect(cloud.get(`project.${doc.meta.id}`)).toMatchObject({ meta: { name: 'Left open' } });

        autosave.flush();
        await vi.advanceTimersByTimeAsync(1_000);
        expect(cloud.get(`project.${doc.meta.id}`)).toMatchObject({
          meta: { name: 'Renamed before leaving' },
        });
      } finally {
        autosave.stop();
      }
    });
  });

  it('uploads on the next visit a project the last one left waiting', async () => {
    signIn('account-a');
    const doc = validDoc('Left behind');
    // No cloud here yet: the tab closes with the upload still waiting.
    expect(saveProject(doc)).toBe(true);
    await withCloud(
      {},
      async (cloud) => {
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(3_000);
          expect(cloud.get(`project.${doc.meta.id}`)).toMatchObject({ meta: doc.meta });
          expect(cloudNames(cloud)).toEqual(['Left behind']);
        } finally {
          autosave.stop();
        }
      },
      [['projects.index.v1', []]],
    );
  });

  it('keeps what another device listed while this one stayed open', async () => {
    const listing = (doc: ProjectDoc) => ({
      id: doc.meta.id,
      name: doc.meta.name,
      updatedAt: doc.meta.updatedAt,
      labelCount: doc.nodes.length,
      productCount: doc.productOrder.length,
    });
    await withCloud(
      {},
      async (cloud) => {
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(1_000);
          const shared = validDoc('Shared');
          const mine = validDoc('Mine');
          expect(saveProject(shared)).toBe(true);
          expect(saveProject(mine)).toBe(true);
          await vi.advanceTimersByTimeAsync(3_000);
          expect(cloudNames(cloud).sort()).toEqual(['Mine', 'Shared']);

          // Another device adds a project and edits the shared one.
          const theirs = validDoc('Made elsewhere');
          const later = { ...edited(shared, 'Shared, edited elsewhere') };
          cloud.set(`project.${theirs.meta.id}`, theirs);
          cloud.set(`project.${shared.meta.id}`, later);
          cloud.set('projects.index.v1', [theirs, later, mine].map(listing));

          await vi.advanceTimersByTimeAsync(20_000);
          expect(saveProject(edited(mine, 'Mine, edited'))).toBe(true);
          await vi.advanceTimersByTimeAsync(3_000);
          expect(cloudNames(cloud).sort()).toEqual([
            'Made elsewhere',
            'Mine, edited',
            'Shared, edited elsewhere',
          ]);

          deleteProject(mine.meta.id);
          await vi.advanceTimersByTimeAsync(3_000);
          expect(cloudNames(cloud).sort()).toEqual(['Made elsewhere', 'Shared, edited elsewhere']);
        } finally {
          autosave.stop();
        }
      },
      [['projects.index.v1', []]],
    );
  });

  it('says once that a project too large to sync is saved on this device only', async () => {
    await withCloud({}, async (cloud) => {
      const doc = validDoc('Photo wall');
      const huge = edited(doc);
      huge.products = {
        photo: { id: 'photo', name: 'Photo', price: 100, imageSrc: 'A'.repeat(600_000) },
      };
      expect(saveProject(huge)).toBe(true);
      expect(localOnlyReason(doc.meta.id)).toBeNull();
      await vi.advanceTimersByTimeAsync(3_000);

      expect(localOnlyReason(doc.meta.id)).toBe('too-large');
      expect(cloud.has(`project.${doc.meta.id}`)).toBe(false);
      expect(cloud.has('projects.index.v1')).toBe(false);
      expect(names()).toContain('Photo wall');

      dismissLocalOnly(doc.meta.id);
      expect(saveProject(edited(huge))).toBe(true);
      await vi.advanceTimersByTimeAsync(15_000);
      expect(localOnlyReason(doc.meta.id)).toBeNull();

      expect(saveProject(edited(doc, 'Photo wall, trimmed'))).toBe(true);
      await vi.advanceTimersByTimeAsync(15_000);
      expect(cloudNames(cloud)).toEqual(['Photo wall, trimmed']);
      expect(saveProject(edited(huge))).toBe(true);
      await vi.advanceTimersByTimeAsync(15_000);
      expect(localOnlyReason(doc.meta.id)).toBe('too-large');
    });
  });

  it('does not list again a project deleted after its cloud copy arrived', async () => {
    signIn('account-a');
    const quick = validDoc('Arrives first');
    const slow = validDoc('Arrives later');
    let release!: () => void;
    const hold = new Promise<void>((resolve) => {
      release = resolve;
    });
    stubCloud(
      new Map<string, unknown>([
        ['projects.index.v1', [quick.meta, slow.meta]],
        [`project.${quick.meta.id}`, quick],
        [`project.${slow.meta.id}`, slow],
      ]),
      { hold, holdOnly: `project.${slow.meta.id}` },
    );
    const autosave = startAutosave();
    try {
      await vi.waitFor(() => expect(loadProject(quick.meta.id)).not.toBeNull());
      expect(deleteProject(quick.meta.id)).toBe(true);
      release();

      await vi.waitFor(() => expect(names()).toEqual(['Arrives later']));
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it('opens the merge flow when another writer wins between the read and conditional write', async () => {
    let release!: () => void;
    const holdPut = new Promise<void>((resolve) => {
      release = resolve;
    });
    const original = validDoc('Original');
    const id = original.meta.id;
    const key = `project.${id}`;
    const local = { ...original, meta: { ...original.meta, name: 'Edited here' } };
    const rival = { ...original, meta: { ...original.meta, name: 'Edited elsewhere' } };
    await withCloud(
      { holdPut },
      async (cloud, fetchMock) => {
        memory.setItem(`lb.erp.price-tags.project:${id}:v1@account-a`, JSON.stringify(original));
        memory.setItem(`${INDEX}@account-a`, JSON.stringify([original.meta]));
        useProjectStore.getState().loadDoc(local);
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(100);
          expect(saveProject(local)).toBe(true);
          await vi.advanceTimersByTimeAsync(3000);
          expect(writesOf(fetchMock)).toContain(`PUT ${key}`);
          cloud.set(key, rival);
          cloud.set('projects.index.v1', [rival.meta]);
          release();
          await vi.advanceTimersByTimeAsync(3000);
          expect(cloud.get(key)).toEqual(rival);
          expect(autosave.conflict()).toEqual({ projectId: id, kind: 'changed' });
          expect(loadProject(id)?.meta.name).toBe('Edited elsewhere');
          expect(useProjectStore.getState().meta.name).toBe('Edited here');
          expect(loadInitialDoc().meta.name).toBe('Edited here');
          expect(autosave.keepMine('Local copy')).toBe(true);
          await vi.advanceTimersByTimeAsync(3000);
          expect(cloudNames(cloud).sort()).toEqual(['Edited elsewhere', 'Local copy']);
        } finally {
          autosave.stop();
        }
      },
      [
        ['projects.index.v1', [original.meta]],
        [key, original],
      ],
    );
  });

  it('does not upload an edit over a newer document while its download is pending', async () => {
    let finish!: () => void;
    const hold = new Promise<void>((resolve) => {
      finish = resolve;
    });
    const local = validDoc('Edited here');
    local.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    const remote = {
      ...local,
      meta: { ...local.meta, name: 'Edited elsewhere', updatedAt: '2026-02-01T00:00:00.000Z' },
    };
    const key = `project.${local.meta.id}`;
    await withCloud(
      { hold, holdOnly: key },
      async (cloud, fetchMock) => {
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(100);
          expect(saveProject(local)).toBe(true);
          await vi.advanceTimersByTimeAsync(3000);
          expect(writesOf(fetchMock)).not.toContain(`PUT ${key}`);
          finish();
          await vi.advanceTimersByTimeAsync(5000);
          expect(loadProject(local.meta.id)?.meta.name).toBe('Edited elsewhere');
          expect(cloud.get(key)).toEqual(remote);
          expect(writesOf(fetchMock)).not.toContain(`PUT ${key}`);
          expect(cloudNames(cloud)).toEqual(
            expect.arrayContaining(['Edited elsewhere', 'Edited here copy']),
          );
        } finally {
          autosave.stop();
        }
      },
      [
        ['projects.index.v1', [remote.meta]],
        [key, remote],
      ],
    );
  });

  it('rolls back the extra copy if the cloud document fails to replace the original', async () => {
    const local = validDoc('Pending');
    local.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    const remote = {
      ...local,
      meta: { ...local.meta, name: 'Edited elsewhere', updatedAt: '2026-02-01T00:00:00.000Z' },
    };
    await withCloud(
      {},
      async (_, fetchMock) => {
        expect(saveProject(local)).toBe(true);
        memory.failKey = `lb.erp.price-tags.project:${local.meta.id}:v1@account-a`;
        const autosave = startAutosave();
        try {
          await vi.advanceTimersByTimeAsync(5000);
          expect(names()).toEqual(['Pending']);
          expect(loadProject(local.meta.id)?.meta.name).toBe('Pending');
          expect(writesOf(fetchMock).filter((write) => write.startsWith('PUT project.'))).toEqual(
            [],
          );
        } finally {
          autosave.stop();
        }
      },
      [
        ['projects.index.v1', [remote.meta]],
        [`project.${local.meta.id}`, remote],
      ],
    );
  });

  it('keeps an unsynced closed project beside its newer cloud version', async () => {
    signIn('account-a');
    const local = validDoc('Pending labels');
    local.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(local)).toBe(true);
    const open = validDoc('Another project');
    expect(saveProject(open)).toBe(true);
    useProjectStore.getState().loadDoc(open);
    const remote = {
      ...local,
      meta: { ...local.meta, name: 'Edited elsewhere', updatedAt: '2026-02-01T00:00:00.000Z' },
    };
    stubCloud(
      new Map<string, unknown>([
        ['projects.index.v1', [remote.meta]],
        [`project.${local.meta.id}`, remote],
      ]),
    );
    const autosave = startAutosave();
    try {
      await vi.waitFor(() =>
        expect(loadProject(local.meta.id)?.meta.name).toBe('Edited elsewhere'),
      );
      const copy = listProjects().find((entry) => entry.name.includes('Pending labels'));
      expect(copy?.id).toBeTruthy();
      expect(copy?.id).not.toBe(local.meta.id);
      expect(loadProject(copy!.id)?.nodes).toEqual(local.nodes);
      expect(loadInitialDoc().meta.id).toBe(open.meta.id);
      expect(autosave.conflict()).toBeNull();
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it("keeps this browser's copy of the open project until one of the two is chosen", async () => {
    signIn('account-a');
    const open = validDoc('Open here');
    open.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(open)).toBe(true);
    useProjectStore.getState().loadDoc(open);
    const arrived = {
      ...open.meta,
      name: 'Edited elsewhere',
      updatedAt: '2026-02-01T00:00:00.000Z',
    };
    stubCloud(
      new Map<string, unknown>([
        ['projects.index.v1', [arrived]],
        [`project.${open.meta.id}`, { ...open, meta: arrived }],
      ]),
    );
    const replaced = `lb.erp.price-tags.project-replaced:${open.meta.id}:v1@account-a`;
    const changed = { projectId: open.meta.id, kind: 'changed' };
    let autosave = startAutosave();
    try {
      await vi.waitFor(() => expect(autosave.conflict()).toEqual(changed));
      expect(JSON.parse(memory.getItem(replaced)!)).toMatchObject({ meta: { name: 'Open here' } });

      // The tab closes with the banner up, and opens again.
      for (let visit = 0; visit < 2; visit += 1) {
        autosave.stop();
        useProjectStore.getState().loadDoc(loadInitialDoc());
        autosave = startAutosave();
        expect(useProjectStore.getState().meta.name).toBe('Open here');
        expect(autosave.conflict()).toEqual(changed);
        expect(autosave.isClean()).toBe(false);
        expect(loadProject(open.meta.id)?.meta.name).toBe('Edited elsewhere');
      }

      expect(autosave.keepMine('Open here copy')).toBe(true);
      expect(names()).toEqual(expect.arrayContaining(['Open here copy', 'Edited elsewhere']));
      expect(memory.getItem(replaced)).toBeNull();
      expect(loadInitialDoc().meta.name).toBe('Open here copy');
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it('tells the open project when a newer copy of it arrives from the cloud', async () => {
    signIn('account-a');
    const open = validDoc('Open here');
    open.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(open)).toBe(true);
    useProjectStore.getState().loadDoc(open);
    const elsewhere = '2026-02-01T00:00:00.000Z';
    stubCloud(
      new Map<string, unknown>([
        [
          'projects.index.v1',
          [{ id: open.meta.id, name: 'Edited elsewhere', updatedAt: elsewhere }],
        ],
        [
          `project.${open.meta.id}`,
          { ...open, meta: { ...open.meta, name: 'Edited elsewhere', updatedAt: elsewhere } },
        ],
      ]),
    );
    const autosave = startAutosave();
    try {
      await vi.waitFor(() =>
        expect(autosave.conflict()).toEqual({ projectId: open.meta.id, kind: 'changed' }),
      );
      // Saving is paused, so this tab's older copy cannot replace the one that arrived.
      useProjectStore.getState().renameProject('Typed here meanwhile');
      autosave.flush();
      expect(loadProject(open.meta.id)?.meta.name).toBe('Edited elsewhere');

      expect(autosave.reloadStored()).toBe(true);
      expect(useProjectStore.getState().meta.name).toBe('Edited elsewhere');
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it('keeps a delete and a new project made while cloud copies were arriving', async () => {
    signIn('account-a');
    const doomed = validDoc('Deleted meanwhile');
    doomed.meta.updatedAt = '2026-01-01T00:00:00.000Z';
    expect(saveProject(doomed)).toBe(true);
    const remote = validDoc('From the cloud');
    remote.meta.updatedAt = '2026-01-15T00:00:00.000Z';
    const newer = { ...doomed.meta, updatedAt: '2026-02-01T00:00:00.000Z' };
    let release!: () => void;
    const hold = new Promise<void>((resolve) => {
      release = resolve;
    });
    const fetchMock = stubCloud(
      new Map<string, unknown>([
        ['projects.index.v1', [newer, remote.meta]],
        [`project.${doomed.meta.id}`, { ...doomed, meta: newer }],
        [`project.${remote.meta.id}`, remote],
      ]),
      { hold },
    );
    const autosave = startAutosave();
    try {
      await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(3));
      expect(deleteProject(doomed.meta.id)).toBe(true);
      const made = validDoc('Made meanwhile');
      made.meta.updatedAt = '2026-03-01T00:00:00.000Z';
      expect(saveProject(made)).toBe(true);
      release();

      await vi.waitFor(() => expect(names()).toEqual(['Made meanwhile', 'From the cloud']));
      expect(loadProject(doomed.meta.id)).toBeNull();
    } finally {
      autosave.stop();
      resetAccountCloudStorageForTests();
      vi.unstubAllGlobals();
    }
  });

  it("drops the departing account's open project instead of autosaving it for the next", () => {
    vi.useFakeTimers();
    try {
      signIn('account-a');
      const open = validDoc('A open');
      expect(saveProject(open)).toBe(true);
      useProjectStore.getState().loadDoc(open);
      const autosave = startAutosave();
      useProjectStore.getState().renameProject('A edited');

      signIn('account-b');
      vi.advanceTimersByTime(1_000);
      expect(useProjectStore.getState().meta.id).not.toBe(open.meta.id);
      expect(listProjects()).toEqual([]);
      autosave.stop();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('deleteProject', () => {
  it('unlists a project, then removes its data', () => {
    const doc = validDoc('Old offers');
    expect(saveProject(doc)).toBe(true);
    expect(hasStoredProject(doc.meta.id)).toBe(true);

    expect(deleteProject(doc.meta.id)).toBe(true);

    expect(listProjects()).toEqual([]);
    expect(hasStoredProject(doc.meta.id)).toBe(false);
  });

  it("leaves the project whole when the index can't be written", () => {
    const doc = validDoc('Old offers');
    expect(saveProject(doc)).toBe(true);
    memory.failKey = 'lb.erp.price-tags.projects:v1';

    // Removing the data first left a listed card that could not be opened.
    expect(deleteProject(doc.meta.id)).toBe(false);

    expect(listProjects().map((entry) => entry.id)).toEqual([doc.meta.id]);
    expect(loadProject(doc.meta.id)?.meta.name).toBe('Old offers');
  });

  it('can unlist a project whose data is already gone', () => {
    const kept = validDoc('Kept');
    const gone = validDoc('Gone');
    saveProject(kept);
    saveProject(gone);
    memory.removeItem(`lb.erp.price-tags.project:${gone.meta.id}:v1`);
    expect(hasStoredProject(gone.meta.id)).toBe(false);

    expect(forgetProject(gone.meta.id)).toBe(true);

    expect(listProjects().map((entry) => entry.id)).toEqual([kept.meta.id]);
    memory.failWrites = true;
    expect(forgetProject(kept.meta.id)).toBe(false);
    expect(hasStoredProject(kept.meta.id)).toBe(true);
  });
});

describe('importProjectJson', () => {
  it('files an imported project as just changed, under a new id', () => {
    const old = validDoc('Old export');
    old.meta.createdAt = '2019-06-01T00:00:00.000Z';
    old.meta.updatedAt = '2020-01-01T00:00:00.000Z';
    saveProject(validDoc('Fresh'));

    const imported = importProjectJson(exportProjectJson(old));
    expect(imported?.meta.id).not.toBe(old.meta.id);
    expect(imported?.meta.createdAt).toBe('2019-06-01T00:00:00.000Z');
    expect(Date.now() - Date.parse(imported?.meta.updatedAt ?? '')).toBeLessThan(5_000);
    saveProject(imported as ProjectDoc);
    expect(listProjects()[0]!.name).toBe('Old export');
  });
});

describe('startAutosave', () => {
  let handle: { stop(): void; flush(): void } | null = null;

  afterEach(() => {
    handle?.stop();
    handle = null;
  });

  it('saves a freshly loaded doc even though dirty resets to 0', () => {
    handle = startAutosave();
    const other = validDoc('Other project');
    useProjectStore.getState().loadDoc(other);
    handle.flush();
    expect(loadProject(other.meta.id)?.meta.name).toBe('Other project');
    expect(JSON.parse(memory.getItem('lb.erp.price-tags.last-project:v1') ?? '""')).toBe(
      other.meta.id,
    );
  });

  it('saves post-switch edits when the dirty counter collides', () => {
    handle = startAutosave();
    useProjectStore.getState().renameProject('First edit');
    useProjectStore.getState().renameProject('Second edit');
    handle.flush();

    const other = validDoc('Fresh');
    useProjectStore.getState().loadDoc(other);
    useProjectStore.getState().renameProject('Fresh A');
    useProjectStore.getState().renameProject('Fresh B');
    handle.flush();
    expect(loadProject(other.meta.id)?.meta.name).toBe('Fresh B');
  });

  it('sets saveFailed on quota failure and clears it after recovery', () => {
    handle = startAutosave();
    memory.failWrites = true;
    useProjectStore.getState().renameProject('Doomed');
    handle.flush();
    expect(useProjectStore.getState().saveFailed).toBe(true);

    memory.failWrites = false;
    useProjectStore.getState().renameProject('Recovered');
    handle.flush();
    expect(useProjectStore.getState().saveFailed).toBe(false);
    expect(loadProject(useProjectStore.getState().meta.id)?.meta.name).toBe('Recovered');
  });

  it('asks before unloading only when the last changes could not be saved', () => {
    const autosave = startAutosave();
    handle = autosave;
    const unload = () => {
      const event = {
        preventDefault: vi.fn(),
        returnValue: undefined as unknown,
      };
      flushOnUnload(autosave, event);
      return event;
    };

    useProjectStore.getState().renameProject('Saved on the way out');
    const clean = unload();
    expect(clean.preventDefault).not.toHaveBeenCalled();
    expect(loadProject(useProjectStore.getState().meta.id)?.meta.name).toBe('Saved on the way out');

    memory.failWrites = true;
    useProjectStore.getState().renameProject('Does not fit');
    const blocked = unload();
    expect(blocked.preventDefault).toHaveBeenCalled();
    expect(blocked.returnValue).toBeTruthy();
  });

  it('skips a scratch doc until its first edit', () => {
    handle = startAutosave();
    const scratch = validDoc('Scratch');
    useProjectStore.getState().loadDoc(scratch);
    markScratchDoc(scratch.meta.id);
    expect(isUntouchedScratch(useProjectStore.getState())).toBe(true);
    handle.flush();
    expect(loadProject(scratch.meta.id)).toBeNull();

    useProjectStore.getState().renameProject('Scratch edited');
    expect(isUntouchedScratch(useProjectStore.getState())).toBe(false);
    handle.flush();
    expect(loadProject(scratch.meta.id)?.meta.name).toBe('Scratch edited');
  });

  it('debounces real saves and stop cancels a pending save', () => {
    vi.useFakeTimers();
    try {
      handle = startAutosave();
      const projectId = useProjectStore.getState().meta.id;

      useProjectStore.getState().renameProject('First pending name');
      vi.advanceTimersByTime(300);
      useProjectStore.getState().renameProject('Debounced name');
      vi.advanceTimersByTime(499);
      expect(loadProject(projectId)).toBeNull();

      vi.advanceTimersByTime(1);
      expect(loadProject(projectId)?.meta.name).toBe('Debounced name');

      useProjectStore.getState().renameProject('Cancelled name');
      handle.stop();
      handle = null;
      vi.advanceTimersByTime(500);
      expect(loadProject(projectId)?.meta.name).toBe('Debounced name');
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('loadInitialDoc', () => {
  it("keeps a first visit's sample unsaved until it is edited", () => {
    const handle = startAutosave();
    try {
      useProjectStore.getState().loadDoc(loadInitialDoc());
      expect(isUntouchedScratch(useProjectStore.getState())).toBe(true);
      handle.flush();
      expect(listProjects()).toEqual([]);

      useProjectStore.getState().renameProject('Edited sample');
      handle.flush();
      expect(listProjects().map((entry) => entry.name)).toEqual(['Edited sample']);
    } finally {
      handle.stop();
    }
  });

  it('reopens the last saved project as a normal doc', () => {
    const saved = validDoc('Saved before');
    saveProject(saved);
    const doc = loadInitialDoc();
    expect(doc.meta.id).toBe(saved.meta.id);
    useProjectStore.getState().loadDoc(doc);
    expect(isUntouchedScratch(useProjectStore.getState())).toBe(false);
  });
});

describe('custom path shapes', () => {
  const frame = { xMm: 1, yMm: 1, wMm: 20, hMm: 10 };
  const wedge = [
    { x: 0, y: 0 },
    { x: 1, y: 0 },
    { x: 0, y: 1 },
  ];

  function docWith(elements: unknown[]) {
    return {
      meta: { id: 'paths', name: 'Paths' },
      nodes: [
        {
          id: 'n1',
          position: { x: 0, y: 0 },
          data: {
            name: 'L',
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            background: { fill: '#fff' },
            elements,
          },
        },
      ],
    };
  }

  it('keeps the outline through load, save, export and import', () => {
    const doc = normalizeDoc(
      docWith([
        {
          id: 'wedge',
          type: 'shape',
          shape: 'path',
          fill: '#f00',
          frame,
          vertices: wedge,
        },
      ]),
    );
    if (!doc) throw new Error('The doc should normalise');
    const outline = { shape: 'path', vertices: wedge };
    expect(doc.nodes[0]!.data.elements[0]).toMatchObject(outline);

    expect(saveProject(doc)).toBe(true);
    expect(loadProject(doc.meta.id)?.nodes[0]!.data.elements[0]).toMatchObject(outline);
    expect(importProjectJson(exportProjectJson(doc))?.nodes[0]!.data.elements[0]).toMatchObject(
      outline,
    );
  });

  it('sanitises broken outlines and unknown shape kinds', () => {
    const crowded = Array.from({ length: 600 }, (_, index) => ({
      x: index / 600,
      y: index % 2,
    }));
    const elements =
      normalizeDoc(
        docWith([
          {
            id: 'messy',
            type: 'shape',
            shape: 'path',
            fill: '#f00',
            frame,
            vertices: [
              { x: -0.5, y: 0 },
              { x: 1, y: '1' },
              null,
              'junk',
              { x: Number.NaN, y: 0 },
              { x: 1.5, y: 0.5 },
              { x: 0.25, y: 2 },
            ],
          },
          {
            id: 'short',
            type: 'shape',
            shape: 'path',
            fill: '#f00',
            frame,
            vertices: wedge.slice(0, 2),
          },
          {
            id: 'not-a-list',
            type: 'shape',
            shape: 'path',
            fill: '#f00',
            frame,
            vertices: { x: 0, y: 0 },
          },
          { id: 'blob', type: 'shape', shape: 'blob', fill: '#f00', frame },
          {
            id: 'crowded',
            type: 'shape',
            shape: 'path',
            fill: '#f00',
            frame,
            vertices: crowded,
          },
          {
            id: 'rect',
            type: 'shape',
            shape: 'rect',
            fill: '#f00',
            frame,
            vertices: wedge,
          },
        ]),
      )?.nodes[0]!.data.elements ?? [];
    const byId = Object.fromEntries(elements.map((element) => [element.id, element]));

    expect(byId.messy).toMatchObject({
      shape: 'path',
      vertices: [
        { x: 0, y: 0 },
        { x: 1, y: 0.5 },
        { x: 0.25, y: 1 },
      ],
    });
    for (const id of ['short', 'not-a-list', 'blob']) {
      expect(byId[id]).toMatchObject({ shape: 'rect' });
      expect(byId[id]).not.toHaveProperty('vertices');
    }
    expect(byId.crowded!.type === 'shape' && byId.crowded!.vertices?.length).toBe(512);
    // A rectangle keeps its stored outline so Custom shape can come back.
    expect(byId.rect).toMatchObject({ shape: 'rect', vertices: wedge });
  });
});

describe('other tabs', () => {
  let handle: AutosaveHandle | null = null;

  afterEach(() => {
    handle?.stop();
    handle = null;
  });

  const key = (id: string) => `lb.erp.price-tags.project:${id}:v1`;
  const storedName = (id: string) => loadProject(id)?.meta.name ?? null;

  function openSaved(name = 'Shared') {
    const doc = validDoc(name);
    expect(saveProject(doc)).toBe(true);
    useProjectStore.getState().loadDoc(doc);
    const autosave = startAutosave();
    handle = autosave;
    const seen: Array<TabConflict | null> = [];
    autosave.subscribeConflict((conflict) => seen.push(conflict));
    return { doc, autosave, seen };
  }

  function shifted(doc: ProjectDoc, ms: number, name = doc.meta.name) {
    const updatedAt = new Date(Date.parse(doc.meta.updatedAt) + ms);
    return JSON.stringify({
      ...doc,
      meta: { ...doc.meta, name, updatedAt: updatedAt.toISOString() },
    });
  }

  it('keeps a single tab saving as before', () => {
    const { doc, autosave, seen } = openSaved();
    useProjectStore.getState().renameProject('Edited here');
    autosave.flush();
    otherTabWrites(key('proj_elsewhere'), '{}');
    otherTabWrites(
      'lb.erp.price-tags.projects:v1',
      memory.getItem('lb.erp.price-tags.projects:v1'),
    );
    otherTabWrites(key(doc.meta.id), memory.getItem(key(doc.meta.id)));
    expect(autosave.conflict()).toBeNull();
    expect(seen).toEqual([]);

    useProjectStore.getState().renameProject('Edited again');
    autosave.flush();
    expect(storedName(doc.meta.id)).toBe('Edited again');
  });

  it('pauses instead of resurrecting a project deleted in another tab', () => {
    const { doc, autosave, seen } = openSaved();
    otherTabWrites(key(doc.meta.id), null);
    otherTabWrites('lb.erp.price-tags.projects:v1', '[]');
    const conflict = { projectId: doc.meta.id, kind: 'deleted' };
    expect(autosave.conflict()).toEqual(conflict);
    expect(seen).toEqual([conflict]);

    useProjectStore.getState().renameProject('Edited after delete');
    autosave.flush();
    expect(memory.getItem(key(doc.meta.id))).toBeNull();
    // Switching projects or importing saves directly; that stays paused too.
    expect(saveProject(docFromState(useProjectStore.getState()))).toBe(true);
    expect(memory.getItem(key(doc.meta.id))).toBeNull();
  });

  it('notices a deletion that only arrives through the project index', () => {
    const { doc, autosave } = openSaved();
    memory.removeItem(key(doc.meta.id));
    otherTabWrites('lb.erp.price-tags.projects:v1', '[]');
    expect(autosave.conflict()?.kind).toBe('deleted');
  });

  it('pauses on a newer save elsewhere, and Reload loads it', () => {
    const { doc, autosave } = openSaved('Mine');
    useProjectStore.getState().renameProject('Unsaved here');
    otherTabWrites(key(doc.meta.id), shifted(doc, 60_000, 'Saved there'));
    expect(autosave.conflict()).toEqual({
      projectId: doc.meta.id,
      kind: 'changed',
    });
    autosave.flush();
    expect(storedName(doc.meta.id)).toBe('Saved there');

    expect(autosave.reloadStored()).toBe(true);
    expect(useProjectStore.getState().meta.name).toBe('Saved there');
    expect(autosave.conflict()).toBeNull();
    useProjectStore.getState().renameProject('After reload');
    autosave.flush();
    expect(storedName(doc.meta.id)).toBe('After reload');
  });

  it("mirrors the pause in the store, for the toolbar's save status", () => {
    const { doc, autosave } = openSaved('Mine');
    const paused = () => useProjectStore.getState().savePaused;
    expect(paused()).toBe(false);
    otherTabWrites(key(doc.meta.id), shifted(doc, 60_000, 'Saved there'));
    expect(paused()).toBe(true);
    useProjectStore.getState().renameProject('Edited while paused');
    autosave.flush();
    expect(paused()).toBe(true);
    expect(autosave.reloadStored()).toBe(true);
    expect(paused()).toBe(false);

    otherTabWrites(key(doc.meta.id), null);
    expect(paused()).toBe(true);
    expect(autosave.keepMine('Mine again')).toBe(true);
    expect(paused()).toBe(false);

    otherTabWrites(key(useProjectStore.getState().meta.id), null);
    expect(paused()).toBe(true);
    autosave.stop();
    handle = null;
    expect(paused()).toBe(false);
  });

  it('treats a rename elsewhere with the same timestamp as a change', () => {
    const { doc, autosave } = openSaved('Mine');
    otherTabWrites(key(doc.meta.id), shifted(doc, 0, 'Renamed there'));
    expect(autosave.conflict()?.kind).toBe('changed');
  });

  it("Keep mine saves this tab's version as a new project and resumes", () => {
    const { doc, autosave } = openSaved('Mine');
    useProjectStore.getState().renameProject('My edits');
    otherTabWrites(key(doc.meta.id), shifted(doc, 60_000, 'Their edits'));
    expect(autosave.keepMine('My edits copy')).toBe(true);

    const copyId = useProjectStore.getState().meta.id;
    expect(copyId).not.toBe(doc.meta.id);
    expect(autosave.conflict()).toBeNull();
    expect(storedName(copyId)).toBe('My edits copy');
    expect(storedName(doc.meta.id)).toBe('Their edits');

    useProjectStore.getState().renameProject('Copy edited');
    autosave.flush();
    expect(storedName(copyId)).toBe('Copy edited');
    expect(storedName(doc.meta.id)).toBe('Their edits');
  });

  it('Reload after a deletion opens the most recent remaining project', () => {
    const other = validDoc('Other');
    expect(saveProject(other)).toBe(true);
    const { doc, autosave } = openSaved('Doomed');
    otherTabWrites(key(doc.meta.id), null);
    expect(autosave.reloadStored()).toBe(false);
    expect(useProjectStore.getState().meta.id).toBe(other.meta.id);
    expect(autosave.conflict()).toBeNull();
    expect(memory.getItem(key(doc.meta.id))).toBeNull();
  });

  it("puts this tab's newer save back over an older copy from elsewhere", () => {
    const { doc, autosave } = openSaved('Old');
    useProjectStore.getState().renameProject('Newer here');
    autosave.flush();
    otherTabWrites(key(doc.meta.id), shifted(doc, -60_000));
    expect(autosave.conflict()).toBeNull();
    autosave.flush();
    expect(storedName(doc.meta.id)).toBe('Newer here');
  });

  it('clears the pause when another project opens or autosave stops', () => {
    const { doc, autosave } = openSaved();
    otherTabWrites(key(doc.meta.id), null);
    const next = validDoc('Next');
    useProjectStore.getState().loadDoc(next);
    expect(autosave.conflict()).toBeNull();
    autosave.flush();
    expect(storedName(next.meta.id)).toBe('Next');

    otherTabWrites(key(next.meta.id), null);
    expect(autosave.conflict()?.kind).toBe('deleted');
    autosave.stop();
    handle = null;
    expect(listeners.get('storage')?.size ?? 0).toBe(0);
    expect(saveProject(docFromState(useProjectStore.getState()))).toBe(true);
    expect(storedName(next.meta.id)).toBe('Next');
  });
});
