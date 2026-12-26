import type { LabelData, Product } from '../../lib/types';
import { contrastRatio, type BrandPalette } from '../../lib/brandKit';
import {
  BADGE_GROUPS,
  BADGES,
  isBadgeLanguage,
  type BadgeDefinition,
  type BadgeLanguage,
} from '../../lib/badges';

export const PHOTO_ACCEPT = 'image/png,image/jpeg,image/webp';
const PHOTO_TYPES = new Set(PHOTO_ACCEPT.split(','));
const MAX_PHOTO_UPLOAD_BYTES = 25 * 1024 * 1024;

/** Why an upload can't be used, naming it as the photo or logo it is for. */
export function photoFileProblem(
  file: {
    name: string;
    type: string;
    size: number;
  },
  noun: 'photo' | 'logo' = 'photo',
): string | null {
  if (!PHOTO_TYPES.has(file.type)) {
    return `“${file.name}” isn’t a PNG, JPG or WebP image.`;
  }
  if (file.size === 0) return `“${file.name}” is empty.`;
  if (file.size > MAX_PHOTO_UPLOAD_BYTES) {
    return `That ${noun} is over 25 MB — export a smaller copy first.`;
  }
  return null;
}

/**
 * A logo has to keep its transparency, so it stays a PNG however large. It
 * is shrunk to no less than 400 px across, enough for the sizes logos print
 * at; one that still will not fit gets advice to simplify it instead of
 * turning into a JPG or a blur.
 */
export const LOGO_IMPORT = {
  maxEdge: 1_000,
  minEdge: 400,
  maxBytes: 300_000,
  tooBigMessage:
    'That logo is too detailed to fit in 300 KB. Try a simpler transparent PNG, 1000 px or smaller.',
} as const;

/** Enter commits a text field the same way leaving it does. */
export function blurOnEnter(event: { key: string; currentTarget: { blur(): void } }): void {
  if (event.key === 'Enter') event.currentTarget.blur();
}

export function dragHasFiles(types: readonly string[]): boolean {
  return types.includes('Files');
}

const PRICE_LIST_FILE = /\.(?:csv|tsv|txt|xlsx?|ods|json)$/iu;

/**
 * What a drop on the Products panel does: any PNG, JPG or WebP opens photo
 * matching (which explains files it can't use), a drop of only price lists
 * opens the import dialog, and anything else is ignored.
 */
export function productsDropAction(
  files: ReadonlyArray<{ name: string; type: string }>,
): 'photos' | 'import' | 'ignore' {
  if (files.some((file) => PHOTO_TYPES.has(file.type))) return 'photos';
  if (files.length > 0 && files.every((file) => PRICE_LIST_FILE.test(file.name))) return 'import';
  return 'ignore';
}

/**
 * Whether a file drag still over the panel may hold a photo. Items show only
 * MIME types until the drop; an item without one could be anything.
 */
export function dragMayHoldPhotos(items: ReadonlyArray<{ kind: string; type: string }>): boolean {
  const files = items.filter((item) => item.kind === 'file');
  return files.length === 0 || files.some((item) => item.type === '' || PHOTO_TYPES.has(item.type));
}

const PRICE_LIST_TYPE =
  /^(?:text\/(?:csv|x-csv|tab-separated-values|plain)|application\/(?:csv|x-csv|json|vnd\.ms-excel|vnd\.openxmlformats-officedocument\.spreadsheetml\.sheet|vnd\.oasis\.opendocument\.spreadsheet))$/iu;

/**
 * What a file drag over the Products panel would do once dropped, from the
 * item types a drag exposes: match photos, import a price list, or nothing
 * the panel can say yet.
 */
export function productsDragKind(
  items: ReadonlyArray<{ kind: string; type: string }>,
): 'photos' | 'prices' | null {
  if (dragMayHoldPhotos(items)) return 'photos';
  const files = items.filter((item) => item.kind === 'file');
  return files.every((item) => PRICE_LIST_TYPE.test(item.type)) ? 'prices' : null;
}

export type ContrastGrade = 'AAA' | 'AA' | 'AA Large' | 'Low';

export function contrastGrade(ratio: number): ContrastGrade {
  if (ratio >= 7) return 'AAA';
  if (ratio >= 4.5) return 'AA';
  if (ratio >= 3) return 'AA Large';
  return 'Low';
}

export interface PaletteCheck {
  id: 'primary' | 'accent' | 'secondary';
  label: string;
  foreground: string;
  background: string;
  ratio: number;
  grade: ContrastGrade;
}

/** The pairings the ad blocks actually print: white copy on the primary and
 * offer fills, and ink copy on a white tag. */
export function paletteChecks(palette: BrandPalette): PaletteCheck[] {
  const pairs: Array<Omit<PaletteCheck, 'ratio' | 'grade'>> = [
    {
      id: 'primary',
      label: 'White on primary',
      foreground: '#ffffff',
      background: palette.primary,
    },
    {
      id: 'accent',
      label: 'White on offer',
      foreground: '#ffffff',
      background: palette.accent,
    },
    {
      id: 'secondary',
      label: 'Ink on white',
      foreground: palette.secondary,
      background: '#ffffff',
    },
  ];
  return pairs.map((pair) => {
    const ratio = contrastRatio(pair.foreground, pair.background);
    return { ...pair, ratio, grade: contrastGrade(ratio) };
  });
}

export interface ChecklistStep {
  id: 'photo' | 'product' | 'price';
  label: string;
  done: boolean;
}

export function adChecklist(data: LabelData, product: Product | null): ChecklistStep[] {
  const hasPhoto = data.elements.some(
    (element) => element.type === 'image' && (element.src !== '' || Boolean(product?.imageSrc)),
  );
  const hasPrice = data.elements.some((element) => element.type === 'price');
  return [
    { id: 'photo', label: 'Photo', done: hasPhoto },
    { id: 'product', label: 'Product', done: product !== null },
    { id: 'price', label: 'Price', done: hasPrice },
  ];
}

export const BADGE_LANGUAGE_STORAGE_KEY = 'lb.erp.price-tags.badge-language:v1';

type ReadableStorage = Pick<Storage, 'getItem'>;
type WritableStorage = Pick<Storage, 'setItem'>;

function browserStorage(): Storage | null {
  try {
    return typeof window === 'undefined' ? null : window.localStorage;
  } catch {
    return null;
  }
}

export type PanelTab = 'create' | 'products';

const TAB_STORAGE_KEY = 'lb.erp.price-tags.left-panel-tab:v1';

export function readPanelTab(storage: ReadableStorage | null = browserStorage()): PanelTab {
  try {
    return storage?.getItem(TAB_STORAGE_KEY) === 'products' ? 'products' : 'create';
  } catch {
    return 'create';
  }
}

export function writePanelTab(
  tab: PanelTab,
  storage: WritableStorage | null = browserStorage(),
): void {
  try {
    storage?.setItem(TAB_STORAGE_KEY, tab);
  } catch {
    // The panel remains usable when storage is blocked.
  }
}

/**
 * The wording last picked for the Create panel's blocks and badges;
 * bilingual until then.
 */
export function readBadgeLanguage(
  storage: ReadableStorage | null = browserStorage(),
): BadgeLanguage {
  try {
    const stored = storage?.getItem(BADGE_LANGUAGE_STORAGE_KEY);
    return isBadgeLanguage(stored) ? stored : 'bilingual';
  } catch {
    return 'bilingual';
  }
}

export function writeBadgeLanguage(
  language: BadgeLanguage,
  storage: WritableStorage | null = browserStorage(),
): void {
  try {
    storage?.setItem(BADGE_LANGUAGE_STORAGE_KEY, language);
  } catch {
    // Storage can be blocked; the toggle simply is not remembered.
  }
}

export function createSectionKey(id: string): string {
  return `lb.erp.price-tags.create-section:${id}:v1`;
}

/** Whether a Create section was left open; every section starts open. */
export function readCreateSectionOpen(
  id: string,
  storage: ReadableStorage | null = browserStorage(),
): boolean {
  try {
    return storage?.getItem(createSectionKey(id)) !== '0';
  } catch {
    return true;
  }
}

export function writeCreateSectionOpen(
  id: string,
  open: boolean,
  storage: WritableStorage | null = browserStorage(),
): void {
  try {
    storage?.setItem(createSectionKey(id), open ? '1' : '0');
  } catch {
    // Storage can be blocked; the section simply is not remembered.
  }
}

export function badgeSections(): Array<{
  id: BadgeDefinition['group'];
  title: string;
  badges: BadgeDefinition[];
}> {
  return BADGE_GROUPS.map((group) => ({
    ...group,
    badges: BADGES.filter((badge) => badge.group === group.id),
  }));
}
