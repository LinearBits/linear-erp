import { describe, expect, it } from 'vitest';
import type { ImageAdjust } from '../types';
import { bakeAdjustedImage, cssFilterFor, isNeutralAdjust, svgFilterFor } from './imageAdjust';

const SRC = 'data:image/png;base64,AAAA';

const NEUTRAL_IMAGE_ADJUST: ImageAdjust = {
  brightness: 1,
  contrast: 1,
  saturation: 1,
  grayscale: 0,
};

function adjust(patch: Partial<ImageAdjust>): ImageAdjust {
  return { ...NEUTRAL_IMAGE_ADJUST, ...patch };
}

describe('isNeutralAdjust', () => {
  it('treats a missing or untouched adjust as neutral', () => {
    expect(isNeutralAdjust(undefined)).toBe(true);
    expect(isNeutralAdjust(NEUTRAL_IMAGE_ADJUST)).toBe(true);
  });

  it('counts a flip as a change even with neutral colour values', () => {
    expect(isNeutralAdjust(adjust({ flipH: true }))).toBe(false);
    expect(isNeutralAdjust(adjust({ flipV: true }))).toBe(false);
  });

  it('detects each colour dimension', () => {
    expect(isNeutralAdjust(adjust({ brightness: 1.1 }))).toBe(false);
    expect(isNeutralAdjust(adjust({ contrast: 0.9 }))).toBe(false);
    expect(isNeutralAdjust(adjust({ saturation: 0 }))).toBe(false);
    expect(isNeutralAdjust(adjust({ grayscale: 1 }))).toBe(false);
  });
});

describe('cssFilterFor', () => {
  it('returns undefined when there is nothing to change', () => {
    expect(cssFilterFor(undefined)).toBeUndefined();
    expect(cssFilterFor(NEUTRAL_IMAGE_ADJUST)).toBeUndefined();
    expect(cssFilterFor(adjust({ flipH: true }))).toBeUndefined();
  });

  it('omits neutral terms and keeps the CSS order', () => {
    expect(cssFilterFor(adjust({ brightness: 1.2, saturation: 0.5, grayscale: 0.25 }))).toBe(
      'brightness(1.2) saturate(0.5) grayscale(0.25)',
    );
  });

  it('emits every term when all four are touched', () => {
    expect(
      cssFilterFor({
        brightness: 0.8,
        contrast: 1.4,
        saturation: 1.5,
        grayscale: 1,
      }),
    ).toBe('brightness(0.8) contrast(1.4) saturate(1.5) grayscale(1)');
  });

  it('clamps out-of-range and non-finite values', () => {
    expect(cssFilterFor(adjust({ brightness: -3 }))).toBe('brightness(0)');
    expect(cssFilterFor(adjust({ grayscale: 4 }))).toBe('grayscale(1)');
    expect(cssFilterFor(adjust({ contrast: NaN }))).toBeUndefined();
  });
});

describe('svgFilterFor', () => {
  it('carries the id and pins the sRGB colour space CSS filters use', () => {
    const svg = svgFilterFor(adjust({ saturation: 0.5 }), 'adj-1');
    expect(svg).toContain('<filter id="adj-1"');
    expect(svg).toContain('color-interpolation-filters="sRGB"');
    expect(svg).toContain('<feColorMatrix type="saturate" values="0.5"/>');
  });

  it('maps grayscale onto the matching desaturation', () => {
    expect(svgFilterFor(adjust({ grayscale: 0.25 }), 'adj-2')).toContain('values="0.75"');
  });

  it('expresses brightness and contrast as linear transfer functions', () => {
    const svg = svgFilterFor(adjust({ brightness: 1.5, contrast: 2 }), 'adj-3');
    expect(svg).toContain('slope="1.5" intercept="0"');
    expect(svg).toContain('slope="2" intercept="-0.5"');
    expect(svg.indexOf('1.5')).toBeLessThan(svg.indexOf('slope="2"'));
  });

  it('stays an identity filter rather than an empty one', () => {
    expect(svgFilterFor(NEUTRAL_IMAGE_ADJUST, 'adj-4')).toContain(
      '<feColorMatrix type="saturate" values="1"/>',
    );
  });
});

describe('bakeAdjustedImage', () => {
  it('passes the source through untouched when there is nothing to bake', async () => {
    await expect(bakeAdjustedImage(SRC)).resolves.toBe(SRC);
    await expect(bakeAdjustedImage(SRC, NEUTRAL_IMAGE_ADJUST)).resolves.toBe(SRC);
    await expect(bakeAdjustedImage('', adjust({ grayscale: 1 }))).resolves.toBe('');
  });

  it('falls back to the source instead of throwing without a canvas', async () => {
    await expect(bakeAdjustedImage(SRC, adjust({ brightness: 2, flipH: true }))).resolves.toBe(SRC);
  });

  it('memoises by source and adjust', async () => {
    const first = bakeAdjustedImage(SRC, adjust({ contrast: 1.3 }));
    const second = bakeAdjustedImage(SRC, adjust({ contrast: 1.3 }));
    expect(second).toBe(first);
    expect(bakeAdjustedImage(SRC, adjust({ contrast: 1.4 }))).not.toBe(first);
  });
});
