import { describe, expect, it, vi } from 'vitest';
import type { LabelNodeShape, ProjectSummary } from '../lib/types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import {
  filterGalleryTemplates,
  readGalleryParams,
  readGalleryTemplateId,
} from '../gallery/galleryState';
import { TEMPLATES } from '@linearbits/label-templates';
import {
  STORAGE_BUDGET_BYTES,
  blockStrayFileDrop,
  checklistSignals,
  cleanProjectName,
  customTemplateGallerySearch,
  deleteConfirmCopy,
  deriveChecklist,
  filterProjects,
  formatBytes,
  greetingFor,
  greetingLine,
  hasBoundDesign,
  hasBrandKit,
  hasDraggedFiles,
  isPlainLeftClick,
  normalizeDashboardPrefs,
  pluralize,
  projectMetaLine,
  shortcutFor,
  showsWorkspaceCard,
  sortProjects,
  suggestTemplates,
  summarizeWorkspace,
  templateGallerySearch,
  validateProjectFile,
  withLiveSummary,
} from './dashboardData';

const NOW = Date.UTC(2026, 8, 11, 12, 0, 0);
const ago = (ms: number) => new Date(NOW - ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

function summary(
  id: string,
  name: string,
  updatedAt: string,
  labelCount = 0,
  productCount = 0,
): ProjectSummary {
  return { id, name, updatedAt, labelCount, productCount };
}

function node(productId: string | null): LabelNodeShape {
  return {
    id: `n-${productId ?? 'none'}`,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: 'Tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

describe('greetingFor', () => {
  it("switches at 5, 12 and 17 o'clock", () => {
    expect(greetingFor(4)).toBe('Good evening');
    expect(greetingFor(5)).toBe('Good morning');
    expect(greetingFor(11)).toBe('Good morning');
    expect(greetingFor(12)).toBe('Good afternoon');
    expect(greetingFor(16)).toBe('Good afternoon');
    expect(greetingFor(17)).toBe('Good evening');
    expect(greetingFor(23)).toBe('Good evening');
  });

  it('wraps out-of-range hours', () => {
    expect(greetingFor(24)).toBe('Good evening');
    expect(greetingFor(29)).toBe('Good morning');
    expect(greetingFor(-1)).toBe('Good evening');
  });
});

describe('greetingLine', () => {
  it('adds a tidied store name when one is set', () => {
    const morning = new Date(2026, 8, 11, 9, 30);
    expect(greetingLine(morning, '  Cairo   Market ')).toBe('Good morning, Cairo Market');
    expect(greetingLine(morning, '')).toBe('Good morning');
    expect(greetingLine(morning, undefined)).toBe('Good morning');
    expect(greetingLine(new Date(2026, 8, 11, 14), '   ')).toBe('Good afternoon');
  });
});

describe('counts and sizes', () => {
  it('pluralizes with grouped numbers', () => {
    expect(pluralize(0, 'design')).toBe('0 designs');
    expect(pluralize(1, 'design')).toBe('1 design');
    expect(pluralize(1200, 'product')).toBe('1,200 products');
    expect(pluralize(2, 'copy', 'copies')).toBe('2 copies');
  });

  it('builds the card meta line and survives bad counts', () => {
    expect(projectMetaLine({ labelCount: 6, productCount: 1 })).toBe('6 designs · 1 product');
    expect(projectMetaLine({ labelCount: Number.NaN, productCount: -3 })).toBe(
      '0 designs · 0 products',
    );
  });

  it('formats bytes like a file browser', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2048)).toBe('2 KB');
    expect(formatBytes(1.5 * 1024 * 1024)).toBe('1.5 MB');
    expect(formatBytes(Number.NaN)).toBe('0 B');
  });
});

describe('summarizeWorkspace', () => {
  it('totals designs and products across projects', () => {
    const result = summarizeWorkspace(
      [summary('a', 'A', ago(0), 3, 10), summary('b', 'B', ago(0), 2, 5)],
      4,
      STORAGE_BUDGET_BYTES / 2,
    );
    expect(result).toMatchObject({
      projects: 2,
      designs: 5,
      products: 15,
      templates: 4,
      usageRatio: 0.5,
      usageLevel: 'ok',
    });
  });

  it('caps the ratio and flags a nearly full store', () => {
    const result = summarizeWorkspace([], 0, STORAGE_BUDGET_BYTES * 2);
    expect(result.usageRatio).toBe(1);
    expect(result.usageLevel).toBe('full');
    expect(summarizeWorkspace([], 0, 10, 0).usageRatio).toBe(0);
    expect(summarizeWorkspace([], 0, 10, 0).usageLevel).toBe('ok');
  });

  it("reads the same bytes on the studio's scale: amber from 70%, red from 90%", () => {
    const level = (ratio: number) =>
      summarizeWorkspace([], 0, STORAGE_BUDGET_BYTES * ratio).usageLevel;
    expect(level(0)).toBe('ok');
    expect(level(0.69)).toBe('ok');
    expect(level(0.7)).toBe('warn');
    expect(level(0.75)).toBe('warn');
    expect(level(0.9)).toBe('full');
    expect(level(0.92)).toBe('full');
    expect(summarizeWorkspace([], 0, Number.NaN).usageLevel).toBe('ok');
  });

  it('assumes writable unless told otherwise', () => {
    expect(summarizeWorkspace([], 0, STORAGE_BUDGET_BYTES / 2).writable).toBe(true);
  });

  it('carries a failed write probe through, whatever the meter reads', () => {
    // Other apps on the origin can exhaust the quota while PriceTag's own
    // share still looks small, so a failed probe turns the meter red too.
    const result = summarizeWorkspace(
      [summary('a', 'A', ago(0), 1, 1)],
      0,
      1024,
      STORAGE_BUDGET_BYTES,
      false,
    );
    expect(result.usageRatio).toBeLessThan(0.01);
    expect(result.usageLevel).toBe('full');
    expect(result.writable).toBe(false);
    expect(result.projects).toBe(1);
  });
});

describe('showsWorkspaceCard', () => {
  it('waits for a first project while storage works', () => {
    expect(showsWorkspaceCard(summarizeWorkspace([], 0, 0))).toBe(false);
    expect(showsWorkspaceCard(summarizeWorkspace([summary('a', 'A', ago(0))], 0, 0))).toBe(true);
  });

  it('shows on first run when nothing can be saved', () => {
    expect(showsWorkspaceCard(summarizeWorkspace([], 0, 0, STORAGE_BUDGET_BYTES, false))).toBe(
      true,
    );
  });
});

describe('project list helpers', () => {
  const list = [
    summary('old', 'Zebra deals', ago(3 * DAY)),
    summary('new', 'apple promo', ago(1 * HOUR)),
    summary('mid', 'Mango week', ago(1 * DAY)),
  ];

  it('finds an exact project ID, identifies empty projects and combines content filters', () => {
    const samples = [
      { ...list[0]!, id: 'sale-1', name: 'Spring sale', productCount: 2, labelCount: 1 },
      { ...list[1]!, id: 'sale-10', name: 'Summer sale', productCount: 0, labelCount: 1 },
      { ...list[2]!, id: 'draft', name: 'New draft', productCount: 0, labelCount: 0 },
    ];
    expect(filterProjects(samples, 'id:sale-1').map((p) => p.id)).toEqual(['sale-1']);
    expect(filterProjects(samples, 'sale has:labels has:products').map((p) => p.id)).toEqual([
      'sale-1',
    ]);
    expect(filterProjects(samples, 'is:empty').map((p) => p.id)).toEqual(['draft']);
  });

  it('sorts by most recent edit, or by name', () => {
    expect(sortProjects(list).map((p) => p.id)).toEqual(['new', 'mid', 'old']);
    expect(sortProjects(list, 'name').map((p) => p.id)).toEqual(['new', 'mid', 'old']);
    expect(list[0]?.id).toBe('old');
  });

  it('breaks updatedAt ties by name', () => {
    const tie = [summary('b', 'Beta', ago(0)), summary('a', 'Alpha', ago(0))];
    expect(sortProjects(tie).map((p) => p.id)).toEqual(['a', 'b']);
  });

  it('swaps in the live summary but never adds an unsaved project', () => {
    const live = summary('old', 'Zebra deals (live)', ago(0), 9, 9);
    const merged = withLiveSummary(list, live);
    expect(merged[0]).toEqual(live);
    expect(merged).toHaveLength(3);
    const ghost = summary('ghost', 'Scratch', ago(0));
    expect(withLiveSummary(list, ghost).map((p) => p.id)).not.toContain('ghost');
    expect(withLiveSummary(list, null).map((p) => p.id)).toEqual(['new', 'mid', 'old']);
  });

  it('filters by every word, ignoring case and accents', () => {
    const named = [
      summary('1', 'Café Ramadan offers', ago(0)),
      summary('2', 'Summer fashion markdown', ago(0)),
      summary('3', 'عروض رمضان', ago(0)),
    ];
    expect(filterProjects(named, 'cafe').map((p) => p.id)).toEqual(['1']);
    expect(filterProjects(named, 'RAMADAN  offers').map((p) => p.id)).toEqual(['1']);
    expect(filterProjects(named, 'fashion mark').map((p) => p.id)).toEqual(['2']);
    expect(filterProjects(named, 'رمضان').map((p) => p.id)).toEqual(['3']);
    expect(filterProjects(named, 'رَمَضان').map((p) => p.id)).toEqual(['3']);
    expect(filterProjects(named, '   ')).toHaveLength(3);
    expect(filterProjects(named, 'nothing here')).toHaveLength(0);
  });

  it('folds Arabic spellings the way template search does', () => {
    const named = [
      summary('1', 'عروض أحمد', ago(0)),
      summary('2', 'مكتبة الإسراء', ago(0)),
      summary('3', 'حلويات مصطفى', ago(0)),
    ];
    expect(filterProjects(named, 'احمد').map((p) => p.id)).toEqual(['1']);
    expect(filterProjects(named, 'مكتبه الاسراء').map((p) => p.id)).toEqual(['2']);
    expect(filterProjects(named, 'مصطفي').map((p) => p.id)).toEqual(['3']);
    expect(filterProjects(named, 'حلـويات').map((p) => p.id)).toEqual(['3']);
  });

  it('cleans names and falls back when empty', () => {
    expect(cleanProjectName('  Eid   sale ', 'Old')).toBe('Eid sale');
    expect(cleanProjectName('   ', 'Old')).toBe('Old');
    expect(cleanProjectName('x'.repeat(200), 'Old')).toHaveLength(120);
  });

  it("says a delete is permanent, the open project's included", () => {
    const busy = { labelCount: 3, productCount: 1 };
    expect(deleteConfirmCopy(busy, false, true)).toBe(
      'Its 3 designs and 1 product are removed from this browser. This can’t be undone.',
    );
    expect(deleteConfirmCopy(busy, true, true)).toBe(
      'Its 3 designs and 1 product are removed from this browser. This can’t be undone. Your next most recent project opens in its place.',
    );
    expect(deleteConfirmCopy({ labelCount: 0, productCount: 0 }, true, false)).toBe(
      'It is removed from this browser. This can’t be undone. A new sample project opens in its place, unsaved until you edit it.',
    );
  });
});

describe('checklist', () => {
  it('derives progress and the next step from signals', () => {
    const empty = deriveChecklist({
      hasDesign: false,
      hasBoundDesign: false,
      hasBrandKit: false,
      hasCustomTemplate: false,
    });
    expect(empty.done).toBe(0);
    expect(empty.total).toBe(4);
    expect(empty.complete).toBe(false);
    expect(empty.next?.id).toBe('design');

    const partial = deriveChecklist({
      hasDesign: true,
      hasBoundDesign: false,
      hasBrandKit: true,
      hasCustomTemplate: false,
    });
    expect(partial.done).toBe(2);
    expect(partial.ratio).toBe(0.5);
    expect(partial.next?.id).toBe('bind');
    expect(partial.steps.map((s) => [s.id, s.done])).toEqual([
      ['design', true],
      ['bind', false],
      ['brand', true],
      ['template', false],
    ]);

    const all = deriveChecklist({
      hasDesign: true,
      hasBoundDesign: true,
      hasBrandKit: true,
      hasCustomTemplate: true,
    });
    expect(all.complete).toBe(true);
    expect(all.next).toBeNull();
  });

  it('detects a brand kit from name, logo or non-default colors', () => {
    expect(hasBrandKit(undefined)).toBe(false);
    expect(hasBrandKit(DEFAULT_SETTINGS)).toBe(false);
    expect(hasBrandKit({ ...DEFAULT_SETTINGS, storeName: '  ' })).toBe(false);
    expect(hasBrandKit({ ...DEFAULT_SETTINGS, storeName: 'Souq' })).toBe(true);
    expect(
      hasBrandKit({
        ...DEFAULT_SETTINGS,
        storeLogo: 'data:image/png;base64,AAAA',
      }),
    ).toBe(true);
    expect(
      hasBrandKit({
        ...DEFAULT_SETTINGS,
        brandColors: {
          primary: '#0B57D0',
          secondary: '#172033',
          accent: '#EF4444',
        },
      }),
    ).toBe(false);
    expect(
      hasBrandKit({
        ...DEFAULT_SETTINGS,
        brandColors: {
          primary: '#123456',
          secondary: '#172033',
          accent: '#ef4444',
        },
      }),
    ).toBe(true);
  });

  it('only counts a binding to a product that still exists', () => {
    const product = { id: 'p1', name: 'Milk', price: 1999 };
    expect(hasBoundDesign({ nodes: [node(null)], products: {} })).toBe(false);
    expect(hasBoundDesign({ nodes: [node('p1')], products: {} })).toBe(false);
    expect(hasBoundDesign({ nodes: [node('p1')], products: { p1: product } })).toBe(true);
  });

  it('reads signals from real workspace state', () => {
    const product = { id: 'p1', name: 'Milk', price: 1999 };
    const blank = { nodes: [], products: {}, settings: DEFAULT_SETTINGS };
    expect(
      checklistSignals({
        docs: [blank],
        designCount: 0,
        customTemplateCount: 0,
      }),
    ).toEqual({
      hasDesign: false,
      hasBoundDesign: false,
      hasBrandKit: false,
      hasCustomTemplate: false,
    });
    expect(
      checklistSignals({
        docs: [
          blank,
          {
            nodes: [node('p1')],
            products: { p1: product },
            settings: { ...DEFAULT_SETTINGS, storeName: 'Souq' },
          },
        ],
        designCount: 0,
        customTemplateCount: 2,
      }),
    ).toEqual({
      hasDesign: true,
      hasBoundDesign: true,
      hasBrandKit: true,
      hasCustomTemplate: true,
    });
    expect(checklistSignals({ docs: [], designCount: 3, customTemplateCount: 0 }).hasDesign).toBe(
      true,
    );
  });
});

describe('dashboard preferences', () => {
  it('normalizes anything into safe defaults', () => {
    expect(normalizeDashboardPrefs(undefined)).toEqual({
      checklistDismissed: false,
      whatsNewExpanded: false,
    });
    expect(normalizeDashboardPrefs('nope')).toEqual({
      checklistDismissed: false,
      whatsNewExpanded: false,
    });
    expect(
      normalizeDashboardPrefs({
        checklistDismissed: 'yes',
        whatsNewExpanded: 1,
      }),
    ).toEqual({ checklistDismissed: false, whatsNewExpanded: false });
    expect(
      normalizeDashboardPrefs({
        checklistDismissed: true,
        whatsNewExpanded: true,
        extra: 1,
      }),
    ).toEqual({ checklistDismissed: true, whatsNewExpanded: true });
  });
});

describe('keyboard shortcuts', () => {
  const key = (value: string, extra: Partial<Parameters<typeof shortcutFor>[0]> = {}) =>
    shortcutFor({
      key: value,
      metaKey: false,
      ctrlKey: false,
      altKey: false,
      target: { tagName: 'BODY' },
      ...extra,
    });

  it('maps / and N, but not while typing or with modifiers', () => {
    expect(key('/')).toBe('search');
    expect(key('n')).toBe('new');
    expect(key('N')).toBe('new');
    expect(key('x')).toBeNull();
    expect(key('n', { target: { tagName: 'INPUT' } })).toBeNull();
    expect(key('n', { metaKey: true })).toBeNull();
    expect(key('n', { ctrlKey: true })).toBeNull();
    expect(key('/', { altKey: true })).toBeNull();
    expect(key('/', { defaultPrevented: true })).toBeNull();
  });

  it('leaves keys to an open card menu or delete confirmation', () => {
    const within = (role: string | null) => ({
      tagName: 'BUTTON',
      closest: (selector: string) =>
        selector.split(',').some((part) => part.trim() === `[role="${role}"]`) ? {} : null,
    });
    expect(key('n', { target: within('alertdialog') })).toBeNull();
    expect(key('/', { target: within('alertdialog') })).toBeNull();
    expect(key('n', { target: within('menu') })).toBeNull();
    expect(key('n', { target: within('dialog') })).toBeNull();
    expect(key('n', { target: within(null) })).toBe('new');
  });

  it('only hijacks plain left clicks on links', () => {
    const click = {
      button: 0,
      metaKey: false,
      ctrlKey: false,
      shiftKey: false,
      altKey: false,
    };
    expect(isPlainLeftClick(click)).toBe(true);
    expect(isPlainLeftClick({ ...click, button: 1 })).toBe(false);
    expect(isPlainLeftClick({ ...click, metaKey: true })).toBe(false);
    expect(isPlainLeftClick({ ...click, shiftKey: true })).toBe(false);
  });
});

describe('stray file drops', () => {
  const drag = (type: string, types: string[], defaultPrevented = false) => ({
    type,
    defaultPrevented,
    dataTransfer: { types, dropEffect: 'copy' },
    preventDefault: vi.fn(),
  });

  it('recognizes drags that carry files', () => {
    expect(hasDraggedFiles({ types: ['Files'] })).toBe(true);
    expect(hasDraggedFiles({ types: ['text/plain', 'text/uri-list'] })).toBe(false);
    expect(hasDraggedFiles(null)).toBe(false);
  });

  it('refuses a file dragged or dropped outside the import card', () => {
    const over = drag('dragover', ['Files']);
    blockStrayFileDrop(over);
    expect(over.preventDefault).toHaveBeenCalled();
    expect(over.dataTransfer.dropEffect).toBe('none');

    const drop = drag('drop', ['Files']);
    blockStrayFileDrop(drop);
    expect(drop.preventDefault).toHaveBeenCalled();
  });

  it("leaves the import card's own drop and non-file drags alone", () => {
    const handled = drag('dragover', ['Files'], true);
    blockStrayFileDrop(handled);
    expect(handled.preventDefault).not.toHaveBeenCalled();
    expect(handled.dataTransfer.dropEffect).toBe('copy');

    const text = drag('drop', ['text/plain']);
    blockStrayFileDrop(text);
    expect(text.preventDefault).not.toHaveBeenCalled();
  });
});

describe('validateProjectFile', () => {
  it('accepts json and rejects the wrong kind of file', () => {
    expect(validateProjectFile({ name: 'promo.json', size: 100 })).toBeNull();
    expect(
      validateProjectFile({
        name: 'export',
        size: 100,
        type: 'application/json',
      }),
    ).toBeNull();
    expect(validateProjectFile({ name: 'tags.csv', size: 100 })).toMatch(/\.json/);
    expect(validateProjectFile({ name: 'a.json', size: 0 })).toMatch(/empty/);
    expect(validateProjectFile({ name: 'a.json', size: 11 * 1024 * 1024 })).toMatch(/10 MB/);
  });
});

describe('template suggestions', () => {
  const templates = ['a', 'b', 'c', 'd', 'e'].map((id) => ({ id }));

  it('orders favorites, then recents, then featured, without repeats', () => {
    const result = suggestTemplates(
      templates,
      { favoriteIds: ['c', 'missing'], recentIds: ['c', 'a'] },
      ['a', 'e', 'b'],
    );
    expect(result.map((entry) => [entry.template.id, entry.reason])).toEqual([
      ['c', 'favorite'],
      ['a', 'recent'],
      ['e', 'featured'],
      ['b', 'featured'],
    ]);
  });

  it('respects the limit', () => {
    const result = suggestTemplates(
      templates,
      { favoriteIds: ['a', 'b'], recentIds: ['c'] },
      ['d', 'e'],
      3,
    );
    expect(result.map((entry) => entry.template.id)).toEqual(['a', 'b', 'c']);
  });

  it.each(TEMPLATES)(
    'deep-links the $id card to a gallery grid that still shows it',
    (template) => {
      const search = templateGallerySearch(template);
      const { filter, query } = readGalleryParams(search);
      expect(readGalleryTemplateId(search)).toBe(template.id);
      expect(
        filterGalleryTemplates(TEMPLATES, filter, query, {
          favoriteIds: [],
          recentIds: [],
        }).map((candidate) => candidate.id),
      ).toContain(template.id);
    },
  );

  it('builds gallery deep links that round-trip', () => {
    const search = templateGallerySearch({
      id: 'shelf-sale',
      name: 'Shelf Sale & more',
      category: 'sale',
    });
    const params = new URLSearchParams(search);
    expect(search.startsWith('?')).toBe(true);
    expect(params.get('filter')).toBe('sale');
    expect(params.get('q')).toBe('Shelf Sale & more');
    expect(params.get('template')).toBe('shelf-sale');
    const arabic = new URLSearchParams(
      templateGallerySearch({
        id: 'arabic-weekly-grocery',
        name: 'عروض الأسبوع',
        category: 'ads',
      }),
    );
    expect(arabic.get('q')).toBe('عروض الأسبوع');
    expect(arabic.get('template')).toBe('arabic-weekly-grocery');
    expect(customTemplateGallerySearch()).toBe('?filter=custom');
    expect(new URLSearchParams(customTemplateGallerySearch('My tag')).get('q')).toBe('My tag');
  });
});
