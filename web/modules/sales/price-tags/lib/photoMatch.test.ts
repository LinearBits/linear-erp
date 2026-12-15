import { describe, expect, it } from 'vitest';
import type { Product } from '../types';
import {
  barcodeDigitsKey,
  codeKey,
  matchPhotosToProducts,
  nameSlug,
  normalizeArabicLetters,
  photoStems,
} from './photoMatch';

function product(id: string, fields: Partial<Product> = {}): Product {
  return { id, name: `Product ${id}`, price: 100, ...fields };
}

function files(...names: string[]): Array<{ name: string }> {
  return names.map((name) => ({ name }));
}

const rice = product('rice', {
  name: 'Basmati Rice 1kg',
  nameAr: 'أرز بسمتي ١ كجم',
  barcode: '6221031492105',
});
const shirt = product('shirt', {
  name: 'Classic Cotton T-Shirt',
  sku: 'TS-1042',
  barcode: '2000000010427',
});
const cheese = product('cheese', {
  name: 'White Cheese 500g',
  nameAr: 'جبنة بيضاء ٥٠٠ جم',
});
const catalog = [rice, shirt, cheese];

describe('photoStems', () => {
  it('strips a known image extension and any folder path', () => {
    expect(photoStems('6221031492105.jpg')).toEqual(['6221031492105']);
    expect(photoStems('shoot/day 2/TS-1042.JPEG')).toEqual(['TS-1042']);
    expect(photoStems('C:\\photos\\rice.webp')).toEqual(['rice']);
  });

  it('keeps dots that are not an image extension', () => {
    expect(photoStems('Olive Oil 0.5L')).toEqual(['Olive Oil 0.5L']);
  });

  it('peels copy and variant suffixes one at a time, full stem first', () => {
    expect(photoStems('TS-1042 (2).png')).toEqual(['TS-1042 (2)', 'TS-1042']);
    expect(photoStems('basmati_rice_front copy 2.webp')).toEqual([
      'basmati_rice_front copy 2',
      'basmati_rice_front',
      'basmati_rice',
    ]);
    expect(photoStems('Milk@2x.png')).toEqual(['Milk@2x', 'Milk']);
    expect(photoStems('SKU-12.jpg')).toEqual(['SKU-12', 'SKU']);
  });

  it('never cuts digits that are not behind a separator', () => {
    expect(photoStems('12345678.png')).toEqual(['12345678']);
    expect(photoStems('.jpg')).toEqual([]);
  });
});

describe('match keys', () => {
  it('compares barcode digits without separators or leading zeros', () => {
    expect(barcodeDigitsKey('0036000291452')).toBe('36000291452');
    expect(barcodeDigitsKey('036000291452')).toBe('36000291452');
    expect(barcodeDigitsKey('6 221031-492105')).toBe('6221031492105');
    expect(barcodeDigitsKey('٦٢٢١٠٣١٤٩٢١٠٥')).toBe('6221031492105');
    expect(barcodeDigitsKey('ABC-123')).toBeNull();
    expect(barcodeDigitsKey('0000')).toBeNull();
  });

  it('folds SKU case and separators', () => {
    for (const variant of ['TS-1042', 'ts_1042', 'Ts 1042', 'ts.1042']) {
      expect(codeKey(variant)).toBe('ts1042');
    }
    expect(codeKey(' - ')).toBeNull();
  });

  it('slugs English names', () => {
    expect(nameSlug('Brown Eggs, 10 pack')).toBe('brown-eggs-10-pack');
    expect(nameSlug('Men’s Shirt')).toBe('mens-shirt');
    expect(nameSlug('Crème Brûlée')).toBe('creme-brulee');
    expect(nameSlug('!!!')).toBeNull();
  });

  it('normalises Arabic spellings a file name may use', () => {
    expect(normalizeArabicLetters('أإآٱ')).toBe('اااا');
    expect(nameSlug('أَرُز بسمتى ١ كجم')).toBe(nameSlug('ارز بسمتي 1 كجم'));
    expect(nameSlug('جبنة')).toBe(nameSlug('جبنه'));
    expect(nameSlug('قهـــوة')).toBe(nameSlug('قهوه'));
  });
});

describe('matchPhotosToProducts', () => {
  it('matches a barcode, a SKU and a name in one batch', () => {
    const result = matchPhotosToProducts(
      files('6221031492105.jpg', 'ts_1042.png', 'white-cheese-500g.webp'),
      catalog,
    );
    expect(result.matches).toEqual([
      { fileIndex: 0, productId: 'rice', method: 'barcode' },
      { fileIndex: 1, productId: 'shirt', method: 'sku' },
      { fileIndex: 2, productId: 'cheese', method: 'name' },
    ]);
    expect(result.unmatched).toEqual([]);
    expect(result.warnings).toEqual([]);
  });

  it('matches barcodes that differ only by leading zeros', () => {
    const upc = product('upc', { barcode: '036000291452' });
    const ean = product('ean', { barcode: '0012345678905' });
    const result = matchPhotosToProducts(files('0036000291452.jpg', '12345678905.png'), [upc, ean]);
    expect(result.matches.map((match) => match.productId)).toEqual(['upc', 'ean']);
    expect(result.matches.every((match) => match.method === 'barcode')).toBe(true);
  });

  it('matches a GTIN named without its check digit', () => {
    const result = matchPhotosToProducts(files('622103149210.jpg'), catalog);
    expect(result.matches[0]).toMatchObject({
      productId: 'rice',
      method: 'barcode',
    });
  });

  it('finds a single long digit run inside a descriptive name', () => {
    const result = matchPhotosToProducts(
      files('6221031492105 basmati front.jpg', 'IMG_20240115_123456.jpg'),
      catalog,
    );
    expect(result.matches[0]).toMatchObject({
      productId: 'rice',
      method: 'barcode',
    });
    expect(result.unmatched).toEqual([1]);
  });

  it('matches alphanumeric barcodes like codes', () => {
    const coded = product('coded', { barcode: 'ABC-123-X' });
    const result = matchPhotosToProducts(files('abc123x.jpg'), [coded]);
    expect(result.matches[0]).toMatchObject({
      productId: 'coded',
      method: 'barcode',
    });
  });

  it('accepts SKU variants with any case, separator or copy suffix', () => {
    for (const name of [
      'TS-1042.jpg',
      'ts1042.png',
      'TS 1042 (2).webp',
      'ts_1042-front.jpg',
      'TS-1042 copy.jpg',
    ]) {
      const result = matchPhotosToProducts(files(name), catalog);
      expect(result.matches[0], name).toMatchObject({
        productId: 'shirt',
        method: 'sku',
      });
    }
  });

  it('matches English and Arabic names', () => {
    const result = matchPhotosToProducts(
      files('basmati-rice-1kg.jpg', 'ارز بسمتي 1 كجم.png', 'جبنه بيضاء ٥٠٠ جم.jpg'),
      [
        { ...rice, barcode: undefined },
        { ...cheese, name: 'Cheese' },
      ],
    );
    expect(result.matches[0]).toMatchObject({
      productId: 'rice',
      method: 'name',
    });
    expect(result.matches[1]!.productId).toBeNull();
    expect(result.warnings[0]).toMatchObject({
      kind: 'duplicate',
      fileIndex: 1,
      productId: 'rice',
      keptFileIndex: 0,
    });
    expect(result.matches[2]).toMatchObject({
      productId: 'cheese',
      method: 'name',
    });
  });

  it('prefers barcode over SKU over name', () => {
    const byBarcode = product('a', { barcode: '123456' });
    const bySku = product('b', { sku: '123456' });
    const byName = product('c', { name: '123456' });
    expect(
      matchPhotosToProducts(files('123456.jpg'), [byName, bySku, byBarcode]).matches[0],
    ).toMatchObject({ productId: 'a', method: 'barcode' });
    expect(matchPhotosToProducts(files('123456.jpg'), [byName, bySku]).matches[0]).toMatchObject({
      productId: 'b',
      method: 'sku',
    });
    expect(matchPhotosToProducts(files('123456.jpg'), [byName]).matches[0]).toMatchObject({
      productId: 'c',
      method: 'name',
    });
  });

  it('tries the full stem before a suffix-stripped one', () => {
    const exact = product('exact', { sku: 'ABC-1' });
    const base = product('base', { sku: 'ABC' });
    const result = matchPhotosToProducts(files('abc-1.jpg', 'abc-2.jpg'), [base, exact]);
    expect(result.matches.map((match) => match.productId)).toEqual(['exact', 'base']);
  });

  it('keeps a product for the first file and warns about later duplicates', () => {
    const result = matchPhotosToProducts(
      files('6221031492105.jpg', 'TS-1042.jpg', 'basmati rice 1kg.png', '6221031492105 (2).jpg'),
      catalog,
    );
    expect(result.matches.map((match) => match.productId)).toEqual(['rice', 'shirt', null, null]);
    expect(result.unmatched).toEqual([2, 3]);
    expect(result.warnings).toEqual([
      {
        kind: 'duplicate',
        fileIndex: 2,
        productId: 'rice',
        method: 'name',
        keptFileIndex: 0,
      },
      {
        kind: 'duplicate',
        fileIndex: 3,
        productId: 'rice',
        method: 'barcode',
        keptFileIndex: 0,
      },
    ]);
  });

  it('gives a product to an exact file name over an earlier copy', () => {
    const result = matchPhotosToProducts(files('TS-1042 (2).jpg', 'TS-1042.jpg'), catalog);
    expect(result.matches).toEqual([
      { fileIndex: 0, productId: null, method: null },
      { fileIndex: 1, productId: 'shirt', method: 'sku' },
    ]);
    expect(result.unmatched).toEqual([0]);
    expect(result.warnings).toEqual([
      {
        kind: 'duplicate',
        fileIndex: 0,
        productId: 'shirt',
        method: 'sku',
        keptFileIndex: 1,
      },
    ]);
  });

  it('prefers fewer peeled suffixes, then the first file', () => {
    const result = matchPhotosToProducts(
      files(
        'TS-1042_front copy.jpg',
        'TS-1042 (3).jpg',
        'TS-1042 (2).jpg',
        '6221031492105 (2).jpg',
      ),
      catalog,
    );
    expect(result.matches.map((match) => match.productId)).toEqual([null, 'shirt', null, 'rice']);
    expect(
      result.warnings.map((warning) =>
        warning.kind === 'duplicate' ? warning.keptFileIndex : undefined,
      ),
    ).toEqual([1, 1]);
  });

  it('never takes a product claimed before the batch, even by exact name', () => {
    const result = matchPhotosToProducts(files('TS-1042 (2).jpg', 'TS-1042.jpg'), catalog, {
      claimed: new Set(['shirt']),
    });
    expect(result.matches.every((match) => match.productId === null)).toBe(true);
    expect(
      result.warnings.map((warning) =>
        warning.kind === 'duplicate' ? warning.keptFileIndex : undefined,
      ),
    ).toEqual([null, null]);
  });

  it('treats products claimed before the batch as taken', () => {
    const result = matchPhotosToProducts(files('TS-1042.jpg'), catalog, {
      claimed: new Set(['shirt']),
    });
    expect(result.matches[0]!.productId).toBeNull();
    expect(result.warnings).toEqual([
      {
        kind: 'duplicate',
        fileIndex: 0,
        productId: 'shirt',
        method: 'sku',
        keptFileIndex: null,
      },
    ]);
  });

  it('picks the first product in list order when a key fits several', () => {
    const first = product('first', { name: 'Milk' });
    const second = product('second', { name: 'MILK' });
    const result = matchPhotosToProducts(files('milk.jpg'), [first, second]);
    expect(result.matches[0]).toMatchObject({
      productId: 'first',
      method: 'name',
    });
    expect(result.warnings).toEqual([
      {
        kind: 'ambiguous',
        fileIndex: 0,
        productIds: ['first', 'second'],
        method: 'name',
      },
    ]);
  });

  it('reports unmatched files in file order', () => {
    const result = matchPhotosToProducts(
      files('IMG_0231.jpg', 'TS-1042.jpg', 'holiday.png', '.jpg'),
      catalog,
    );
    expect(result.unmatched).toEqual([0, 2, 3]);
    expect(result.matches).toHaveLength(4);
  });

  it('matches nothing without products', () => {
    expect(matchPhotosToProducts(files('TS-1042.jpg'), []).unmatched).toEqual([0]);
  });
});
