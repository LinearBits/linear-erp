import { describe, expect, it } from 'vitest';
import {
  availableSearchSuggestions,
  arrangeGallery,
  galleryView,
  countGalleryFilters,
  countGridColumns,
  customSizeBelowMinimum,
  customSizeHint,
  defaultSizeChoice,
  filterGalleryTemplates,
  formatSizeMm,
  type GalleryTemplate,
  isGalleryFilter,
  isNewProjectSearch,
  matchesCustomTemplateName,
  neighborKeyAfterRemoval,
  nextGridIndex,
  opensTemplateSheet,
  readGalleryParams,
  readGalleryTemplateId,
  recordedSheetState,
  searchFallbacks,
  sizeFromChoice,
  templateSizeFromChoice,
  templateSizeOptions,
  withSheetState,
  withoutNewProjectFlag,
  writeGallerySearch,
} from './galleryState';
import { templatePreviewContext } from '../components/label/TemplatePreview';
import { makeLabelSize } from '../catalog/sizes';
import { resolveLabel } from '../lib/labelRender';
import { approximateMeasurer } from '../lib/textMeasure';
import { ptToMm } from '../lib/units';
import { DEFAULT_SETTINGS } from '../store/defaults';
import {
  ALL_TEMPLATES,
  LABEL_TEMPLATES,
  TEMPLATES,
  getTemplate,
} from '@linearbits/label-templates';
import { instantiateTemplate } from '../templates/instantiate';

const theme = {
  id: 't',
  name: 'Fresh red',
  accent: '#f00',
  accentInk: '#fff',
  ink: '#111',
  muted: '#666',
  paper: '#fff',
};

function template(
  id: string,
  category: GalleryTemplate['category'],
  extra: Partial<GalleryTemplate> = {},
): GalleryTemplate {
  return {
    id,
    category,
    name: id,
    description: `${id} description`,
    bestFor: 'Shelves',
    tags: [],
    themes: [theme],
    ...extra,
  };
}

const catalog: GalleryTemplate[] = [
  template('grocery-hero', 'ads', { tags: ['poster', 'coffee'] }),
  template('shelf-sale', 'sale', { tags: ['discount'] }),
  template('ramadan-offer', 'seasonal', { rtl: true, tags: ['ramadan'] }),
  template('clean-tag', 'minimal'),
  template('fashion-drop', 'clothing', { tags: ['fashion'] }),
];

describe('gallery url params', () => {
  it('orders default stock by area or name and filters by shape without changing source order', () => {
    const samples = [
      { name: 'B', defaultSizeId: 'shelf-105x74' },
      { name: 'C', defaultSizeId: 'shelf-38x25' },
      { name: 'A', defaultSizeId: 'hangtag-50x90' },
    ];
    expect(
      arrangeGallery(samples, galleryView('?order=size&shape=landscape')).map((item) => item.name),
    ).toEqual(['C', 'B']);
    expect(arrangeGallery(samples, galleryView('?order=name')).map((item) => item.name)).toEqual([
      'A',
      'B',
      'C',
    ]);
    expect(samples[0]?.name).toBe('B');
  });

  it('reads a known filter and trimmed query', () => {
    expect(readGalleryParams('?filter=grocery&q=%20coffee%20')).toEqual({
      filter: 'grocery',
      query: 'coffee',
    });
  });

  it('falls back to all for unknown filters and reads either spelling', () => {
    expect(readGalleryParams('?filter=toys').filter).toBe('all');
    expect(readGalleryParams('?filter=FAVOURITES').filter).toBe('favorites');
    expect(readGalleryParams('?filter=favorites').filter).toBe('favorites');
    expect(readGalleryParams('').filter).toBe('all');
  });

  it('spells the favourites filter the British way in the address', () => {
    const search = writeGallerySearch('?filter=favorites', {
      filter: 'favorites',
      query: '',
    });
    expect(search).toBe('?filter=favourites');
    expect(readGalleryParams(search).filter).toBe('favorites');
    expect(writeGallerySearch('', { filter: 'sale', query: '' })).toBe('?filter=sale');
  });

  it('caps very long queries', () => {
    expect(readGalleryParams(`?q=${'a'.repeat(500)}`).query).toHaveLength(120);
  });

  it('round-trips Arabic queries', () => {
    const search = writeGallerySearch('', { filter: 'arabic', query: 'عروض' });
    expect(readGalleryParams(search)).toEqual({
      filter: 'arabic',
      query: 'عروض',
    });
  });

  it('omits defaults and keeps unrelated params', () => {
    expect(writeGallerySearch('?filter=sale&q=x', { filter: 'all', query: ' ' })).toBe('');
    expect(writeGallerySearch('?ref=home', { filter: 'bold', query: 'big sign' })).toBe(
      '?ref=home&filter=bold&q=big+sign',
    );
  });

  it('keeps the new-project flag through filter and search rewrites', () => {
    let search = '?new=1';
    search = writeGallerySearch(search, { filter: 'sale', query: '' });
    search = writeGallerySearch(search, { filter: 'sale', query: 'tea' });
    search = writeGallerySearch(search, { filter: 'all', query: '' });
    expect(isNewProjectSearch(search)).toBe(true);
  });

  it('detects and strips the new-project flag', () => {
    expect(isNewProjectSearch('?new=1&filter=sale')).toBe(true);
    expect(isNewProjectSearch('?new=0')).toBe(false);
    expect(isNewProjectSearch('?filter=sale')).toBe(false);
    expect(isNewProjectSearch('')).toBe(false);
    expect(withoutNewProjectFlag('?new=1&filter=sale&q=tea')).toBe('?filter=sale&q=tea');
    expect(withoutNewProjectFlag('?new=1')).toBe('');
  });

  it('reads the template a deep link opens on', () => {
    expect(readGalleryTemplateId('?filter=grocery&q=Fresh+Market&template=fresh-market')).toBe(
      'fresh-market',
    );
    expect(readGalleryTemplateId('?template=%20')).toBeNull();
    expect(readGalleryTemplateId('?filter=grocery')).toBeNull();
  });

  it('keeps the deep-linked template through filter and search rewrites', () => {
    const search = writeGallerySearch('?template=fresh-market', {
      filter: 'grocery',
      query: 'fresh',
    });
    expect(readGalleryTemplateId(search)).toBe('fresh-market');
  });

  it('follows the picked template instead of the one a deep link opened', () => {
    const picked = writeGallerySearch('?filter=grocery&q=Fresh+Market&template=fresh-market', {
      filter: 'all',
      query: '',
      template: 'hangtag-classic',
    });
    expect(picked).toBe('?template=hangtag-classic');
    expect(readGalleryTemplateId(picked)).toBe('hangtag-classic');
    expect(
      writeGallerySearch('?template=fresh-market&new=1', {
        filter: 'all',
        query: '',
        template: null,
      }),
    ).toBe('?new=1');
  });

  it("opens a linked template's sheet, but not one the gallery wrote itself", () => {
    const known = (id: string) => id === 'promo-burst';
    const link = '?filter=sale&template=promo-burst';
    // A pasted link, and the app's own links, carry no gallery record.
    expect(opensTemplateSheet(null, link, known)).toBe(true);
    expect(opensTemplateSheet({}, link, known)).toBe(true);
    // Filtering rewrites template= without opening anything; a reload or
    // Back/Forward then shows the sheet only if the user had it open.
    expect(opensTemplateSheet(withSheetState({}, false), link, known)).toBe(false);
    expect(opensTemplateSheet(withSheetState(null, true), link, known)).toBe(true);
    expect(opensTemplateSheet(null, '?template=missing', known)).toBe(false);
    expect(opensTemplateSheet(withSheetState({}, true), '', known)).toBe(false);
  });

  it('records the sheet alongside whatever the history entry held', () => {
    const state = withSheetState({ from: 'home' }, true);
    expect(state).toEqual({ from: 'home', templateSheet: true });
    expect(recordedSheetState(state)).toBe(true);
    expect(recordedSheetState(withSheetState(state, false))).toBe(false);
    expect(recordedSheetState(null)).toBeNull();
    expect(recordedSheetState({ templateSheet: 'yes' })).toBeNull();
  });

  it('validates filter ids', () => {
    expect(isGalleryFilter('custom')).toBe(true);
    expect(isGalleryFilter('labels')).toBe(true);
    expect(isGalleryFilter('shipping')).toBe(true);
    expect(isGalleryFilter('brother')).toBe(true);
    expect(isGalleryFilter('thermal')).toBe(true);
    expect(isGalleryFilter('nope')).toBe(false);
    expect(isGalleryFilter(3)).toBe(false);
  });
});

describe('filterGalleryTemplates', () => {
  const collections = {
    favoriteIds: ['clean-tag', 'missing'],
    recentIds: ['fashion-drop', 'grocery-hero'],
  };

  it('filters by category and query', () => {
    expect(filterGalleryTemplates(catalog, 'sale', '', collections).map((t) => t.id)).toEqual([
      'shelf-sale',
    ]);
    expect(filterGalleryTemplates(catalog, 'all', 'coffee', collections).map((t) => t.id)).toEqual([
      'grocery-hero',
    ]);
  });

  it('keeps recent order and skips unknown ids', () => {
    expect(filterGalleryTemplates(catalog, 'recent', '', collections).map((t) => t.id)).toEqual([
      'fashion-drop',
      'grocery-hero',
    ]);
    expect(filterGalleryTemplates(catalog, 'favorites', '', collections).map((t) => t.id)).toEqual([
      'clean-tag',
    ]);
  });

  it('returns Arabic templates and nothing for the custom filter', () => {
    expect(filterGalleryTemplates(catalog, 'arabic', '', collections).map((t) => t.id)).toEqual([
      'ramadan-offer',
    ]);
    expect(filterGalleryTemplates(catalog, 'custom', '', collections)).toEqual([]);
  });

  it('filters label templates by label-specific filters', () => {
    const none = { favoriteIds: [], recentIds: [] };
    const brother = filterGalleryTemplates(LABEL_TEMPLATES, 'brother', '', none);
    expect(brother.length).toBeGreaterThan(0);
    expect(brother.map((t) => t.id)).toContain('lbl-dk11201-address');

    const shipping = filterGalleryTemplates(LABEL_TEMPLATES, 'shipping', '', none);
    expect(shipping.length).toBeGreaterThan(0);
    expect(shipping.map((t) => t.id)).toContain('lbl-thermal-4x6-shipping');

    const barcode = filterGalleryTemplates(LABEL_TEMPLATES, 'barcode', '', none);
    expect(barcode.length).toBeGreaterThan(0);
    expect(barcode.map((t) => t.id)).toContain('lbl-thermal-50x25-barcode');
  });

  it('finds every Arabic catalog template when searching for arabic', () => {
    const none = { favoriteIds: [], recentIds: [] };
    const ids = (filter: 'all' | 'arabic', query: string) =>
      filterGalleryTemplates(TEMPLATES, filter, query, none).map((t) => t.id);
    const arabic = ids('arabic', '');
    expect(arabic.length).toBeGreaterThan(10);
    expect(ids('all', 'arabic')).toEqual(expect.arrayContaining(arabic));
    expect(ids('all', 'hangtag')).toEqual(
      expect.arrayContaining(['hangtag-classic', 'hangtag-sale']),
    );
  });

  it('finds English-named Arabic templates by Arabic words', () => {
    const none = { favoriteIds: [], recentIds: [] };
    const ids = (query: string) =>
      filterGalleryTemplates(ALL_TEMPLATES, 'all', query, none).map((t) => t.id);
    expect(ids('رمضان')).toEqual(
      expect.arrayContaining(['arabic-ramadan-lantern', 'ramadan-offer']),
    );
    expect(ids('رمضان كريم')).toContain('ramadan-offer');
    expect(ids('ثنائي')).toEqual(['shelf-bilingual', 'lbl-arabic-product-60x40']);
    // Every Arabic template answers to Arabic words of its own, beyond the
    // generic عربي every one of them gets.
    const arabicScript = /[\u0600-\u06ff]/;
    const unsearchable = filterGalleryTemplates(ALL_TEMPLATES, 'arabic', '', none)
      .filter(
        (template) =>
          ![
            template.name,
            template.description,
            template.bestFor,
            ...template.tags.filter((tag) => tag !== 'عربي'),
          ].some((text) => arabicScript.test(text)),
      )
      .map((template) => template.id);
    expect(unsearchable).toEqual([]);
  });

  it('keeps the British spelling of jewellery findable both ways', () => {
    const none = { favoriteIds: [], recentIds: [] };
    for (const query of ['jewellery', 'jewelry']) {
      expect(filterGalleryTemplates(TEMPLATES, 'all', query, none).map((t) => t.name)).toContain(
        'Jewellery Barbell',
      );
    }
  });
});

describe('countGalleryFilters', () => {
  it('counts every filter under the current query', () => {
    const counts = countGalleryFilters(
      catalog,
      '',
      { favoriteIds: ['clean-tag', 'missing'], recentIds: ['shelf-sale'] },
      ['Weekly promo', 'Eid sign'],
    );
    expect(counts.all).toBe(5);
    expect(counts.ads).toBe(1);
    expect(counts.grocery).toBe(0);
    expect(counts.arabic).toBe(1);
    expect(counts.favorites).toBe(1);
    expect(counts.recent).toBe(1);
    expect(counts.custom).toBe(2);
  });

  it('narrows counts when searching', () => {
    const counts = countGalleryFilters(
      catalog,
      'promo',
      { favoriteIds: ['clean-tag'], recentIds: [] },
      ['Weekly promo', 'Eid sign'],
    );
    expect(counts.all).toBe(0);
    expect(counts.favorites).toBe(0);
    expect(counts.custom).toBe(1);
  });
});

describe('searchFallbacks', () => {
  const collections = { favoriteIds: [], recentIds: [] };
  const savedOnly = countGalleryFilters(catalog, 'promo', collections, ['Weekly promo']);
  const unfiltered = countGalleryFilters(catalog, '', collections, ['Weekly promo']);

  it('points a catalog search with no results at the saved template', () => {
    // Saved templates never show under a catalog filter, so the empty state
    // has to offer the pill that does list them.
    expect(savedOnly.all).toBe(0);
    expect(searchFallbacks(savedOnly, 'all')).toEqual({ all: 0, custom: 1 });
    expect(searchFallbacks(savedOnly, 'grocery')).toEqual({
      all: 0,
      custom: 1,
    });
  });

  it('offers the catalog when the saved templates came up empty', () => {
    expect(searchFallbacks(unfiltered, 'custom')).toEqual({
      all: 5,
      custom: 0,
    });
    expect(searchFallbacks(unfiltered, 'all')).toEqual({ all: 0, custom: 1 });
  });
});

describe('matchesCustomTemplateName', () => {
  it('matches every token, ignoring case and Arabic diacritics', () => {
    expect(matchesCustomTemplateName('Weekly Promo Sign', 'promo weekly')).toBe(true);
    expect(matchesCustomTemplateName('Weekly Promo', 'sale')).toBe(false);
    expect(matchesCustomTemplateName('عَرض', 'عرض')).toBe(true);
    expect(matchesCustomTemplateName('Anything', '  ')).toBe(true);
  });
});

describe('availableSearchSuggestions', () => {
  it('only suggests searches with results', () => {
    expect(availableSearchSuggestions(catalog, ['toys', 'ramadan', 'fashion'], 1)).toEqual([
      'ramadan',
    ]);
  });
});

describe('grid navigation', () => {
  it('counts resolved grid tracks', () => {
    expect(countGridColumns('240px 240px 240px')).toBe(3);
    expect(countGridColumns('none')).toBe(1);
    expect(countGridColumns('')).toBe(1);
  });

  it('moves horizontally, flipping in RTL', () => {
    expect(nextGridIndex(1, 'ArrowRight', 7, 3)).toBe(2);
    expect(nextGridIndex(1, 'ArrowLeft', 7, 3)).toBe(0);
    expect(nextGridIndex(0, 'ArrowLeft', 7, 3)).toBe(0);
    expect(nextGridIndex(6, 'ArrowRight', 7, 3)).toBe(6);
    expect(nextGridIndex(1, 'ArrowLeft', 7, 3, true)).toBe(2);
  });

  it('moves vertically and lands on the last item of a short row', () => {
    expect(nextGridIndex(1, 'ArrowDown', 7, 3)).toBe(4);
    expect(nextGridIndex(5, 'ArrowDown', 7, 3)).toBe(6);
    expect(nextGridIndex(6, 'ArrowDown', 7, 3)).toBe(6);
    expect(nextGridIndex(4, 'ArrowUp', 7, 3)).toBe(1);
    expect(nextGridIndex(1, 'ArrowUp', 7, 3)).toBe(1);
  });

  it('supports Home/End and ignores other keys', () => {
    expect(nextGridIndex(3, 'Home', 7, 3)).toBe(0);
    expect(nextGridIndex(3, 'End', 7, 3)).toBe(6);
    expect(nextGridIndex(3, 'a', 7, 3)).toBeNull();
    expect(nextGridIndex(0, 'ArrowRight', 0, 3)).toBeNull();
  });
});

describe('neighborKeyAfterRemoval', () => {
  it('prefers the next item, then the previous one', () => {
    expect(neighborKeyAfterRemoval(['a', 'b', 'c'], 'a')).toBe('b');
    expect(neighborKeyAfterRemoval(['a', 'b', 'c'], 'b')).toBe('c');
    expect(neighborKeyAfterRemoval(['a', 'b', 'c'], 'c')).toBe('b');
  });

  it('returns null when the list empties or the key is unknown', () => {
    expect(neighborKeyAfterRemoval(['a'], 'a')).toBeNull();
    expect(neighborKeyAfterRemoval(['a', 'b'], 'z')).toBeNull();
  });
});

describe('size choices', () => {
  it('resolves catalog sizes', () => {
    expect(sizeFromChoice(defaultSizeChoice('shelf-60x30'))).toEqual({
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });
  });

  it("starts a custom size from the template's default stock", () => {
    expect(defaultSizeChoice('promo-burst-90x90')).toEqual({
      sizeId: 'promo-burst-90x90',
      customWidthMm: 90,
      customHeightMm: 90,
    });
    expect(defaultSizeChoice('retired-stock')).toMatchObject({
      customWidthMm: 60,
      customHeightMm: 30,
    });
  });

  it("flags a custom size below the layout's minimum", () => {
    const min = { widthMm: 38, heightMm: 25 };
    const custom = (customWidthMm: number, customHeightMm: number) => ({
      sizeId: 'custom',
      customWidthMm,
      customHeightMm,
    });
    expect(customSizeBelowMinimum(custom(30, 30), min)).toBe(true);
    expect(customSizeBelowMinimum(custom(40, 20), min)).toBe(true);
    expect(customSizeBelowMinimum(custom(38, 25), min)).toBe(false);
    expect(customSizeBelowMinimum(custom(30, 30), undefined)).toBe(false);
    expect(
      customSizeBelowMinimum({ sizeId: 'shelf-38x25', customWidthMm: 10, customHeightMm: 10 }, min),
    ).toBe(false);
    // Out-of-range entries are judged at the size they will be fitted to.
    expect(customSizeBelowMinimum(custom(9999, 9999), min)).toBe(false);
  });

  it("raises a custom size to the layout's minimum, as it fits the range", () => {
    const min = { widthMm: 60, heightMm: 30 };
    const custom = (customWidthMm: number, customHeightMm: number) => ({
      sizeId: 'custom',
      customWidthMm,
      customHeightMm,
    });
    expect(templateSizeFromChoice(custom(40, 90), min)).toEqual({
      widthMm: 60,
      heightMm: 90,
      sizeId: null,
    });
    expect(templateSizeFromChoice(custom(2, 9999), min)).toEqual({
      widthMm: 60,
      heightMm: 450,
      sizeId: null,
    });
    expect(templateSizeFromChoice(custom(80, 40), min)).toMatchObject({
      widthMm: 80,
      heightMm: 40,
    });
    expect(templateSizeFromChoice(custom(40, 20), undefined)).toMatchObject({
      widthMm: 40,
      heightMm: 20,
    });
    expect(templateSizeFromChoice(defaultSizeChoice('shelf-38x25'), min)).toMatchObject({
      widthMm: 38,
      heightMm: 25,
      sizeId: 'shelf-38x25',
    });
  });

  it("leads the hint with the layout's minimum when a size is below it", () => {
    const min = { widthMm: 60, heightMm: 30 };
    const custom = (customWidthMm: number, customHeightMm: number) => ({
      sizeId: 'custom',
      customWidthMm,
      customHeightMm,
    });
    expect(customSizeHint(custom(40, 90), min)).toEqual({
      text: "This layout needs at least 60 × 30 mm — we'll use 60 × 90 mm.",
      warning: true,
    });
    expect(customSizeHint(custom(500, 20), min)).toEqual({
      text: "This layout needs at least 60 × 30 mm — we'll use 450 × 30 mm.",
      warning: true,
    });
    expect(customSizeHint(custom(500, 90), min)).toEqual({
      text: "From 60 × 30 mm up to 450 mm per side for this layout — we'll fit it into that range.",
      warning: true,
    });
    expect(customSizeHint(custom(90, 90), min)).toEqual({
      text: 'From 60 × 30 mm up to 450 mm per side for this layout.',
      warning: false,
    });
    expect(customSizeHint(custom(40, 20), undefined)).toEqual({
      text: 'Any size from 10 to 450 mm per side.',
      warning: false,
    });
    expect(customSizeHint(custom(5, 20), undefined)).toEqual({
      text: "Sizes run from 10 to 450 mm per side — we'll fit it into that range.",
      warning: true,
    });
  });

  it('clamps custom sizes to the supported range', () => {
    expect(
      sizeFromChoice({
        sizeId: 'custom',
        customWidthMm: 2,
        customHeightMm: 9999,
      }),
    ).toEqual({ widthMm: 10, heightMm: 450, sizeId: null });
  });

  it('offers a template its suited size categories and its default size', () => {
    const ids = templateSizeOptions(getTemplate('hangtag-classic')).map((size) => size.id);
    expect(ids).toContain('hangtag-50x90');
    expect(ids).toContain('care-label-40x60');
    expect(ids).not.toContain('shelf-60x30');
  });

  it.each(['hangtag-classic', 'hangtag-sale', 'hangtag-minimal'])(
    'keeps %s off stock too small for a hang-tag layout',
    (id) => {
      const ids = templateSizeOptions(getTemplate(id)).map((size) => size.id);
      expect(ids).not.toContain('jewelry-45x10');
      expect(ids).not.toContain('size-sticker-30x20');
    },
  );

  it.each(TEMPLATES)(
    'never offers $id at a size where its sample type overflows at the 4 pt floor',
    (template) => {
      const preview = templatePreviewContext(template, DEFAULT_SETTINGS);
      const crushed: string[] = [];
      for (const size of templateSizeOptions(template)) {
        const data = instantiateTemplate({
          template,
          size: makeLabelSize(size.id),
        });
        const { primitives } = resolveLabel(data, preview.product, {
          settings: preview.settings,
          measurer: approximateMeasurer,
        });
        for (const primitive of primitives) {
          if (primitive.kind !== 'text' || primitive.sizePt > 4.01) continue;
          const block = ptToMm(primitive.sizePt * primitive.lineHeight * primitive.lines.length);
          const widest = Math.max(...primitive.lines.map((line) => line.widthMm));
          if (block > primitive.frame.hMm + 0.01 || widest > primitive.frame.wMm + 0.01) {
            crushed.push(`${size.id}:${primitive.elementId}`);
          }
        }
      }
      expect(crushed).toEqual([]);
    },
  );

  it.each(TEMPLATES)(
    'offers $id only where its type, price and barcode stay usable',
    (template) => {
      const preview = templatePreviewContext(template, DEFAULT_SETTINGS);
      const problems: string[] = [];
      for (const size of templateSizeOptions(template)) {
        for (const theme of template.themes) {
          const at = `${size.id}:${theme.id}`;
          const data = instantiateTemplate({
            template,
            themeId: theme.id,
            size: makeLabelSize(size.id),
          });
          const { primitives } = resolveLabel(data, preview.product, {
            settings: preview.settings,
            measurer: approximateMeasurer,
          });
          let largestPrice: number | null = null;
          for (const primitive of primitives) {
            if (primitive.kind !== 'text') continue;
            if (primitive.lines.every((line) => line.widthMm === 0)) continue;
            // Autofit stops at 4 pt; anything this close was squeezed to it.
            if (primitive.sizePt < 4.25) {
              problems.push(`${at}:${primitive.elementId}@${primitive.sizePt}`);
            }
            const element = data.elements.find((candidate) => candidate.id === primitive.elementId);
            if (element?.type === 'price') {
              largestPrice = Math.max(largestPrice ?? 0, primitive.sizePt);
            }
          }
          if (largestPrice !== null && largestPrice < 9) {
            problems.push(`${at}:price@${largestPrice}`);
          }
          for (const element of data.elements) {
            if (element.type !== 'barcode') continue;
            const { wMm, hMm } = element.frame;
            // An EAN-13 narrower than 12 mm has modules finer than 0.11 mm.
            if (wMm < 12 || hMm < 2.5) {
              problems.push(`${at}:${element.id}@${wMm}x${hMm}`);
            }
          }
        }
      }
      expect(problems).toEqual([]);
    },
  );

  it.each([
    ['shelf-strip', 'shelf-38x25'],
    ['shelf-strip', 'shelf-60x30'],
    ['shelf-sale', 'roll-dymo-30332'],
    ['shelf-sale', 'roll-thermal-30x20mm'],
    ['shelf-classic', 'sticker-38x21'],
    ['shelf-bilingual', 'shelf-38x25'],
    ['price-cube', 'roll-thermal-30x20mm'],
    ['fresh-market', 'shelf-38x25'],
    ['promo-burst', 'shelf-38x25'],
    ['size-run', 'size-sticker-30x20'],
    ['percent-banner', 'sticker-38x21'],
    ['holiday-deal', 'sticker-38x21'],
    ['jewelry-barbell', 'hangtag-50x90'],
    ['jewelry-barbell', 'care-label-40x60'],
  ])('no longer offers %s on %s', (id, sizeId) => {
    const ids = templateSizeOptions(getTemplate(id)).map((size) => size.id);
    expect(ids).not.toContain(sizeId);
    expect(ids).toContain(getTemplate(id).defaultSizeId);
  });

  it('formats millimetre dimensions', () => {
    expect(formatSizeMm(210, 297)).toBe('210 × 297 mm');
    expect(formatSizeMm(62.54, 29)).toBe('62.5 × 29 mm');
  });
});
