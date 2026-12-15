import { describe, expect, it } from 'vitest';
import type { LabelElement, LabelNodeShape } from '../types';
import { createElement } from './elementFactory';
import {
  escapeRegExp,
  findInNodes,
  findPattern,
  findRanges,
  replaceInElement,
  replaceInNodes,
  replaceInText,
  searchableText,
  type FindOptions,
} from './findReplace';

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function find(query: string, patch: Partial<FindOptions> = {}): FindOptions {
  return { query, matchCase: false, wholeWord: false, ...patch };
}

function text(id: string, content: string): LabelElement {
  return { ...createElement('text', SIZE), id, content } as LabelElement;
}

function code(
  id: string,
  type: 'barcode' | 'qrcode',
  literal: string,
  source: 'literal' | 'barcode' | 'sku' = 'literal',
): LabelElement {
  return {
    ...createElement(type, SIZE),
    id,
    source,
    literal,
  } as LabelElement;
}

function design(id: string, name: string, elements: LabelElement[]): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name,
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    },
  };
}

function matched(value: string, options: FindOptions): string[] {
  return findRanges(value, options).map((range) => value.slice(range.start, range.end));
}

describe('findPattern', () => {
  it('finds nothing for an empty query', () => {
    expect(findPattern(find(''))).toBeNull();
    expect(findRanges('anything', find(''))).toEqual([]);
  });

  it('escapes every regular expression special character', () => {
    const specials = '^$.*+?()[]{}|\\/';
    expect(new RegExp(escapeRegExp(specials), 'u').test(specials)).toBe(true);
    expect(matched('Now $9.99 (x2)', find('$9.99 (x2)'))).toEqual(['$9.99 (x2)']);
    expect(matched('price 9199', find('9.99'))).toEqual([]);
    expect(matched('a.b axb', find('a.b'))).toEqual(['a.b']);
    expect(matched('[50%] off', find('[50%]'))).toEqual(['[50%]']);
    expect(matched('C:\\tags\\sale', find('\\tags\\'))).toEqual(['\\tags\\']);
    expect(matched('a|b ab', find('a|b'))).toEqual(['a|b']);
    expect(matched('1-2 day', find('1-2'))).toEqual(['1-2']);
  });

  it('ignores case by default and respects match case', () => {
    expect(matched('Sale SALE sale', find('sale'))).toEqual(['Sale', 'SALE', 'sale']);
    expect(matched('Sale SALE sale', find('Sale', { matchCase: true }))).toEqual(['Sale']);
  });

  it('matches tokens as plain text', () => {
    expect(matched('Only {price} today', find('{price}'))).toEqual(['{price}']);
    expect(matched('Only {price} today', find('price'))).toEqual(['price']);
    expect(matched('{pricePerPack}', find('{price}'))).toEqual([]);
  });
});

describe('whole word', () => {
  const whole = (query: string) => find(query, { wholeWord: true });

  it('treats punctuation and spaces as word boundaries', () => {
    expect(matched('Sale! Sale, (Sale) Sale-price Sale.', whole('sale'))).toEqual([
      'Sale',
      'Sale',
      'Sale',
      'Sale',
      'Sale',
    ]);
    expect(matched('Salesman resale Sale2 sale_x', whole('sale'))).toEqual([]);
  });

  it('only guards query edges that are word characters', () => {
    expect(matched('Save 50% now', whole('50%'))).toEqual(['50%']);
    expect(matched('150% 50%off', whole('50%'))).toEqual(['50%']);
    expect(matched('(new) renew', whole('(new)'))).toEqual(['(new)']);
    expect(matched('{price}s', whole('{price}'))).toEqual(['{price}']);
  });

  it('keeps Arabic words whole, including attached articles and harakat', () => {
    expect(matched('عرض خاص', whole('عرض'))).toEqual(['عرض']);
    expect(matched('العرض الخاص', whole('عرض'))).toEqual([]);
    expect(matched('العرض الخاص', find('عرض'))).toEqual(['عرض']);
    expect(matched('عرضٌ جديد', whole('عرض'))).toEqual([]);
    expect(matched('خصم، عرض؟ (عرض)', whole('عرض'))).toEqual(['عرض', 'عرض']);
    expect(matched('سعر ٥٠ جنيه', whole('٥٠'))).toEqual(['٥٠']);
    expect(matched('سعر ٥٠٠ جنيه', whole('٥٠'))).toEqual([]);
  });

  it('finds Arabic next to Latin text and tokens', () => {
    expect(matched('{nameAr} عرض Sale', whole('عرض'))).toEqual(['عرض']);
    expect(matched('Offerعرض', whole('عرض'))).toEqual([]);
  });
});

describe('replaceInText', () => {
  it('replaces every match and counts them', () => {
    expect(replaceInText('Sale sale SALE', find('sale'), 'Eid')).toEqual({
      text: 'Eid Eid Eid',
      count: 3,
    });
  });

  it('writes the replacement literally', () => {
    expect(replaceInText('Ramadan offer', find('Ramadan'), '$& $1 $$')).toEqual({
      text: '$& $1 $$ offer',
      count: 1,
    });
  });

  it('replaces Arabic whole words only', () => {
    expect(replaceInText('عرض رمضان والعرض', find('عرض', { wholeWord: true }), 'خصم').text).toBe(
      'خصم رمضان والعرض',
    );
  });

  it('can delete matches and turn literals into tokens', () => {
    expect(replaceInText('Only  today', find(' today'), '').text).toBe('Only ');
    expect(replaceInText('Valid until 30 Sep', find('30 Sep'), '{validUntil}').text).toBe(
      'Valid until {validUntil}',
    );
  });
});

describe('searchableText', () => {
  it('reads text content and literal code values only', () => {
    expect(searchableText(text('t', 'Hello'))).toEqual({
      field: 'content',
      text: 'Hello',
    });
    expect(searchableText(code('q', 'qrcode', 'https://a.test'))).toEqual({
      field: 'literal',
      text: 'https://a.test',
    });
    expect(searchableText(code('b', 'barcode', '6221234567890', 'barcode'))).toBeNull();
    expect(searchableText(createElement('price', SIZE))).toBeNull();
    expect(searchableText(createElement('shape', SIZE))).toBeNull();
  });
});

describe('findInNodes', () => {
  const nodes = [
    design('a', 'Ramadan shelf', [
      text('a1', 'Ramadan Kareem'),
      createElement('price', SIZE),
      text('a2', 'ramadan ramadan {name}'),
    ]),
    design('b', '  ', [text('b1', 'No match here')]),
    design('c', 'Poster', [
      code('c1', 'qrcode', 'https://shop.test/ramadan'),
      code('c2', 'barcode', 'ramadan', 'sku'),
    ]),
  ];

  it('groups counts by design in document order', () => {
    const result = findInNodes(nodes, find('ramadan'));
    expect(result.total).toBe(4);
    expect(result.elementCount).toBe(3);
    expect(result.designs.map((entry) => [entry.nodeId, entry.designName, entry.count])).toEqual([
      ['a', 'Ramadan shelf', 3],
      ['c', 'Poster', 1],
    ]);
    expect(result.designs[0]!.hits.map((hit) => [hit.elementId, hit.ranges.length])).toEqual([
      ['a1', 1],
      ['a2', 2],
    ]);
    expect(result.designs[1]!.hits[0]).toMatchObject({
      field: 'literal',
      text: 'https://shop.test/ramadan',
    });
  });

  it('names untitled designs', () => {
    const result = findInNodes(nodes, find('match'));
    expect(result.designs[0]!.designName).toBe('Untitled design');
  });

  it('limits the search to the target designs and elements', () => {
    expect(findInNodes(nodes, find('ramadan'), { nodeIds: ['c'] }).total).toBe(1);
    expect(findInNodes(nodes, find('ramadan'), { nodeIds: [] }).total).toBe(0);
    expect(
      findInNodes(nodes, find('ramadan'), {
        nodeIds: ['a'],
        elementIds: ['a2'],
      }).total,
    ).toBe(2);
  });

  it('counts matches that fall inside tokens', () => {
    const result = findInNodes(nodes, find('name'));
    expect(result.total).toBe(1);
    expect(result.tokenMatches).toBe(1);
    expect(findInNodes(nodes, find('Kareem')).tokenMatches).toBe(0);
  });

  it('counts matches inside piped tokens and project variables', () => {
    const piped = [
      design('p', 'Piped', [text('p1', '{name|upper} {store_2} {price|prefix:Now }')]),
    ];
    expect(findInNodes(piped, find('upper')).tokenMatches).toBe(1);
    expect(findInNodes(piped, find('store_2')).tokenMatches).toBe(1);
    expect(findInNodes(piped, find('Now')).tokenMatches).toBe(1);
    expect(findInNodes(piped, find('{')).tokenMatches).toBe(3);
  });

  it('lists locked elements but counts their matches apart', () => {
    const locked = [
      design('l', 'Locked', [
        { ...text('l1', 'ramadan {name}'), locked: true } as LabelElement,
        text('l2', 'Ramadan'),
      ]),
    ];
    const result = findInNodes(locked, find('ramadan'));
    expect(result.total).toBe(2);
    expect(result.elementCount).toBe(2);
    expect(result.lockedMatches).toBe(1);
    expect(result.designs[0]!.hits.map((hit) => hit.locked)).toEqual([true, false]);
    expect(findInNodes(locked, find('name')).tokenMatches).toBe(0);
    expect(findInNodes(nodes, find('ramadan')).lockedMatches).toBe(0);
  });
});

describe('replaceInNodes', () => {
  const nodes = [
    design('a', 'One', [text('a1', 'Ramadan offer'), text('a2', 'Other')]),
    design('b', 'Two', [
      code('b1', 'qrcode', 'https://x.test/ramadan'),
      code('b2', 'barcode', 'ramadan', 'barcode'),
    ]),
  ];

  it('rewrites content and literals and keeps untouched identities', () => {
    const result = replaceInNodes(nodes, find('ramadan'), 'Eid');
    expect(result.replaced).toBe(2);
    expect(result.elements).toBe(2);
    const [a, b] = result.nodes;
    expect(a).not.toBe(nodes[0]);
    expect(a!.data.elements[0]).toMatchObject({ content: 'Eid offer' });
    expect(a!.data.elements[1]).toBe(nodes[0]!.data.elements[1]);
    expect(b!.data.elements[0]).toMatchObject({ literal: 'https://x.test/Eid' });
    expect(b!.data.elements[1]).toBe(nodes[1]!.data.elements[1]);
  });

  it('returns the same nodes when nothing changes', () => {
    const none = replaceInNodes(nodes, find('zzz'), 'Eid');
    expect(none.replaced).toBe(0);
    none.nodes.forEach((node, index) => expect(node).toBe(nodes[index]));
    const same = replaceInNodes(nodes, find('Ramadan', { matchCase: true }), 'Ramadan');
    expect(same.replaced).toBe(0);
    expect(same.nodes[0]).toBe(nodes[0]);
  });

  it('leaves locked elements unchanged, even when targeted', () => {
    const locked = { ...text('l1', 'Ramadan'), locked: true } as LabelElement;
    const input = [design('l', 'Locked', [locked, text('l2', 'Ramadan')])];
    const result = replaceInNodes(input, find('ramadan'), 'Eid');
    expect(result.replaced).toBe(1);
    expect(result.nodes[0]!.data.elements[0]).toBe(locked);
    expect(result.nodes[0]!.data.elements[1]).toMatchObject({ content: 'Eid' });
    const only = replaceInNodes(input, find('ramadan'), 'Eid', {
      elementIds: ['l1'],
    });
    expect(only.replaced).toBe(0);
    expect(only.nodes[0]).toBe(input[0]);
  });

  it('replaces only inside the target', () => {
    const result = replaceInNodes(nodes, find('ramadan'), 'Eid', {
      nodeIds: ['b'],
    });
    expect(result.replaced).toBe(1);
    expect(result.nodes[0]).toBe(nodes[0]);
  });

  it('leaves elements without searchable text alone', () => {
    const price = createElement('price', SIZE);
    expect(replaceInElement(price, find('price'), 'x')).toEqual({
      element: price,
      count: 0,
    });
  });
});
