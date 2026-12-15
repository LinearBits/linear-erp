import { describe, expect, it } from 'vitest';
import {
  CANVAS_MAX_SIDE_PX,
  DEFAULT_CANVAS_LIMITS,
  SAFE_CANVAS_LIMITS,
  canvasFit,
  canvasHoldsPixels,
  highestSafeDpi,
  oversizeError,
  oversizeNotice,
  pixelBoxAtDpi,
  releaseCanvas,
} from './canvasLimits';

const DPI_OPTIONS = [150, 300, 600];

describe('canvasFit', () => {
  it('accepts an ordinary shelf tag at any resolution', () => {
    for (const dpi of DPI_OPTIONS) {
      const box = pixelBoxAtDpi(60, 40, dpi);
      expect(canvasFit(box.width, box.height).fits).toBe(true);
    }
  });

  it('names the side as the reason past 16 384 pixels', () => {
    const fit = canvasFit(CANVAS_MAX_SIDE_PX + 1, 10);
    expect(fit.fits).toBe(false);
    expect(fit.reason).toBe('side');
  });

  it('names the area as the reason for a tall, wide image', () => {
    const fit = canvasFit(9000, 9000);
    expect(fit.fits).toBe(false);
    expect(fit.reason).toBe('area');
    expect(fit.megapixels).toBeCloseTo(81, 5);
  });

  it('judges against the cautious area unless told otherwise', () => {
    // 9 000 × 9 000 = 81 Mpx: Chrome's own cap allows it, real devices don't.
    expect(canvasFit(9000, 9000, SAFE_CANVAS_LIMITS).fits).toBe(false);
    expect(canvasFit(9000, 9000, DEFAULT_CANVAS_LIMITS).fits).toBe(true);
  });

  it('leaves ordinary print sizes alone', () => {
    // A3 at 300 dpi is 17 megapixels and draws fine on a laptop.
    const a3 = pixelBoxAtDpi(297, 420, 300);
    expect(canvasFit(a3.width, a3.height).fits).toBe(true);
    // The same page at 600 dpi is 70 megapixels, which nothing will draw.
    const poster = pixelBoxAtDpi(297, 420, 600);
    expect(canvasFit(poster.width, poster.height).fits).toBe(false);
  });
});

describe('highestSafeDpi', () => {
  it('picks the best resolution a big poster can actually be drawn at', () => {
    // A3 at 600 dpi is 70 Mpx; at 300 dpi it is 17 Mpx.
    expect(highestSafeDpi(297, 420, DPI_OPTIONS)).toBe(300);
    expect(highestSafeDpi(60, 40, DPI_OPTIONS)).toBe(600);
  });

  it('returns null when no resolution on the list would fit', () => {
    expect(highestSafeDpi(2000, 2000, DPI_OPTIONS)).toBeNull();
    expect(highestSafeDpi(297, 420, [])).toBeNull();
  });
});

describe('oversizeNotice', () => {
  it('says nothing when the image fits', () => {
    expect(oversizeNotice(canvasFit(1000, 1000), 300, 150)).toBeNull();
  });

  it('offers the resolution that works, in plain words', () => {
    const box = pixelBoxAtDpi(297, 420, 600);
    const notice = oversizeNotice(canvasFit(box.width, box.height), 600, 150);

    expect(notice?.title).toMatch(/megapixels/);
    expect(notice?.detail).toContain('At 600 dpi');
    expect(notice?.detail).toContain('Export at 150 dpi instead');
  });

  it('falls back to the PDF when no resolution would help', () => {
    const notice = oversizeNotice(canvasFit(20000, 20000), 600, null);
    expect(notice?.detail).toContain('Export a PDF instead');
    expect(notice?.detail).not.toContain('dpi instead');
  });

  it('words a fixed pixel box without a resolution', () => {
    const notice = oversizeNotice(canvasFit(20000, 10), null, null);
    expect(notice?.detail).toContain('That size is more than');
  });

  it('carries the whole notice into the thrown error', () => {
    const error = oversizeError(canvasFit(20000, 20000), 600, 150);
    expect(error.message).toContain('Export at 150 dpi instead');
  });
});

describe('canvasHoldsPixels', () => {
  function fakeCanvas(honest: boolean) {
    return {
      width: 0,
      height: 0,
      getContext: () => ({
        fillStyle: '',
        fillRect: () => undefined,
        getImageData: () => ({ data: [0, 0, 0, honest ? 255 : 0] }),
      }),
    };
  }

  it('believes a canvas that keeps the pixel it was given', () => {
    expect(canvasHoldsPixels(fakeCanvas(true), 100, 100)).toBe(true);
  });

  it('catches a canvas that accepted the size and drew nothing', () => {
    expect(canvasHoldsPixels(fakeCanvas(false), 100, 100)).toBe(false);
  });

  it('treats a context it cannot get, or one that throws, as unusable', () => {
    expect(canvasHoldsPixels({ width: 0, height: 0, getContext: () => null }, 1, 1)).toBe(false);
    expect(
      canvasHoldsPixels(
        {
          width: 0,
          height: 0,
          getContext: () => {
            throw new Error('context lost');
          },
        },
        1,
        1,
      ),
    ).toBe(false);
  });
});

describe('releaseCanvas', () => {
  it('shrinks a finished canvas so its pixels are freed', () => {
    const canvas = { width: 8000, height: 6000 };
    releaseCanvas(canvas);
    expect(canvas).toEqual({ width: 1, height: 1 });
  });

  it('never throws over a canvas that refuses to shrink', () => {
    const stubborn = {
      get width() {
        return 10;
      },
      set width(_value: number) {
        throw new Error('detached');
      },
      height: 10,
    };
    expect(() => releaseCanvas(stubborn)).not.toThrow();
  });
});
