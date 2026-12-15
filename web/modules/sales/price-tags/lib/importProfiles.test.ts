import { describe, expect, it } from 'vitest';
import { guessMapping, type ColumnMapping } from './csvImport';
import {
  applyImportProfile,
  findImportProfile,
  headerSignature,
  IMPORT_PROFILE_LIMIT,
  IMPORT_PROFILES_KEY,
  loadImportProfiles,
  MAX_PROFILE_COLUMNS,
  normalizeHeaderName,
  normalizeImportProfiles,
  rememberImportProfile,
  resetToAutomaticMapping,
  restoreRememberedMapping,
  startColumnMapping,
} from './importProfiles';
import { MemoryStorage } from '../test/memoryStorage';

const POS_HEADERS = ['Item Description', 'Sell Price', 'Was', 'EAN', 'Dept'];
const POS_MAPPING: ColumnMapping = {
  name: 0,
  price: 1,
  oldPrice: 2,
  barcode: 3,
  category: 4,
};

function at(minute: number): Date {
  return new Date(Date.UTC(2026, 0, 1, 0, minute));
}

describe('header signatures', () => {
  it('normalises BOM, surrounding and repeated whitespace and case', () => {
    expect(normalizeHeaderName('\uFEFF  Sell \t  PRICE ')).toBe('sell price');
    expect(normalizeHeaderName('Old\u00a0Price')).toBe('old price');
  });

  it('composes accents so visually equal headers match', () => {
    expect(normalizeHeaderName('Cafe\u0301')).toBe(normalizeHeaderName('Caf\u00e9'));
  });

  it('ignores column order but not the column set', () => {
    const signature = headerSignature(POS_HEADERS);
    expect(headerSignature([...POS_HEADERS].reverse())).toBe(signature);
    expect(headerSignature(['\uFEFFITEM DESCRIPTION', 'sell  price', 'WAS', 'ean', 'dept'])).toBe(
      signature,
    );
    expect(headerSignature(POS_HEADERS.slice(1))).not.toBe(signature);
    expect(headerSignature([...POS_HEADERS, 'Brand'])).not.toBe(signature);
    expect(headerSignature(['Sell Price', 'Price'])).not.toBe(
      headerSignature(['SellPrice', 'Price']),
    );
  });

  it('counts repeated headers, so an extra duplicate is a different layout', () => {
    expect(headerSignature(['Price', 'Price', 'Name'])).not.toBe(
      headerSignature(['Price', 'Name']),
    );
  });

  it('cannot be confused by headers that contain the separator', () => {
    expect(headerSignature(['a,b', 'c'])).not.toBe(headerSignature(['a', 'b,c']));
  });
});

describe('applyImportProfile', () => {
  const profile = { headers: POS_HEADERS, mapping: POS_MAPPING };

  it('returns the saved mapping for the same layout', () => {
    expect(applyImportProfile(profile, POS_HEADERS)).toEqual(POS_MAPPING);
  });

  it('follows reordered columns by header name', () => {
    const reordered = ['dept', 'EAN', 'Sell Price', 'was', 'Item Description'];
    expect(applyImportProfile(profile, reordered)).toEqual({
      name: 4,
      price: 2,
      oldPrice: 3,
      barcode: 1,
      category: 0,
    });
  });

  it('pairs repeated header names in file order', () => {
    const saved = {
      headers: ['Price', 'Name', 'Price'],
      mapping: { price: 0, name: 1, oldPrice: 2 } as ColumnMapping,
    };
    expect(applyImportProfile(saved, ['Name', 'Price', 'Price'])).toEqual({
      name: 0,
      price: 1,
      oldPrice: 2,
    });
  });

  it('refuses a different column set', () => {
    expect(applyImportProfile(profile, POS_HEADERS.slice(0, 4))).toBeNull();
    expect(applyImportProfile(profile, [...POS_HEADERS, 'Brand'])).toBeNull();
  });
});

describe('normalizeImportProfiles', () => {
  it('repairs anything that is not a list', () => {
    for (const raw of [undefined, null, '', 1, {}, { headers: [] }]) {
      expect(normalizeImportProfiles(raw)).toEqual([]);
    }
  });

  it('drops stale indices, unknown fields and doubly used columns', () => {
    const [profile] = normalizeImportProfiles([
      {
        headers: ['Name', 'Price', 'Colour'],
        mapping: {
          name: 0,
          price: 1,
          oldPrice: 1,
          colour: 2,
          barcode: 7,
          sku: -1,
          category: 1.5,
          brand: '2',
        },
        usedAt: at(1).toISOString(),
      },
    ]);
    expect(profile!.mapping).toEqual({ name: 0, price: 1 });
    expect(profile!.headers).toEqual(['name', 'price', 'colour']);
    expect(profile!.signature).toBe(headerSignature(['Price', 'Colour', 'Name']));
  });

  it('drops profiles that cannot map anything or are malformed', () => {
    expect(
      normalizeImportProfiles([
        {
          headers: ['Name'],
          mapping: { name: 3 },
          usedAt: at(1).toISOString(),
        },
        { headers: ['Name', 4], mapping: { name: 0 } },
        { headers: 'Name', mapping: { name: 0 } },
        { headers: ['Name'], mapping: [0] },
        null,
      ]),
    ).toEqual([]);
  });

  it('recomputes a tampered signature from the headers', () => {
    const [profile] = normalizeImportProfiles([
      { signature: 'nope', headers: ['Name'], mapping: { name: 0 } },
    ]);
    expect(profile!.signature).toBe(headerSignature(['NAME']));
    expect(profile!.usedAt).toBe(new Date(0).toISOString());
  });

  it('keeps the newest profile per layout, newest first, within the cap', () => {
    const raw = Array.from({ length: IMPORT_PROFILE_LIMIT + 5 }, (_, i) => ({
      headers: ['Name', `Column ${i}`],
      mapping: { name: 0 },
      usedAt: at(i).toISOString(),
    }));
    raw.push({
      headers: ['Column 3', 'Name'],
      mapping: { name: 1 },
      usedAt: at(100).toISOString(),
    });
    const profiles = normalizeImportProfiles(raw);
    expect(profiles).toHaveLength(IMPORT_PROFILE_LIMIT);
    expect(profiles[0]!.headers).toEqual(['column 3', 'name']);
    expect(profiles.filter((p) => p.headers.includes('column 3'))).toHaveLength(1);
    expect(profiles[1]!.headers).toEqual(['name', 'column 24']);
    expect(profiles.some((p) => p.headers.includes('column 5'))).toBe(false);
  });
});

describe('rememberImportProfile', () => {
  it('stores the mapping under a versioned pricetag key', () => {
    const storage = new MemoryStorage();
    expect(rememberImportProfile(POS_HEADERS, POS_MAPPING, storage, at(1))).toBe(true);
    expect(IMPORT_PROFILES_KEY).toBe('lb.erp.price-tags.import-profiles:v1');
    const stored = JSON.parse(storage.getItem(IMPORT_PROFILES_KEY) ?? 'null');
    expect(stored).toEqual([
      {
        signature: headerSignature(POS_HEADERS),
        headers: POS_HEADERS.map(normalizeHeaderName),
        mapping: POS_MAPPING,
        usedAt: at(1).toISOString(),
      },
    ]);
    expect(loadImportProfiles(storage)).toEqual(stored);
  });

  it('replaces the profile for a layout and moves it to the front', () => {
    const storage = new MemoryStorage();
    rememberImportProfile(POS_HEADERS, POS_MAPPING, storage, at(1));
    rememberImportProfile(['Name', 'Price'], { name: 0, price: 1 }, storage, at(2));
    rememberImportProfile([...POS_HEADERS].reverse(), { name: 4, price: 3 }, storage, at(3));
    const profiles = loadImportProfiles(storage);
    expect(profiles).toHaveLength(2);
    expect(profiles[0]!.usedAt).toBe(at(3).toISOString());
    expect(profiles[0]!.mapping).toEqual({ name: 4, price: 3 });
    expect(applyImportProfile(profiles[0]!, POS_HEADERS)).toEqual({
      name: 0,
      price: 1,
    });
  });

  it('evicts the least recently used layout beyond the cap', () => {
    const storage = new MemoryStorage();
    for (let i = 0; i <= IMPORT_PROFILE_LIMIT; i += 1) {
      rememberImportProfile(['Name', `Extra ${i}`], { name: 0 }, storage, at(i));
    }
    const profiles = loadImportProfiles(storage);
    expect(profiles).toHaveLength(IMPORT_PROFILE_LIMIT);
    expect(findImportProfile(['Name', 'Extra 0'], profiles)).toBeNull();
    expect(findImportProfile(['Name', 'Extra 1'], profiles)).not.toBeNull();

    rememberImportProfile(['Name', 'Extra 1'], { name: 0 }, storage, at(50));
    rememberImportProfile(['Name', 'Extra 99'], { name: 0 }, storage, at(51));
    const after = loadImportProfiles(storage);
    expect(findImportProfile(['Name', 'Extra 1'], after)).not.toBeNull();
    expect(findImportProfile(['Name', 'Extra 2'], after)).toBeNull();
    expect(after[0]!.headers).toEqual(['name', 'extra 99']);
  });

  it('skips empty mappings and oversized layouts', () => {
    const storage = new MemoryStorage();
    expect(rememberImportProfile(['Name'], {}, storage)).toBe(false);
    const wide = Array.from({ length: MAX_PROFILE_COLUMNS + 1 }, (_, i) => `C${i}`);
    expect(rememberImportProfile(wide, { name: 0 }, storage)).toBe(false);
    expect(rememberImportProfile(['x'.repeat(500)], { name: 0 }, storage)).toBe(false);
    expect(storage.getItem(IMPORT_PROFILES_KEY)).toBeNull();
  });

  it('survives unavailable, full or corrupt storage', () => {
    expect(rememberImportProfile(POS_HEADERS, POS_MAPPING, null)).toBe(false);
    expect(loadImportProfiles(null)).toEqual([]);

    const full = new MemoryStorage();
    full.failWrites = true;
    expect(rememberImportProfile(POS_HEADERS, POS_MAPPING, full)).toBe(false);

    const corrupt = new MemoryStorage();
    corrupt.setItem(IMPORT_PROFILES_KEY, '{not json');
    expect(loadImportProfiles(corrupt)).toEqual([]);
    expect(rememberImportProfile(POS_HEADERS, POS_MAPPING, corrupt)).toBe(true);
    expect(loadImportProfiles(corrupt)).toHaveLength(1);

    const throwing = {
      getItem(): string | null {
        throw new Error('denied');
      },
      setItem(): void {
        throw new Error('denied');
      },
    };
    expect(loadImportProfiles(throwing)).toEqual([]);
    expect(rememberImportProfile(POS_HEADERS, POS_MAPPING, throwing)).toBe(false);
  });
});

describe('column mapping state', () => {
  const storageWithProfile = () => {
    const storage = new MemoryStorage();
    rememberImportProfile(POS_HEADERS, { name: 0, oldPrice: 1, price: 2 }, storage, at(1));
    return storage;
  };

  it('guesses when no layout matches', () => {
    const headers = ['Name', 'Price'];
    const state = startColumnMapping(headers, loadImportProfiles(storageWithProfile()));
    expect(state).toEqual({
      mapping: guessMapping(headers),
      source: 'automatic',
      remembered: null,
    });
  });

  it('applies the remembered mapping instead of guessing, even reordered', () => {
    const headers = ['Sell Price', 'Dept', 'Was', 'Item Description', 'EAN'];
    const state = startColumnMapping(headers, loadImportProfiles(storageWithProfile()));
    const remembered = { name: 3, oldPrice: 0, price: 2 };
    expect(state).toEqual({
      mapping: remembered,
      source: 'profile',
      remembered,
    });
    expect(state.mapping).not.toEqual(guessMapping(headers));
  });

  it('resets to the automatic guess and can switch back', () => {
    const profiles = loadImportProfiles(storageWithProfile());
    const started = startColumnMapping(POS_HEADERS, profiles);
    const reset = resetToAutomaticMapping(started, POS_HEADERS);
    expect(reset.source).toBe('automatic');
    expect(reset.mapping).toEqual(guessMapping(POS_HEADERS));
    expect(reset.remembered).toEqual(started.remembered);

    const restored = restoreRememberedMapping(reset);
    expect(restored.source).toBe('profile');
    expect(restored.mapping).toEqual({ name: 0, oldPrice: 1, price: 2 });
    expect(restored.mapping).not.toBe(started.remembered);
  });

  it('leaves a state without a remembered mapping alone', () => {
    const state = startColumnMapping(['Name'], []);
    expect(restoreRememberedMapping(state)).toBe(state);
  });
});
