import { countOf } from '@erp/kit/format';
import type { ProjectDoc, ProjectSettings, ProjectSummary } from '../lib/types';
import { foldArabic } from '../lib/arabicText';
import { DEFAULT_BRAND_PALETTE } from '../lib/brandKit';
import { STORAGE_BUDGET_BYTES, storageLevel, type StorageLevel } from '../lib/storage';
import { isTypingTarget } from '../lib/typingTarget';

export const DASHBOARD_PREFS_KEY = 'lb.erp.price-tags.dashboard:v1';
/** Re-exported so dashboard code has one budget, defined with the storage. */
export { STORAGE_BUDGET_BYTES };
/** The studio's project rows word edit times with these too. */
export { relativeTime } from '../lib/relativeTime';
export { formatBytes } from '../lib/fileSize';
export const SEARCH_THRESHOLD = 6;
export const RECENT_PREVIEW_COUNT = 6;

export type Greeting = 'Good morning' | 'Good afternoon' | 'Good evening';

export function greetingFor(hour: number): Greeting {
  const h = ((Math.floor(hour) % 24) + 24) % 24;
  if (h >= 5 && h < 12) return 'Good morning';
  if (h >= 12 && h < 17) return 'Good afternoon';
  return 'Good evening';
}

export function greetingLine(date: Date, storeName: string | undefined): string {
  const greeting = greetingFor(date.getHours());
  const name = (storeName ?? '').trim().replace(/\s+/g, ' ');
  return name === '' ? greeting : `${greeting}, ${name}`;
}

export function pluralize(count: number, singular: string, plural?: string): string {
  return countOf(count, singular, plural);
}

export function projectMetaLine(
  summary: Pick<ProjectSummary, 'labelCount' | 'productCount'>,
): string {
  return `${pluralize(safeCount(summary.labelCount), 'design')} · ${pluralize(
    safeCount(summary.productCount),
    'product',
  )}`;
}

function safeCount(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

export interface WorkspaceSummary {
  projects: number;
  designs: number;
  products: number;
  templates: number;
  usageBytes: number;
  usageRatio: number;
  /** The studio's storage scale, so both meters agree on the same bytes. */
  usageLevel: StorageLevel;
  /** False once the origin's quota is full: saved work is readable, not writable. */
  writable: boolean;
}

export function summarizeWorkspace(
  summaries: readonly ProjectSummary[],
  customTemplateCount: number,
  usageBytes: number,
  budgetBytes = STORAGE_BUDGET_BYTES,
  writable = true,
): WorkspaceSummary {
  const bytes = safeCount(usageBytes);
  const ratio = budgetBytes > 0 ? Math.min(1, bytes / budgetBytes) : 0;
  return {
    projects: summaries.length,
    designs: summaries.reduce((sum, s) => sum + safeCount(s.labelCount), 0),
    products: summaries.reduce((sum, s) => sum + safeCount(s.productCount), 0),
    templates: safeCount(customTemplateCount),
    usageBytes: bytes,
    usageRatio: ratio,
    usageLevel: storageLevel(bytes, budgetBytes, writable),
    writable,
  };
}

/**
 * The workspace card waits for a first project, unless storage cannot take
 * one: then its alert is the only place the dashboard says so.
 */
export function showsWorkspaceCard(summary: WorkspaceSummary): boolean {
  return summary.projects > 0 || !summary.writable;
}

/* ------------------------------------------------------------ projects */

export type ProjectSort = 'recent' | 'name';

function byRecent(a: ProjectSummary, b: ProjectSummary): number {
  const diff = (b.updatedAt ?? '').localeCompare(a.updatedAt ?? '');
  return diff !== 0 ? diff : a.name.localeCompare(b.name);
}

export function sortProjects(
  summaries: readonly ProjectSummary[],
  sort: ProjectSort = 'recent',
): ProjectSummary[] {
  const copy = [...summaries];
  if (sort === 'name') {
    return copy.sort(
      (a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }) || byRecent(a, b),
    );
  }
  return copy.sort(byRecent);
}

/**
 * The open project can be ahead of its stored copy while autosave is
 * debouncing; prefer the live numbers, but never list an unsaved scratch doc.
 */
export function withLiveSummary(
  summaries: readonly ProjectSummary[],
  live: ProjectSummary | null,
): ProjectSummary[] {
  if (!live) return sortProjects(summaries);
  return sortProjects(summaries.map((summary) => (summary.id === live.id ? live : summary)));
}

/** Folded like template search: accents, harakat and Arabic letter variants. */
function normalizeSearchText(value: string): string {
  return foldArabic(value).toLocaleLowerCase().replace(/\s+/g, ' ').trim();
}

export function filterProjects(
  summaries: readonly ProjectSummary[],
  query: string,
): ProjectSummary[] {
  const tokens = normalizeSearchText(query).split(' ').filter(Boolean);
  if (tokens.length === 0) return [...summaries];
  return summaries.filter((summary) => {
    const name = normalizeSearchText(summary.name);
    return tokens.every((token) => {
      if (token === 'has:products') return summary.productCount > 0;
      if (token === 'has:labels') return summary.labelCount > 0;
      if (token === 'is:empty') return summary.labelCount === 0 && summary.productCount === 0;
      if (token.startsWith('id:') && token.length > 3)
        return normalizeSearchText(summary.id) === token.slice(3);
      return name.includes(token);
    });
  });
}

/**
 * The body of a card's delete confirmation. Deleting the open project is just
 * as permanent, so it says so before naming what opens in its place.
 */
export function deleteConfirmCopy(
  summary: Pick<ProjectSummary, 'labelCount' | 'productCount'>,
  isCurrent: boolean,
  hasOtherProjects: boolean,
): string {
  const removed =
    summary.labelCount > 0 || summary.productCount > 0
      ? `Its ${pluralize(summary.labelCount, 'design')} and ${pluralize(
          summary.productCount,
          'product',
        )} are removed from this browser.`
      : 'It is removed from this browser.';
  const replacement = !isCurrent
    ? ''
    : hasOtherProjects
      ? ' Your next most recent project opens in its place.'
      : ' A new sample project opens in its place, unsaved until you edit it.';
  return `${removed} This can’t be undone.${replacement}`;
}

export function cleanProjectName(value: string, fallback: string): string {
  const name = value.replace(/\s+/g, ' ').trim().slice(0, 120);
  return name === '' ? fallback : name;
}

/* ----------------------------------------------------------- checklist */

export interface ChecklistSignals {
  hasDesign: boolean;
  hasBoundDesign: boolean;
  hasBrandKit: boolean;
  hasCustomTemplate: boolean;
}

export type ChecklistStepId = 'design' | 'bind' | 'brand' | 'template';

interface ChecklistStep {
  id: ChecklistStepId;
  title: string;
  description: string;
  actionLabel: string;
  done: boolean;
}

export interface Checklist {
  steps: ChecklistStep[];
  done: number;
  total: number;
  ratio: number;
  complete: boolean;
  next: ChecklistStep | null;
}

const CHECKLIST_STEPS: ReadonlyArray<
  Omit<ChecklistStep, 'done'> & { signal: keyof ChecklistSignals }
> = [
  {
    id: 'design',
    signal: 'hasDesign',
    title: 'Create your first design',
    description: 'Pick a template and make it yours.',
    actionLabel: 'Browse templates',
  },
  {
    id: 'bind',
    signal: 'hasBoundDesign',
    title: 'Connect a design to a product',
    description: 'Prices and names then fill in on their own.',
    actionLabel: 'Import products',
  },
  {
    id: 'brand',
    signal: 'hasBrandKit',
    title: 'Set up your brand kit',
    description: 'Store name, logo and three colors.',
    actionLabel: 'Open brand kit',
  },
  {
    id: 'template',
    signal: 'hasCustomTemplate',
    title: 'Save a design as a template',
    description: 'Reuse your layout for every campaign.',
    actionLabel: 'Open studio',
  },
];

export function deriveChecklist(signals: ChecklistSignals): Checklist {
  const steps = CHECKLIST_STEPS.map(({ signal, ...step }) => ({
    ...step,
    done: signals[signal],
  }));
  const done = steps.filter((step) => step.done).length;
  return {
    steps,
    done,
    total: steps.length,
    ratio: done / steps.length,
    complete: done === steps.length,
    next: steps.find((step) => !step.done) ?? null,
  };
}

export function hasBrandKit(settings: Partial<ProjectSettings> | null | undefined): boolean {
  if (!settings) return false;
  if ((settings.storeName ?? '').trim() !== '') return true;
  if (settings.storeLogo) return true;
  const colors = settings.brandColors;
  if (!colors) return false;
  return (
    colors.primary.toLowerCase() !== DEFAULT_BRAND_PALETTE.primary.toLowerCase() ||
    colors.secondary.toLowerCase() !== DEFAULT_BRAND_PALETTE.secondary.toLowerCase() ||
    colors.accent.toLowerCase() !== DEFAULT_BRAND_PALETTE.accent.toLowerCase()
  );
}

export function hasBoundDesign(doc: Pick<ProjectDoc, 'nodes' | 'products'>): boolean {
  return doc.nodes.some((node) => {
    const productId = node.data.productId;
    return productId !== null && productId !== undefined ? Boolean(doc.products[productId]) : false;
  });
}

export function checklistSignals(input: {
  docs: ReadonlyArray<Pick<ProjectDoc, 'nodes' | 'products' | 'settings'>>;
  designCount: number;
  customTemplateCount: number;
}): ChecklistSignals {
  return {
    hasDesign: input.designCount > 0 || input.docs.some((doc) => doc.nodes.length > 0),
    hasBoundDesign: input.docs.some(hasBoundDesign),
    hasBrandKit: input.docs.some((doc) => hasBrandKit(doc.settings)),
    hasCustomTemplate: input.customTemplateCount > 0,
  };
}

/* ---------------------------------------------------------- dashboard */

export interface DashboardPrefs {
  checklistDismissed: boolean;
  whatsNewExpanded: boolean;
}

const DEFAULT_DASHBOARD_PREFS: DashboardPrefs = {
  checklistDismissed: false,
  whatsNewExpanded: false,
};

export function normalizeDashboardPrefs(raw: unknown): DashboardPrefs {
  if (typeof raw !== 'object' || raw === null) {
    return { ...DEFAULT_DASHBOARD_PREFS };
  }
  const candidate = raw as Partial<Record<keyof DashboardPrefs, unknown>>;
  return {
    checklistDismissed: candidate.checklistDismissed === true,
    whatsNewExpanded: candidate.whatsNewExpanded === true,
  };
}

export type DashboardShortcut = 'search' | 'new';

const POPUP_SCOPE = '[role="menu"], [role="alertdialog"], [role="dialog"]';

function isInPopup(target: unknown): boolean {
  const closest = (target as { closest?: unknown } | null)?.closest;
  return typeof closest === 'function' && closest.call(target, POPUP_SCOPE) !== null;
}

export function shortcutFor(event: {
  key: string;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  target: unknown;
  defaultPrevented?: boolean | undefined;
}): DashboardShortcut | null {
  if (event.defaultPrevented) return null;
  if (event.metaKey || event.ctrlKey || event.altKey) return null;
  if (isTypingTarget(event.target) || isInPopup(event.target)) return null;
  if (event.key === '/') return 'search';
  if (event.key === 'n' || event.key === 'N') return 'new';
  return null;
}

export function isPlainLeftClick(event: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}): boolean {
  return event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;
}

/** Whether a drag carries files, which a browser opens in place of the page. */
export function hasDraggedFiles(
  transfer: { readonly types: readonly string[] } | null | undefined,
): boolean {
  return transfer ? Array.from(transfer.types).includes('Files') : false;
}

/**
 * Claims a file drag that nothing on the page handled, so a project dropped
 * beside the import card is refused instead of replacing the app.
 */
export function blockStrayFileDrop(event: {
  type: string;
  defaultPrevented: boolean;
  dataTransfer: {
    readonly types: readonly string[];
    dropEffect: string;
  } | null;
  preventDefault(): void;
}): void {
  if (event.defaultPrevented || !hasDraggedFiles(event.dataTransfer)) return;
  event.preventDefault();
  if (event.type === 'dragover' && event.dataTransfer) {
    event.dataTransfer.dropEffect = 'none';
  }
}

const MAX_PROJECT_FILE_BYTES = 10 * 1024 * 1024;

export function validateProjectFile(file: {
  name: string;
  size: number;
  type?: string | undefined;
}): string | null {
  const looksJson = /\.json$/i.test(file.name) || (file.type ?? '').includes('json');
  if (!looksJson) {
    return 'Choose a .json project file exported from PriceTag Studio.';
  }
  if (file.size === 0) return 'That file is empty.';
  if (file.size > MAX_PROJECT_FILE_BYTES) {
    return 'That file is over 10 MB — too large to be a PriceTag project.';
  }
  return null;
}

/* ----------------------------------------------------------- templates */

const FEATURED_TEMPLATE_IDS: readonly string[] = [
  'shelf-classic',
  'hangtag-sale',
  'promo-burst',
  'grocery-hero-ad',
  'arabic-weekly-grocery',
  'fresh-market',
  'fashion-sale-ad',
  'price-cube',
  'ramadan-offer',
  'shelf-bilingual',
];

export type SuggestionReason = 'favorite' | 'recent' | 'featured';

export interface TemplateSuggestion<T> {
  template: T;
  reason: SuggestionReason;
}

export function suggestTemplates<T extends { id: string }>(
  templates: readonly T[],
  preferences: { favoriteIds: readonly string[]; recentIds: readonly string[] },
  featuredIds: readonly string[] = FEATURED_TEMPLATE_IDS,
  limit = 10,
): TemplateSuggestion<T>[] {
  const byId = new Map(templates.map((template) => [template.id, template]));
  const seen = new Set<string>();
  const out: TemplateSuggestion<T>[] = [];
  const take = (ids: readonly string[], reason: SuggestionReason) => {
    for (const id of ids) {
      if (out.length >= limit) return;
      const template = byId.get(id);
      if (!template || seen.has(id)) continue;
      seen.add(id);
      out.push({ template, reason });
    }
  };
  take(preferences.favoriteIds, 'favorite');
  take(preferences.recentIds, 'recent');
  take(featuredIds, 'featured');
  return out;
}

export function templateGallerySearch(template: {
  id: string;
  name: string;
  category: string;
}): string {
  const params = new URLSearchParams({
    filter: template.category,
    q: template.name,
    template: template.id,
  });
  return `?${params.toString()}`;
}

export function customTemplateGallerySearch(name?: string): string {
  const params = new URLSearchParams({ filter: 'custom' });
  if (name) params.set('q', name);
  return `?${params.toString()}`;
}
