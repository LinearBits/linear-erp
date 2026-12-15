import { describe, expect, it } from 'vitest';
import { JsonProblem, parseProductsJson } from './jsonImport';
import { buildProducts, guessMapping } from './csvImport';

describe('parseProductsJson', () => {
  it('reads a plain array of products', () => {
    const parsed = parseProductsJson(
      JSON.stringify([
        { name: 'Basmati Rice 5kg', price: '289.95', barcode: '6221031234569' },
        { name: 'Sunflower Oil', price: '164.99', barcode: '6221032345677' },
      ]),
    );
    expect(parsed.headers).toEqual(['name', 'price', 'barcode']);
    expect(parsed.rows).toEqual([
      ['Basmati Rice 5kg', '289.95', '6221031234569'],
      ['Sunflower Oil', '164.99', '6221032345677'],
    ]);
    expect(parsed.rowNumbers).toEqual([2, 3]);
  });

  it('reads a products list inside an object, and inside a project file', () => {
    expect(
      parseProductsJson(JSON.stringify({ products: [{ name: 'Rice', price: 10 }] })).rows,
    ).toEqual([['Rice', '10']]);
    expect(
      parseProductsJson(
        JSON.stringify({
          app: 'pricetag-studio',
          project: {
            products: { p1: { id: 'p1', name: 'Rice', price: 1000 } },
          },
        }),
      ).headers,
    ).toEqual(['id', 'name', 'price']);
  });

  it('reads the minor-unit amounts of a project file as that amount, not a hundred times it', () => {
    const projectFile = (currency: string, price: number) =>
      JSON.stringify({
        app: 'pricetag-studio',
        version: 1,
        project: {
          settings: { currency },
          products: {
            p1: {
              id: 'p1',
              name: 'Rice',
              price,
              oldPrice: price + 3505,
              packQty: 5,
              multiBuy: { qty: 2, price: price * 2 - 1990 },
            },
          },
        },
      });
    const build = (text: string, currency: 'EGP' | 'KWD') => {
      const parsed = parseProductsJson(text);
      return buildProducts(
        parsed.rows,
        guessMapping(parsed.headers),
        currency,
        () => 'p1',
        'en-GB',
        parsed.rowNumbers,
      ).products[0]!;
    };

    const pounds = build(projectFile('EGP', 28995), 'EGP');
    expect(pounds.price).toBe(28995);
    expect(pounds.oldPrice).toBe(32500);
    expect(pounds.packQty).toBe(5);
    expect(pounds.multiBuy).toEqual({ qty: 2, price: 56000 });

    expect(build(projectFile('KWD', 89990), 'KWD').price).toBe(89990);
    // A price list still writes decimals, so its numbers are left alone.
    expect(
      build(JSON.stringify({ products: [{ name: 'Rice', price: 289.95 }] }), 'EGP').price,
    ).toBe(28995);
  });

  it('marks JSON numbers, so a comma-decimal project does not read 11.988 as 11,988', () => {
    const parsed = parseProductsJson(
      JSON.stringify([
        { name: 'Rice', price: 11.988, packQty: 1.125, multiBuy: { qty: 2, price: 23.976 } },
        { name: 'Oil', price: '11.988', packQty: '1.125' },
      ]),
    );
    expect(parsed.numeric).toEqual([new Set([1, 2, 3, 4]), new Set()]);
    const built = buildProducts(
      parsed.rows,
      guessMapping(parsed.headers),
      'EUR',
      () => 'p1',
      'de-DE',
      parsed.rowNumbers,
      parsed.numeric,
    );
    expect(built.products[0]).toMatchObject({
      price: 1199,
      packQty: 1.125,
      multiBuy: { qty: 2, price: 2398 },
    });
    expect(built.products[1]).toMatchObject({ price: 1198800, packQty: 1125 });
  });

  it('takes the union of the keys, in the order they first appear', () => {
    const parsed = parseProductsJson(
      JSON.stringify([
        { name: 'Rice', price: '10.00' },
        { name: 'Oil', price: '20.00', brand: 'Crystal' },
      ]),
    );
    expect(parsed.headers).toEqual(['name', 'price', 'brand']);
    expect(parsed.rows[0]).toEqual(['Rice', '10.00', '']);
  });

  it('writes booleans, numbers, nulls and string lists as cells', () => {
    const parsed = parseProductsJson(
      JSON.stringify([
        {
          name: 'Shirt',
          price: 349,
          sizes: ['S', 'M', 'L'],
          note: null,
          inStock: true,
        },
      ]),
    );
    expect(parsed.rows[0]).toEqual(['Shirt', '349', 'S/M/L', '', 'TRUE']);
  });

  it('flattens a nested deal into the fields the mapping knows', () => {
    const parsed = parseProductsJson(
      JSON.stringify([
        {
          name: 'Rice',
          price: '10.00',
          multiBuy: { qty: 2, price: '18.00', label: '2 for 18' },
          extra: { unknown: 'x' },
        },
      ]),
    );
    expect(parsed.headers).toEqual([
      'name',
      'price',
      'multiBuyQty',
      'multiBuyPrice',
      'multiBuyLabel',
      'extra.unknown',
    ]);
    const mapping = guessMapping(parsed.headers);
    const built = buildProducts(
      parsed.rows,
      mapping,
      'EGP',
      () => 'p1',
      'en-GB',
      parsed.rowNumbers,
    );
    expect(built.products[0]!.multiBuy).toEqual({
      qty: 2,
      price: 1800,
      label: '2 for 18',
    });
  });

  it('keeps Arabic names and CRLF-free text intact', () => {
    const parsed = parseProductsJson(
      JSON.stringify([{ name: 'Rice', nameAr: 'أرز بسمتي', note: 'a\r\nb' }]),
    );
    expect(parsed.rows[0]).toEqual(['Rice', 'أرز بسمتي', 'a\r\nb']);
  });

  it('never takes a prototype-polluting key as a column', () => {
    const parsed = parseProductsJson(
      '[{"name":"Rice","price":"10.00","__proto__":{"polluted":true},"constructor":1}]',
    );
    expect(parsed.headers).toEqual(['name', 'price']);
    expect(({} as Record<string, unknown>).polluted).toBeUndefined();
  });

  it('drops a non-finite number rather than writing NaN into a cell', () => {
    // JSON has no NaN literal, so a writer that emits one is malformed; a
    // number that survives JSON.parse is always finite.
    expect(() => parseProductsJson('[{"price": NaN}]')).toThrow(JsonProblem);
    expect(() => parseProductsJson('[{"price": Infinity}]')).toThrow(JsonProblem);
  });

  it('explains a file that is not JSON, or not a product list', () => {
    expect(() => parseProductsJson('name,price\nRice,10')).toThrow(/isn’t valid JSON/);
    expect(() => parseProductsJson('{"designs": []}')).toThrow(/isn’t a list of products/);
    expect(() => parseProductsJson('[1, 2, 3]')).toThrow(/isn’t a list of products/);
  });

  it('refuses very deep nesting and very large files', () => {
    const deep = `${'['.repeat(20_000)}1${']'.repeat(20_000)}`;
    expect(() => parseProductsJson(deep)).toThrow(JsonProblem);
    expect(() => parseProductsJson(' '.repeat(11 * 1024 * 1024))).toThrow(/over 10 MB/);
  });

  it('refuses more products than a price list ever holds', () => {
    const many = JSON.stringify(Array.from({ length: 50_001 }, () => ({ name: 'x' })));
    expect(() => parseProductsJson(many)).toThrow(/split it into smaller/);
  });

  it('strips a UTF-8 byte order mark left by a text editor', () => {
    expect(parseProductsJson('﻿[{"name":"Rice","price":"10.00"}]').rows).toEqual([
      ['Rice', '10.00'],
    ]);
  });
});
