import { afterEach, describe, expect, it, vi } from 'vitest';
import { approximateMeasurer, fitText, wrapText, type MeasureSpec } from './textMeasure';

const spec: MeasureSpec = {
  fontToken: 'cairo',
  weight: 700,
  italic: false,
  sizePt: 72,
  letterSpacing: 0,
};

/** Canvas and FontFaceSet stand-ins: the real face is 20% wider than the fallback. */
function stubBrowser() {
  let loaded = false;
  const waiting: Array<() => void> = [];
  const measureText = vi.fn((text: string) => ({
    width: text.length * (loaded ? 60 : 50),
  }));
  vi.stubGlobal('document', {
    createElement: () => ({
      getContext: () => ({ font: '', measureText }),
    }),
    fonts: {
      check: () => loaded,
      load: () => new Promise<FontFace[]>((resolve) => waiting.push(() => resolve([]))),
    },
  });
  return {
    measureText,
    arrive() {
      loaded = true;
      for (const resolve of waiting.splice(0)) resolve();
    },
  };
}

async function freshMeasurer() {
  vi.resetModules();
  return import('./textMeasure');
}

const settleTimers = () => new Promise((resolve) => setTimeout(resolve, 10));

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('createCanvasMeasurer', () => {
  it('caches widths measured with a loaded face', async () => {
    const browser = stubBrowser();
    browser.arrive();
    const { createCanvasMeasurer } = await freshMeasurer();
    const measurer = createCanvasMeasurer();

    const first = measurer.widthMm('عرض خاص', spec);
    expect(measurer.widthMm('عرض خاص', { ...spec, sizePt: 36 })).toBeCloseTo(first / 2);
    expect(browser.measureText).toHaveBeenCalledTimes(1);
  });

  it('re-measures fallback widths once the face arrives', async () => {
    const browser = stubBrowser();
    const { createCanvasMeasurer } = await freshMeasurer();
    const measurer = createCanvasMeasurer();

    const fallback = measurer.widthMm('عرض خاص', spec);
    measurer.widthMm('عرض خاص', spec);
    expect(browser.measureText).toHaveBeenCalledTimes(1);

    browser.arrive();
    await settleTimers();

    const real = measurer.widthMm('عرض خاص', spec);
    expect(real / fallback).toBeCloseTo(1.2);
    measurer.widthMm('عرض خاص', spec);
    expect(browser.measureText).toHaveBeenCalledTimes(2);
  });

  it('estimates widths without a document', async () => {
    const { approximateMeasurer, createCanvasMeasurer } = await freshMeasurer();
    expect(createCanvasMeasurer().widthMm('Sale', spec)).toBe(
      approximateMeasurer.widthMm('Sale', spec),
    );
  });
});

describe('fitText', () => {
  const oswald: MeasureSpec = { ...spec, fontToken: 'oswald' };
  const inter: MeasureSpec = {
    ...spec,
    fontToken: 'inter',
    weight: 400,
    sizePt: 24,
  };

  it('shrinks a line of whole words rather than breaking a Latin word', () => {
    // At 72 pt two lines fit the height but SEASON is wider than the frame.
    expect(wrapText('MEGA SEASON', 60, oswald, approximateMeasurer).lines).toEqual([
      'MEGA',
      'SEAS',
      'ON',
    ]);

    const fitted = fitText('MEGA SEASON', 60, 60, oswald, 1, approximateMeasurer);
    expect(fitted.lines).toEqual(['MEGA', 'SEASON']);
    expect(fitted.sizePt).toBeCloseTo(72 * 0.96 ** 10);
    expect(fitted.maxWidthMm).toBeLessThanOrEqual(60.01);
    expect(fitted.overflow).toBe(false);
  });

  it('keeps an Arabic word whole instead of wrapping its last letter', () => {
    const fitted = fitText('تخفيضات كبرى', 100, 80, spec, 1, approximateMeasurer);
    expect(fitted.lines).toEqual(['تخفيضات', 'كبرى']);
    expect(fitted.sizePt).toBeCloseTo(72 * 0.96);
  });

  it('keeps greedy word wrap for copy whose words fit', () => {
    const roomy = fitText('Fresh organic apples', 40, 40, inter, 1.2, approximateMeasurer);
    expect(roomy).toEqual({
      ...wrapText('Fresh organic apples', 40, inter, approximateMeasurer),
      sizePt: 24,
      overflow: false,
    });
    expect(roomy.lines).toEqual(['Fresh', 'organic', 'apples']);

    const short = fitText('Fresh organic apples', 40, 20, inter, 1.2, approximateMeasurer);
    expect(short.lines).toEqual(['Fresh organic', 'apples']);
    expect(short.sizePt).toBeCloseTo(24 * 0.96 ** 10);
  });

  it('shrinks past 60 steps before it would break a word', () => {
    const fitted = fitText('SEASON', 20, 100, { ...oswald, sizePt: 400 }, 1, approximateMeasurer);
    expect(fitted.lines).toEqual(['SEASON']);
    expect(fitted.sizePt).toBeLessThan(400 * 0.96 ** 60);
    expect(fitted.maxWidthMm).toBeLessThanOrEqual(20.01);
  });

  it('breaks a word only when it is too wide even at the minimum size', () => {
    const word = 'Supercalifragilistic';
    expect(approximateMeasurer.widthMm(word, { ...inter, sizePt: 4 })).toBeGreaterThan(10);

    const fitted = fitText(word, 10, 30, inter, 1, approximateMeasurer);
    expect(fitted.lines.length).toBeGreaterThan(1);
    expect(fitted.lines.join('')).toBe(word);
    expect(fitted.maxWidthMm).toBeLessThanOrEqual(10.01);
    expect(fitted.sizePt).toBeGreaterThan(4);
    expect(fitted.overflow).toBe(false);
  });

  it.each(['\u00a0', '\u202f', '\u2007'])(
    'never ends a line at the no-break space (%j) inside a price',
    (space) => {
      const price = `€1${space}234,50`;
      const width = approximateMeasurer.widthMm(price, inter) + 0.1;
      expect(wrapText(`Prix ${price}`, width, inter, approximateMeasurer).lines).toEqual([
        'Prix',
        price,
      ]);
    },
  );
});
