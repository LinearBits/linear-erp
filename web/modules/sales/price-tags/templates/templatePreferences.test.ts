import { describe, expect, it } from 'vitest';
import {
  DEFAULT_TEMPLATE_PREFERENCES,
  RECENT_TEMPLATE_LIMIT,
  TEMPLATE_PREFERENCES_KEY,
  loadTemplatePreferences,
  normalizeTemplatePreferences,
  recordRecentTemplate,
  saveTemplatePreferences,
  setTemplateGalleryDensity,
  templatePreferencesKey,
  toggleFavoriteTemplate,
  updateTemplatePreferences,
} from './templatePreferences';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import { MemoryStorage } from '../test/memoryStorage';

describe('template preferences', () => {
  it('names the key a signed-in account writes under, which other tabs listen on', () => {
    resetAccountSessionForTests();
    try {
      expect(templatePreferencesKey()).toBe(TEMPLATE_PREFERENCES_KEY);
      publishAccountSession({ id: 'account-a', anonymous: false });
      const storage = new MemoryStorage();
      expect(saveTemplatePreferences(DEFAULT_TEMPLATE_PREFERENCES, storage)).toBe(true);
      expect(templatePreferencesKey()).not.toBe(TEMPLATE_PREFERENCES_KEY);
      expect(storage.getItem(templatePreferencesKey())).not.toBeNull();
      expect(storage.getItem(TEMPLATE_PREFERENCES_KEY)).toBeNull();
    } finally {
      resetAccountSessionForTests();
    }
  });

  it('normalizes malformed values, duplicates and recent history limits', () => {
    const recentIds = Array.from(
      { length: RECENT_TEMPLATE_LIMIT + 4 },
      (_, index) => `template-${index}`,
    );
    expect(
      normalizeTemplatePreferences({
        favoriteIds: ['one', 'one', null, '', 'two'],
        recentIds: ['latest', 'latest', ...recentIds],
        density: 'huge',
      }),
    ).toEqual({
      favoriteIds: ['one', 'two'],
      recentIds: ['latest', ...recentIds].slice(0, RECENT_TEMPLATE_LIMIT),
      density: 'comfortable',
    });
  });

  it('toggles favorites without mutating the original preferences', () => {
    const added = toggleFavoriteTemplate(DEFAULT_TEMPLATE_PREFERENCES, 'sale');
    expect(added.favoriteIds).toEqual(['sale']);
    expect(DEFAULT_TEMPLATE_PREFERENCES.favoriteIds).toEqual([]);
    expect(toggleFavoriteTemplate(added, 'sale').favoriteIds).toEqual([]);
  });

  it('records unique recent templates newest first', () => {
    let preferences = { ...DEFAULT_TEMPLATE_PREFERENCES };
    for (let index = 0; index < RECENT_TEMPLATE_LIMIT + 2; index += 1) {
      preferences = recordRecentTemplate(preferences, `template-${index}`);
    }
    preferences = recordRecentTemplate(preferences, 'template-5');
    expect(preferences.recentIds[0]).toBe('template-5');
    expect(preferences.recentIds).toHaveLength(RECENT_TEMPLATE_LIMIT);
    expect(new Set(preferences.recentIds).size).toBe(RECENT_TEMPLATE_LIMIT);
  });

  it('persists favorites, recent templates and density', () => {
    const storage = new MemoryStorage();
    const preferences = setTemplateGalleryDensity(
      recordRecentTemplate(toggleFavoriteTemplate(DEFAULT_TEMPLATE_PREFERENCES, 'hero'), 'hero'),
      'compact',
    );
    expect(saveTemplatePreferences(preferences, storage)).toBe(true);
    expect(storage.getItem(TEMPLATE_PREFERENCES_KEY)).not.toBeNull();
    expect(loadTemplatePreferences(storage)).toEqual(preferences);
  });

  it("applies a change to the stored copy, keeping another tab's edits", () => {
    const storage = new MemoryStorage();
    // This tab read its preferences before another tab starred "hero".
    const stale = loadTemplatePreferences(storage);
    saveTemplatePreferences(toggleFavoriteTemplate(DEFAULT_TEMPLATE_PREFERENCES, 'hero'), storage);
    expect(stale.favoriteIds).toEqual([]);

    const next = updateTemplatePreferences(
      (stored) => toggleFavoriteTemplate(stored, 'sale'),
      storage,
    );
    expect(next.favoriteIds).toEqual(['hero', 'sale']);
    expect(loadTemplatePreferences(storage)).toEqual(next);

    const compact = updateTemplatePreferences(
      (stored) => setTemplateGalleryDensity(stored, 'compact'),
      storage,
    );
    expect(compact).toEqual({ ...next, density: 'compact' });
  });

  it('falls back safely when stored JSON is invalid', () => {
    const storage = new MemoryStorage();
    storage.setItem(TEMPLATE_PREFERENCES_KEY, 'not json');
    expect(loadTemplatePreferences(storage)).toEqual(DEFAULT_TEMPLATE_PREFERENCES);
  });
});
