import { describe, expect, it, vi } from 'vitest';
import type { LabelData, LabelElement } from '../../lib/types';
import { DEFAULT_BRAND_PALETTE } from '../../lib/brandKit';
import { BADGES } from '../../lib/badges';
import { MemoryStorage } from '../../test/memoryStorage';
import {
  BADGE_LANGUAGE_STORAGE_KEY,
  LOGO_IMPORT,
  adChecklist,
  badgeSections,
  blurOnEnter,
  createSectionKey,
  readCreateSectionOpen,
  readPanelTab,
  writePanelTab,
  writeCreateSectionOpen,
  contrastGrade,
  dragHasFiles,
  dragMayHoldPhotos,
  paletteChecks,
  photoFileProblem,
  readBadgeLanguage,
  writeBadgeLanguage,
  productsDragKind,
  productsDropAction,
} from './designPanelModel';

describe('photoFileProblem', () => {
  it('accepts PNG, JPG and WebP photos', () => {
    expect(photoFileProblem({ name: 'a.png', type: 'image/png', size: 10 })).toBeNull();
    expect(photoFileProblem({ name: 'a.jpg', type: 'image/jpeg', size: 10 })).toBeNull();
    expect(photoFileProblem({ name: 'a.webp', type: 'image/webp', size: 10 })).toBeNull();
  });

  it('names the file when the type is wrong', () => {
    expect(photoFileProblem({ name: 'menu.pdf', type: 'application/pdf', size: 9 })).toBe(
      '“menu.pdf” isn’t a PNG, JPG or WebP image.',
    );
  });

  it('rejects empty and oversized files', () => {
    expect(photoFileProblem({ name: 'a.png', type: 'image/png', size: 0 })).toMatch(/empty/);
    expect(
      photoFileProblem({
        name: 'a.png',
        type: 'image/png',
        size: 26 * 1024 * 1024,
      }),
    ).toMatch(/25 MB/);
  });

  it('calls a logo a logo', () => {
    const huge = {
      name: 'logo.png',
      type: 'image/png',
      size: 26 * 1024 * 1024,
    };
    expect(photoFileProblem(huge)).toBe('That photo is over 25 MB — export a smaller copy first.');
    expect(photoFileProblem(huge, 'logo')).toBe(
      'That logo is over 25 MB — export a smaller copy first.',
    );
  });

  it('only treats file drags as droppable', () => {
    expect(dragHasFiles(['Files'])).toBe(true);
    expect(dragHasFiles(['text/plain'])).toBe(false);
  });
});

describe('productsDropAction', () => {
  const file = (name: string, type = '') => ({ name, type });

  it('opens photo matching when any photo is dropped', () => {
    expect(productsDropAction([file('rice.jpg', 'image/jpeg')])).toBe('photos');
    expect(
      productsDropAction([file('prices.csv', 'text/csv'), file('rice.webp', 'image/webp')]),
    ).toBe('photos');
  });

  it('opens the import dialog for a drop of only price lists', () => {
    expect(productsDropAction([file('prices.csv', 'text/csv')])).toBe('import');
    expect(
      productsDropAction([
        file('Prices.XLSX'),
        file('pos-export.tsv', 'text/tab-separated-values'),
      ]),
    ).toBe('import');
  });

  it('ignores other files and empty drops', () => {
    expect(productsDropAction([file('menu.pdf', 'application/pdf')])).toBe('ignore');
    expect(productsDropAction([file('prices.csv'), file('menu.pdf')])).toBe('ignore');
    expect(productsDropAction([])).toBe('ignore');
  });
});

describe('dragMayHoldPhotos', () => {
  it('shows the photo overlay only when a dragged file can be a photo', () => {
    expect(dragMayHoldPhotos([{ kind: 'file', type: 'image/png' }])).toBe(true);
    expect(
      dragMayHoldPhotos([
        { kind: 'file', type: 'text/csv' },
        { kind: 'file', type: 'image/jpeg' },
      ]),
    ).toBe(true);
    expect(dragMayHoldPhotos([{ kind: 'file', type: 'text/csv' }])).toBe(false);
  });

  it('gives files with a hidden type the benefit of the doubt', () => {
    expect(dragMayHoldPhotos([{ kind: 'file', type: '' }])).toBe(true);
    expect(dragMayHoldPhotos([])).toBe(true);
  });
});

describe('productsDragKind', () => {
  const files = (...types: string[]) => types.map((type) => ({ kind: 'file', type }));

  it('tells a price list drag apart from a photo drag', () => {
    expect(productsDragKind(files('text/csv'))).toBe('prices');
    expect(
      productsDragKind(
        files(
          'text/tab-separated-values',
          'application/vnd.ms-excel',
          'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        ),
      ),
    ).toBe('prices');
    expect(productsDragKind(files('text/csv', 'image/png'))).toBe('photos');
    // A file with a hidden type may still be a photo.
    expect(productsDragKind(files('text/csv', ''))).toBe('photos');
  });

  it("promises nothing for files the panel can't take", () => {
    expect(productsDragKind(files('application/pdf'))).toBeNull();
    expect(productsDragKind(files('text/csv', 'application/zip'))).toBeNull();
  });
});

describe('contrastGrade', () => {
  it('maps ratios onto WCAG levels', () => {
    expect(contrastGrade(8)).toBe('AAA');
    expect(contrastGrade(4.5)).toBe('AA');
    expect(contrastGrade(3.2)).toBe('AA Large');
    expect(contrastGrade(2)).toBe('Low');
  });
});

describe('paletteChecks', () => {
  it('checks white copy on the fills and ink on white', () => {
    const checks = paletteChecks(DEFAULT_BRAND_PALETTE);
    expect(checks.map((check) => check.id)).toEqual(['primary', 'accent', 'secondary']);
    expect(checks[0]!.grade).toBe('AA');
    expect(checks[2]!.grade).toBe('AAA');
    expect(checks[1]!.ratio).toBeGreaterThan(3);
    expect(checks[1]!.ratio).toBeLessThan(4.5);
  });

  it('reports a pale fill as low contrast', () => {
    const [primary] = paletteChecks({
      ...DEFAULT_BRAND_PALETTE,
      primary: '#fde68a',
    });
    expect(primary!.grade).toBe('Low');
  });
});

describe('adChecklist', () => {
  const base: LabelData = {
    name: 'Ad',
    templateId: 'tpl',
    size: { widthMm: 100, heightMm: 75, sizeId: 'custom' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  };
  const frame = { xMm: 0, yMm: 0, wMm: 10, hMm: 10 };
  const emptyImage = {
    id: 'img',
    type: 'image',
    frame,
    src: '',
    fit: 'cover',
  } as LabelElement;

  it('starts with nothing done', () => {
    expect(adChecklist(base, null).every((step) => !step.done)).toBe(true);
  });

  it('counts an empty image slot as a photo only when the product has one', () => {
    const data = { ...base, elements: [emptyImage] };
    expect(adChecklist(data, null)[0]!.done).toBe(false);
    expect(adChecklist(data, { id: 'p', name: 'P', price: 1, imageSrc: 'data:x' })[0]!.done).toBe(
      true,
    );
  });

  it('marks product and price steps', () => {
    const price = {
      id: 'pr',
      type: 'price',
      frame,
      field: 'price',
    } as unknown as LabelElement;
    const steps = adChecklist(
      { ...base, elements: [price] },
      {
        id: 'p',
        name: 'P',
        price: 1,
      },
    );
    expect(steps.map((step) => step.done)).toEqual([false, true, true]);
  });
});

describe('badge language preference', () => {
  it('defaults to bilingual and remembers the last choice', () => {
    const storage = new MemoryStorage();
    expect(readBadgeLanguage(storage)).toBe('bilingual');
    writeBadgeLanguage('ar', storage);
    expect(storage.getItem(BADGE_LANGUAGE_STORAGE_KEY)).toBe('ar');
    expect(readBadgeLanguage(storage)).toBe('ar');
  });

  it('ignores junk and blocked storage', () => {
    const storage = new MemoryStorage();
    storage.setItem(BADGE_LANGUAGE_STORAGE_KEY, 'fr');
    expect(readBadgeLanguage(storage)).toBe('bilingual');
    expect(readBadgeLanguage(null)).toBe('bilingual');
    const blocked = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    };
    expect(readBadgeLanguage(blocked)).toBe('bilingual');
    expect(() => writeBadgeLanguage('en', blocked)).not.toThrow();
  });
});

describe('badgeSections', () => {
  it('groups every badge exactly once, claims first', () => {
    const sections = badgeSections();
    expect(sections.map((section) => section.id)).toEqual(['claims', 'seasonal']);
    expect(sections.flatMap((section) => section.badges.map((badge) => badge.id))).toEqual(
      BADGES.map((badge) => badge.id),
    );
  });
});

describe('brand kit fields', () => {
  it('commits a text field on Enter only', () => {
    const blur = vi.fn();
    blurOnEnter({ key: 'a', currentTarget: { blur } });
    blurOnEnter({ key: 'Escape', currentTarget: { blur } });
    expect(blur).not.toHaveBeenCalled();
    blurOnEnter({ key: 'Enter', currentTarget: { blur } });
    expect(blur).toHaveBeenCalledOnce();
  });

  it('never tells a logo that will not fit to become a JPG', () => {
    expect(LOGO_IMPORT).toMatchObject({
      maxEdge: 1_000,
      minEdge: 400,
      maxBytes: 300_000,
    });
    expect(LOGO_IMPORT.tooBigMessage).toMatch(/transparent PNG/);
    expect(LOGO_IMPORT.tooBigMessage).not.toMatch(/JPG|WebP/);
  });
});

describe('Create section open state', () => {
  it('keys each section like the other panel preferences', () => {
    expect(createSectionKey('badges')).toBe('lb.erp.price-tags.create-section:badges:v1');
  });

  it('starts open and remembers a closed section', () => {
    const storage = new MemoryStorage();
    expect(readCreateSectionOpen('blocks', storage)).toBe(true);
    writeCreateSectionOpen('blocks', false, storage);
    expect(readCreateSectionOpen('blocks', storage)).toBe(false);
    expect(readCreateSectionOpen('badges', storage)).toBe(true);
    writeCreateSectionOpen('blocks', true, storage);
    expect(readCreateSectionOpen('blocks', storage)).toBe(true);
  });

  it('stays open when storage is missing or refuses', () => {
    expect(readCreateSectionOpen('blocks', null)).toBe(true);
    const broken = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    };
    expect(readCreateSectionOpen('blocks', broken)).toBe(true);
    expect(() => writeCreateSectionOpen('blocks', false, broken)).not.toThrow();
  });
});

describe('panel tab persistence', () => {
  it('round-trips the selected tab and rejects unknown values', () => {
    const storage = new MemoryStorage();
    expect(readPanelTab(storage)).toBe('create');
    writePanelTab('products', storage);
    expect(readPanelTab(storage)).toBe('products');
    writePanelTab('create', storage);
    expect(readPanelTab(storage)).toBe('create');
    expect(readPanelTab({ getItem: () => 'other' })).toBe('create');
  });

  it('works without browser storage or when access is denied', () => {
    const denied = () => {
      throw new Error('blocked');
    };
    expect(readPanelTab(null)).toBe('create');
    expect(readPanelTab({ getItem: denied })).toBe('create');
    expect(() => writePanelTab('products', { setItem: denied })).not.toThrow();
  });
});
