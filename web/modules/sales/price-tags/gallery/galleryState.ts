import { CUSTOM_SIZE_LIMITS, LABEL_SIZES, getLabelSize, makeLabelSize } from '../catalog/sizes';
import type { Mm, SizeDef } from '../lib/types';
import {
  isArabicTemplate,
  matchesTemplateQuery,
  normalizeTemplateSearchText,
} from './templateSearch';
import type { LabelTemplate } from '@linearbits/label-templates';

const GALLERY_FILTERS = [
  'all',
  'ads',
  'grocery',
  'clothing',
  'sale',
  'seasonal',
  'minimal',
  'bold',
  'labels',
  'shipping',
  'address',
  'barcode',
  'product',
  'badges',
  'brother',
  'thermal',
  'arabic',
  'favorites',
  'recent',
  'custom',
] as const;

export type GalleryFilter = (typeof GALLERY_FILTERS)[number];

export interface GalleryUrlState {
  filter: GalleryFilter;
  query: string;
  order?: string;
  shape?: string;
}

export function galleryView(search: string) {
  const params = new URLSearchParams(search);
  const order = params.get('order');
  const shape = params.get('shape');
  return {
    order: order === 'name' || order === 'size' ? order : '',
    shape: shape === 'portrait' || shape === 'landscape' || shape === 'square' ? shape : '',
  };
}

export function arrangeGallery<T extends { name: string; defaultSizeId: string }>(
  templates: readonly T[],
  view: ReturnType<typeof galleryView>,
): T[] {
  const size = (template: T) => defaultSizeChoice(template.defaultSizeId);
  const result = templates.filter((template) => {
    if (!view.shape) return true;
    const { customWidthMm: w, customHeightMm: h } = size(template);
    return view.shape === (w === h ? 'square' : w < h ? 'portrait' : 'landscape');
  });
  if (view.order === 'name') result.sort((a, b) => a.name.localeCompare(b.name));
  if (view.order === 'size') {
    const area = (template: T) => {
      const { customWidthMm: w, customHeightMm: h } = size(template);
      return w * h;
    };
    result.sort((a, b) => area(a) - area(b));
  }
  return result;
}

export interface GalleryCollections {
  favoriteIds: readonly string[];
  recentIds: readonly string[];
}

export type GalleryTemplate = Pick<
  LabelTemplate,
  'id' | 'category' | 'name' | 'description' | 'bestFor' | 'tags' | 'themes' | 'rtl' | 'defaults'
>;

const GALLERY_QUERY_MAX_LENGTH = 120;

export function isGalleryFilter(value: unknown): value is GalleryFilter {
  return typeof value === 'string' && (GALLERY_FILTERS as readonly string[]).includes(value);
}

/** Filters whose URL value is spelt as the interface spells them. */
const FILTER_URL_VALUES: Partial<Record<GalleryFilter, string>> = {
  favorites: 'favourites',
};

export function readGalleryParams(search: string): GalleryUrlState {
  const params = new URLSearchParams(search);
  const rawFilter = (params.get('filter') ?? '').trim().toLowerCase();
  // Links written before the British spelling still say "favorites".
  const filter: GalleryFilter = isGalleryFilter(rawFilter)
    ? rawFilter
    : rawFilter === FILTER_URL_VALUES.favorites
      ? 'favorites'
      : 'all';
  const query = (params.get('q') ?? '').trim().slice(0, GALLERY_QUERY_MAX_LENGTH);
  return { filter, query };
}

/**
 * Returns a `?…` search string (or "") that keeps unrelated params intact. A
 * `template` id replaces the deep-linked one, null drops it, and leaving it out
 * keeps whatever the URL had.
 */
export function writeGallerySearch(
  search: string,
  state: GalleryUrlState & { template?: string | null | undefined },
): string {
  const params = new URLSearchParams(search);
  if (state.filter === 'all') params.delete('filter');
  else params.set('filter', FILTER_URL_VALUES[state.filter] ?? state.filter);
  const query = state.query.trim();
  if (query === '') params.delete('q');
  else params.set('q', query);
  for (const key of ['order', 'shape'] as const) {
    const value = state[key];
    if (value) params.set(key, value);
    else if (value === '') params.delete(key);
  }
  if (state.template === null) params.delete('template');
  else if (state.template !== undefined) {
    params.set('template', state.template);
  }
  const serialized = params.toString();
  return serialized === '' ? '' : `?${serialized}`;
}

/** `?template=<id>`: the template a deep link opens the detail panel on. */
export function readGalleryTemplateId(search: string): string | null {
  const id = new URLSearchParams(search).get('template')?.trim();
  return id ? id : null;
}

const SHEET_STATE_KEY = 'templateSheet';

function historyRecord(state: unknown): Record<string, unknown> {
  return state !== null && typeof state === 'object' ? (state as Record<string, unknown>) : {};
}

/** Whether the phone details sheet was open when the gallery last wrote this history entry. */
export function recordedSheetState(state: unknown): boolean | null {
  const open = historyRecord(state)[SHEET_STATE_KEY];
  return typeof open === 'boolean' ? open : null;
}

/** A history state that also records whether the phone details sheet is open. */
export function withSheetState(state: unknown, open: boolean): Record<string, unknown> {
  return { ...historyRecord(state), [SHEET_STATE_KEY]: open };
}

/**
 * Whether a phone opens on a template's details sheet. The gallery writes
 * `template=` for every card that becomes active, filters included, so an
 * entry it already showed (a reload, Back/Forward) comes back as the user
 * left it; only a link from elsewhere opens the template it names.
 */
export function opensTemplateSheet(
  state: unknown,
  search: string,
  isTemplate: (id: string) => boolean,
): boolean {
  const linked = readGalleryTemplateId(search);
  if (linked === null || !isTemplate(linked)) return false;
  return recordedSheetState(state) ?? true;
}

const NEW_PROJECT_PARAM = 'new';

/** `?new=1`: the gallery was opened to start a new project with a template. */
export function isNewProjectSearch(search: string): boolean {
  return new URLSearchParams(search).get(NEW_PROJECT_PARAM) === '1';
}

export function withoutNewProjectFlag(search: string): string {
  const params = new URLSearchParams(search);
  params.delete(NEW_PROJECT_PARAM);
  const serialized = params.toString();
  return serialized === '' ? '' : `?${serialized}`;
}

/** The item that takes over focus when `key` leaves the list, if any. */
export function neighborKeyAfterRemoval(keys: readonly string[], key: string): string | null {
  const index = keys.indexOf(key);
  if (index < 0) return null;
  return keys[index + 1] ?? keys[index - 1] ?? null;
}

export function matchesCustomTemplateName(name: string, query: string): boolean {
  const tokens = normalizeTemplateSearchText(query).split(' ').filter(Boolean);
  if (tokens.length === 0) return true;
  const haystack = normalizeTemplateSearchText(name);
  return tokens.every((token) => haystack.includes(token));
}

function isLabelFilter(filter: GalleryFilter): boolean {
  return (
    filter === 'shipping' ||
    filter === 'address' ||
    filter === 'barcode' ||
    filter === 'product' ||
    filter === 'badges' ||
    filter === 'brother' ||
    filter === 'thermal'
  );
}

function matchesLabelFilter(template: GalleryTemplate, filter: GalleryFilter): boolean {
  if (filter === 'shipping') return template.tags.includes('shipping');
  if (filter === 'address')
    return template.tags.includes('address') || template.tags.includes('folder');
  if (filter === 'barcode')
    return template.tags.includes('barcode') && !template.tags.includes('shipping');
  if (filter === 'product')
    return (
      template.tags.includes('product') ||
      template.tags.includes('shelf') ||
      template.tags.includes('carton')
    );
  if (filter === 'badges') return template.tags.includes('badge');
  if (filter === 'sale')
    return (
      template.tags.includes('sale') ||
      template.tags.includes('clearance') ||
      template.tags.includes('price')
    );
  if (filter === 'brother')
    return (
      template.tags.includes('brother') ||
      template.id.startsWith('lbl-dk') ||
      template.id === 'lbl-small-price-sticker' ||
      template.id === 'lbl-sale-sticker-62mm' ||
      template.id === 'lbl-arabic-price-sticker' ||
      template.id === 'lbl-arabic-shipping'
    );
  if (filter === 'thermal')
    return (
      template.tags.includes('thermal') ||
      template.id.startsWith('lbl-thermal-') ||
      template.id === 'lbl-clearance-dot-label' ||
      template.id === 'lbl-arabic-price-sticker' ||
      template.id === 'lbl-arabic-product-60x40'
    );
  return false;
}

export function filterGalleryTemplates<T extends GalleryTemplate>(
  templates: readonly T[],
  filter: GalleryFilter,
  query: string,
  collections: GalleryCollections,
): T[] {
  if (filter === 'custom') return [];
  let candidates: T[];
  if (filter === 'favorites') {
    const favorites = new Set(collections.favoriteIds);
    candidates = templates.filter((template) => favorites.has(template.id));
  } else if (filter === 'recent') {
    const byId = new Map(templates.map((template) => [template.id, template]));
    candidates = collections.recentIds
      .map((id) => byId.get(id))
      .filter((template): template is T => template !== undefined);
  } else if (filter === 'arabic') {
    candidates = templates.filter(isArabicTemplate);
  } else if (filter === 'all') {
    candidates = [...templates];
  } else if (isLabelFilter(filter)) {
    candidates = templates.filter((template) => matchesLabelFilter(template, filter));
  } else if (filter === 'sale' && templates.some((template) => template.category === 'labels')) {
    candidates = templates.filter(
      (template) => template.category === 'sale' || matchesLabelFilter(template, 'sale'),
    );
  } else {
    candidates = templates.filter((template) => template.category === filter);
  }
  return candidates.filter((template) => matchesTemplateQuery(template, query));
}

export function countGalleryFilters(
  templates: readonly GalleryTemplate[],
  query: string,
  collections: GalleryCollections,
  customNames: readonly string[],
): Record<GalleryFilter, number> {
  const counts = Object.fromEntries(GALLERY_FILTERS.map((filter) => [filter, 0])) as Record<
    GalleryFilter,
    number
  >;
  const matchingIds = new Set<string>();
  const isLabelList = templates.some((template) => template.category === 'labels');

  for (const template of templates) {
    if (!matchesTemplateQuery(template, query)) continue;
    matchingIds.add(template.id);
    counts.all += 1;
    if (isGalleryFilter(template.category)) counts[template.category] += 1;
    if (isArabicTemplate(template)) counts.arabic += 1;

    if (isLabelList) {
      if (matchesLabelFilter(template, 'shipping')) counts.shipping += 1;
      if (matchesLabelFilter(template, 'address')) counts.address += 1;
      if (matchesLabelFilter(template, 'barcode')) counts.barcode += 1;
      if (matchesLabelFilter(template, 'product')) counts.product += 1;
      if (matchesLabelFilter(template, 'badges')) counts.badges += 1;
      if (matchesLabelFilter(template, 'sale')) counts.sale += 1;
      if (matchesLabelFilter(template, 'brother')) counts.brother += 1;
      if (matchesLabelFilter(template, 'thermal')) counts.thermal += 1;
    }
  }
  counts.favorites = new Set(collections.favoriteIds.filter((id) => matchingIds.has(id))).size;
  counts.recent = new Set(collections.recentIds.filter((id) => matchingIds.has(id))).size;
  counts.custom = customNames.filter((name) => matchesCustomTemplateName(name, query)).length;
  return counts;
}

/**
 * Where a query's matches sit when the open filter shows none of them: saved
 * templates never appear under a catalog filter, and the catalog never appears
 * under "My templates", so an empty result has to point at the other list.
 */
export function searchFallbacks(
  counts: Record<GalleryFilter, number>,
  filter: GalleryFilter,
): { all: number; custom: number } {
  return {
    all: filter === 'all' ? 0 : counts.all,
    custom: filter === 'custom' ? 0 : counts.custom,
  };
}

/** Suggested searches that are guaranteed to return at least one template. */
export function availableSearchSuggestions(
  templates: readonly GalleryTemplate[],
  candidates: readonly string[],
  limit = 5,
): string[] {
  return candidates
    .filter((candidate) => templates.some((template) => matchesTemplateQuery(template, candidate)))
    .slice(0, limit);
}

/** Track count of a resolved `grid-template-columns` value ("240px 240px"). */
export function countGridColumns(gridTemplateColumns: string): number {
  const tracks = gridTemplateColumns
    .trim()
    .split(/\s+/)
    .filter((track) => track !== '' && track !== 'none');
  return Math.max(1, tracks.length);
}

export function nextGridIndex(
  index: number,
  key: string,
  total: number,
  columns: number,
  rtl = false,
): number | null {
  if (total <= 0) return null;
  const cols = Math.max(1, Math.floor(columns));
  const current = Math.min(Math.max(index, 0), total - 1);
  const forward = rtl ? 'ArrowLeft' : 'ArrowRight';
  const backward = rtl ? 'ArrowRight' : 'ArrowLeft';
  switch (key) {
    case forward:
      return Math.min(total - 1, current + 1);
    case backward:
      return Math.max(0, current - 1);
    case 'ArrowDown': {
      if (current + cols < total) return current + cols;
      const lastRow = Math.floor((total - 1) / cols);
      return Math.floor(current / cols) < lastRow ? total - 1 : current;
    }
    case 'ArrowUp':
      return current - cols >= 0 ? current - cols : current;
    case 'Home':
      return 0;
    case 'End':
      return total - 1;
    default:
      return null;
  }
}

export interface SizeChoice {
  sizeId: string;
  customWidthMm: number;
  customHeightMm: number;
}

export const CUSTOM_SIZE_ID = 'custom';

/** The template's default stock; a custom size starts from its dimensions. */
export function defaultSizeChoice(defaultSizeId: string): SizeChoice {
  const stock = getLabelSize(defaultSizeId);
  return {
    sizeId: defaultSizeId,
    customWidthMm: stock?.widthMm ?? 60,
    customHeightMm: stock?.heightMm ?? 30,
  };
}

/** A custom size smaller than the smallest stock the layout is offered on. */
export function customSizeBelowMinimum(
  choice: SizeChoice,
  minSizeMm: LabelTemplate['minSizeMm'],
): boolean {
  if (choice.sizeId !== CUSTOM_SIZE_ID || !minSizeMm) return false;
  const size = sizeFromChoice(choice);
  return size.widthMm < minSizeMm.widthMm || size.heightMm < minSizeMm.heightMm;
}

/** Catalog stock the gallery offers a template on. */
export function templateSizeOptions(
  template: Pick<LabelTemplate, 'suitedSizes' | 'defaultSizeId' | 'minSizeMm'>,
): SizeDef[] {
  const min = template.minSizeMm;
  return LABEL_SIZES.filter(
    (size) =>
      size.id === template.defaultSizeId ||
      (template.suitedSizes.includes(size.category) &&
        (!min || (size.widthMm >= min.widthMm && size.heightMm >= min.heightMm))),
  );
}

export function sizeFromChoice(choice: SizeChoice): {
  widthMm: Mm;
  heightMm: Mm;
  sizeId: string | null;
} {
  if (choice.sizeId === CUSTOM_SIZE_ID) {
    return makeLabelSize(null, choice.customWidthMm, choice.customHeightMm);
  }
  const def = getLabelSize(choice.sizeId);
  return makeLabelSize(choice.sizeId, def?.widthMm, def?.heightMm);
}

/**
 * The size "Use this template" makes. A custom entry is fitted into the
 * supported range and, the same way, raised to the layout's minimum.
 */
export function templateSizeFromChoice(
  choice: SizeChoice,
  minSizeMm: LabelTemplate['minSizeMm'],
): ReturnType<typeof sizeFromChoice> {
  const size = sizeFromChoice(choice);
  if (choice.sizeId !== CUSTOM_SIZE_ID || !minSizeMm) return size;
  return {
    ...size,
    widthMm: Math.max(size.widthMm, minSizeMm.widthMm),
    heightMm: Math.max(size.heightMm, minSizeMm.heightMm),
  };
}

/** The line under a custom size; `warning` when the entry won't be used as typed. */
export function customSizeHint(
  choice: SizeChoice,
  minSizeMm: LabelTemplate['minSizeMm'],
): { text: string; warning: boolean } {
  const { minMm, maxMm } = CUSTOM_SIZE_LIMITS;
  const outOfRange = [choice.customWidthMm, choice.customHeightMm].some(
    (value) => !Number.isFinite(value) || value < minMm || value > maxMm,
  );
  if (!minSizeMm) {
    return outOfRange
      ? {
          text: `Sizes run from ${minMm} to ${maxMm} mm per side — we'll fit it into that range.`,
          warning: true,
        }
      : {
          text: `Any size from ${minMm} to ${maxMm} mm per side.`,
          warning: false,
        };
  }
  const least = formatSizeMm(minSizeMm.widthMm, minSizeMm.heightMm);
  if (customSizeBelowMinimum(choice, minSizeMm)) {
    const used = templateSizeFromChoice(choice, minSizeMm);
    return {
      text: `This layout needs at least ${least} — we'll use ${formatSizeMm(used.widthMm, used.heightMm)}.`,
      warning: true,
    };
  }
  const range = `From ${least} up to ${maxMm} mm per side for this layout`;
  return outOfRange
    ? { text: `${range} — we'll fit it into that range.`, warning: true }
    : { text: `${range}.`, warning: false };
}

export function formatSizeMm(widthMm: number, heightMm: number): string {
  const round = (value: number) => Math.round(value * 10) / 10;
  return `${round(widthMm)} × ${round(heightMm)} mm`;
}
