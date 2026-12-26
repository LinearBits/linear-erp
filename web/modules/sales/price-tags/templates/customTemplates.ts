import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { countLabel } from '@/lib/utils/plural';
import type { CurrencyCode, LabelData, LabelElement, LabelSize, Product } from '../lib/types';
import { getLabelSize } from '../catalog/sizes';
import { makeId } from '../lib/elementFactory';
import { duplicateName } from '../lib/names';
import { CURRENCIES, shiftMinorUnits } from '../lib/pricing';
import { normalizeElements } from '../store/persistence';

const stateStore = createModuleStateStore('erp-price-tags');

export type TemplateProduct = Omit<Product, 'id'>;

export interface CustomTemplate {
  id: string;
  name: string;
  createdAt: string;
  size: LabelSize;
  data: LabelData;
  /** The product the design was bound to, so its name and prices fill the copy. */
  product?: TemplateProduct | undefined;
  /** The currency the product's minor-unit prices were saved in. */
  currency?: CurrencyCode | undefined;
  /** What the save had to drop, e.g. an oversized embedded photo. */
  warnings?: string[] | undefined;
}

interface CustomTemplateStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export const CUSTOM_TEMPLATES_KEY = 'lb.erp.price-tags.custom-templates:v1';
const CUSTOM_TEMPLATES_EVENT = 'lb.erp.price-tags.custom-templates-changed';
export const CUSTOM_TEMPLATE_LIMIT = 30;
export const MAX_EMBEDDED_IMAGE_BYTES = 120 * 1024;

function clone<T>(value: T): T {
  return structuredClone(value);
}

export function dataUrlBytes(src: string): number {
  if (!src.startsWith('data:')) return 0;
  const comma = src.indexOf(',');
  if (comma === -1) return 0;
  const payload = src.slice(comma + 1);
  if (!src.slice(0, comma).includes(';base64')) return payload.length;
  const padding = payload.endsWith('==') ? 2 : payload.endsWith('=') ? 1 : 0;
  return Math.max(0, Math.floor((payload.length * 3) / 4) - padding);
}

function droppedPhotoWarnings(count: number): string[] {
  return count === 0
    ? []
    : [
        `${countLabel(count, 'photo')} over 120 KB ${
          count === 1 ? 'was' : 'were'
        } left out — the template keeps an empty photo slot instead.`,
      ];
}

function isHeavyImage(src: string | undefined): boolean {
  return dataUrlBytes(src ?? '') > MAX_EMBEDDED_IMAGE_BYTES;
}

export function stripHeavyImages(elements: LabelElement[]): {
  elements: LabelElement[];
  warnings: string[];
} {
  let stripped = 0;
  const next = elements.map((element) => {
    if (element.type !== 'image' || !isHeavyImage(element.src)) return element;
    stripped += 1;
    return { ...element, src: '' };
  });
  return { elements: next, warnings: droppedPhotoWarnings(stripped) };
}

function withoutId(product: Partial<Product>): TemplateProduct {
  const copy = clone(product);
  delete copy.id;
  return copy as TemplateProduct;
}

function normalizeTemplateProduct(value: unknown): TemplateProduct | null {
  if (typeof value !== 'object' || value === null) return null;
  const candidate = value as Partial<Product>;
  if (typeof candidate.name !== 'string' || !Number.isFinite(candidate.price)) {
    return null;
  }
  return withoutId(candidate);
}

function isCurrencyCode(value: unknown): value is CurrencyCode {
  return typeof value === 'string' && Object.hasOwn(CURRENCIES, value);
}

/** A stock id the catalog no longer has turns the size into a custom one. */
function knownSizeId(sizeId: unknown): string | null {
  return typeof sizeId === 'string' && getLabelSize(sizeId) ? sizeId : null;
}

function normalizeSize(value: unknown): LabelSize | null {
  if (typeof value !== 'object' || value === null) return null;
  const candidate = value as Partial<LabelSize>;
  if (!Number.isFinite(candidate.widthMm)) return null;
  if (!Number.isFinite(candidate.heightMm)) return null;
  return {
    widthMm: Number(candidate.widthMm),
    heightMm: Number(candidate.heightMm),
    sizeId: knownSizeId(candidate.sizeId),
  };
}

function normalizeCustomTemplate(value: unknown): CustomTemplate | null {
  if (typeof value !== 'object' || value === null) return null;
  const candidate = value as Partial<CustomTemplate>;
  if (typeof candidate.id !== 'string' || candidate.id === '') return null;
  if (typeof candidate.name !== 'string' || candidate.name.trim() === '') {
    return null;
  }
  const data = candidate.data;
  if (typeof data !== 'object' || data === null) return null;
  const size = normalizeSize(candidate.size ?? data.size);
  if (!size) return null;
  const background =
    typeof data.background === 'object' && data.background !== null
      ? data.background
      : { fill: '#ffffff' };
  const warnings = Array.isArray(candidate.warnings)
    ? candidate.warnings.filter((entry): entry is string => typeof entry === 'string')
    : [];
  const normalized: CustomTemplate = {
    id: candidate.id,
    name: candidate.name.trim(),
    createdAt:
      typeof candidate.createdAt === 'string' ? candidate.createdAt : new Date(0).toISOString(),
    size,
    data: {
      ...data,
      name: typeof data.name === 'string' ? data.name : candidate.name.trim(),
      templateId: `custom:${candidate.id}`,
      size,
      productId: null,
      background,
      elements: normalizeElements(data.elements),
    },
  };
  const product = normalizeTemplateProduct(candidate.product);
  if (product) {
    normalized.product = product;
    if (isCurrencyCode(candidate.currency)) {
      normalized.currency = candidate.currency;
    }
  }
  if (warnings.length > 0) normalized.warnings = warnings;
  return normalized;
}

export function normalizeCustomTemplates(value: unknown): CustomTemplate[] {
  if (!Array.isArray(value)) return [];
  const templates: CustomTemplate[] = [];
  const seen = new Set<string>();
  for (const entry of value) {
    const template = normalizeCustomTemplate(entry);
    if (!template || seen.has(template.id)) continue;
    seen.add(template.id);
    templates.push(template);
    if (templates.length >= CUSTOM_TEMPLATE_LIMIT) break;
  }
  return templates;
}

function browserStorage(): CustomTemplateStorage | null {
  if (typeof window === 'undefined') return null;
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

function notifyCustomTemplates(): void {
  if (typeof window === 'undefined') return;
  try {
    window.dispatchEvent(new CustomEvent(CUSTOM_TEMPLATES_EVENT));
  } catch {
    /* a browser without CustomEvent still has the stored list */
  }
}

export function listCustomTemplates(
  storage: CustomTemplateStorage | null = browserStorage(),
): CustomTemplate[] {
  if (!storage) return [];
  try {
    if (storage.getItem(accountLocalKey(CUSTOM_TEMPLATES_KEY)) === null) {
      stateStore.hydrate<unknown>('custom-templates.v1', (remote, accountId) => {
        const key = accountLocalKey(CUSTOM_TEMPLATES_KEY, accountId);
        if (storage.getItem(key) !== null) return;
        const hydrated = normalizeCustomTemplates(remote);
        if (hydrated.length === 0) return;
        try {
          storage.setItem(key, JSON.stringify(hydrated));
          notifyCustomTemplates();
        } catch {
          // ignore
        }
      });
    }
    const raw = readAccountLocalItem(storage, CUSTOM_TEMPLATES_KEY);
    return raw === null ? [] : normalizeCustomTemplates(JSON.parse(raw));
  } catch {
    return [];
  }
}

function writeCustomTemplates(
  templates: CustomTemplate[],
  storage: CustomTemplateStorage | null,
): void {
  if (!storage) {
    throw new Error('This browser will not let PriceTag store saved templates.');
  }
  try {
    storage.setItem(accountLocalKey(CUSTOM_TEMPLATES_KEY), JSON.stringify(templates));
  } catch {
    throw new Error(
      'There is no room left in browser storage. Delete a saved template or a project and try again.',
    );
  }
  stateStore.scheduleWrite('custom-templates.v1', templates);
  notifyCustomTemplates();
}

/** The saved template with this name, ignoring case and outer spaces. */
export function findCustomTemplateByName(
  name: string,
  storage: CustomTemplateStorage | null = browserStorage(),
): CustomTemplate | null {
  const wanted = name.trim().toLocaleLowerCase();
  if (wanted === '') return null;
  return (
    listCustomTemplates(storage).find((template) => template.name.toLocaleLowerCase() === wanted) ??
    null
  );
}

/**
 * Saves a design as a template, newest first. `replaceId` names a saved
 * template the new one takes the place of in the same write, which also
 * frees its slot under the cap; without one, a name already taken gets a
 * copy number.
 */
export function saveCustomTemplate(
  name: string,
  data: LabelData,
  storage: CustomTemplateStorage | null = browserStorage(),
  bound: { product: Product; currency: CurrencyCode } | null = null,
  replaceId: string | null = null,
): CustomTemplate {
  const existing = listCustomTemplates(storage).filter((template) => template.id !== replaceId);
  if (existing.length >= CUSTOM_TEMPLATE_LIMIT) {
    throw new Error(
      `You already have ${CUSTOM_TEMPLATE_LIMIT} saved templates. Delete one to make room.`,
    );
  }
  const trimmed = name.trim();
  const wanted = trimmed === '' ? 'Untitled template' : trimmed;
  // Kept alongside a template of the same name (ignoring case), it takes a
  // numbered copy name, as duplicated projects and products do.
  const taken =
    replaceId === null &&
    existing.some((template) => template.name.toLocaleLowerCase() === wanted.toLocaleLowerCase());
  const unique = taken
    ? duplicateName(
        wanted,
        existing.map((template) => template.name),
      )
    : wanted;
  const id = makeId('custom');
  const stripped = stripHeavyImages(clone(data.elements));
  const size = normalizeSize(data.size) ?? {
    widthMm: 60,
    heightMm: 40,
    sizeId: null,
  };
  const template: CustomTemplate = {
    id,
    name: unique,
    createdAt: new Date().toISOString(),
    size,
    data: {
      ...clone(data),
      name: trimmed === '' ? data.name : unique,
      templateId: `custom:${id}`,
      size,
      productId: null,
      elements: stripped.elements,
    },
  };
  let warnings = stripped.warnings;
  if (bound) {
    const product = withoutId(bound.product);
    if (isHeavyImage(product.imageSrc)) {
      delete product.imageSrc;
      const heavyElements = data.elements.filter(
        (element) => element.type === 'image' && isHeavyImage(element.src),
      ).length;
      warnings = droppedPhotoWarnings(heavyElements + 1);
    }
    template.product = product;
    template.currency = bound.currency;
  }
  if (warnings.length > 0) template.warnings = warnings;
  writeCustomTemplates([template, ...existing], storage);
  return template;
}

export function deleteCustomTemplate(
  id: string,
  storage: CustomTemplateStorage | null = browserStorage(),
): void {
  const remaining = listCustomTemplates(storage).filter((template) => template.id !== id);
  try {
    writeCustomTemplates(remaining, storage);
  } catch {
    /* nothing the user can do about a read-only store */
  }
}

export function subscribeCustomTemplates(fn: (templates: CustomTemplate[]) => void): () => void {
  if (typeof window === 'undefined') return () => {};
  const handler = () => fn(listCustomTemplates());
  window.addEventListener(CUSTOM_TEMPLATES_EVENT, handler);
  window.addEventListener('storage', handler);
  return () => {
    window.removeEventListener(CUSTOM_TEMPLATES_EVENT, handler);
    window.removeEventListener('storage', handler);
  };
}

export function instantiateCustomTemplate(template: CustomTemplate): LabelData {
  const data = clone(template.data);
  return {
    ...data,
    name: template.name,
    templateId: `custom:${template.id}`,
    size: { ...template.size, sizeId: knownSizeId(template.size.sizeId) },
    productId: null,
    generatedFrom: undefined,
    elements: data.elements.map(
      (element) => ({ ...element, id: makeId(element.type) }) as LabelElement,
    ),
  };
}

/** A fresh copy of the saved product, its prices moved into `currency`. */
export function customTemplateProduct(
  template: CustomTemplate,
  currency: CurrencyCode,
): TemplateProduct | null {
  if (!template.product) return null;
  return shiftMinorUnits(clone(template.product), template.currency ?? currency, currency);
}

/** The saved product as the gallery and dashboard cards preview it. */
export function customTemplatePreviewProduct(
  template: CustomTemplate,
  currency: CurrencyCode,
): Product | null {
  const product = customTemplateProduct(template, currency);
  return product ? { ...product, id: `custom:${template.id}` } : null;
}
