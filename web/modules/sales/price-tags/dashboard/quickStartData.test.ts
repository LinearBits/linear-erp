import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { QuickStartIllustration } from './Illustrations';
import { QUICK_STARTS } from './quickStartData';

const GALLERY_FILTERS = new Set([
  'all',
  'ads',
  'grocery',
  'clothing',
  'sale',
  'seasonal',
  'minimal',
  'bold',
  'arabic',
  'favorites',
  'recent',
  'custom',
]);

describe('QUICK_STARTS', () => {
  it('offers six distinct use cases', () => {
    expect(QUICK_STARTS).toHaveLength(6);
    expect(new Set(QUICK_STARTS.map((start) => start.id)).size).toBe(6);
    expect(new Set(QUICK_STARTS.map((start) => start.art)).size).toBe(6);
  });

  it('deep-links gallery tiles to a real filter', () => {
    const gallery = QUICK_STARTS.filter((start) => start.page === 'templates');
    expect(gallery.map((start) => start.search)).toEqual([
      '?filter=grocery',
      '?filter=clothing',
      '?filter=sale',
      '?filter=ads',
      '?filter=arabic',
    ]);
    for (const start of gallery) {
      const filter = new URLSearchParams(start.search).get('filter');
      expect(GALLERY_FILTERS.has(filter ?? '')).toBe(true);
    }
  });

  it("sends the product-list tile to the editor's import dialog", () => {
    const list = QUICK_STARTS.find((start) => start.id === 'list');
    expect(list?.page).toBe('editor');
    expect(list?.search).toBe('?open=import');
  });

  it('gives every tile copy and a size hint', () => {
    for (const start of QUICK_STARTS) {
      expect(start.title.length).toBeGreaterThan(3);
      expect(start.description.length).toBeGreaterThan(10);
      expect(start.sizeHint.length).toBeGreaterThan(2);
    }
  });

  it('calls the crossed-out price the was price, as the studio does', () => {
    const copy = QUICK_STARTS.map((start) => start.description).join(' ');
    expect(copy).toContain('size runs and was prices');
    expect(copy).not.toMatch(/old price|was-price/i);
  });
});

describe('QuickStartIllustration', () => {
  it("tags the Arabic art's words so they set in Cairo", () => {
    const html = renderToStaticMarkup(createElement(QuickStartIllustration, { art: 'arabic' }));
    expect(html.match(/<text class="illo-arabic[^"]*" lang="ar"/g)).toHaveLength(2);
  });
});
