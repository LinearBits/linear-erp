import { describe, expect, it } from 'vitest';
import type { Product } from '../../lib/types';
import {
  appendPhotoRows,
  assignPhotoRow,
  importablePhotoRows,
  newPhotoFiles,
  photoImportNotice,
  photoProgressLabel,
  photoStorageProblem,
  productOptionLabel,
  projectedStorageBytes,
  summarizePhotoRows,
  type PhotoFileLike,
} from './photoMatchModel';

function photo(name: string, type = 'image/jpeg', size = 2048): PhotoFileLike {
  return { name, type, size, lastModified: 1 };
}

const rice: Product = {
  id: 'rice',
  name: 'Basmati Rice 1kg',
  price: 8999,
  barcode: '6221031492105',
};
const shirt: Product = {
  id: 'shirt',
  name: 'Classic Cotton T-Shirt',
  price: 34900,
  sku: 'TS-1042',
  imageSrc: 'data:image/jpeg;base64,AAAA',
};
const jeans: Product = { id: 'jeans', name: 'Slim Fit Jeans', price: 79900 };
const products = [rice, shirt, jeans];
const byId = Object.fromEntries(products.map((entry) => [entry.id, entry]));

describe('newPhotoFiles', () => {
  it('drops files already listed and repeats within the added batch', () => {
    const existing = [photo('a.jpg')];
    const added = [photo('a.jpg'), photo('b.jpg'), photo('b.jpg')];
    expect(newPhotoFiles(existing, added).map((file) => file.name)).toEqual(['b.jpg']);
    expect(newPhotoFiles(existing, [photo('a.jpg', 'image/jpeg', 9)])).toEqual([
      photo('a.jpg', 'image/jpeg', 9),
    ]);
  });
});

describe('appendPhotoRows', () => {
  it('lists matched, then unmatched, then unusable files', () => {
    const rows = appendPhotoRows(
      [],
      [
        photo('IMG_0231.jpg'),
        photo('notes.txt', 'text/plain'),
        photo('TS-1042.png', 'image/png'),
        photo('6221031492105.jpg'),
      ],
      products,
    );
    expect(rows.map((row) => [row.fileIndex, row.productId, row.method])).toEqual([
      [2, 'shirt', 'sku'],
      [3, 'rice', 'barcode'],
      [0, null, null],
      [1, null, null],
    ]);
    expect(rows[3]!.problem).toContain('isn’t a PNG, JPG or WebP image');
    expect(rows[0]).toMatchObject({
      autoProductId: 'shirt',
      autoMethod: 'sku',
    });
  });

  it('explains a duplicate and names the file that keeps the product', () => {
    const rows = appendPhotoRows([], [photo('TS-1042.jpg'), photo('ts_1042 (2).jpg')], products);
    expect(rows[1]).toMatchObject({ productId: null, method: null });
    expect(rows[1]!.note).toBe(
      'Also fits “Classic Cotton T-Shirt” by SKU, which stays with TS-1042.jpg.',
    );
  });

  it('flags a key that fits several products', () => {
    const twin: Product = { id: 'twin', name: 'slim fit jeans', price: 1 };
    const rows = appendPhotoRows([], [photo('slim-fit-jeans.jpg')], [jeans, twin]);
    expect(rows[0]!.productId).toBe('jeans');
    expect(rows[0]!.note).toBe('This name fits 2 products; the first is picked, so check it.');
  });

  it('keeps products chosen by earlier rows when more files are added', () => {
    const first = appendPhotoRows([], [photo('TS-1042.jpg')], products);
    const rows = appendPhotoRows(
      first,
      [photo('ts-1042-back.jpg'), photo('6221031492105.jpg')],
      products,
    );
    expect(rows.map((row) => [row.fileIndex, row.productId])).toEqual([
      [0, 'shirt'],
      [2, 'rice'],
      [1, null],
    ]);
    expect(rows[2]!.note).toContain('which stays with TS-1042.jpg');
  });
});

describe('assignPhotoRow', () => {
  const rows = appendPhotoRows(
    [],
    [photo('TS-1042.jpg'), photo('IMG_0231.jpg'), photo('readme.pdf', '')],
    products,
  );

  it('marks a hand-picked product as chosen', () => {
    const next = assignPhotoRow(rows, 1, 'jeans');
    expect(next[1]).toMatchObject({ productId: 'jeans', method: 'manual' });
    expect(rows[1]!.productId).toBeNull();
  });

  it('moves a product off the row that held it', () => {
    const next = assignPhotoRow(rows, 1, 'shirt');
    expect(next[0]).toMatchObject({
      productId: null,
      method: null,
      note: 'Its product moved to IMG_0231.jpg.',
    });
    expect(next[1]).toMatchObject({ productId: 'shirt', method: 'manual' });
  });

  it('restores the match method when the automatic product is picked again', () => {
    const cleared = assignPhotoRow(rows, 0, null);
    expect(cleared[0]).toMatchObject({ productId: null, method: null });
    expect(assignPhotoRow(cleared, 0, 'shirt')[0]).toMatchObject({
      productId: 'shirt',
      method: 'sku',
    });
  });

  it('leaves unusable rows and no-op picks alone', () => {
    expect(assignPhotoRow(rows, 2, 'jeans')).toEqual(rows);
    expect(assignPhotoRow(rows, 0, 'shirt')).toEqual(rows);
    expect(assignPhotoRow(rows, 99, 'shirt')).toEqual(rows);
  });
});

describe('summarizePhotoRows', () => {
  it('counts what will import, what replaces a photo and what is left out', () => {
    const rows = appendPhotoRows(
      [],
      [
        photo('TS-1042.jpg'),
        photo('6221031492105.jpg'),
        photo('IMG_0231.jpg'),
        photo('clip.mov', 'video/quicktime'),
      ],
      products,
    );
    expect(summarizePhotoRows(rows, byId)).toEqual({
      toImport: 2,
      unmatched: ['IMG_0231.jpg'],
      unusable: 1,
      replacing: 1,
    });
  });

  it('treats rows pointing at a deleted product as unmatched', () => {
    const rows = appendPhotoRows([], [photo('TS-1042.jpg')], products);
    const { shirt: _removed, ...remaining } = byId;
    expect(importablePhotoRows(rows, remaining)).toEqual([]);
    expect(summarizePhotoRows(rows, remaining).unmatched).toEqual(['TS-1042.jpg']);
  });
});

describe('photo import copy', () => {
  it('labels product options with their code', () => {
    expect(productOptionLabel(shirt)).toBe('Classic Cotton T-Shirt · TS-1042');
    expect(productOptionLabel(rice)).toBe('Basmati Rice 1kg · 6221031492105');
    expect(productOptionLabel({ ...jeans, name: '' })).toBe('Untitled product');
  });

  it('summarises the result for the undo notice', () => {
    expect(photoImportNotice(1, [])).toBe('Added 1 product photo.');
    expect(photoImportNotice(14, ['a.jpg'])).toBe(
      'Added 14 product photos · 1 couldn’t be read (a.jpg).',
    );
    expect(photoImportNotice(0, ['a.jpg', 'b.jpg', 'c.jpg', 'd.jpg'])).toBe(
      'No photos were added · 4 couldn’t be read (a.jpg, b.jpg, +2 more).',
    );
  });

  it('counts progress from one', () => {
    expect(photoProgressLabel(0, 12)).toBe('Optimising photo 1 of 12…');
    expect(photoProgressLabel(12, 12)).toBe('Optimising photo 12 of 12…');
  });
});

describe('photo storage guard', () => {
  it('adds two bytes per character less the photos being replaced', () => {
    expect(
      projectedStorageBytes(1000, [
        { imageSrc: 'x'.repeat(300) },
        { imageSrc: 'y'.repeat(100), previousSrc: 'z'.repeat(150) },
      ]),
    ).toBe(1000 + (300 + 100 - 150) * 2);
    expect(projectedStorageBytes(10, [{ imageSrc: '', previousSrc: 'abcdef' }])).toBe(0);
  });

  it('refuses only past the budget and says by how much', () => {
    expect(photoStorageProblem(5_000, 5_000)).toBeNull();
    expect(photoStorageProblem(5 * 1024 * 1024 + 300 * 1024, 5 * 1024 * 1024)).toBe(
      'These photos need about 300 KB more than the storage this browser keeps for projects. Add fewer photos, or delete old projects in the Project panel, then try again.',
    );
  });
});
