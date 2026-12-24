import { describe, expect, it } from 'vitest';
import {
  DEFAULT_ERP_PREFS,
  mergeErpPrefs,
  nextDensity,
  parseErpPrefs,
  withAppPinToggled,
  withRecentApp,
  withScreenPref,
  withScreenPrefsPatch,
  withScreenPrefsReset,
} from './useErpPrefs';

describe('parseErpPrefs view options', () => {
  it('falls back to the defaults for missing or malformed values', () => {
    expect(parseErpPrefs(null)).toBe(DEFAULT_ERP_PREFS);
    expect(parseErpPrefs('{not json')).toBe(DEFAULT_ERP_PREFS);
    const parsed = parseErpPrefs(
      JSON.stringify({ density: 'huge', contentWidth: 'wide', showLedes: 'no', focusMode: 1 }),
    );
    expect(parsed.density).toBe(DEFAULT_ERP_PREFS.density);
    expect(parsed.contentWidth).toBe('contained');
    expect(parsed.showLedes).toBe(true);
    expect(parsed.focusMode).toBe(false);
  });

  it('centres pages by default and keeps a saved full width', () => {
    expect(DEFAULT_ERP_PREFS.contentWidth).toBe('contained');
    expect(parseErpPrefs(JSON.stringify({ contentWidth: 'full' })).contentWidth).toBe('full');
  });

  it('keeps every valid density and explicit toggles', () => {
    for (const density of ['compact', 'comfortable', 'spacious'] as const) {
      expect(parseErpPrefs(JSON.stringify({ density })).density).toBe(density);
    }
    const parsed = parseErpPrefs(
      JSON.stringify({
        contentWidth: 'contained',
        showLedes: false,
        showKpis: false,
        condenseHeader: false,
        focusMode: true,
      }),
    );
    expect(parsed).toMatchObject({
      contentWidth: 'contained',
      showLedes: false,
      showKpis: false,
      condenseHeader: false,
      focusMode: true,
    });
  });

  it('keeps only primitive screen choices', () => {
    const parsed = parseErpPrefs(
      JSON.stringify({
        screenPrefs: {
          '/erp/sales': { 'section:open': true, view: 'grid', width: 3, bad: { x: 1 } },
          '/erp/empty': { bad: null },
          '/erp/junk': 'nope',
        },
      }),
    );
    expect(parsed.screenPrefs).toEqual({
      '/erp/sales': { 'section:open': true, view: 'grid', width: 3 },
    });
  });
});

describe('screen pref helpers', () => {
  it('sets, forgets, and resets one screen without touching others', () => {
    let prefs = withScreenPref(DEFAULT_ERP_PREFS, '/a', 'view', 'grid');
    prefs = withScreenPref(prefs, '/b', 'section:x', true);
    expect(prefs.screenPrefs).toEqual({ '/a': { view: 'grid' }, '/b': { 'section:x': true } });
    expect(withScreenPref(prefs, '/a', 'view', 'grid')).toBe(prefs);

    prefs = withScreenPref(prefs, '/a', 'view', undefined);
    expect(prefs.screenPrefs).toEqual({ '/b': { 'section:x': true } });

    prefs = withScreenPrefsPatch(prefs, '/b', { 'section:y': true, 'section:x': undefined });
    expect(prefs.screenPrefs).toEqual({ '/b': { 'section:y': true } });

    expect(withScreenPrefsReset(prefs, '/b').screenPrefs).toEqual({});
    expect(withScreenPrefsReset(prefs, '/missing')).toBe(prefs);
  });

  it('caps how many screens are remembered, dropping the oldest', () => {
    let prefs = DEFAULT_ERP_PREFS;
    for (let i = 0; i < 205; i += 1) prefs = withScreenPref(prefs, `/s${i}`, 'v', true);
    const keys = Object.keys(prefs.screenPrefs);
    expect(keys).toHaveLength(200);
    expect(keys[0]).toBe('/s5');
    expect(keys.at(-1)).toBe('/s204');
  });

  it('cycles density compact → comfortable → spacious → compact', () => {
    expect(nextDensity('compact')).toBe('comfortable');
    expect(nextDensity('comfortable')).toBe('spacious');
    expect(nextDensity('spacious')).toBe('compact');
  });
});

describe('mergeErpPrefs', () => {
  const recent = (path: string) => ({ path, label: path, moduleId: 'm' });

  it('takes the copy changed more recently, deletions included', () => {
    const local = { ...DEFAULT_ERP_PREFS, density: 'comfortable' as const, updatedAt: 10 };
    const remote = {
      ...DEFAULT_ERP_PREFS,
      density: 'spacious' as const,
      focusMode: true,
      screenPrefs: {},
      updatedAt: 20,
    };
    const withChoice = { ...local, screenPrefs: { '/erp/x': { view: 'grid' } } };
    const merged = mergeErpPrefs(withChoice, remote);
    expect(merged.density).toBe('spacious');
    expect(merged.focusMode).toBe(true);
    expect(merged.screenPrefs).toEqual({});
    expect(mergeErpPrefs({ ...withChoice, updatedAt: 30 }, remote).density).toBe('comfortable');
  });

  it('keeps recent screens from both devices, newest copy first, without duplicates', () => {
    const local = {
      ...DEFAULT_ERP_PREFS,
      recents: { t: [recent('/a'), recent('/b')] },
      updatedAt: 1,
    };
    const remote = {
      ...DEFAULT_ERP_PREFS,
      recents: { t: [recent('/c'), recent('/a')] },
      updatedAt: 2,
    };
    expect(mergeErpPrefs(local, remote).recents['t']?.map((r) => r.path)).toEqual([
      '/c',
      '/a',
      '/b',
    ]);
  });
});

describe('launcher apps', () => {
  it('reads pinned and recent apps, dropping junk, repeats and overflow', () => {
    const parsed = parseErpPrefs(
      JSON.stringify({
        pinnedApps: ['finance', 7, '', 'finance', 'sales'],
        recentApps: Array.from({ length: 20 }, (_, i) => `app-${i}`),
      }),
    );
    expect(parsed.pinnedApps).toEqual(['finance', 'sales']);
    expect(parsed.recentApps).toHaveLength(8);
    expect(parseErpPrefs(JSON.stringify({ pinnedApps: 'finance' })).pinnedApps).toEqual([]);
  });

  it('pins an app at the end and unpins it on the second toggle', () => {
    const once = withAppPinToggled(withAppPinToggled(DEFAULT_ERP_PREFS, 'finance'), 'sales');
    expect(once.pinnedApps).toEqual(['finance', 'sales']);
    expect(withAppPinToggled(once, 'finance').pinnedApps).toEqual(['sales']);
  });

  it('moves the opened app to the front of the recents, once', () => {
    const visited = ['finance', 'sales', 'finance'].reduce(withRecentApp, DEFAULT_ERP_PREFS);
    expect(visited.recentApps).toEqual(['finance', 'sales']);
    expect(withRecentApp(visited, 'finance')).toBe(visited);
  });

  it('keeps recent apps from both devices, while the newer copy decides the pins', () => {
    const local = {
      ...DEFAULT_ERP_PREFS,
      pinnedApps: ['finance'],
      recentApps: ['sales', 'finance'],
      updatedAt: 1,
    };
    const remote = {
      ...DEFAULT_ERP_PREFS,
      pinnedApps: [],
      recentApps: ['hr', 'sales'],
      updatedAt: 2,
    };
    const merged = mergeErpPrefs(local, remote);
    expect(merged.recentApps).toEqual(['hr', 'sales', 'finance']);
    expect(merged.pinnedApps).toEqual([]);
  });
});

describe('screen pref budget', () => {
  it('drops the oldest screens once the choices outgrow the cloud budget', () => {
    let prefs = DEFAULT_ERP_PREFS;
    const long = 'x'.repeat(200);
    for (let i = 0; i < 150; i += 1) prefs = withScreenPref(prefs, `/erp/screen-${i}`, long, true);
    expect(JSON.stringify(prefs.screenPrefs).length).toBeLessThanOrEqual(12_000);
    expect(prefs.screenPrefs['/erp/screen-149']).toBeTruthy();
    expect(prefs.screenPrefs['/erp/screen-0']).toBeUndefined();
  });
});
