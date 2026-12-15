import { afterEach, describe, expect, it, vi } from 'vitest';
import type { MeasureSpec } from './textMeasure';
import { ptToMm } from './units';

const spec: MeasureSpec = {
  fontToken: 'inter',
  weight: 700,
  italic: false,
  sizePt: 72,
  letterSpacing: 0,
};

/** Advances and pair kerns at the measurer's 100px reference size. */
const ADVANCE: Record<string, number> = {
  T: 60,
  O: 80,
  D: 72,
  A: 70,
  Y: 64,
  f: 30,
  i: 20,
};
const KERN: Record<string, number> = { TO: -4, AY: -7 };

interface Measured {
  text: string;
  font: string;
  textRendering: string;
  fontKerning: string;
}

/** A canvas that kerns, and ligates "fi" unless asked to render for speed. */
function stubCanvas() {
  const measured: Measured[] = [];
  const context = {
    font: '',
    textRendering: 'auto',
    fontKerning: 'auto',
    measureText(text: string) {
      measured.push({
        text,
        font: this.font,
        textRendering: this.textRendering,
        fontKerning: this.fontKerning,
      });
      const characters = [...text];
      let width = characters.reduce((sum, character) => sum + (ADVANCE[character] ?? 50), 0);
      if (this.fontKerning !== 'none') {
        for (let i = 1; i < characters.length; i += 1) {
          width += KERN[characters[i - 1]! + characters[i]!] ?? 0;
        }
      }
      if (this.textRendering !== 'optimizeSpeed' && text.includes('fi')) {
        width -= 20;
      }
      return { width };
    },
  };
  vi.stubGlobal('document', {
    createElement: () => ({ getContext: () => context }),
    fonts: { check: () => true, load: () => Promise.resolve([]) },
  });
  return measured;
}

async function freshModule() {
  vi.resetModules();
  return import('./textMeasure');
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('canvas pair kerning', () => {
  it("reads each pair's kerning in ems off the canvas", async () => {
    stubCanvas();
    const measurer = (await freshModule()).createCanvasMeasurer();
    expect(measurer.kerningEm?.('T', 'O', spec)).toBeCloseTo(-0.04, 9);
    expect(measurer.kerningEm?.('O', 'D', spec)).toBe(0);
    expect(measurer.kerningEm?.('A', 'Y', { ...spec, sizePt: 9 })).toBeCloseTo(-0.07, 9);
  });

  it('measures Latin text kerned and without ligatures, as the canvas sets it', async () => {
    const measured = stubCanvas();
    const measurer = (await freshModule()).createCanvasMeasurer();
    expect(measurer.widthMm('fi', spec)).toBeCloseTo(ptToMm(0.5 * 72), 9);
    expect(measurer.kerningEm?.('f', 'i', spec)).toBe(0);
    expect(measurer.widthMm('TODAY', spec)).toBeCloseTo(
      ptToMm(((60 + 80 + 72 + 70 + 64 - 4 - 7) / 100) * 72),
      9,
    );
    expect(measured.length).toBeGreaterThan(0);
    for (const call of measured) {
      expect(call.textRendering).toBe('optimizeSpeed');
      expect(call.fontKerning).toBe('normal');
    }
  });

  it('leaves Arabic to the shaping it needs', async () => {
    const measured = stubCanvas();
    const measurer = (await freshModule()).createCanvasMeasurer();
    expect(measurer.kerningEm?.('ع', 'ر', spec)).toBe(0);
    expect(measured).toEqual([]);
    measurer.widthMm('عرض خاص', spec);
    expect(measured).toHaveLength(1);
    expect(measured[0]!.textRendering).toBe('auto');
    expect(measured[0]!.fontKerning).toBe('auto');
  });

  it("keeps each face's pairs once measured", async () => {
    const measured = stubCanvas();
    const measurer = (await freshModule()).createCanvasMeasurer();
    measurer.kerningEm?.('T', 'O', spec);
    const first = measured.length;
    measurer.kerningEm?.('T', 'O', { ...spec, sizePt: 12 });
    expect(measured).toHaveLength(first);
    measurer.kerningEm?.('T', 'O', { ...spec, weight: 400 });
    expect(measured.length).toBeGreaterThan(first);
    expect(measured.at(-1)?.font).toMatch(/^400 /);
  });

  it('has nothing to offer without a canvas', async () => {
    const { approximateMeasurer, createCanvasMeasurer } = await freshModule();
    expect(createCanvasMeasurer().kerningEm?.('T', 'O', spec)).toBe(0);
    expect(approximateMeasurer.kerningEm).toBeUndefined();
  });
});
