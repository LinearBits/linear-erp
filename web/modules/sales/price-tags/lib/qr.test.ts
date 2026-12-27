import { describe, it, expect } from 'vitest';
import { encodeQr, qrModuleRects, QR_EC_OPTIONS } from './qr';

describe('encodeQr', () => {
  it('produces an odd square matrix of at least 21 modules', () => {
    const { matrix, error } = encodeQr('HELLO WORLD', 'M');
    expect(error).toBeNull();
    expect(matrix!.size).toBeGreaterThanOrEqual(21);
    expect(matrix!.size % 2).toBe(1);
    expect(matrix!.data.length).toBe(matrix!.size * matrix!.size);
  });

  it('never shrinks when raising the EC level', () => {
    const content = 'https://example.com/products/12345?ref=shelf';
    const low = encodeQr(content, 'L').matrix!;
    const high = encodeQr(content, 'H').matrix!;
    expect(high.size).toBeGreaterThanOrEqual(low.size);
  });

  it('exposes isDark consistent with data', () => {
    const { matrix } = encodeQr('X', 'L');
    const size = matrix!.size;
    expect(matrix!.isDark(0, 0)).toBe(true);
    let dark = 0;
    for (let r = 0; r < size; r++) {
      for (let c = 0; c < size; c++) {
        if (matrix!.isDark(r, c)) dark++;
      }
    }
    expect(dark).toBeGreaterThan(0);
    expect(dark).toBeLessThan(size * size);
  });

  it('returns an error for an empty value without throwing', () => {
    const { matrix, error } = encodeQr('', 'M');
    expect(matrix).toBeNull();
    expect(error).toMatch(/empty/i);
  });
});

describe('qrModuleRects', () => {
  it('keeps every rect inside the frame', () => {
    const { matrix } = encodeQr('HELLO WORLD', 'M');
    const rects = qrModuleRects(matrix!, 30, 20, 4);
    expect(rects.length).toBeGreaterThan(0);
    for (const rect of rects) {
      expect(rect.xMm).toBeGreaterThanOrEqual(0);
      expect(rect.yMm).toBeGreaterThanOrEqual(0);
      expect(rect.xMm + rect.wMm).toBeLessThanOrEqual(30 + 1e-9);
      expect(rect.yMm + rect.hMm).toBeLessThanOrEqual(20 + 1e-9);
    }
  });

  it('fits the module block into the shorter dimension, centered', () => {
    const { matrix } = encodeQr('HELLO WORLD', 'M');
    const margin = 2;
    const rects = qrModuleRects(matrix!, 50, 25, margin);
    const moduleMm = 25 / (matrix!.size + 2 * margin);
    const minX = Math.min(...rects.map((r) => r.xMm));
    const maxX = Math.max(...rects.map((r) => r.xMm + r.wMm));
    expect(minX).toBeCloseTo((50 - 25) / 2 + margin * moduleMm, 6);
    expect(maxX).toBeLessThanOrEqual(50 - (50 - 25) / 2 - margin * moduleMm + 1e-9);
    for (const rect of rects) {
      expect(rect.hMm).toBeCloseTo(moduleMm, 9);
    }
  });

  it('merges horizontally adjacent dark modules', () => {
    const { matrix } = encodeQr('HELLO WORLD', 'M');
    const rects = qrModuleRects(matrix!, 21, 21, 0);
    const moduleMm = 21 / matrix!.size;
    const topRow = rects.filter((r) => r.yMm < moduleMm / 2);
    expect(topRow[0]!.wMm).toBeCloseTo(7 * moduleMm, 6);
  });
});

describe('QR_EC_OPTIONS', () => {
  it('lists the four EC levels in order', () => {
    expect(QR_EC_OPTIONS.map((o) => o.id)).toEqual(['L', 'M', 'Q', 'H']);
    for (const opt of QR_EC_OPTIONS) {
      expect(opt.name.length).toBeGreaterThan(0);
      expect(opt.hint.length).toBeGreaterThan(0);
    }
  });
});
