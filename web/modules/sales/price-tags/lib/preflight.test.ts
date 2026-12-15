import { describe, expect, it } from 'vitest';
import { getLabelSize } from '../catalog/sizes';
import { TEMPLATES } from '@linearbits/label-templates';
import { instantiateTemplate } from '../templates/instantiate';
import type {
  LabelElement,
  LabelNodeShape,
  PriceField,
  PriceStyle,
  Product,
  ProjectSettings,
  TextElement,
  TextStyle,
} from '../types';
import { DEFAULT_TEXT_STYLE } from './elementFactory';
import {
  buildPreflightReport,
  preflightScore,
  unprintableCodeCount,
  type PreflightInput,
} from './preflight';

const settings: ProjectSettings = {
  currency: 'USD',
  locale: 'en-US',
  showUnitPrice: false,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
  storeName: 'Market',
};

const product: Product = {
  id: 'p1',
  name: 'Coffee',
  price: 799,
  oldPrice: 999,
  validUntil: '31 Aug',
  imageSrc: 'data:image/png;base64,AAAA',
};

function campaignNode(): LabelNodeShape {
  return {
    id: 'node',
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: 'Ad',
      templateId: null,
      size: { widthMm: 100, heightMm: 100, sizeId: null },
      productId: product.id,
      background: { fill: '#ffffff' },
      elements: [
        {
          id: 'photo',
          type: 'image',
          frame: { xMm: 5, yMm: 5, wMm: 40, hMm: 40 },
          src: '',
          fit: 'cover',
        },
        {
          id: 'price',
          type: 'price',
          frame: { xMm: 5, yMm: 50, wMm: 50, hMm: 20 },
          field: 'price',
          style: {
            fontToken: 'archivo',
            sizePt: 20,
            weight: 700,
            color: '#111111',
            align: 'center',
            valign: 'middle',
            lineHeight: 1,
            currencyDisplay: 'symbol',
            currencyPosition: 'before',
            centsStyle: 'inline',
            centsScale: 0.5,
          },
        },
      ],
    },
  };
}

describe('campaign preflight', () => {
  it('marks a complete product ad ready', () => {
    const report = buildPreflightReport({
      nodes: [campaignNode()],
      products: { [product.id]: product },
      settings,
    });
    expect(report.ready).toBe(true);
    expect(report.score).toBe(100);
  });

  it('flags a charm ending that lifts the price above the was price', () => {
    const charmed: Product = {
      ...product,
      price: 9000,
      oldPrice: 9050,
    };
    const report = buildPreflightReport({
      nodes: [campaignNode()],
      products: { [charmed.id]: charmed },
      settings: { ...settings, charmEnding: '0.99' },
    });
    const pricing = report.checks.find((check) => check.id === 'pricing');
    expect(pricing?.status).toBe('warning');
    expect(pricing?.count).toBe(1);
  });

  it('keeps a credible sale credible when the charm ending stays below', () => {
    const charmed: Product = {
      ...product,
      price: 9000,
      oldPrice: 9950,
    };
    const report = buildPreflightReport({
      nodes: [campaignNode()],
      products: { [charmed.id]: charmed },
      settings: { ...settings, charmEnding: '0.99' },
    });
    expect(report.checks.find((check) => check.id === 'pricing')?.status).toBe('pass');
  });

  it('finds missing photos, bindings and artwork overflow', () => {
    const node = campaignNode();
    node.data.productId = null;
    node.data.elements[0]!.frame.xMm = 90;
    const report = buildPreflightReport({
      nodes: [node],
      products: {},
      settings,
    });
    expect(report.ready).toBe(false);
    expect(report.checks.find((check) => check.id === 'photos')?.status).toBe('error');
    expect(report.checks.find((check) => check.id === 'products')?.status).toBe('error');
    expect(report.checks.find((check) => check.id === 'bounds')?.status).toBe('warning');
  });

  it('rejects dangling products and recognizes every product token', () => {
    const node = campaignNode();
    node.data.productId = 'missing';
    node.data.elements = [
      {
        id: 'pack',
        type: 'text',
        frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 10 },
        content: '{packQty|default:1}{unit|upper}',
        style: {
          fontToken: 'inter',
          sizePt: 12,
          weight: 400,
          color: '#111111',
          align: 'left',
          valign: 'middle',
          lineHeight: 1.2,
        },
      },
    ];
    const report = buildPreflightReport({
      nodes: [node],
      products: {},
      settings,
    });
    expect(report.ready).toBe(false);
    expect(report.checks.find((check) => check.id === 'products')?.status).toBe('error');
  });

  it('asks for a store name when a design shows the store name', () => {
    const node = campaignNode();
    node.data.elements.push({
      id: 'store',
      type: 'text',
      frame: { xMm: 5, yMm: 75, wMm: 50, hMm: 10 },
      content: '{store}',
      style: {
        fontToken: 'inter',
        sizePt: 12,
        weight: 400,
        color: '#111111',
        align: 'left',
        valign: 'middle',
        lineHeight: 1.2,
      },
    });
    const storeCheck = (storeName: string) =>
      buildPreflightReport({
        nodes: [node],
        products: { [product.id]: product },
        settings: { ...settings, storeName },
      }).checks.find((check) => check.id === 'store');

    expect(storeCheck(' ')).toMatchObject({
      status: 'warning',
      detail: 'Add a store name in the Brand kit so the store name text fills in.',
    });
    expect(storeCheck('Market')?.status).toBe('pass');
    node.data.elements[node.data.elements.length - 1] = {
      ...node.data.elements[node.data.elements.length - 1],
      content: '{store|upper|prefix:At }',
    } as (typeof node.data.elements)[number];
    expect(storeCheck('')?.status).toBe('warning');
  });

  describe('project variables', () => {
    const textElement = (id: string, content: string, hidden = false): TextElement => ({
      id,
      type: 'text',
      frame: { xMm: 5, yMm: 75, wMm: 50, hMm: 10 },
      content,
      hidden,
      style: { ...DEFAULT_TEXT_STYLE },
    });
    const variablesCheck = (
      contents: Array<[string, boolean?]>,
      variables: ProjectSettings['variables'],
    ) => {
      const node = campaignNode();
      contents.forEach(([content, hidden], index) =>
        node.data.elements.push(textElement(`t${index}`, content, hidden)),
      );
      const report = buildPreflightReport({
        nodes: [node],
        products: { [product.id]: product },
        settings: { ...settings, variables },
      });
      return {
        score: report.score,
        check: report.checks.find((check) => check.id === 'variables'),
      };
    };

    it('passes when every variable on the artwork has a value', () => {
      expect(
        variablesCheck(
          [['{campaign|upper}']],
          [
            { key: 'campaign', value: 'Ramadan' },
            { key: 'unused', value: '' },
          ],
        ),
      ).toEqual({
        score: 100,
        check: expect.objectContaining({
          status: 'pass',
          count: 0,
          detail: 'Every project variable on the artwork has a value.',
        }),
      });
      expect(variablesCheck([], undefined).check?.status).toBe('pass');
    });

    it('warns about empty variables and names nothing defines', () => {
      const { check, score } = variablesCheck(
        [['Call {hotline}'], ['{promo|upper} {nope}'], ['{branch}', true]],
        [
          { key: 'hotline', value: ' ' },
          { key: 'branch', value: '' },
        ],
      );
      expect(score).toBe(93);
      expect(check).toMatchObject({
        status: 'warning',
        count: 3,
        detail:
          '{hotline} has no value, so text using it may print blank. {promo} and {nope} are not fields or project variables, so they print as typed.',
        targets: [{ kind: 'design', nodeId: 'node', elementId: 't0' }],
      });
    });
  });
});

describe('preflight and showWhen rules', () => {
  function ruledNode(): LabelNodeShape {
    const node = campaignNode();
    node.data.elements.push({
      id: 'burst',
      type: 'shape',
      shape: 'starburst',
      fill: '#e11d48',
      frame: { xMm: 85, yMm: -5, wMm: 30, hMm: 30 },
      showWhen: { when: 'onSale' },
    });
    return node;
  }
  const bounds = (report: ReturnType<typeof buildPreflightReport>) =>
    report.checks.find((check) => check.id === 'bounds')?.status;

  it('ignores an overflowing element its rule drops for the bound product', () => {
    const regular: Product = { ...product, oldPrice: undefined };
    const report = buildPreflightReport({
      nodes: [ruledNode()],
      products: { [regular.id]: regular },
      settings,
    });
    expect(bounds(report)).toBe('pass');
  });

  it('still checks the element when the product meets the rule', () => {
    const report = buildPreflightReport({
      nodes: [ruledNode()],
      products: { [product.id]: product },
      settings,
    });
    expect(bounds(report)).toBe('warning');
  });

  it('does not ask for a photo in an image slot its rule drops', () => {
    const node = campaignNode();
    node.data.elements[0] = {
      ...node.data.elements[0]!,
      showWhen: { when: 'has', field: 'brand' },
    };
    const photoless: Product = { ...product, imageSrc: undefined };
    const report = buildPreflightReport({
      nodes: [node],
      products: { [photoless.id]: photoless },
      settings,
    });
    expect(report.checks.find((check) => check.id === 'photos')?.status).toBe('pass');
  });

  it('does not block export on a code its rule drops for the bound product', () => {
    const code = (showWhen?: LabelElement['showWhen']): LabelNodeShape => {
      const node = campaignNode();
      node.data.elements = [
        {
          id: 'code',
          type: 'barcode',
          frame: { xMm: 5, yMm: 75, wMm: 40, hMm: 14 },
          symbology: 'EAN13',
          source: 'barcode',
          showText: true,
          quietZone: true,
          color: '#000000',
          background: '#ffffff',
          ...(showWhen ? { showWhen } : {}),
        },
      ];
      return node;
    };
    const status = (node: LabelNodeShape) =>
      buildPreflightReport({
        nodes: [node],
        products: { [product.id]: product },
        settings,
      }).checks.find((check) => check.id === 'codes')?.status;

    expect(status(code())).toBe('error');
    const ruled = code({ when: 'has', field: 'barcode' });
    expect(status(ruled)).toBe('pass');
    expect(unprintableCodeCount(ruled.data, product, settings)).toBe(0);
  });

  it('does not ask for unit-price data a rule-hidden line would print', () => {
    const unitSettings = { ...settings, showUnitPrice: true };
    const unitLine = (showWhen?: LabelElement['showWhen']): LabelNodeShape => {
      const node = campaignNode();
      const price = node.data.elements[1] as Extract<LabelElement, { type: 'price' }>;
      node.data.elements = [
        {
          ...price,
          id: 'unit',
          field: 'unitPrice',
          ...(showWhen ? { showWhen } : {}),
        },
      ];
      return node;
    };
    const status = (node: LabelNodeShape) =>
      buildPreflightReport({
        nodes: [node],
        products: { [product.id]: product },
        settings: unitSettings,
      }).checks.find((check) => check.id === 'unit-price')?.status;

    expect(status(unitLine())).toBe('warning');
    expect(status(unitLine({ when: 'has', field: 'unitPrice' }))).toBe('pass');
  });
});

const codeStyle = {
  color: '#000000',
  background: '#ffffff',
} as const;

function codesNode(elements: LabelNodeShape['data']['elements']) {
  const node = campaignNode();
  node.data.elements = elements;
  return node;
}

describe('barcode and QR preflight', () => {
  const barcode = (patch: Record<string, unknown> = {}) =>
    ({
      id: 'barcode',
      type: 'barcode',
      frame: { xMm: 5, yMm: 75, wMm: 40, hMm: 14 },
      symbology: 'EAN13',
      source: 'barcode',
      showText: true,
      quietZone: true,
      ...codeStyle,
      ...patch,
    }) as LabelNodeShape['data']['elements'][number];
  const qr = (patch: Record<string, unknown> = {}) =>
    ({
      id: 'qr',
      type: 'qrcode',
      frame: { xMm: 60, yMm: 60, wMm: 20, hMm: 20 },
      source: 'literal',
      literal: 'https://example.com',
      ecLevel: 'M',
      margin: 4,
      ...codeStyle,
      ...patch,
    }) as LabelNodeShape['data']['elements'][number];
  const codesCheck = (node: LabelNodeShape, bound: Product | null) =>
    buildPreflightReport({
      nodes: [node],
      products: bound ? { [bound.id]: bound } : {},
      settings,
    });

  it('blocks export when a bound barcode has a wrong check digit', () => {
    const report = codesCheck(codesNode([barcode()]), {
      ...product,
      barcode: '4006381333930',
    });
    expect(report.ready).toBe(false);
    expect(report.checks.find((check) => check.id === 'codes')).toMatchObject({
      status: 'error',
      count: 1,
    });
  });

  it('blocks export when literal codes are left empty', () => {
    const node = codesNode([barcode({ source: 'literal', literal: '' }), qr({ literal: '' })]);
    expect(unprintableCodeCount(node.data, product, settings)).toBe(2);
    const report = codesCheck(node, product);
    expect(report.ready).toBe(false);
    expect(report.checks.find((check) => check.id === 'codes')?.status).toBe('error');
  });

  it('passes valid codes and leaves unbound designs to the products check', () => {
    const valid = codesNode([barcode(), qr()]);
    expect(
      codesCheck(valid, { ...product, barcode: '4006381333931' }).checks.find(
        (check) => check.id === 'codes',
      )?.status,
    ).toBe('pass');

    const unbound = codesNode([barcode()]);
    unbound.data.productId = null;
    const report = codesCheck(unbound, null);
    expect(report.checks.find((check) => check.id === 'codes')?.status).toBe('pass');
    expect(report.checks.find((check) => check.id === 'products')?.status).toBe('error');
  });

  it('ignores hidden codes', () => {
    const node = codesNode([barcode({ source: 'literal', literal: '', hidden: true })]);
    expect(unprintableCodeCount(node.data, product, settings)).toBe(0);
  });
});

describe('store and trim preflight', () => {
  const text = (patch: Record<string, unknown>) =>
    ({
      id: 'text',
      type: 'text',
      frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 10 },
      content: '',
      style: {
        fontToken: 'inter',
        sizePt: 12,
        weight: 400,
        color: '#111111',
        align: 'left',
        valign: 'middle',
        lineHeight: 1.2,
      },
      ...patch,
    }) as LabelNodeShape['data']['elements'][number];

  it('does not ask for a store name when the store text is hidden', () => {
    const node = codesNode([text({ content: '{store}', hidden: true })]);
    const report = buildPreflightReport({
      nodes: [node],
      products: { [product.id]: product },
      settings: { ...settings, storeName: '' },
    });
    expect(report.checks.find((check) => check.id === 'store')?.status).toBe('pass');
  });

  const boundsStatus = (
    frame: { xMm: number; yMm: number; wMm: number; hMm: number },
    rotationDeg: number,
  ) => {
    const node = codesNode([
      {
        id: 'bar',
        type: 'shape',
        shape: 'rect',
        fill: '#ff0000',
        frame: { ...frame, rotationDeg },
      },
    ]);
    node.data.size = { widthMm: 80, heightMm: 50, sizeId: null };
    return buildPreflightReport({
      nodes: [node],
      products: { [product.id]: product },
      settings,
    }).checks.find((check) => check.id === 'bounds')?.status;
  };

  it('measures rotated elements by the area they cover', () => {
    expect(boundsStatus({ xMm: 0, yMm: 20, wMm: 80, hMm: 4 }, 0)).toBe('pass');
    expect(boundsStatus({ xMm: 0, yMm: 20, wMm: 80, hMm: 4 }, 45)).toBe('warning');
    expect(boundsStatus({ xMm: -10, yMm: 20, wMm: 50, hMm: 10 }, 90)).toBe('pass');
  });

  const shapeBounds = (
    element: Record<string, unknown>,
    frame: { xMm: number; yMm: number; wMm: number; hMm: number },
    rotationDeg: number,
  ) => {
    const node = codesNode([
      {
        id: 'shape',
        type: 'shape',
        fill: '#ff0000',
        ...element,
        frame: { ...frame, rotationDeg },
      } as LabelNodeShape['data']['elements'][number],
    ]);
    node.data.size = { widthMm: 80, heightMm: 50, sizeId: null };
    return buildPreflightReport({
      nodes: [node],
      products: { [product.id]: product },
      settings,
    }).checks.find((check) => check.id === 'bounds')?.status;
  };

  it('measures rotated shapes by the outline they draw, not their frame', () => {
    const tip = [
      { x: 0.5, y: 0.3 },
      { x: 0.7, y: 0.7 },
      { x: 0.3, y: 0.7 },
    ];
    const pathShape = { shape: 'path', vertices: tip };
    const nearTop = { xMm: 30, yMm: -1, wMm: 20, hMm: 20 };
    expect(shapeBounds(pathShape, nearTop, 30)).toBe('pass');
    expect(shapeBounds({ shape: 'rect' }, nearTop, 30)).toBe('warning');
    expect(shapeBounds(pathShape, { ...nearTop, yMm: -7 }, 30)).toBe('warning');

    const circle = { shape: 'ellipse' };
    const corner = { xMm: 0, yMm: 0, wMm: 20, hMm: 20 };
    expect(shapeBounds(circle, corner, 45)).toBe('pass');
    expect(shapeBounds({ shape: 'rect' }, corner, 45)).toBe('warning');
    const wide = { xMm: -4, yMm: 20, wMm: 40, hMm: 10 };
    expect(shapeBounds(circle, wide, 45)).toBe('pass');
    expect(shapeBounds({ shape: 'rect' }, wide, 45)).toBe('warning');
    expect(shapeBounds(circle, { ...wide, xMm: -6 }, 45)).toBe('warning');

    expect(shapeBounds({ shape: 'starburst', points: 5 }, corner, 36)).toBe('pass');
    expect(shapeBounds({ shape: 'triangle' }, corner, 180)).toBe('pass');
    expect(shapeBounds({ shape: 'ribbon' }, corner, 10)).toBe('warning');
  });

  it('passes the rotated brush and ray artwork of the promo templates as built', () => {
    const ids = ['promo-wholesale-gold', 'promo-spice-split'];
    const templates = TEMPLATES.filter((template) => ids.includes(template.id));
    expect(templates.map((template) => template.id).sort()).toEqual([...ids].sort());
    for (const template of templates) {
      const size = getLabelSize(template.defaultSizeId);
      if (!size) throw new Error(template.defaultSizeId);
      for (const theme of template.themes) {
        const node = campaignNode();
        node.data = instantiateTemplate({
          template,
          themeId: theme.id,
          size: {
            widthMm: size.widthMm,
            heightMm: size.heightMm,
            sizeId: size.id,
          },
        });
        const bounds = buildPreflightReport({
          nodes: [node],
          products: {},
          settings,
        }).checks.find((check) => check.id === 'bounds');
        expect(bounds, `${template.id}:${theme.id}`).toMatchObject({
          status: 'pass',
        });
      }
    }
  });

  it('points a missing store name at the Brand kit and the text that prints it', () => {
    const node = codesNode([
      text({ id: 'plain', content: 'Fresh' }),
      text({ id: 'store', content: '{store} deals' }),
      text({ id: 'again', content: '{store}' }),
    ]);
    const storeCheck = (storeName: string) =>
      buildPreflightReport({
        nodes: [node],
        products: { [product.id]: product },
        settings: { ...settings, storeName },
      }).checks.find((check) => check.id === 'store');
    expect(storeCheck('')?.targets).toEqual([
      { kind: 'brand' },
      { kind: 'design', nodeId: node.id, elementId: 'store' },
    ]);
    expect(storeCheck('Market')).toMatchObject({ status: 'pass', targets: [] });
  });
});

const TODAY = '2026-09-15';

const textStyle: TextStyle = {
  fontToken: 'inter',
  sizePt: 12,
  weight: 400,
  color: '#111111',
  align: 'left',
  valign: 'middle',
  lineHeight: 1.2,
};

const priceStyle: PriceStyle = {
  ...textStyle,
  fontToken: 'archivo',
  sizePt: 20,
  weight: 700,
  currencyDisplay: 'symbol',
  currencyPosition: 'before',
  centsStyle: 'inline',
  centsScale: 0.5,
};

function textEl(
  id: string,
  content: string,
  patch: Partial<LabelElement> & { style?: Partial<TextStyle> | undefined } = {},
): LabelElement {
  const { style, ...rest } = patch;
  return {
    id,
    type: 'text',
    frame: { xMm: 5, yMm: 5, wMm: 60, hMm: 10 },
    content,
    style: { ...textStyle, ...style },
    ...rest,
  } as LabelElement;
}

function priceEl(
  id: string,
  field: Extract<LabelElement, { type: 'price' }>['field'],
  style: Partial<PriceStyle> = {},
  patch: Partial<LabelElement> = {},
): LabelElement {
  return {
    id,
    type: 'price',
    frame: { xMm: 5, yMm: 50, wMm: 60, hMm: 20 },
    field,
    style: { ...priceStyle, ...style },
    ...patch,
  } as LabelElement;
}

function barcodeEl(patch: Record<string, unknown> = {}): LabelElement {
  return {
    id: 'barcode',
    type: 'barcode',
    frame: { xMm: 5, yMm: 75, wMm: 40, hMm: 14 },
    symbology: 'EAN13',
    source: 'barcode',
    showText: true,
    quietZone: true,
    color: '#000000',
    background: '#ffffff',
    ...patch,
  } as LabelElement;
}

function design(id: string, productId: string | null, elements: LabelElement[]): LabelNodeShape {
  const node = campaignNode();
  node.id = id;
  node.data.name = `Design ${id}`;
  node.data.productId = productId;
  node.data.elements = elements;
  return node;
}

const item = (id: string, patch: Partial<Product> = {}): Product => ({
  id,
  name: `Product ${id}`,
  price: 1000,
  ...patch,
});

function run(
  nodes: LabelNodeShape[],
  items: Product[],
  extra: Partial<Omit<PreflightInput, 'nodes' | 'products'>> = {},
) {
  const report = buildPreflightReport({
    nodes,
    products: Object.fromEntries(items.map((entry) => [entry.id, entry])),
    today: TODAY,
    ...extra,
    settings: { ...settings, ...extra.settings },
  });
  const check = (id: string) => {
    const found = report.checks.find((entry) => entry.id === id);
    if (!found) throw new Error(`No ${id} check`);
    return found;
  };
  return { report, check };
}

describe('product data preflight', () => {
  it('blocks a printed price of zero or less and points at the product', () => {
    const { report, check } = run(
      [
        design('a', 'zero', [priceEl('price', 'price')]),
        design('b', 'negative', [textEl('line', 'Now {price}')]),
        design('c', 'fine', [priceEl('price', 'price')]),
      ],
      [item('zero', { price: 0 }), item('negative', { price: -5 }), item('fine')],
    );
    expect(report.ready).toBe(false);
    expect(check('prices')).toMatchObject({
      status: 'error',
      count: 2,
      detail: '2 products would print a price of zero or less.',
      targets: [
        { kind: 'product', productId: 'zero' },
        { kind: 'product', productId: 'negative' },
      ],
    });
  });

  it('counts a charm ending that rounds a price down to zero', () => {
    const { check } = run(
      [design('a', 'p', [priceEl('price', 'price')])],
      [item('p', { price: 50 })],
      { settings: { ...settings, charmEnding: '0.00' } },
    );
    expect(check('prices').status).toBe('error');
  });

  it('ignores zero prices that never print', () => {
    const { check } = run(
      [
        design('name-only', 'p', [textEl('name', '{name}')]),
        design('deal', 'deal', [priceEl('deal', 'multiBuyPrice')]),
        design('hidden', 'q', [priceEl('price', 'price', {}, { hidden: true })]),
      ],
      [
        item('p', { price: 0 }),
        item('deal', { price: 0, multiBuy: { qty: 2, price: 1500 } }),
        item('q', { price: 0 }),
      ],
    );
    expect(check('prices')).toMatchObject({ status: 'pass', targets: [] });
  });

  it('counts VAT splits of a zero price only once a VAT rate is set', () => {
    const nodes = [
      design('a', 'p', [priceEl('net', 'priceExVat')]),
      design('b', 'q', [textEl('line', 'VAT {vatAmount}')]),
    ];
    const items = [item('p', { price: 0 }), item('q', { price: 0 })];
    expect(run(nodes, items).check('prices')).toMatchObject({
      status: 'pass',
    });
    expect(
      run(nodes, items, { settings: { ...settings, vatRate: 15 } }).check('prices'),
    ).toMatchObject({
      status: 'error',
      targets: [
        { kind: 'product', productId: 'p' },
        { kind: 'product', productId: 'q' },
      ],
    });
  });

  it('points the was-price check at each product once', () => {
    const flat = item('p', { oldPrice: 1000 });
    const { check } = run(
      [
        design('a', 'p', [priceEl('price', 'price')]),
        design('b', 'p', [priceEl('price', 'price')]),
      ],
      [flat],
    );
    expect(check('pricing')).toMatchObject({
      status: 'warning',
      count: 1,
      targets: [{ kind: 'product', productId: 'p' }],
    });
  });

  it('blocks offers whose end date has passed', () => {
    const { report, check } = run(
      [design('a', 'p', [priceEl('price', 'price')])],
      [item('p', { oldPrice: 1500, validUntil: '2026-09-14' })],
    );
    expect(report.ready).toBe(false);
    expect(check('expired')).toMatchObject({
      status: 'error',
      count: 1,
      targets: [{ kind: 'product', productId: 'p' }],
    });
  });

  it('keeps offers ending today, free-text dates and untagged products', () => {
    const { check } = run(
      [
        design('a', 'today', [priceEl('price', 'price')]),
        design('b', 'text', [priceEl('price', 'price')]),
      ],
      [
        item('today', { validUntil: TODAY }),
        item('text', { validUntil: '31 Aug' }),
        item('untagged', { validUntil: '2020-01-01' }),
      ],
    );
    expect(check('expired').status).toBe('pass');
  });

  it('compares end dates with the real today unless one is given', () => {
    const nodes = [design('a', 'p', [priceEl('price', 'price')])];
    const status = (validUntil: string) =>
      buildPreflightReport({
        nodes,
        products: { p: item('p', { validUntil }) },
        settings,
      }).checks.find((check) => check.id === 'expired')?.status;
    expect(status('2000-01-01')).toBe('error');
    expect(status('2999-12-31')).toBe('pass');
  });

  it('flags a wrong barcode check digit as an error when it prints', () => {
    const bad = item('p', { barcode: '4006381333930' });
    const printed = run([design('a', 'p', [barcodeEl()])], [bad]);
    expect(printed.check('barcodes')).toMatchObject({
      status: 'error',
      count: 1,
      targets: [{ kind: 'product', productId: 'p' }],
    });

    const unprinted = run([design('a', 'p', [textEl('name', '{name}')])], [bad]);
    expect(unprinted.check('barcodes').status).toBe('warning');
  });

  it('validates product barcodes against the symbology that prints them', () => {
    const twelve = item('p', { barcode: '400638133393' });
    expect(run([design('a', 'p', [barcodeEl()])], [twelve]).check('barcodes').status).toBe('pass');
    expect(
      run([design('a', 'p', [barcodeEl({ symbology: 'UPC' })])], [twelve]).check('barcodes').status,
    ).toBe('error');
    expect(
      run(
        [design('a', 'p', [barcodeEl({ symbology: 'CODE128' })])],
        [item('p', { barcode: '4006381333930' })],
      ).check('barcodes').status,
    ).toBe('warning');
  });

  it('only blocks export when a GTIN barcode scans the wrong check digit', () => {
    const twelve = item('p', { barcode: '400638133393' });
    const textOnly = run([design('a', 'p', [textEl('code', '{barcode}')])], [twelve]);
    expect(textOnly.check('barcodes').status).toBe('warning');
    expect(textOnly.report.ready).toBe(true);

    const qrOnly = run(
      [
        design('a', 'p', [
          {
            id: 'qr',
            type: 'qrcode',
            frame: { xMm: 5, yMm: 75, wMm: 14, hMm: 14 },
            source: 'barcode',
            ecLevel: 'M',
            margin: 1,
            color: '#000000',
            background: '#ffffff',
          } as LabelElement,
        ]),
      ],
      [twelve],
    );
    expect(qrOnly.check('barcodes').status).toBe('warning');
    expect(qrOnly.report.ready).toBe(true);

    const hidden = run(
      [design('a', 'p', [barcodeEl({ symbology: 'UPC', hidden: true })])],
      [twelve],
    );
    expect(hidden.check('barcodes').status).toBe('warning');
  });

  it('passes valid GTINs, internal codes and untagged products', () => {
    const { check } = run(
      [
        design('a', 'gtin', [barcodeEl()]),
        design('b', 'internal', [barcodeEl({ symbology: 'CODE128' })]),
      ],
      [
        item('gtin', { barcode: '4006381333931' }),
        item('internal', { barcode: 'ABC-123' }),
        item('loose', { barcode: '4006381333930' }),
      ],
    );
    expect(check('barcodes').status).toBe('pass');
  });

  it('warns when products share a barcode or SKU', () => {
    const { check } = run(
      [design('a', 'one', [priceEl('price', 'price')])],
      [
        item('one', { barcode: '4006381333931', sku: 'RICE-1' }),
        item('two', { barcode: '4006 3813-33931' }),
        item('three', { sku: ' rice-1 ' }),
        item('four', { barcode: '6221031492105', sku: 'OIL-2' }),
      ],
    );
    expect(check('duplicates')).toMatchObject({
      status: 'warning',
      count: 3,
      detail: '1 barcode and 1 SKU are each used by more than one product.',
      targets: [
        { kind: 'product', productId: 'one' },
        { kind: 'product', productId: 'two' },
        { kind: 'product', productId: 'three' },
      ],
    });
  });

  it('orders product targets like the product list', () => {
    const { check } = run([], [item('a', { sku: 'X' }), item('b', { sku: 'X' })], {
      productOrder: ['b', 'a'],
    });
    expect(check('duplicates')).toMatchObject({
      detail: '1 SKU is used by more than one product.',
      targets: [
        { kind: 'product', productId: 'b' },
        { kind: 'product', productId: 'a' },
      ],
    });
  });

  it('does not treat blank barcodes and SKUs as duplicates', () => {
    const { check } = run(
      [],
      [item('a', { barcode: '', sku: ' ' }), item('b', { barcode: ' ', sku: '' }), item('c')],
    );
    expect(check('duplicates').status).toBe('pass');
  });

  it('warns when a unit-price line has no pack quantity or matching unit', () => {
    const unitSettings = { ...settings, showUnitPrice: true };
    const { check } = run(
      [
        design('a', 'bare', [priceEl('unit', 'unitPrice')]),
        design('b', 'piece', [textEl('unit', '{unitPrice}')]),
        design('c', 'rice', [priceEl('unit', 'unitPrice')]),
      ],
      [
        item('bare'),
        item('piece', { packQty: 6, unit: 'pc' }),
        item('rice', { packQty: 500, unit: 'g' }),
      ],
      { settings: unitSettings },
    );
    expect(check('unit-price')).toMatchObject({
      status: 'warning',
      count: 2,
      detail:
        '2 products cannot show a price per kg: 1 product is sold by the piece, ' +
        'which no basis covers — take the unit price off that tag; ' +
        '1 product needs a pack quantity and a matching unit.',
      targets: [
        { kind: 'product', productId: 'bare' },
        { kind: 'product', productId: 'piece' },
      ],
    });
  });

  it('sends a product the basis cannot convert to the basis, not its fields', () => {
    const { check } = run(
      [
        design('a', 'oil', [priceEl('unit', 'unitPrice')]),
        design('b', 'pepsi', [textEl('unit', '{unitPrice}')]),
      ],
      [item('oil', { packQty: 1.8, unit: 'l' }), item('pepsi', { packQty: 1500, unit: 'ml' })],
      { settings: { ...settings, showUnitPrice: true } },
    );
    expect(check('unit-price')).toMatchObject({
      status: 'warning',
      count: 2,
      detail:
        '2 products cannot show a price per kg: they are sold by volume — ' +
        'switch Unit price basis to Per litre.',
    });
  });

  it('keeps the advice per cause when the reasons differ', () => {
    const { check } = run(
      [
        design('a', 'oil', [priceEl('unit', 'unitPrice')]),
        design('b', 'rice', [priceEl('unit', 'unitPrice')]),
        design('c', 'bare', [priceEl('unit', 'unitPrice')]),
      ],
      [
        item('oil', { packQty: 1, unit: 'l' }),
        item('rice', { packQty: 500, unit: 'g' }),
        item('bare'),
      ],
      { settings: { ...settings, showUnitPrice: true, unitPriceBasis: 'l' } },
    );
    expect(check('unit-price')).toMatchObject({
      status: 'warning',
      count: 2,
      detail:
        '2 products cannot show a price per litre: 1 product is sold by weight — ' +
        'switch Unit price basis to Per kg; ' +
        '1 product needs a pack quantity and a matching unit.',
    });
  });

  it('skips unit prices that are switched off or not on the design', () => {
    const bare = item('bare');
    expect(
      run([design('a', 'bare', [priceEl('unit', 'unitPrice')])], [bare], {
        settings: { ...settings, showUnitPrice: false },
      }).check('unit-price').status,
    ).toBe('pass');
    expect(
      run([design('a', 'bare', [priceEl('price', 'price')])], [bare], {
        settings: { ...settings, showUnitPrice: true },
      }).check('unit-price').status,
    ).toBe('pass');
  });

  it('warns about products without a tag once the campaign binds tags', () => {
    const { report, check } = run(
      [design('a', 'tagged', [priceEl('price', 'price')])],
      [item('tagged'), item('loose')],
    );
    expect(check('untagged')).toMatchObject({
      status: 'warning',
      count: 1,
      detail: '1 product has no tag on the canvas.',
      targets: [{ kind: 'product', productId: 'loose' }],
    });
    expect(report.score).toBe(98);
  });

  it('does not flag untagged products in a project with no bound designs', () => {
    const { check } = run(
      [design('a', null, [textEl('title', 'Weekend sale')])],
      [item('a'), item('b')],
    );
    expect(check('untagged')).toMatchObject({
      status: 'pass',
      detail: 'No design is bound to a product yet.',
    });
  });
});

describe('Arabic readiness preflight', () => {
  const arabicPrice = (id: string, style: Partial<PriceStyle> = {}, field: PriceField = 'price') =>
    priceEl(id, field, {
      fontToken: 'cairo',
      arabicNumerals: true,
      currencyPosition: 'after',
      rtl: true,
      ...style,
    });
  const egp = { ...settings, currency: 'EGP' as const, locale: 'ar-EG' };

  it('warns when {nameAr} falls back to the English name', () => {
    const { check } = run(
      [design('a', 'p', [textEl('ar', '{nameAr}', { style: { fontToken: 'cairo' } })])],
      [item('p', { name: 'Coffee' })],
    );
    expect(check('arabic-names')).toMatchObject({
      status: 'warning',
      count: 1,
      targets: [{ kind: 'product', productId: 'p' }],
    });
  });

  it('accepts Arabic names, Arabic product names and designs without {nameAr}', () => {
    const { check } = run(
      [
        design('a', 'filled', [textEl('ar', '{nameAr}')]),
        design('b', 'arabic', [textEl('ar', '{nameAr}')]),
        design('c', 'english', [textEl('name', '{name}')]),
        design('d', 'hidden', [textEl('ar', '{nameAr}', { hidden: true })]),
      ],
      [
        item('filled', { name: 'Coffee', nameAr: 'قهوة' }),
        item('arabic', { name: 'قهوة' }),
        item('english', { name: 'Coffee' }),
        item('hidden', { name: 'Tea' }),
      ],
    );
    expect(check('arabic-names').status).toBe('pass');
  });

  it('warns when one design mixes Western and Eastern digits', () => {
    const { check } = run(
      [design('a', 'p', [arabicPrice('now'), priceEl('was', 'oldPrice')])],
      [item('p', { oldPrice: 1500 })],
      { settings: egp },
    );
    expect(check('mixed-digits')).toMatchObject({
      status: 'warning',
      count: 1,
      detail: '1 design mixes Western (123) and Eastern Arabic (١٢٣) digits.',
      targets: [{ kind: 'design', nodeId: 'a', elementId: 'was' }],
    });
  });

  it('points at the element that uses the less common digits', () => {
    const { check } = run(
      [
        design('a', 'p', [
          textEl('pack', '{packQty} {unit}'),
          arabicPrice('now'),
          arabicPrice('was', { strikethrough: true }),
        ]),
      ],
      [item('p', { packQty: 500, unit: 'g' })],
      { settings: egp },
    );
    expect(check('mixed-digits').targets).toEqual([
      { kind: 'design', nodeId: 'a', elementId: 'pack' },
    ]);
  });

  it('does not count barcode digits, hidden text or single-system designs', () => {
    const { check } = run(
      [
        design('codes', 'p', [
          arabicPrice('now'),
          textEl('digits', '{barcode} · {sku}'),
          barcodeEl(),
        ]),
        design('hidden', 'p', [
          arabicPrice('now'),
          priceEl('was', 'oldPrice', {}, { hidden: true }),
        ]),
        design('arabic', 'p', [
          arabicPrice('now'),
          textEl('pack', 'العبوة {packQty} جم', {
            style: { fontToken: 'cairo' },
          }),
        ]),
        design('english', 'p', [priceEl('now', 'price'), textEl('pack', '{packQty} g')]),
      ],
      [
        item('p', {
          oldPrice: 1500,
          packQty: 500,
          barcode: '4006381333931',
          sku: 'SKU-1',
        }),
      ],
      { settings: egp },
    );
    expect(check('mixed-digits')).toMatchObject({
      status: 'pass',
      targets: [],
    });
  });

  it('does not count code digits that carry token modifiers', () => {
    const { check } = run(
      [
        design('codes', 'p', [
          arabicPrice('now'),
          textEl('digits', '{barcode|prefix:# } · {sku|upper}'),
        ]),
      ],
      [item('p', { barcode: '4006381333931', sku: 'sku-1' })],
      { settings: egp },
    );
    expect(check('mixed-digits')).toMatchObject({
      status: 'pass',
      targets: [],
    });
  });

  it('does not count digits the renderer always prints in one style', () => {
    const perGram = {
      ...egp,
      showUnitPrice: true,
      unitPriceBasis: '100g' as const,
    };
    const { check } = run(
      [
        design('unit', 'p', [arabicPrice('u', { centsStyle: 'inline' }, 'unitPrice')]),
        design('pack', 'p', [arabicPrice('pp', {}, 'pricePerPack')]),
        design('offer', 'p', [
          arabicPrice('now'),
          textEl('until', '{unitPrice} حتى {validUntil}', {
            style: { fontToken: 'cairo' },
          }),
        ]),
      ],
      [
        item('p', {
          price: 1250,
          packQty: 500,
          unit: 'g',
          validUntil: '2026-09-30',
        }),
      ],
      { settings: perGram },
    );
    expect(check('mixed-digits')).toMatchObject({
      status: 'pass',
      targets: [],
    });
  });

  it('points past an element that mixes digits within itself when another prints only the odd style', () => {
    const { check } = run(
      [
        design('a', 'p', [
          textEl('both', '{packQty} × 2', {
            style: { fontToken: 'cairo', rtl: true },
          }),
          textEl('english', 'Pack of 2'),
          arabicPrice('now'),
          arabicPrice('was', { strikethrough: true }),
        ]),
      ],
      [item('p', { packQty: 6 })],
      { settings: egp },
    );
    expect(check('mixed-digits').targets).toEqual([
      { kind: 'design', nodeId: 'a', elementId: 'english' },
    ]);
  });

  it('warns when Arabic text is set in a Latin-only font', () => {
    const { check } = run(
      [
        design('literal', null, [textEl('latin', 'Fresh'), textEl('ar', 'طازج')]),
        design('price', 'p', [arabicPrice('now', { fontToken: 'archivo' })]),
        design('fine', 'p', [
          textEl('ar', 'طازج', { style: { fontToken: 'cairo' } }),
          arabicPrice('now'),
        ]),
      ],
      [item('p')],
      { settings: egp },
    );
    expect(check('arabic-font')).toMatchObject({
      status: 'warning',
      count: 2,
      detail: '2 designs set Arabic text in a Latin-only font, so it prints in Cairo instead.',
      targets: [
        { kind: 'design', nodeId: 'literal', elementId: 'ar' },
        { kind: 'design', nodeId: 'price', elementId: 'now' },
      ],
    });
  });

  it('judges the printed text, not the token, for the font check', () => {
    const { check } = run(
      [
        design('fallback', 'english', [textEl('ar', '{nameAr}')]),
        design('hidden', null, [textEl('ar', 'طازج', { hidden: true })]),
        design('bound', 'arabic', [textEl('name', '{nameAr}')]),
      ],
      [item('english', { name: 'Coffee' }), item('arabic', { nameAr: 'قهوة' })],
    );
    expect(check('arabic-font').targets).toEqual([
      { kind: 'design', nodeId: 'bound', elementId: 'name' },
    ]);
  });

  it('scores a complete bilingual campaign 100', () => {
    const { report } = run(
      [
        design('a', 'p', [
          textEl('name', '{name}'),
          textEl('ar', '{nameAr}', {
            style: { fontToken: 'cairo', rtl: true },
          }),
          arabicPrice('now'),
          arabicPrice('was', { strikethrough: true }),
        ]),
      ],
      [
        item('p', {
          name: 'Coffee',
          nameAr: 'قهوة',
          oldPrice: 1500,
          validUntil: '2026-09-30',
        }),
      ],
      { settings: egp },
    );
    expect(report.checks.filter((check) => check.status !== 'pass')).toEqual([]);
    expect(report.score).toBe(100);
  });
});

describe('preflight targets and score', () => {
  it('points artwork checks at the design element to fix', () => {
    const node = design('a', null, [
      { ...barcodeEl({ source: 'literal', literal: '' }) },
      textEl('far', '{name}', { frame: { xMm: 90, yMm: 5, wMm: 40, hMm: 10 } }),
      {
        id: 'photo',
        type: 'image',
        frame: { xMm: 5, yMm: 5, wMm: 20, hMm: 20 },
        src: '',
        fit: 'cover',
      },
    ]);
    const { check } = run([node], []);
    expect(check('photos').targets).toEqual([{ kind: 'design', nodeId: 'a', elementId: 'photo' }]);
    expect(check('products').targets).toEqual([{ kind: 'design', nodeId: 'a' }]);
    expect(check('codes').targets).toEqual([{ kind: 'design', nodeId: 'a', elementId: 'barcode' }]);
    expect(check('bounds').targets).toEqual([{ kind: 'design', nodeId: 'a', elementId: 'far' }]);
  });

  it('weights advisory checks below blocking ones', () => {
    expect(preflightScore([{ id: 'prices', status: 'pass' }])).toBe(100);
    expect(preflightScore([{ id: 'prices', status: 'error' }])).toBe(82);
    expect(preflightScore([{ id: 'bounds', status: 'warning' }])).toBe(93);
    expect(preflightScore([{ id: 'barcodes', status: 'error' }])).toBe(91);
    expect(
      preflightScore([
        { id: 'arabic-font', status: 'warning' },
        { id: 'mixed-digits', status: 'warning' },
      ]),
    ).toBe(93);
    expect(preflightScore([{ id: 'untagged', status: 'warning' }])).toBe(98);
    expect(
      preflightScore(
        Array.from({ length: 8 }, (_, index) => ({
          id: `blocker-${index}`,
          status: 'error' as const,
        })),
      ),
    ).toBe(0);
  });
});
