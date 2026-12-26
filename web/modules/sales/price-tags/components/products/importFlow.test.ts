import { describe, expect, it } from 'vitest';
import type { Product } from '../../lib/types';
import { buildProducts, guessMapping, parseCsvText, SAMPLE_CSV } from '../../lib/csvImport';
import {
  columnLetter,
  columnSamples,
  importFileProblem,
  estimateDataRows,
  formatBytes,
  groupIssues,
  importFocusTarget,
  importNotice,
  importShortcutAction,
  importSummary,
  keepFocusInside,
  pickDroppedPriceList,
  skippedFilesNote,
  mappedFieldCount,
  matchExistingProducts,
  plural,
} from './importFlow';

describe('importFileProblem', () => {
  it('accepts csv, tsv and txt files', () => {
    expect(importFileProblem({ name: 'prices.csv', type: 'text/csv', size: 20 })).toBeNull();
    expect(importFileProblem({ name: 'prices.TSV', type: '', size: 20 })).toBeNull();
    expect(
      importFileProblem({
        name: 'export.csv',
        type: 'application/vnd.ms-excel',
        size: 20,
      }),
    ).toBeNull();
  });

  it('accepts Excel workbooks and JSON price lists', () => {
    expect(
      importFileProblem({
        name: 'prices.xlsx',
        type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        size: 20,
      }),
    ).toBeNull();
    expect(
      importFileProblem({
        name: 'prices.json',
        type: 'application/json',
        size: 20,
      }),
    ).toBeNull();
  });

  it('explains how to fix an older spreadsheet or an image drop', () => {
    expect(importFileProblem({ name: 'prices.xls', type: '', size: 20 })).toMatch(
      /save a copy as Excel Workbook/,
    );
    expect(importFileProblem({ name: 'photo.png', type: 'image/png', size: 20 })).toMatch(
      /“photo.png” isn’t a price list/,
    );
  });

  it('rejects empty and huge files', () => {
    expect(importFileProblem({ name: 'a.csv', type: 'text/csv', size: 0 })).toMatch(/empty/);
    expect(
      importFileProblem({
        name: 'a.csv',
        type: 'text/csv',
        size: 11 * 1024 ** 2,
      }),
    ).toMatch(/10 MB/);
  });
});

describe('formatBytes', () => {
  it('uses B, KB and MB', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(4300)).toBe('4 KB');
    expect(formatBytes(1.5 * 1024 * 1024)).toBe('1.5 MB');
  });
});

describe('estimateDataRows', () => {
  it('counts non-blank lines after the header', () => {
    expect(estimateDataRows('Name,Price\nA,1\n\nB,2\r\n')).toBe(2);
    expect(estimateDataRows('Name,Price')).toBe(0);
    expect(estimateDataRows('')).toBe(0);
  });
});

describe('columnLetter', () => {
  it('labels columns like a spreadsheet', () => {
    expect(columnLetter(0)).toBe('A');
    expect(columnLetter(25)).toBe('Z');
    expect(columnLetter(26)).toBe('AA');
    expect(columnLetter(27)).toBe('AB');
  });
});

describe('columnSamples', () => {
  it('returns distinct non-empty values up to the limit', () => {
    const rows = [
      ['Rice', ''],
      ['Rice', '5'],
      ['Oil', '7'],
      ['Tea', '9'],
    ];
    expect(columnSamples(rows, 0)).toEqual(['Rice', 'Oil', 'Tea']);
    expect(columnSamples(rows, 1, 2)).toEqual(['5', '7']);
    expect(columnSamples(rows, 4)).toEqual([]);
  });
});

describe('mappedFieldCount', () => {
  it('counts mapped fields', () => {
    expect(mappedFieldCount({ name: 0, price: 2 })).toBe(2);
    expect(mappedFieldCount({})).toBe(0);
  });
});

describe('groupIssues', () => {
  it('separates file-level issues and groups the rest by field', () => {
    const { fileIssues, groups } = groupIssues([
      { row: 0, field: 'price', message: 'No price column' },
      { row: 3, field: 'barcode', message: 'Bad barcode' },
      { row: 4, field: 'price', message: 'Missing price' },
      { row: 7, field: 'price', message: 'Could not read price' },
      { row: 8, field: 'oldPrice', message: 'Could not read was price "x"' },
    ]);
    expect(fileIssues).toHaveLength(1);
    expect(groups.map((group) => [group.label, group.count])).toEqual([
      ['Price', 2],
      ['Barcode', 1],
      ['Was price', 1],
    ]);
    expect(groups[0]!.issues.map((issue) => issue.row)).toEqual([4, 7]);
  });
});

describe('importShortcutAction', () => {
  const ready = { hasText: true, nameMapped: true, importCount: 3 };

  it('continues, reviews or imports from the step that is showing', () => {
    expect(importShortcutAction('input', ready)).toBe('continue');
    expect(importShortcutAction('mapping', ready)).toBe('review');
    expect(importShortcutAction('preview', ready)).toBe('import');
  });

  it("does nothing while a step can't move on", () => {
    expect(importShortcutAction('input', { ...ready, hasText: false })).toBeNull();
    expect(importShortcutAction('mapping', { ...ready, nameMapped: false })).toBeNull();
    expect(importShortcutAction('preview', { ...ready, importCount: 0 })).toBeNull();
  });
});

describe('importFocusTarget', () => {
  const idle = { reading: false, pasted: false };

  it("hands each step's focus to a control that keeps ⌘↵ in the dialog", () => {
    expect(importFocusTarget('input', idle)).toBe('choose');
    expect(importFocusTarget('mapping', idle)).toBe('firstColumn');
    // Review focuses the dialog itself, so a held Enter can't import.
    expect(importFocusTarget('preview', idle)).toBe('dialog');
  });

  it('keeps pasted rows, and a file being read, on the paste box', () => {
    expect(importFocusTarget('input', { ...idle, pasted: true })).toBe('paste');
    // Choose file is disabled while it reads, so it can't hold focus.
    expect(importFocusTarget('input', { ...idle, reading: true })).toBe('paste');
    expect(importFocusTarget('mapping', { reading: false, pasted: true })).toBe('firstColumn');
  });
});

describe('keepFocusInside', () => {
  const node = (name: string) => ({ name }) as unknown as Element;
  const inside = node('select');
  const fake = (label: string, focused: string[]) => ({
    focus: (options?: FocusOptions) => {
      expect(options).toEqual({ preventScroll: true });
      focused.push(label);
    },
  });
  const dialogWith = (focused: string[]) => ({
    ...fake('dialog', focused),
    contains: (candidate: Node | null) => candidate === (inside as unknown as Node),
  });

  it("moves focus that fell to the page onto the step's control", () => {
    const focused: string[] = [];
    expect(keepFocusInside(dialogWith(focused), node('body'), fake('choose', focused))).toBe(true);
    expect(focused).toEqual(['choose']);
  });

  it('falls back to the dialog when the step has no control to focus', () => {
    const focused: string[] = [];
    expect(keepFocusInside(dialogWith(focused), null, null)).toBe(true);
    expect(focused).toEqual(['dialog']);
  });

  it('leaves focus that is still inside the dialog alone', () => {
    const focused: string[] = [];
    expect(keepFocusInside(dialogWith(focused), inside, fake('choose', focused))).toBe(false);
    expect(focused).toEqual([]);
  });
});

describe('dropped price lists', () => {
  const file = (name: string, type = 'text/csv', size = 20) => ({
    name,
    type,
    size,
  });

  it('loads the first file the import can read and keeps the rest', () => {
    const sheet = file('summer.pdf', 'application/pdf');
    const a = file('a.csv');
    const b = file('b.tsv', 'text/tab-separated-values');
    expect(pickDroppedPriceList([sheet, a, b])).toEqual({
      file: a,
      skipped: [sheet, b],
    });
    expect(pickDroppedPriceList([a])).toEqual({ file: a, skipped: [] });
  });

  it('falls back to the first file, so its problem is explained', () => {
    const sheet = file('summer.pdf', 'application/pdf');
    const empty = file('empty.csv', 'text/csv', 0);
    expect(pickDroppedPriceList([sheet, empty])).toEqual({
      file: sheet,
      skipped: [empty],
    });
    expect(pickDroppedPriceList([])).toEqual({ file: null, skipped: [] });
  });

  it("says which files didn't load", () => {
    expect(skippedFilesNote([])).toBeNull();
    expect(skippedFilesNote([file('b.csv')])).toBe(
      'One price list imports at a time, so “b.csv” wasn’t loaded — import it next.',
    );
    expect(skippedFilesNote([file('b.csv'), file('c.csv')])).toBe(
      'One price list imports at a time, so 2 other files weren’t loaded — import them next.',
    );
  });

  it('only suggests importing next what the import can read', () => {
    expect(skippedFilesNote([file('summer.pdf', 'application/pdf')])).toBe(
      'One price list imports at a time, so “summer.pdf” wasn’t loaded.',
    );
    expect(skippedFilesNote([file('b.csv'), file('summer.pdf', 'application/pdf')])).toBe(
      'One price list imports at a time, so 2 other files weren’t loaded.',
    );
  });
});

describe('plural and importSummary', () => {
  it('uses the singular only for exactly one', () => {
    expect(plural(1, 'row')).toBe('1 row');
    expect(plural(0, 'column')).toBe('0 columns');
    expect(plural(7, 'more product')).toBe('7 more products');
  });

  it('counts updated and added products', () => {
    expect(importSummary({ updated: 1, added: 2 })).toBe('1 product updated · 2 products added');
    expect(importSummary({ updated: 12, added: 0 })).toBe('12 products updated · 0 products added');
  });

  it('words the result notice by what the import did', () => {
    expect(importNotice({ updated: 0, added: 1 })).toBe('Imported 1 product.');
    expect(importNotice({ updated: 12, added: 0 })).toBe('Updated 12 products.');
    expect(importNotice({ updated: 3, added: 9 })).toBe(
      'Imported 12 products: 3 updated, 9 added.',
    );
  });
});

describe('matchExistingProducts', () => {
  function importCsv(text: string) {
    const parsed = parseCsvText(text);
    const mapping = guessMapping(parsed.headers);
    let next = 0;
    const result = buildProducts(parsed.rows, mapping, 'EGP', () => {
      next += 1;
      return `row${next}`;
    });
    return { result, mapping };
  }

  it('updates the products an earlier import of the same list created', () => {
    const first = importCsv(SAMPLE_CSV).result.products.map((product) => ({
      ...product,
      id: `kept-${product.id}`,
    }));
    const existing: Product[] = first.map((product, index) =>
      index === 0 ? { ...product, imageSrc: 'data:image/png;base64,AAAA' } : product,
    );
    const again = importCsv(SAMPLE_CSV);

    const match = matchExistingProducts(again.result, existing, again.mapping);

    expect(match.updated).toBe(12);
    expect(match.added).toBe(0);
    expect(match.products).toEqual(existing);
  });

  it('keeps what the file leaves out and clears what a mapped column leaves blank', () => {
    const existing: Product[] = [
      {
        id: 'rice',
        name: 'Basmati Rice',
        price: 1000,
        oldPrice: 1200,
        sku: 'R-1',
        barcode: '6221031492105',
        brand: 'Sunrise',
        imageSrc: 'data:image/png;base64,AAAA',
      },
    ];
    const { result, mapping } = importCsv(
      'Name,Price,Old Price,Barcode\nBasmati Rice 1kg,9.50,,6221031492105',
    );

    expect(matchExistingProducts(result, existing, mapping).products).toEqual([
      {
        id: 'rice',
        name: 'Basmati Rice 1kg',
        price: 950,
        sku: 'R-1',
        barcode: '6221031492105',
        brand: 'Sunrise',
        imageSrc: 'data:image/png;base64,AAAA',
      },
    ]);
  });

  it('keeps a value whose cell could not be read', () => {
    const existing: Product[] = [
      { id: 'rice', name: 'Rice', price: 1000, barcode: '6221031492105' },
    ];
    const { result, mapping } = importCsv('Name,Price,Barcode\nRice,n/a,6221031492105');

    const match = matchExistingProducts(result, existing, mapping);

    expect(result.products[0]!.price).toBe(0);
    expect(match.updated).toBe(1);
    expect(match.products[0]).toMatchObject({ id: 'rice', price: 1000 });
  });

  it('never merges size variants that share a barcode', () => {
    const variants = importCsv(
      'Name,Price,Barcode\nTee S,100,6291041500213\nTee M,100,6291041500213',
    );
    const one: Product[] = [{ id: 'tee', name: 'Tee', price: 10000, barcode: '6291041500213' }];
    expect(matchExistingProducts(variants.result, one, variants.mapping)).toMatchObject({
      updated: 0,
      added: 2,
    });

    const single = importCsv('Name,Price,Barcode\nTee,120,6291041500213');
    const two: Product[] = [
      { id: 'tee-s', name: 'Tee S', price: 10000, barcode: '6291041500213' },
      { id: 'tee-m', name: 'Tee M', price: 10000, barcode: '6291041500213' },
    ];
    const match = matchExistingProducts(single.result, two, single.mapping);
    expect(match).toMatchObject({ updated: 0, added: 1 });
    expect(match.products[0]!.id).toBe('row1');
  });

  it('matches by SKU only for a row without a barcode', () => {
    const existing: Product[] = [
      {
        id: 'oil',
        name: 'Oil',
        price: 500,
        sku: 'OIL-1',
        barcode: '6221032345677',
      },
    ];
    const { result, mapping } = importCsv(
      'Name,Price,SKU,Barcode\nSunflower Oil,5.50,OIL-1,\nOlive Oil,9.00,OIL-1,6221039876543',
    );

    const match = matchExistingProducts(result, existing, mapping);

    expect(match).toMatchObject({ updated: 1, added: 1 });
    expect(match.products[0]).toEqual({
      id: 'oil',
      name: 'Sunflower Oil',
      price: 550,
      sku: 'OIL-1',
      barcode: '6221032345677',
    });
    expect(match.products[1]!.id).toBe('row2');
  });

  it('leaves a product alone when two rows claim it', () => {
    const existing: Product[] = [
      {
        id: 'oil',
        name: 'Oil',
        price: 500,
        sku: 'OIL-1',
        barcode: '6221032345677',
      },
    ];
    const { result, mapping } = importCsv(
      'Name,Price,SKU,Barcode\nOil,5.50,,6221032345677\nOil refill,4.00,OIL-1,',
    );

    expect(matchExistingProducts(result, existing, mapping)).toMatchObject({
      updated: 0,
      added: 2,
    });
  });

  it('replaces a deal only when both deal columns are mapped', () => {
    const existing: Product[] = [
      {
        id: 'juice',
        name: 'Juice',
        price: 5000,
        barcode: '6221034567893',
        multiBuy: { qty: 2, price: 9000, label: '2 for 90' },
      },
    ];
    const ended = importCsv('Name,Price,Barcode,Deal Qty,Deal Price\nJuice,50,6221034567893,,');
    expect(
      matchExistingProducts(ended.result, existing, ended.mapping).products[0],
    ).not.toHaveProperty('multiBuy');

    const headlineOnly = importCsv(
      'Name,Price,Barcode,Deal Headline\nJuice,50,6221034567893,Hot deal',
    );
    expect(
      matchExistingProducts(headlineOnly.result, existing, headlineOnly.mapping).products[0]!
        .multiBuy,
    ).toEqual({ qty: 2, price: 9000, label: '2 for 90' });
  });

  it('updates print copies from a mapped column and keeps them otherwise', () => {
    const existing: Product[] = [
      {
        id: 'milk',
        name: 'Milk',
        price: 3850,
        barcode: '6221034567893',
        copies: 6,
      },
    ];
    const merged = (csv: string) => {
      const { result, mapping } = importCsv(csv);
      return matchExistingProducts(result, existing, mapping).products[0];
    };

    expect(merged('Name,Price,Barcode,Facings\nMilk,38.50,6221034567893,4')).toMatchObject({
      id: 'milk',
      copies: 4,
    });
    expect(merged('Name,Price,Barcode,Facings\nMilk,38.50,6221034567893,')).not.toHaveProperty(
      'copies',
    );
    expect(merged('Name,Price,Barcode,Facings\nMilk,38.50,6221034567893,none')).toMatchObject({
      copies: 6,
    });
    expect(merged('Name,Price,Barcode\nMilk,38.50,6221034567893')).toMatchObject({ copies: 6 });
  });
});
