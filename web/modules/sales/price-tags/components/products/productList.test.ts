import { describe, expect, it } from 'vitest';
import type { LabelNodeShape, Product } from '../../lib/types';
import { parsePriceInput } from '../../lib/pricing';
import {
  copiesKeyStep,
  focusAfterRemoval,
  isoDay,
  isProductSort,
  moreRowsNote,
  newProduct,
  nextRowIndex,
  productCopy,
  productInitials,
  productIssues,
  priceDraft,
  printTagCount,
  priceDraftError,
  productMatches,
  resolveCopiesDraft,
  resolveDealQty,
  resolvePackQty,
  resolvePriceCommit,
  resultSummary,
  searchListing,
  selectRange,
  sortProducts,
  stepCopies,
  generatedTagCount,
  tagCountsByProduct,
  toggleInSet,
  isProductViewMode,
  productFigures,
  unitFromSelect,
  UNIT_OPTIONS,
} from './productList';

const rice: Product = {
  id: 'rice',
  name: 'Basmati Rice 5kg',
  nameAr: 'أرز بسمتي',
  price: 28995,
  oldPrice: 32500,
  sku: 'RC-5',
  barcode: '4006381333931',
  category: 'Pantry',
  brand: 'Nile',
};
const apple: Product = { id: 'apple', name: 'apple juice', price: 4500 };
const zaatar: Product = {
  id: 'zaatar',
  name: "Za'atar 200g",
  price: 4500,
  oldPrice: 9000,
};

describe('productMatches', () => {
  it('combines fields, matches an exact SKU and finds incomplete labels', () => {
    expect(productMatches(rice, 'nile basmati')).toBe(true);
    expect(productMatches(rice, 'sku:rc-5 pantry')).toBe(true);
    expect(productMatches(rice, 'sku:rc')).toBe(false);
    expect(productMatches(apple, 'juice missing:barcode missing:translation')).toBe(true);
    expect(productMatches(rice, 'missing:sku')).toBe(false);
  });
  it('searches name, Arabic name, sku, barcode, category and brand', () => {
    expect(productMatches(rice, 'basmati')).toBe(true);
    expect(productMatches(rice, 'بسمتي')).toBe(true);
    expect(productMatches(rice, 'rc-5')).toBe(true);
    expect(productMatches(rice, '400638')).toBe(true);
    expect(productMatches(rice, 'pantry')).toBe(true);
    expect(productMatches(rice, 'NILE')).toBe(true);
    expect(productMatches(rice, 'juice')).toBe(false);
  });

  it('matches everything for a blank query', () => {
    expect(productMatches(apple, '   ')).toBe(true);
  });

  it('ignores Arabic spelling variants, marks and tatweel', () => {
    expect(productMatches(rice, 'ارز')).toBe(true);
    expect(productMatches(rice, 'أرز بسمتى')).toBe(true);
    expect(productMatches({ ...rice, nameAr: 'أَرُزّ' }, 'ارز')).toBe(true);
    expect(productMatches({ ...rice, nameAr: 'بـسـمـتـي' }, 'بسمتي')).toBe(true);
    expect(productMatches({ ...apple, nameAr: 'عصير تفاحة' }, 'تفاحه')).toBe(true);
  });

  it('finds codes typed in either digit script', () => {
    expect(productMatches(rice, '٤٠٠٦٣٨')).toBe(true);
    expect(productMatches(rice, '۴۰۰۶۳۸')).toBe(true);
    expect(productMatches({ ...apple, sku: 'AJ-٧٧' }, 'aj-77')).toBe(true);
    expect(productMatches(rice, '٩٩٩')).toBe(false);
  });

  it('ignores Latin accents', () => {
    expect(productMatches({ ...apple, name: 'Café Latte' }, 'cafe')).toBe(true);
  });
});

describe('newProduct', () => {
  it('starts every added product named and unpriced', () => {
    expect(newProduct()).toEqual({ name: 'New product', price: 0 });
    expect(newProduct()).not.toBe(newProduct());
  });
});

describe('productCopy', () => {
  const products = { rice, apple };

  it('numbers copies like designs instead of stacking the suffix', () => {
    const first = productCopy(rice, products);
    expect(first).toEqual({
      ...rice,
      id: undefined,
      name: 'Basmati Rice 5kg copy',
    });
    expect('id' in first).toBe(false);
    const withCopy = {
      ...products,
      copy: { ...first, id: 'copy' },
    };
    expect(productCopy(rice, withCopy).name).toBe('Basmati Rice 5kg copy 2');
    expect(productCopy({ ...first, id: 'copy' }, withCopy).name).toBe('Basmati Rice 5kg copy 2');
  });

  it('names the copy of an unnamed product', () => {
    expect(productCopy({ ...apple, name: '  ' }, products).name).toBe('Untitled product copy');
  });
});

describe('sortProducts', () => {
  const list = [rice, apple, zaatar];

  it('keeps list order for manual and returns a copy', () => {
    const sorted = sortProducts(list, 'manual');
    expect(sorted).toEqual(list);
    expect(sorted).not.toBe(list);
  });

  it('sorts by name case-insensitively', () => {
    expect(sortProducts(list, 'name').map((p) => p.id)).toEqual(['apple', 'rice', 'zaatar']);
  });

  it('sorts by price and keeps ties in list order', () => {
    expect(sortProducts(list, 'price-asc').map((p) => p.id)).toEqual(['apple', 'zaatar', 'rice']);
    expect(sortProducts(list, 'price-desc').map((p) => p.id)).toEqual(['rice', 'apple', 'zaatar']);
  });

  it('puts the biggest discount first and undiscounted items last', () => {
    expect(sortProducts(list, 'discount').map((p) => p.id)).toEqual(['zaatar', 'rice', 'apple']);
  });

  it('ranks discounts against the charm-adjusted price', () => {
    const a: Product = { id: 'a', name: 'A', price: 4901, oldPrice: 5600 };
    const b: Product = { id: 'b', name: 'B', price: 4999, oldPrice: 5700 };
    const ids = (pricing?: Parameters<typeof sortProducts>[3]) =>
      sortProducts([a, b], 'discount', 'en', pricing).map((p) => p.id);
    expect(ids()).toEqual(['a', 'b']);
    expect(ids({ charmEnding: '0.99', currency: 'EGP' })).toEqual(['b', 'a']);
  });

  it('recognizes valid sort ids only', () => {
    expect(isProductSort('price-asc')).toBe(true);
    expect(isProductSort('random')).toBe(false);
    expect(isProductSort(null)).toBe(false);
  });
});

describe('isProductViewMode', () => {
  it('accepts the three list layouts only', () => {
    expect(['list', 'grid', 'compact'].every(isProductViewMode)).toBe(true);
    expect(isProductViewMode('board')).toBe(false);
    expect(isProductViewMode(null)).toBe(false);
  });
});

describe('unitFromSelect', () => {
  it('reads a listed unit and clears on the blank option', () => {
    for (const unit of UNIT_OPTIONS) expect(unitFromSelect(unit)).toBe(unit);
    expect(unitFromSelect('')).toBeUndefined();
    expect(unitFromSelect('lb')).toBeUndefined();
  });
});

describe('productFigures', () => {
  const settings = { charmEnding: 'none', currency: 'EGP', locale: 'en' } as const;

  it('gives the charged price, discount and label count', () => {
    const figures = productFigures(rice, settings, new Map([['rice', 3]]));
    expect(figures).toEqual({ charged: 28995, discount: 10, deal: null, tags: 3 });
  });

  it('has no discount without an old price and no labels when unbound', () => {
    expect(productFigures(apple, settings, new Map())).toMatchObject({
      charged: 4500,
      discount: null,
      tags: 0,
    });
  });

  it('prints the charm ending and the multi-buy deal', () => {
    const figures = productFigures(
      { ...apple, multiBuy: { qty: 3, price: 12000 } },
      { ...settings, charmEnding: '0.99' },
      new Map(),
    );
    expect(figures.charged).not.toBe(apple.price);
    expect(figures.deal).not.toBeNull();
  });
});

describe('tagCountsByProduct', () => {
  it('counts labels bound to each product', () => {
    const node = (id: string, productId: string | null) =>
      ({ id, data: { productId } }) as unknown as LabelNodeShape;
    const counts = tagCountsByProduct([
      node('a', 'rice'),
      node('b', 'rice'),
      node('c', null),
      node('d', 'apple'),
    ]);
    expect(counts.get('rice')).toBe(2);
    expect(counts.get('apple')).toBe(1);
    expect(counts.has('zaatar')).toBe(false);
  });
});

describe('generatedTagCount', () => {
  it('counts only the tags generated from the base design', () => {
    const node = (id: string, generatedFrom?: string) =>
      ({ id, data: { productId: null, generatedFrom } }) as LabelNodeShape;
    const nodes = [
      node('base'),
      node('a', 'base'),
      node('b', 'base'),
      node('c', 'other'),
      node('other'),
    ];
    expect(generatedTagCount(nodes, 'base')).toBe(2);
    expect(generatedTagCount(nodes, 'other')).toBe(1);
    expect(generatedTagCount(nodes, 'c')).toBe(0);
  });
});

describe('nextRowIndex', () => {
  it('moves within bounds and jumps with Home/End', () => {
    expect(nextRowIndex(0, 'ArrowDown', 3)).toBe(1);
    expect(nextRowIndex(2, 'ArrowDown', 3)).toBe(2);
    expect(nextRowIndex(0, 'ArrowUp', 3)).toBe(0);
    expect(nextRowIndex(1, 'Home', 3)).toBe(0);
    expect(nextRowIndex(0, 'End', 3)).toBe(2);
  });

  it('ignores other keys and empty lists', () => {
    expect(nextRowIndex(0, 'Enter', 3)).toBeNull();
    expect(nextRowIndex(0, 'ArrowDown', 0)).toBeNull();
  });
});

describe('selection helpers', () => {
  it('toggles an id without mutating the input', () => {
    const start = new Set(['a']);
    expect([...toggleInSet(start, 'b')]).toEqual(['a', 'b']);
    expect([...toggleInSet(start, 'a')]).toEqual([]);
    expect([...start]).toEqual(['a']);
  });

  it('selects an inclusive range in either direction', () => {
    const ids = ['a', 'b', 'c', 'd', 'e'];
    expect([...selectRange(ids, 'b', 'd', new Set())].sort()).toEqual(['b', 'c', 'd']);
    expect([...selectRange(ids, 'd', 'a', new Set(['e']))].sort()).toEqual([
      'a',
      'b',
      'c',
      'd',
      'e',
    ]);
  });

  it('falls back to the single target without a usable anchor', () => {
    expect([...selectRange(['a', 'b'], null, 'b', new Set())]).toEqual(['b']);
    expect([...selectRange(['a', 'b'], 'gone', 'a', new Set())]).toEqual(['a']);
  });
});

describe('focusAfterRemoval', () => {
  const ids = ['a', 'b', 'c', 'd'];

  it('moves to the next row that is left', () => {
    expect(focusAfterRemoval(ids, 1, new Set(['b']))).toBe('c');
    expect(focusAfterRemoval(ids, 1, new Set(['b', 'c']))).toBe('d');
    expect(focusAfterRemoval(ids, 0, new Set(['c']))).toBe('a');
  });

  it('falls back to the nearest row above', () => {
    expect(focusAfterRemoval(ids, 2, new Set(['c', 'd']))).toBe('b');
    expect(focusAfterRemoval(ids, 9, new Set(['d']))).toBe('c');
  });

  it('returns null when nothing is left', () => {
    expect(focusAfterRemoval(ids, 1, new Set(ids))).toBeNull();
    expect(focusAfterRemoval([], 0, new Set())).toBeNull();
  });
});

describe('moreRowsNote', () => {
  it('points to the search only once one is typed', () => {
    expect(moreRowsNote(100, '')).toBe('+100 more — search or sort to reach them');
    expect(moreRowsNote(3, ' rice ')).toBe('+3 more — refine your search');
    expect(moreRowsNote(1500, '')).toBe('+1,500 more — search or sort to reach them');
  });
});

describe('searchListing', () => {
  const products: Product[] = [
    { id: 'rice', name: 'Basmati Rice', price: 100 },
    { id: 'hoodie', name: 'Kids Hoodie', price: 300 },
    { id: 'tea', name: 'Green Tea', price: 50, category: 'Rice drinks' },
  ];
  const ids = (list: readonly Product[]) => list.map((product) => product.id);

  it('lists the matches in their order', () => {
    const { listed, matchIds } = searchListing(products, 'rice', null);
    expect(ids(listed)).toEqual(['rice', 'tea']);
    expect([...matchIds]).toEqual(['rice', 'tea']);
  });

  it('keeps the open product listed but out of the matches', () => {
    const { listed, matchIds } = searchListing(products, 'nothing-matches', 'hoodie');
    expect(ids(listed)).toEqual(['hoodie']);
    // So the count reads "0 of 3" and the "No matches" state still shows.
    expect(matchIds.size).toBe(0);
    expect(resultSummary(matchIds.size, products.length)).toBe('0 of 3 products');
    const open = searchListing(products, 'rice', 'hoodie');
    expect(ids(open.listed)).toEqual(['rice', 'hoodie', 'tea']);
    expect(open.matchIds.has('hoodie')).toBe(false);
  });

  it('lists everything, all matched, without a search', () => {
    const { listed, matchIds } = searchListing(products, '  ', 'hoodie');
    expect(ids(listed)).toEqual(['rice', 'hoodie', 'tea']);
    expect(matchIds.size).toBe(3);
  });
});

describe('resultSummary', () => {
  it('reads naturally for full, filtered and single results', () => {
    expect(resultSummary(10, 10)).toBe('10 products');
    expect(resultSummary(3, 10)).toBe('3 of 10 products');
    expect(resultSummary(1, 1)).toBe('1 product');
    expect(resultSummary(1200, 2400)).toBe('1,200 of 2,400 products');
  });
});

describe('productInitials', () => {
  it('takes two letters from the first words', () => {
    expect(productInitials('Basmati Rice 5kg')).toBe('BR');
    expect(productInitials('milk')).toBe('MI');
    expect(productInitials('أرز بسمتي')).toBe('أب');
    expect(productInitials('  ')).toBe('?');
  });
});

describe('productIssues', () => {
  const today = '2026-09-11';
  const pricing = { charmEnding: 'none' as const, currency: 'EGP' as const };

  it('compares the was-price with the charm-adjusted price', () => {
    const charmed = { ...pricing, charmEnding: '0.99' as const };
    const product = { id: 'x', name: 'Oil', price: 4950, oldPrice: 4960 };
    expect(productIssues(product, today, pricing).oldPrice).toBeUndefined();
    expect(productIssues(product, today, charmed).oldPrice).toMatch(/higher/);
    expect(productIssues({ ...product, oldPrice: 5000 }, today, charmed).oldPrice).toBeUndefined();
  });

  it('returns nothing for a healthy product', () => {
    expect(productIssues(rice, today, pricing)).toEqual({});
  });

  it('flags a price that would print as zero, like preflight', () => {
    const priced = (price: number) =>
      productIssues({ id: 'x', name: 'Oil', price }, today, pricing).price;
    expect(priced(0)).toMatch(/above zero/);
    expect(priced(-100)).toMatch(/above zero/);
    expect(priced(1)).toBeUndefined();
  });

  it('flags a blank name and a was-price that is not higher', () => {
    const issues = productIssues({ id: 'x', name: ' ', price: 500, oldPrice: 500 }, today, pricing);
    expect(issues.name).toMatch(/name/i);
    expect(issues.oldPrice).toMatch(/higher/);
  });

  it('flags a barcode with a bad check digit but accepts free-form codes', () => {
    expect(productIssues({ ...rice, barcode: '4006381333932' }, today, pricing).barcode).toMatch(
      /EAN-13/,
    );
    expect(
      productIssues({ ...rice, barcode: 'SKU-ABC-1' }, today, pricing).barcode,
    ).toBeUndefined();
  });

  it('flags an ISO end date in the past only', () => {
    expect(productIssues({ ...rice, validUntil: '2026-09-10' }, today, pricing).validUntil).toMatch(
      /ended/,
    );
    expect(
      productIssues({ ...rice, validUntil: '2026-09-11' }, today, pricing).validUntil,
    ).toBeUndefined();
    expect(
      productIssues({ ...rice, validUntil: '31 Aug' }, today, pricing).validUntil,
    ).toBeUndefined();
  });

  it('flags an offer that ends before it starts', () => {
    const issue = (validFrom: string, validUntil: string) =>
      productIssues({ ...rice, validFrom, validUntil }, today, pricing).validUntil;
    expect(issue('2026-09-20', '2026-09-18')).toMatch(/before the offer starts/);
    expect(issue('2026-09-18', '2026-09-18')).toBeUndefined();
    expect(issue('2026-09-12', '2026-09-18')).toBeUndefined();
    expect(issue('next week', '2026-09-18')).toBeUndefined();
    expect(issue('2026-09-01', '2026-09-05')).toMatch(/ended/);
  });

  it('formats local dates as ISO days', () => {
    expect(isoDay(new Date(2026, 0, 5))).toBe('2026-01-05');
  });
});

describe('resolveDealQty', () => {
  it('keeps a two-digit entry the per-keystroke clamp used to destroy', () => {
    expect(resolveDealQty('12', 2)).toBe(12);
    expect(resolveDealQty('10', 2)).toBe(10);
    expect(resolveDealQty('15', 2)).toBe(15);
  });

  it('keeps the previous quantity while the field is empty', () => {
    expect(resolveDealQty('', 12)).toBe(12);
    expect(resolveDealQty('   ', 12)).toBe(12);
  });

  it('keeps the previous quantity for unreadable text', () => {
    expect(resolveDealQty('abc', 5)).toBe(5);
  });

  it('clamps and rounds once on commit', () => {
    expect(resolveDealQty('1', 5)).toBe(2);
    expect(resolveDealQty('0', 5)).toBe(2);
    expect(resolveDealQty('-3', 5)).toBe(2);
    expect(resolveDealQty('2.6', 2)).toBe(3);
  });
});

describe('priceDraft', () => {
  it("writes the amount with the locale's decimal mark and no grouping", () => {
    expect(priceDraft(123456, 'EGP', 'en-EG')).toBe('1234.56');
    expect(priceDraft(123456, 'EUR', 'de-DE')).toBe('1234,56');
    expect(priceDraft(1250500, 'KWD', 'fr-FR')).toBe('1250,500');
    expect(priceDraft(1500, 'KWD', 'ar-KW')).toBe('1.500');
    expect(priceDraft(1500, 'MAD', 'ar-MA')).toBe('15,00');
    expect(priceDraft(undefined, 'EGP', 'en-EG')).toBe('');
  });

  it('parses back to the same amount in every locale', () => {
    for (const locale of ['en-US', 'ar-EG', 'ar-MA', 'de-DE', 'fr-FR']) {
      for (const currency of ['EGP', 'EUR', 'KWD', 'BHD'] as const) {
        for (const minor of [0, 5, 1500, 12345, 1250500, 999999999]) {
          const draft = priceDraft(minor, currency, locale);
          expect(parsePriceInput(draft, currency, locale), draft).toBe(minor);
        }
      }
    }
  });
});

describe('priceDraftError', () => {
  const egp = { currency: 'EGP' as const, locale: 'en-EG' };

  it('accepts readable amounts, zero and an empty optional price', () => {
    expect(priceDraftError('12.50', egp)).toBeNull();
    expect(priceDraftError('-0', egp)).toBeNull();
    expect(priceDraftError('  ', egp)).toBeNull();
  });

  it('asks for a required price', () => {
    expect(priceDraftError('', { ...egp, required: true })).toBe('Price is required.');
  });

  it('says a negative price is the problem', () => {
    expect(priceDraftError('-5', egp)).toBe('Prices can’t be negative.');
    expect(priceDraftError('−12,50', { ...egp, locale: 'de-DE' })).toBe(
      'Prices can’t be negative.',
    );
  });

  it("shows an example in the locale's decimal mark for unreadable text", () => {
    expect(priceDraftError('abc', egp)).toBe('Enter an amount like 19.99.');
    expect(priceDraftError('abc', { ...egp, locale: 'de-DE' })).toBe('Enter an amount like 19,99.');
  });
});

describe('resolvePackQty', () => {
  it('keeps any amount above zero, fractions included', () => {
    expect(resolvePackQty('0.5')).toBe(0.5);
    expect(resolvePackQty('1.5')).toBe(1.5);
    expect(resolvePackQty('500')).toBe(500);
  });

  it('clears the pack size for zero, negative, blank or unreadable text', () => {
    for (const draft of ['0', '-1', '', '  ', 'abc']) {
      expect(resolvePackQty(draft), draft).toBeUndefined();
    }
  });
});

describe('resolvePriceCommit', () => {
  const egp = { currency: 'EGP' as const, locale: 'en-EG' };

  it('commits a changed amount', () => {
    expect(resolvePriceCommit('65', 7000, egp)).toEqual({ minor: 6500 });
  });

  it('skips an unchanged amount so Enter then blur is one undo step', () => {
    expect(resolvePriceCommit('70', 7000, egp)).toBeNull();
    expect(resolvePriceCommit('70.00', 7000, egp)).toBeNull();
  });

  it('leaves an untouched dinar draft alone in a comma-decimal locale', () => {
    for (const locale of ['ar-MA', 'de-DE', 'fr-FR']) {
      const options = { currency: 'KWD' as const, locale, required: true };
      expect(priceDraft(5000, 'KWD', locale)).toBe('5,000');
      expect(resolvePriceCommit('5,000', 5000, options)).toBeNull();
      expect(resolvePriceCommit('5.000', 5000, options)).toEqual({
        minor: 5000000,
      });
    }
  });

  it('never commits a draft that still shows the current amount', () => {
    const kwd = { currency: 'KWD' as const, locale: 'en-US', required: true };
    expect(resolvePriceCommit('5.000', 5000, kwd)).toBeNull();
    expect(
      resolvePriceCommit(' 1500,00 ', 150000, {
        currency: 'EUR',
        locale: 'de-DE',
      }),
    ).toBeNull();
  });

  it('refuses a negative amount', () => {
    expect(resolvePriceCommit('-5', 1000, { ...egp, required: true })).toBeNull();
  });

  it('clears an optional amount only when there is one to clear', () => {
    expect(resolvePriceCommit('', 7500, egp)).toEqual({ minor: undefined });
    expect(resolvePriceCommit('  ', undefined, egp)).toBeNull();
    expect(resolvePriceCommit('', 7000, { ...egp, required: true })).toBeNull();
  });

  it('ignores unreadable text', () => {
    expect(resolvePriceCommit('abc', 7000, egp)).toBeNull();
  });
});

describe('print copies helpers', () => {
  it('returns a blank field to the sheet default', () => {
    expect(resolveCopiesDraft('', 4)).toBeUndefined();
    expect(resolveCopiesDraft('  ', undefined)).toBeUndefined();
  });

  it('keeps the count for unreadable text and clamps readable text', () => {
    expect(resolveCopiesDraft('abc', 4)).toBe(4);
    expect(resolveCopiesDraft('abc', undefined)).toBeUndefined();
    expect(resolveCopiesDraft('12', 4)).toBe(12);
    expect(resolveCopiesDraft('0', 4)).toBe(1);
    expect(resolveCopiesDraft('-2', 4)).toBe(1);
    expect(resolveCopiesDraft('2.6', 4)).toBe(3);
    expect(resolveCopiesDraft('5000', 4)).toBe(999);
  });

  it('steps from what the product prints now', () => {
    expect(stepCopies(undefined, 3, 1)).toBe(4);
    expect(stepCopies(undefined, 3, -1)).toBe(2);
    expect(stepCopies(5, 3, 1)).toBe(6);
    expect(stepCopies(1, 3, -1)).toBe(1);
    expect(stepCopies(999, 1, 1)).toBe(999);
  });

  it('reads plus and minus keys, shifted or not', () => {
    expect(['+', '=', '-', '_', 'x', 'ArrowUp'].map(copiesKeyStep)).toEqual([
      1,
      1,
      -1,
      -1,
      null,
      null,
    ]);
  });

  it('counts the tags a set of products prints', () => {
    const products: Record<string, Product> = {
      rice,
      apple: { ...apple, copies: 6 },
    };
    expect(printTagCount(products, ['rice', 'apple'], 2)).toBe(8);
    expect(printTagCount(products, ['rice'], 1)).toBe(1);
    expect(printTagCount(products, [], 3)).toBe(0);
  });
});
