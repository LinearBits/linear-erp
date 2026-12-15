import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { MemoryStorage } from '../../test/memoryStorage';
import {
  CUSTOM_SIZE_CHOICE,
  REFIT_ON_RESIZE_KEY,
  duplicateSize,
  readRefitOnResize,
  sizeChoice,
  writeRefitOnResize,
} from './labelInspectorModel';

const memory = new MemoryStorage();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
  };
});

beforeEach(() => {
  memory.clear();
  memory.failWrites = false;
});

describe('sizeChoice', () => {
  it('names a catalog size by its id', () => {
    expect(sizeChoice({ widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' })).toEqual({
      value: 'shelf-60x30',
      isCustom: false,
      name: 'Shelf label 60 x 30 mm',
    });
  });

  it('reads a custom size as custom', () => {
    expect(sizeChoice({ widthMm: 88, heightMm: 44, sizeId: null })).toEqual({
      value: CUSTOM_SIZE_CHOICE,
      isCustom: true,
      name: 'Custom size',
    });
  });

  it('reads a stock id the catalog no longer has as a custom size', () => {
    expect(sizeChoice({ widthMm: 57, heightMm: 32, sizeId: 'roll-retired-57x32' })).toEqual({
      value: CUSTOM_SIZE_CHOICE,
      isCustom: true,
      name: 'Custom size',
    });
  });
});

describe('duplicateSize', () => {
  const stale = { widthMm: 57, heightMm: 32, sizeId: 'roll-retired-57x32' };

  it('copies to the stock size picked', () => {
    expect(duplicateSize('shelf-talker-100x75', stale)).toEqual({
      widthMm: 100,
      heightMm: 75,
      sizeId: 'shelf-talker-100x75',
    });
  });

  it("copies to today's width and height as a custom size, never a stale id", () => {
    expect(duplicateSize(CUSTOM_SIZE_CHOICE, stale)).toEqual({
      widthMm: 57,
      heightMm: 32,
      sizeId: null,
    });
    expect(
      duplicateSize(CUSTOM_SIZE_CHOICE, {
        widthMm: 60,
        heightMm: 30,
        sizeId: 'shelf-60x30',
      }),
    ).toEqual({ widthMm: 60, heightMm: 30, sizeId: null });
  });
});

describe('refit on resize preference', () => {
  it('is on until turned off', () => {
    expect(readRefitOnResize()).toBe(true);
    memory.setItem(REFIT_ON_RESIZE_KEY, 'not json');
    expect(readRefitOnResize()).toBe(true);
  });

  it('remembers the last choice', () => {
    expect(REFIT_ON_RESIZE_KEY).toBe('lb.erp.price-tags.refit-on-resize:v1');
    writeRefitOnResize(false);
    expect(memory.getItem(REFIT_ON_RESIZE_KEY)).toBe('false');
    expect(readRefitOnResize()).toBe(false);
    writeRefitOnResize(true);
    expect(readRefitOnResize()).toBe(true);
  });

  it('keeps working when storage refuses writes', () => {
    memory.failWrites = true;
    writeRefitOnResize(false);
    expect(readRefitOnResize()).toBe(true);
  });
});
