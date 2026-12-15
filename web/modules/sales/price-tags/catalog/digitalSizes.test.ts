import { describe, it, expect } from 'vitest';
import {
  DEFAULT_DIGITAL_SIZE_ID,
  DIGITAL_DPI,
  DIGITAL_SIZES,
  getDigitalSize,
  pixelSizeFor,
  pxToMmAtDigitalDpi,
} from './digitalSizes';

describe('DIGITAL_SIZES', () => {
  it('has unique ids and whole positive pixel dimensions', () => {
    const ids = new Set(DIGITAL_SIZES.map((size) => size.id));
    expect(ids.size).toBe(DIGITAL_SIZES.length);
    for (const size of DIGITAL_SIZES) {
      expect(Number.isInteger(size.widthPx)).toBe(true);
      expect(Number.isInteger(size.heightPx)).toBe(true);
      expect(size.widthPx).toBeGreaterThan(0);
      expect(size.heightPx).toBeGreaterThan(0);
      expect(size.name.length).toBeGreaterThan(0);
      expect(size.description.length).toBeGreaterThan(0);
    }
  });

  it('covers the channels retail teams post to', () => {
    const byId = (id: string) => getDigitalSize(id);
    expect(byId('ig-post')).toMatchObject({ widthPx: 1080, heightPx: 1080 });
    expect(byId('ig-story')).toMatchObject({ widthPx: 1080, heightPx: 1920 });
    expect(byId('fb-feed')).toMatchObject({ widthPx: 1200, heightPx: 628 });
    expect(byId('whatsapp-status')).toMatchObject({
      widthPx: 1080,
      heightPx: 1920,
    });
    expect(byId('x-post')).toMatchObject({ widthPx: 1200, heightPx: 675 });
    expect(byId('web-banner')).toMatchObject({ widthPx: 1456, heightPx: 180 });
    expect(byId('square-2048')).toMatchObject({
      widthPx: 2048,
      heightPx: 2048,
    });
  });

  it('derives millimetres at 300 dpi', () => {
    expect(DIGITAL_DPI).toBe(300);
    expect(pxToMmAtDigitalDpi(1080)).toBeCloseTo(91.44, 6);
    expect(pxToMmAtDigitalDpi(300)).toBeCloseTo(25.4, 6);
    for (const size of DIGITAL_SIZES) {
      expect(size.widthMm).toBeCloseTo((size.widthPx * 25.4) / 300, 9);
      expect(size.heightMm).toBeCloseTo((size.heightPx * 25.4) / 300, 9);
    }
  });

  it('resolves ids and rejects unknown ones', () => {
    expect(getDigitalSize(DEFAULT_DIGITAL_SIZE_ID)?.id).toBe(DEFAULT_DIGITAL_SIZE_ID);
    expect(getDigitalSize('not-a-size')).toBeNull();
    expect(getDigitalSize(null)).toBeNull();
  });
});

describe('pixelSizeFor', () => {
  it('letterboxes a square design inside a wide box', () => {
    const fit = pixelSizeFor({ widthPx: 1200, heightPx: 628 }, { widthMm: 100, heightMm: 100 });
    expect(fit).toMatchObject({
      widthPx: 1200,
      heightPx: 628,
      drawWidthPx: 628,
      drawHeightPx: 628,
      offsetXPx: 286,
      offsetYPx: 0,
    });
  });

  it('pillarboxes a wide design inside a square box', () => {
    const fit = pixelSizeFor({ widthPx: 1080, heightPx: 1080 }, { widthMm: 60, heightMm: 30 });
    expect(fit.drawWidthPx).toBe(1080);
    expect(fit.drawHeightPx).toBe(540);
    expect(fit.offsetXPx).toBe(0);
    expect(fit.offsetYPx).toBe(270);
  });

  it('never stretches and never spills out of the target box', () => {
    const boxes = DIGITAL_SIZES;
    const labels = [
      { widthMm: 38, heightMm: 25 },
      { widthMm: 210, heightMm: 26 },
      { widthMm: 100, heightMm: 100 },
      { widthMm: 74, heightMm: 210 },
    ];
    for (const box of boxes) {
      for (const label of labels) {
        const fit = pixelSizeFor(box, label);
        expect(fit.drawWidthPx).toBeLessThanOrEqual(fit.widthPx);
        expect(fit.drawHeightPx).toBeLessThanOrEqual(fit.heightPx);
        expect(fit.offsetXPx).toBeGreaterThanOrEqual(0);
        expect(fit.offsetYPx).toBeGreaterThanOrEqual(0);
        expect(fit.drawWidthPx / fit.drawHeightPx).toBeCloseTo(label.widthMm / label.heightMm, 1);
        expect(fit.drawWidthPx === fit.widthPx || fit.drawHeightPx === fit.heightPx).toBe(true);
      }
    }
  });

  it('scales at the effective pixels-per-millimetre it reports', () => {
    const fit = pixelSizeFor(
      { widthPx: 1080, heightPx: 1080 },
      { widthMm: 91.44, heightMm: 91.44 },
    );
    expect(fit.pxPerMm * 25.4).toBeCloseTo(300, 6);
  });

  it('survives a degenerate design size', () => {
    const fit = pixelSizeFor(
      { widthPx: 1080, heightPx: 1920 },
      { widthMm: 0, heightMm: Number.NaN },
    );
    expect(Number.isFinite(fit.drawWidthPx)).toBe(true);
    expect(fit.drawWidthPx).toBeLessThanOrEqual(1080);
    expect(fit.drawHeightPx).toBeLessThanOrEqual(1920);
    expect(fit.drawWidthPx).toBeGreaterThan(0);
  });
});
