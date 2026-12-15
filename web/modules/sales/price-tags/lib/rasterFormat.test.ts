import { describe, expect, it, vi } from 'vitest';
import {
  DEFAULT_RASTER_QUALITY,
  RASTER_FORMATS,
  RASTER_FORMAT_ORDER,
  canvasToBlob,
  clampRasterQuality,
  detectWebpEncode,
  effectiveTransparent,
  formatRasterQuality,
  isLossyRaster,
  isRasterFormat,
  rasterExtension,
  rasterLabel,
  supportsWebpEncode,
  usableRasterFormat,
  type RasterFormat,
} from './rasterFormat';

function fakeCanvas(blob: Blob | null) {
  const toBlob = vi.fn((callback: BlobCallback, _type?: string, _quality?: number) => {
    callback(blob);
  });
  return { toBlob };
}

describe('raster format facts', () => {
  it('maps each format to its MIME type, extension and label', () => {
    expect(RASTER_FORMAT_ORDER).toEqual(['png', 'jpeg', 'webp']);
    expect(RASTER_FORMAT_ORDER.map((format) => RASTER_FORMATS[format].mime)).toEqual([
      'image/png',
      'image/jpeg',
      'image/webp',
    ]);
    expect(RASTER_FORMAT_ORDER.map(rasterExtension)).toEqual(['png', 'jpg', 'webp']);
    expect(RASTER_FORMAT_ORDER.map(rasterLabel)).toEqual(['PNG', 'JPEG', 'WebP']);
    expect(RASTER_FORMAT_ORDER.map(isLossyRaster)).toEqual([false, true, true]);
  });

  it('recognises only the three raster formats', () => {
    expect(RASTER_FORMAT_ORDER.every(isRasterFormat)).toBe(true);
    for (const value of ['jpg', 'PNG', 'pdf', '', null, 1, undefined])
      expect(isRasterFormat(value)).toBe(false);
  });

  it('flattens transparency for JPEG only', () => {
    expect(effectiveTransparent('png', true)).toBe(true);
    expect(effectiveTransparent('webp', true)).toBe(true);
    expect(effectiveTransparent('jpeg', true)).toBe(false);
    for (const format of RASTER_FORMAT_ORDER)
      expect(effectiveTransparent(format, false)).toBe(false);
  });
});

describe('clampRasterQuality', () => {
  it('defaults to 0.92 and keeps quality between 0.5 and 1', () => {
    expect(DEFAULT_RASTER_QUALITY).toBe(0.92);
    expect(clampRasterQuality(undefined)).toBe(0.92);
    expect(clampRasterQuality('0.8')).toBe(0.92);
    expect(clampRasterQuality(Number.NaN)).toBe(0.92);
    expect(clampRasterQuality(Number.POSITIVE_INFINITY)).toBe(0.92);
    expect(clampRasterQuality(0.1)).toBe(0.5);
    expect(clampRasterQuality(1.4)).toBe(1);
    expect(clampRasterQuality(0.853)).toBe(0.85);
    expect(clampRasterQuality(0.7)).toBe(0.7);
  });

  it('reads as a whole percentage', () => {
    expect(formatRasterQuality(0.92)).toBe('92%');
    expect(formatRasterQuality(1)).toBe('100%');
    expect(formatRasterQuality(0.2)).toBe('50%');
  });
});

describe('WebP support', () => {
  it("falls back to PNG where WebP can't be encoded", () => {
    expect(usableRasterFormat('webp', false)).toBe('png');
    expect(usableRasterFormat('webp', true)).toBe('webp');
    expect(usableRasterFormat('jpeg', false)).toBe('jpeg');
  });

  it('detects encoding from the data URL prefix', () => {
    const canvas = (url: string) => () => ({
      width: 0,
      height: 0,
      toDataURL: vi.fn(() => url),
    });
    expect(detectWebpEncode(canvas('data:image/webp;base64,UklGR'))).toBe(true);
    expect(detectWebpEncode(canvas('data:image/png;base64,iVBOR'))).toBe(false);
    expect(detectWebpEncode(canvas('data:,'))).toBe(false);
    expect(detectWebpEncode(() => null)).toBe(false);
    expect(
      detectWebpEncode(() => ({
        width: 0,
        height: 0,
        toDataURL: () => {
          throw new Error('Not implemented');
        },
      })),
    ).toBe(false);
  });

  it('checks once and remembers the answer', () => {
    expect(supportsWebpEncode()).toBe(false);
    const createElement = vi.fn(() => ({
      width: 0,
      height: 0,
      toDataURL: () => 'data:image/webp;base64,UklGR',
    }));
    vi.stubGlobal('document', { createElement });
    try {
      expect(supportsWebpEncode()).toBe(false);
      expect(createElement).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe('canvasToBlob', () => {
  it("encodes with the format's MIME type and passes quality to lossy formats", async () => {
    const cases: Array<[RasterFormat, number | undefined, unknown]> = [
      ['png', 0.7, undefined],
      ['jpeg', 0.7, 0.7],
      ['webp', undefined, 0.92],
      ['jpeg', 3, 1],
    ];
    for (const [format, quality, passed] of cases) {
      const { mime } = RASTER_FORMATS[format];
      const blob = new Blob(['x'], { type: mime });
      const canvas = fakeCanvas(blob);
      await expect(canvasToBlob(canvas, format, quality)).resolves.toBe(blob);
      expect(canvas.toBlob).toHaveBeenCalledWith(expect.any(Function), mime, passed);
    }
  });

  it('rejects when the browser encodes nothing', async () => {
    await expect(canvasToBlob(fakeCanvas(null), 'jpeg')).rejects.toThrow('JPEG encoding failed');
  });

  it('refuses PNG bytes handed back for a WebP request', async () => {
    const png = new Blob(['x'], { type: 'image/png' });
    await expect(canvasToBlob(fakeCanvas(png), 'webp', 0.9)).rejects.toThrow(
      'This browser can’t save WebP images.',
    );
  });
});
