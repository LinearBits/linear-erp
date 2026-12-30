import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { MemoryStorage } from '../test/memoryStorage';
import {
  estimateUsageBytes,
  readJson,
  storageLevel,
  storageNote,
  storageWritable,
  writeJson,
} from './storage';

const memory = new MemoryStorage();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
  };
});

beforeEach(() => memory.clear());
afterEach(() => {
  memory.failWrites = false;
});

describe('estimateUsageBytes', () => {
  it('counts the UTF-16 code units browsers meter the quota in', () => {
    memory.setItem('lb.erp.price-tags.a', 'xyz');
    memory.setItem('lb.erp.price-tags.b', 'سعر');
    expect(estimateUsageBytes()).toBe(19 + 3 + 19 + 3);
  });

  it("ignores other apps' keys on the same origin", () => {
    memory.setItem('other:key', 'x'.repeat(1000));
    memory.setItem('lb.erp.price-tags.k', '12');
    expect(estimateUsageBytes()).toBe(19 + 2);
  });

  it('still reports the real usage once the origin is full', () => {
    memory.setItem('lb.erp.price-tags.a', 'xyz');
    const used = estimateUsageBytes();
    memory.failWrites = true;
    // Reporting 0 at exactly the moment storage is full would read as empty.
    expect(estimateUsageBytes()).toBe(used);
    expect(used).toBeGreaterThan(0);
  });
});

describe('a full origin', () => {
  it('keeps what is already saved readable', () => {
    writeJson('lb.erp.price-tags.project', { name: 'Ramadan offers' });
    memory.failWrites = true;
    // The bug this guards: a failed write probe made every read fall back to
    // defaults, so saved projects looked as though they had vanished.
    expect(readJson('lb.erp.price-tags.project', (raw) => raw)).toEqual({
      name: 'Ramadan offers',
    });
  });

  it('reports writes as failed without losing the stored copy', () => {
    writeJson('lb.erp.price-tags.project', { name: 'Ramadan offers' });
    memory.failWrites = true;
    expect(writeJson('lb.erp.price-tags.project', { name: 'Edited' })).toBe(false);
    expect(readJson('lb.erp.price-tags.project', (raw) => raw)).toEqual({
      name: 'Ramadan offers',
    });
  });

  it('lets saving resume once space is freed, with no reload', () => {
    memory.failWrites = true;
    expect(storageWritable()).toBe(false);
    expect(writeJson('lb.erp.price-tags.project', { name: 'Edited' })).toBe(false);
    memory.failWrites = false;
    expect(storageWritable()).toBe(true);
    expect(writeJson('lb.erp.price-tags.project', { name: 'Edited' })).toBe(true);
    expect(readJson('lb.erp.price-tags.project', (raw) => raw)).toEqual({
      name: 'Edited',
    });
  });

  it('leaves no probe key behind in the usage it reports', () => {
    expect(storageWritable()).toBe(true);
    expect(estimateUsageBytes()).toBe(0);
  });
});

describe('storageLevel', () => {
  it('flags usage at 70% and 90% of the limit', () => {
    expect(storageLevel(0, 100)).toBe('ok');
    expect(storageLevel(69, 100)).toBe('ok');
    expect(storageLevel(70, 100)).toBe('warn');
    expect(storageLevel(90, 100)).toBe('full');
    expect(storageLevel(500, 100)).toBe('full');
    expect(storageLevel(10, 0)).toBe('ok');
    expect(storageLevel(Number.NaN, 100)).toBe('ok');
  });

  it('reads full whenever writes fail, however little is used', () => {
    expect(storageLevel(1, 100, false)).toBe('full');
    expect(storageLevel(0, 0, false)).toBe('full');
    expect(storageLevel(1, 100, true)).toBe('ok');
  });
});

describe('storageNote', () => {
  it('words each level once, for the dashboard and the studio alike', () => {
    const notes = (['ok', 'warn', 'full'] as const).map(storageNote);
    expect(new Set(notes).size).toBe(3);
    expect(notes[0]).toMatch(/^Plenty of room\. .*backup outside this browser/);
    expect(notes[1]).toMatch(/^Getting full\. /);
    expect(notes[2]).toMatch(/^Almost full — new changes may not save\. /);
    for (const note of notes) {
      // One name for the backup the dashboard and the studio both export.
      expect(note).toMatch(/project file|as files/);
      expect(note).not.toMatch(/JSON/);
    }
  });
});
