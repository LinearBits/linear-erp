import { afterEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import type { LabelData, TextElement, TextStyle } from '../types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { DEFAULT_TEXT_STYLE } from './elementFactory';

const { events } = vi.hoisted(() => ({ events: [] as string[] }));

vi.mock('./labelRender', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./labelRender')>();
  return {
    ...actual,
    resolveLabel: (...args: Parameters<typeof actual.resolveLabel>) => {
      events.push('resolve');
      return actual.resolveLabel(...args);
    },
  };
});

const arabicLabel: LabelData = {
  name: 'Font wait fixture',
  templateId: null,
  size: { widthMm: 60, heightMm: 30, sizeId: null },
  productId: null,
  background: { fill: '#ffffff' },
  elements: [
    {
      id: 'headline',
      type: 'text',
      content: 'خصم كبير',
      frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 20 },
      style: { ...DEFAULT_TEXT_STYLE, fontToken: 'cairo', weight: 700 },
    },
  ],
};

/** A document whose Cairo face arrives only when the test says so. */
function stubFonts(): { arrive: () => void; load: ReturnType<typeof vi.fn> } {
  let loaded = false;
  const waiting: Array<() => void> = [];
  const load = vi.fn(() => {
    events.push('load');
    return new Promise<FontFace[]>((resolve) => waiting.push(() => resolve([])));
  });
  vi.stubGlobal('document', {
    fonts: { check: () => loaded, load },
    createElement: () => ({ getContext: () => null }),
  });
  return {
    load,
    arrive: () => {
      loaded = true;
      events.push('loaded');
      for (const resolve of waiting.splice(0)) resolve();
    },
  };
}

afterEach(() => {
  events.length = 0;
  vi.unstubAllGlobals();
});

describe('export font wait', () => {
  it('measures labels again once the faces they draw with have loaded', async () => {
    const fonts = stubFonts();
    const { resolveLabelsForExport } = await import('./pdfExport');

    const pending = resolveLabelsForExport(
      [{ data: arabicLabel, product: null }],
      DEFAULT_SETTINGS,
    );
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(events).toEqual(['resolve', 'load']);
    expect(fonts.load).toHaveBeenCalledWith(
      "700 16px 'Cairo', 'Segoe UI', Tahoma, sans-serif",
      expect.stringContaining('خ'),
    );

    fonts.arrive();
    const [label] = await pending;
    expect(events).toEqual(['resolve', 'load', 'loaded', 'resolve']);
    expect(label!.primitives[0]).toMatchObject({ kind: 'text' });
  });

  it('holds a PDF export until its fonts are ready', async () => {
    const fonts = stubFonts();
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) =>
      new Response(readFileSync(`public${String(input)}`))) as typeof fetch;
    try {
      const { exportSingleLabelsPdf } = await import('./pdfExport');
      const pending = exportSingleLabelsPdf([{ data: arabicLabel, product: null }], {
        settings: DEFAULT_SETTINGS,
      });
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(events).toEqual(['resolve', 'load']);
      fonts.arrive();
      expect((await pending).size).toBeGreaterThan(0);
      expect(events).toEqual(['resolve', 'load', 'loaded', 'resolve']);
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});

describe('SVG font faces', () => {
  it('embeds one face per file and slant the labels draw with', async () => {
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) =>
      new Response(readFileSync(`public${String(input)}`))) as typeof fetch;
    try {
      const { resolveLabelsForExport } = await import('./pdfExport');
      const { fontFaceCss } = await import('./fontLoader');
      const text = (id: string, style: Partial<TextStyle>): TextElement => ({
        id,
        type: 'text',
        content: 'Fresh deals',
        frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 20 },
        style: { ...DEFAULT_TEXT_STYLE, ...style },
      });
      const [label] = await resolveLabelsForExport(
        [
          {
            data: {
              ...arabicLabel,
              elements: [
                text('price', { fontToken: 'archivo', weight: 700 }),
                text('unit', { fontToken: 'archivo' }),
                text('name', { fontToken: 'inter', weight: 700, italic: true }),
                text('note', { fontToken: 'oswald', italic: true }),
              ],
            },
            product: null,
          },
        ],
        DEFAULT_SETTINGS,
      );

      const face = (family: string, style: string, weight: string, metrics: string) =>
        `@font-face{font-family:'${family}';font-style:${style};font-weight:${weight};src:url(data:font/ttf;base64,…) format('truetype');${metrics}line-gap-override:0%;}`;
      const css = await fontFaceCss([label!]);
      expect(css.replace(/base64,[^)]+/g, 'base64,…').split('\n')).toEqual([
        face('Archivo Black', 'normal', '400 700', 'ascent-override:87.8%;descent-override:21%;'),
        face('PT Inter', 'italic', '700', 'ascent-override:96.875%;descent-override:24.121%;'),
        face('Oswald', 'normal', '400', 'ascent-override:119.3%;descent-override:28.9%;'),
      ]);
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});
