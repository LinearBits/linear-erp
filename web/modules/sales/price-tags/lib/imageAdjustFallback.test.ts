import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ImageAdjust } from '../types';
import {
  adjustPixels,
  bakeAdjustedImage,
  canvasFilterWorks,
  cssFilterFor,
  svgFilterFor,
} from './imageAdjust';

const NEUTRAL: ImageAdjust = {
  brightness: 1,
  contrast: 1,
  saturation: 1,
  grayscale: 0,
};

const adjust = (patch: Partial<ImageAdjust>): ImageAdjust => ({
  ...NEUTRAL,
  ...patch,
});

type Rgb = [number, number, number];

const clamp = (value: number) => Math.min(1, Math.max(0, value));

/**
 * Runs a colour through the primitives svgFilterFor writes, by the Filter
 * Effects definitions of a linear feFuncR/G/B and a saturate feColorMatrix.
 */
function throughSvgFilter(svg: string, [r, g, b]: Rgb): Rgb {
  let c = [r / 255, g / 255, b / 255];
  const primitives = svg.matchAll(
    /<feComponentTransfer><feFuncR type="linear" slope="([^"]+)" intercept="([^"]+)"\/>|<feColorMatrix type="saturate" values="([^"]+)"\/>/g,
  );
  for (const [, slope, intercept, values] of primitives) {
    if (values === undefined) {
      c = c.map((v) => clamp(Number(slope) * v + Number(intercept)));
      continue;
    }
    const s = Number(values);
    const m = [
      [0.213 + 0.787 * s, 0.715 - 0.715 * s, 0.072 - 0.072 * s],
      [0.213 - 0.213 * s, 0.715 + 0.285 * s, 0.072 - 0.072 * s],
      [0.213 - 0.213 * s, 0.715 - 0.715 * s, 0.072 + 0.928 * s],
    ];
    c = m.map((row) => clamp(row[0]! * c[0]! + row[1]! * c[1]! + row[2]! * c[2]!));
  }
  return c.map((v) => v * 255) as Rgb;
}

function adjusted(colours: Rgb[], settings: ImageAdjust, alpha = 255) {
  const data = new Uint8ClampedArray(colours.flatMap(([r, g, b]) => [r, g, b, alpha]));
  adjustPixels(data, settings);
  return data;
}

const COLOURS: Rgb[] = [
  [0, 0, 0],
  [255, 255, 255],
  [255, 0, 0],
  [34, 139, 34],
  [200, 100, 50],
  [12, 200, 240],
  [128, 128, 128],
];

describe('adjustPixels', () => {
  it.each([
    adjust({ brightness: 1.35 }),
    adjust({ brightness: 0.6 }),
    adjust({ contrast: 1.8 }),
    adjust({ contrast: 0.4 }),
    adjust({ saturation: 0 }),
    adjust({ saturation: 2.2 }),
    adjust({ grayscale: 0.65 }),
    { brightness: 1.2, contrast: 1.4, saturation: 1.6, grayscale: 0.3 },
    { brightness: 0.7, contrast: 0.8, saturation: 0.5, grayscale: 1 },
  ])("matches the SVG export's filter for %o", (settings) => {
    const svg = svgFilterFor(settings, 'check');
    const data = adjusted(COLOURS, settings);
    COLOURS.forEach((colour, index) => {
      const expected = throughSvgFilter(svg, colour);
      for (let channel = 0; channel < 3; channel += 1) {
        expect(Math.abs(data[index * 4 + channel]! - expected[channel]!)).toBeLessThanOrEqual(0.5);
      }
    });
  });

  it('works a few colours out by hand', () => {
    expect([...adjusted([[100, 50, 200]], adjust({ brightness: 1.5 }))]).toEqual([
      150, 75, 255, 255,
    ]);
    expect([...adjusted([[100, 50, 200]], adjust({ contrast: 1.5 }))]).toEqual([86, 11, 236, 255]);
    // A saturate matrix of 0: every channel takes red's 0.213 weight.
    expect([...adjusted([[255, 0, 0]], adjust({ grayscale: 1 }))]).toEqual([54, 54, 54, 255]);
    expect([...adjusted([[200, 100, 50]], adjust({ saturation: 2 }))]).toEqual([255, 82, 0, 255]);
  });

  it('clamps after each primitive, as a filter chain does', () => {
    // 200 × 2 clips to white before contrast halves its distance from grey.
    expect([...adjusted([[200, 200, 200]], adjust({ brightness: 2, contrast: 0.5 }))]).toEqual([
      191, 191, 191, 255,
    ]);
  });

  it('leaves alpha, and neutral settings, alone', () => {
    expect([...adjusted([[10, 20, 30]], adjust({ brightness: 3 }), 77)]).toEqual([30, 60, 90, 77]);
    expect([...adjusted([[10, 20, 30]], adjust({ flipH: true }))]).toEqual([10, 20, 30, 255]);
  });
});

type Scenario = 'native' | 'missing' | 'unkept' | 'ignored';

const PHOTOS = new Map<string, Rgb[]>();

class FakeImage {
  src = '';
  get naturalWidth() {
    return PHOTOS.get(this.src)?.length ?? 0;
  }
  naturalHeight = 1;
  width = 0;
  height = 0;
  decode() {
    return Promise.resolve();
  }
}

class FakeContext {
  pixels: Uint8ClampedArray;
  fillStyle = '#000000';
  filterAtDraw: string | undefined;
  readBack = false;
  private kept = 'none';

  constructor(
    width: number,
    height: number,
    private scenario: Scenario,
  ) {
    this.pixels = new Uint8ClampedArray(width * height * 4);
    if (scenario === 'missing') return;
    Object.defineProperty(this, 'filter', {
      get: () => (scenario === 'unkept' ? 'none' : this.kept),
      set: (value: string) => {
        this.kept = value;
      },
    });
  }

  private get applied(): string {
    return this.scenario === 'native' ? this.kept : 'none';
  }

  translate() {}
  scale() {}

  fillRect() {
    const value = this.applied === 'brightness(0)' ? 0 : 255;
    this.pixels.fill(value);
    for (let i = 3; i < this.pixels.length; i += 4) this.pixels[i] = 255;
  }

  drawImage(image: FakeImage) {
    this.filterAtDraw = this.applied;
    this.pixels = new Uint8ClampedArray(
      (PHOTOS.get(image.src) ?? []).flatMap(([r, g, b]) => [r, g, b, 255]),
    );
  }

  getImageData() {
    this.readBack = true;
    return { data: new Uint8ClampedArray(this.pixels) };
  }

  putImageData(image: { data: Uint8ClampedArray }) {
    this.pixels = new Uint8ClampedArray(image.data);
  }
}

function stubCanvas(scenario: Scenario): FakeContext[] {
  const contexts: FakeContext[] = [];
  vi.stubGlobal('Image', FakeImage);
  vi.stubGlobal('document', {
    createElement: () => {
      const canvas = {
        width: 0,
        height: 0,
        context: null as FakeContext | null,
        getContext() {
          canvas.context ??= new FakeContext(canvas.width, canvas.height, scenario);
          contexts.push(canvas.context);
          return canvas.context;
        },
        toDataURL: (type: string) =>
          `data:${type};base64,${Buffer.from(canvas.context?.pixels ?? []).toString('base64')}`,
      };
      return canvas;
    },
  });
  return contexts;
}

/** The context the photo was drawn into, not the filter probe's. */
function photoContext(contexts: FakeContext[]): FakeContext | undefined {
  return contexts.find((context) => context.filterAtDraw !== undefined);
}

function pixelsOf(dataUrl: string): number[] {
  return [...Buffer.from(dataUrl.split(',')[1]!, 'base64')];
}

let photoSeq = 0;

function photo(colours: Rgb[]): string {
  const src = `data:image/png;base64,photo-${(photoSeq += 1)}`;
  PHOTOS.set(src, colours);
  return src;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('canvasFilterWorks', () => {
  it('is false without a DOM', () => {
    expect(canvasFilterWorks()).toBe(false);
  });

  it.each([
    ['native', true],
    ['missing', false],
    ['unkept', false],
    ['ignored', false],
  ] as const)('reads a %s canvas filter as %s', (scenario, works) => {
    stubCanvas(scenario);
    expect(canvasFilterWorks()).toBe(works);
  });
});

describe('baking adjusted photos without canvas filters', () => {
  const settings = adjust({ brightness: 1.3, saturation: 0.4, grayscale: 0.2 });
  const colours: Rgb[] = [
    [200, 100, 50],
    [12, 200, 240],
    [90, 90, 90],
  ];

  it.each(['missing', 'unkept', 'ignored'] as const)(
    'applies the adjustment to the pixels when the filter is %s',
    async (scenario) => {
      const contexts = stubCanvas(scenario);
      const baked = await bakeAdjustedImage(photo(colours), settings);
      const expected = [...adjusted(colours, settings)];
      expect(pixelsOf(baked)).toEqual(expected);
      const drawn = photoContext(contexts);
      expect(drawn?.filterAtDraw).toBe('none');
      expect(drawn?.readBack).toBe(true);
    },
  );

  it('leaves the work to a canvas filter that applies', async () => {
    const contexts = stubCanvas('native');
    const baked = await bakeAdjustedImage(photo(colours), settings);
    const drawn = photoContext(contexts);
    expect(drawn?.filterAtDraw).toBe(cssFilterFor(settings));
    expect(drawn?.readBack).toBe(false);
    // The fake canvas filter changes nothing, so the pixels come back as drawn.
    expect(pixelsOf(baked)).toEqual(colours.flatMap(([r, g, b]) => [r, g, b, 255]));
  });

  it('does not read pixels back for a flip alone', async () => {
    const contexts = stubCanvas('missing');
    const baked = await bakeAdjustedImage(photo(colours), adjust({ flipH: true }));
    expect(photoContext(contexts)?.readBack).toBe(false);
    expect(pixelsOf(baked)).toEqual(colours.flatMap(([r, g, b]) => [r, g, b, 255]));
  });
});
