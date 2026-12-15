import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';

const stateStore = createModuleStateStore('erp-price-tags');

export type TemplateGalleryDensity = 'comfortable' | 'compact';

export interface TemplatePreferences {
  favoriteIds: string[];
  recentIds: string[];
  density: TemplateGalleryDensity;
}

interface PreferenceStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export const TEMPLATE_PREFERENCES_KEY = 'lb.erp.price-tags.template-preferences:v1';
export const RECENT_TEMPLATE_LIMIT = 12;

/** The storage key the signed-in account's preferences are written under. */
export function templatePreferencesKey(): string {
  return accountLocalKey(TEMPLATE_PREFERENCES_KEY);
}

export const DEFAULT_TEMPLATE_PREFERENCES: TemplatePreferences = {
  favoriteIds: [],
  recentIds: [],
  density: 'comfortable',
};

function uniqueIds(value: unknown, limit?: number): string[] {
  if (!Array.isArray(value)) return [];
  const ids: string[] = [];
  for (const entry of value) {
    if (typeof entry !== 'string' || entry.trim() === '') continue;
    if (!ids.includes(entry)) ids.push(entry);
    if (limit !== undefined && ids.length >= limit) break;
  }
  return ids;
}

export function normalizeTemplatePreferences(value: unknown): TemplatePreferences {
  if (typeof value !== 'object' || value === null) {
    return { ...DEFAULT_TEMPLATE_PREFERENCES };
  }
  const candidate = value as Partial<TemplatePreferences>;
  return {
    favoriteIds: uniqueIds(candidate.favoriteIds),
    recentIds: uniqueIds(candidate.recentIds, RECENT_TEMPLATE_LIMIT),
    density: candidate.density === 'compact' ? 'compact' : 'comfortable',
  };
}

function browserStorage(): PreferenceStorage | null {
  if (typeof window === 'undefined') return null;
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function loadTemplatePreferences(
  storage: PreferenceStorage | null = browserStorage(),
): TemplatePreferences {
  if (!storage) return { ...DEFAULT_TEMPLATE_PREFERENCES };
  try {
    if (storage.getItem(accountLocalKey(TEMPLATE_PREFERENCES_KEY)) === null) {
      stateStore.hydrate<unknown>('template-preferences.v1', (remote, accountId) => {
        const key = accountLocalKey(TEMPLATE_PREFERENCES_KEY, accountId);
        if (storage.getItem(key) !== null) return;
        const hydrated = normalizeTemplatePreferences(remote);
        try {
          storage.setItem(key, JSON.stringify(hydrated));
        } catch {
          // ignore
        }
      });
    }
    const raw = readAccountLocalItem(storage, TEMPLATE_PREFERENCES_KEY);
    return raw === null
      ? { ...DEFAULT_TEMPLATE_PREFERENCES }
      : normalizeTemplatePreferences(JSON.parse(raw));
  } catch {
    return { ...DEFAULT_TEMPLATE_PREFERENCES };
  }
}

export function saveTemplatePreferences(
  preferences: TemplatePreferences,
  storage: PreferenceStorage | null = browserStorage(),
): boolean {
  if (!storage) return false;
  const normalized = normalizeTemplatePreferences(preferences);
  try {
    storage.setItem(accountLocalKey(TEMPLATE_PREFERENCES_KEY), JSON.stringify(normalized));
    stateStore.scheduleWrite('template-preferences.v1', normalized);
    return true;
  } catch {
    return false;
  }
}

/**
 * Applies `change` to what is stored now rather than to a copy read earlier,
 * so an edit made in another tab meanwhile survives.
 */
export function updateTemplatePreferences(
  change: (stored: TemplatePreferences) => TemplatePreferences,
  storage: PreferenceStorage | null = browserStorage(),
): TemplatePreferences {
  const next = normalizeTemplatePreferences(change(loadTemplatePreferences(storage)));
  saveTemplatePreferences(next, storage);
  return next;
}

export function toggleFavoriteTemplate(
  preferences: TemplatePreferences,
  templateId: string,
): TemplatePreferences {
  const favorite = preferences.favoriteIds.includes(templateId);
  return {
    ...preferences,
    favoriteIds: favorite
      ? preferences.favoriteIds.filter((id) => id !== templateId)
      : [...preferences.favoriteIds, templateId],
  };
}

export function recordRecentTemplate(
  preferences: TemplatePreferences,
  templateId: string,
): TemplatePreferences {
  return {
    ...preferences,
    recentIds: [templateId, ...preferences.recentIds.filter((id) => id !== templateId)].slice(
      0,
      RECENT_TEMPLATE_LIMIT,
    ),
  };
}

export function setTemplateGalleryDensity(
  preferences: TemplatePreferences,
  density: TemplateGalleryDensity,
): TemplatePreferences {
  return { ...preferences, density };
}
