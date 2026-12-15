import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { MemoryStorage } from '../../test/memoryStorage';
import {
  DEFAULT_EXPORT_PREFS,
  EXPORT_PREFS_KEY,
  mergeExportPrefs,
  normalizeExportPrefs,
  readExportPrefs,
  writeExportPrefs,
} from './exportPrefs';

const memory = new MemoryStorage();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  };
});

beforeEach(() => {
  memory.clear();
  memory.failWrites = false;
});

describe('normalizeExportPrefs', () => {
  it('starts from PNG at 92% quality, 300 dpi and an opaque background', () => {
    expect(DEFAULT_EXPORT_PREFS).toEqual({
      dpi: 300,
      transparent: false,
      digitalSizeId: 'ig-post',
      zipItemFormat: 'image',
      raster: 'png',
      quality: 0.92,
    });
    for (const raw of [undefined, null, 'png', 42, []])
      expect(normalizeExportPrefs(raw)).toEqual(DEFAULT_EXPORT_PREFS);
  });

  it('keeps valid choices', () => {
    const prefs = {
      dpi: 600,
      transparent: true,
      digitalSizeId: 'ig-story',
      zipItemFormat: 'pdf',
      raster: 'webp',
      quality: 0.8,
    };
    expect(normalizeExportPrefs(prefs)).toEqual(prefs);
  });

  it('replaces each bad field on its own', () => {
    expect(
      normalizeExportPrefs({
        dpi: 72,
        transparent: 'yes',
        digitalSizeId: 'fax',
        zipItemFormat: 'png',
        raster: 'gif',
        quality: 0.1,
      }),
    ).toEqual({ ...DEFAULT_EXPORT_PREFS, quality: 0.5 });
    expect(normalizeExportPrefs({ raster: 'jpeg' })).toEqual({
      ...DEFAULT_EXPORT_PREFS,
      raster: 'jpeg',
    });
  });

  it('merges a patch and re-validates it', () => {
    const next = mergeExportPrefs(DEFAULT_EXPORT_PREFS, {
      raster: 'jpeg',
      quality: 2,
    });
    expect(next).toEqual({
      ...DEFAULT_EXPORT_PREFS,
      raster: 'jpeg',
      quality: 1,
    });
  });
});

describe('remembered export prefs', () => {
  it('reads the defaults when nothing is stored or the entry is corrupt', () => {
    expect(readExportPrefs()).toEqual(DEFAULT_EXPORT_PREFS);
    memory.setItem(EXPORT_PREFS_KEY, '{not json');
    expect(readExportPrefs()).toEqual(DEFAULT_EXPORT_PREFS);
  });

  it('round-trips the image format and quality with the other settings', () => {
    const prefs = {
      ...DEFAULT_EXPORT_PREFS,
      dpi: 150,
      raster: 'jpeg' as const,
      quality: 0.85,
      zipItemFormat: 'pdf' as const,
    };
    expect(writeExportPrefs(prefs)).toBe(true);
    expect(JSON.parse(memory.getItem(EXPORT_PREFS_KEY) ?? '')).toEqual(prefs);
    expect(readExportPrefs()).toEqual(prefs);
  });

  it('reports a failed write without throwing', () => {
    memory.failWrites = true;
    expect(writeExportPrefs(DEFAULT_EXPORT_PREFS)).toBe(false);
  });
});
