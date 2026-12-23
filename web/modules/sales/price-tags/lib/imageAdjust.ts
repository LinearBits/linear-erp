import { memoizePure } from '@/lib/utils/pureMemo';
import type { ImageAdjust } from '../types';

const EPSILON = 1e-4;

function num(value: number, fallback: number): number {
  return Number.isFinite(value) ? value : fallback;
}

function positive(value: number, fallback: number): number {
  return Math.max(0, num(value, fallback));
}

function unit(value: number, fallback: number): number {
  return Math.min(1, Math.max(0, num(value, fallback)));
}

function near(value: number, target: number): boolean {
  return Math.abs(value - target) < EPSILON;
}

function trim(value: number): string {
  return String(Math.round(value * 10000) / 10000);
}

export function isNeutralAdjust(adjust?: ImageAdjust): boolean {
  if (!adjust) return true;
  if (adjust.flipH || adjust.flipV) return false;
  return (
    near(positive(adjust.brightness, 1), 1) &&
    near(positive(adjust.contrast, 1), 1) &&
    near(positive(adjust.saturation, 1), 1) &&
    near(unit(adjust.grayscale, 0), 0)
  );
}

export function cssFilterFor(adjust?: ImageAdjust): string | undefined {
  if (!adjust) return undefined;
  const brightness = positive(adjust.brightness, 1);
  const contrast = positive(adjust.contrast, 1);
  const saturation = positive(adjust.saturation, 1);
  const grayscale = unit(adjust.grayscale, 0);

  const terms: string[] = [];
  if (!near(brightness, 1)) terms.push(`brightness(${trim(brightness)})`);
  if (!near(contrast, 1)) terms.push(`contrast(${trim(contrast)})`);
  if (!near(saturation, 1)) terms.push(`saturate(${trim(saturation)})`);
  if (!near(grayscale, 0)) terms.push(`grayscale(${trim(grayscale)})`);
  return terms.length > 0 ? terms.join(' ') : undefined;
}

function linearTransfer(slope: number, intercept: number): string {
  const attrs = `type="linear" slope="${trim(slope)}" intercept="${trim(intercept)}"`;
  return (
    '<feComponentTransfer>' +
    `<feFuncR ${attrs}/><feFuncG ${attrs}/><feFuncB ${attrs}/>` +
    '</feComponentTransfer>'
  );
}

/** One filter primitive of an adjustment, in the order the filters run. */
type AdjustStep =
  | { kind: 'linear'; slope: number; intercept: number }
  | { kind: 'saturate'; value: number };

/**
 * The CSS shorthand filters as their SVG primitives: brightness and contrast
 * are linear transfers, saturation a saturate matrix, and grayscale the
 * matching desaturation.
 */
function adjustSteps(adjust: ImageAdjust): AdjustStep[] {
  const brightness = positive(adjust.brightness, 1);
  const contrast = positive(adjust.contrast, 1);
  const saturation = positive(adjust.saturation, 1);
  const grayscale = unit(adjust.grayscale, 0);

  const steps: AdjustStep[] = [];
  if (!near(brightness, 1)) {
    steps.push({ kind: 'linear', slope: brightness, intercept: 0 });
  }
  if (!near(contrast, 1)) {
    steps.push({
      kind: 'linear',
      slope: contrast,
      intercept: -(0.5 * contrast) + 0.5,
    });
  }
  if (!near(saturation, 1)) {
    steps.push({ kind: 'saturate', value: saturation });
  }
  if (!near(grayscale, 0)) {
    steps.push({ kind: 'saturate', value: 1 - grayscale });
  }
  return steps;
}

/** Mirrors the CSS shorthand filters, which are defined in sRGB, not linearRGB. */
export function svgFilterFor(adjust: ImageAdjust, id: string): string {
  const parts = adjustSteps(adjust).map((step) =>
    step.kind === 'linear'
      ? linearTransfer(step.slope, step.intercept)
      : `<feColorMatrix type="saturate" values="${trim(step.value)}"/>`,
  );
  if (parts.length === 0) {
    parts.push('<feColorMatrix type="saturate" values="1"/>');
  }
  return `<filter id="${id}" color-interpolation-filters="sRGB">` + parts.join('') + '</filter>';
}

/** The feColorMatrix type="saturate" matrix, row by row, for red, green, blue. */
function saturateMatrix(s: number): number[] {
  return [
    0.213 + 0.787 * s,
    0.715 - 0.715 * s,
    0.072 - 0.072 * s,
    0.213 - 0.213 * s,
    0.715 + 0.285 * s,
    0.072 - 0.072 * s,
    0.213 - 0.213 * s,
    0.715 - 0.715 * s,
    0.072 + 0.928 * s,
  ];
}

const clampUnit = (value: number) => (value < 0 ? 0 : value > 1 ? 1 : value);

/**
 * Applies the adjustment to straight-alpha RGBA pixels in place, through the
 * same primitives svgFilterFor emits, each clamped as a filter result is.
 * Alpha is left alone, as those primitives leave it.
 */
export function adjustPixels(data: Uint8ClampedArray, adjust: ImageAdjust): void {
  const steps = adjustSteps(adjust).map((step) =>
    step.kind === 'linear' ? step : { kind: 'matrix' as const, m: saturateMatrix(step.value) },
  );
  if (steps.length === 0) return;
  for (let i = 0; i < data.length; i += 4) {
    let r = data[i]! / 255;
    let g = data[i + 1]! / 255;
    let b = data[i + 2]! / 255;
    for (let s = 0; s < steps.length; s += 1) {
      const step = steps[s];
      if (step!.kind === 'linear') {
        r = clampUnit(step!.slope * r + step!.intercept);
        g = clampUnit(step!.slope * g + step!.intercept);
        b = clampUnit(step!.slope * b + step!.intercept);
      } else {
        const { m } = step!;
        const nr = clampUnit(m[0]! * r + m[1]! * g + m[2]! * b);
        const ng = clampUnit(m[3]! * r + m[4]! * g + m[5]! * b);
        b = clampUnit(m[6]! * r + m[7]! * g + m[8]! * b);
        r = nr;
        g = ng;
      }
    }
    data[i] = r * 255;
    data[i + 1] = g * 255;
    data[i + 2] = b * 255;
  }
}

/**
 * Whether this browser applies CanvasRenderingContext2D.filter. Safari and
 * iOS ship it behind a flag, so the property may be missing, may not keep a
 * value, or may keep one it never applies: a filtered pixel settles it.
 */
export function canvasFilterWorks(): boolean {
  try {
    const canvas = document.createElement('canvas');
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext('2d');
    if (!context || typeof context.filter !== 'string') return false;
    context.filter = 'brightness(0)';
    if (context.filter !== 'brightness(0)') return false;
    context.fillStyle = '#ffffff';
    context.fillRect(0, 0, 1, 1);
    return context.getImageData(0, 0, 1, 1).data[0]! < 128;
  } catch {
    return false;
  }
}

const BAKE_CACHE_LIMIT = 48;

function mimeFor(src: string): string {
  return src.startsWith('data:image/jpeg') || src.startsWith('data:image/jpg')
    ? 'image/jpeg'
    : 'image/png';
}

async function bake(src: string, adjust: ImageAdjust): Promise<string> {
  if (typeof document === 'undefined' || typeof Image === 'undefined') {
    return src;
  }
  const image = new Image();
  image.src = src;
  await image.decode();

  const width = image.naturalWidth || image.width;
  const height = image.naturalHeight || image.height;
  if (width <= 0 || height <= 0) return src;

  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext('2d');
  if (!context) return src;

  const filter = cssFilterFor(adjust);
  const nativeFilter = filter !== undefined && canvasFilterWorks();
  if (filter && nativeFilter) context.filter = filter;
  context.translate(adjust.flipH ? width : 0, adjust.flipV ? height : 0);
  context.scale(adjust.flipH ? -1 : 1, adjust.flipV ? -1 : 1);
  context.drawImage(image, 0, 0, width, height);
  if (filter && !nativeFilter) {
    const pixels = context.getImageData(0, 0, width, height);
    adjustPixels(pixels.data, adjust);
    context.putImageData(pixels, 0, 0);
  }

  const baked = canvas.toDataURL(mimeFor(src));
  return baked.startsWith('data:image/') ? baked : src;
}

const bakeMemo = memoizePure((key: string): Promise<string> => {
  const sep = key.indexOf('|');
  const src = key.slice(0, sep);
  const adjust = JSON.parse(key.slice(sep + 1)) as ImageAdjust;
  return bake(src, adjust).catch(() => src);
}, BAKE_CACHE_LIMIT);

/** Print cannot run CSS filters, so the adjusted pixels are baked up front. */
export function bakeAdjustedImage(src: string, adjust?: ImageAdjust): Promise<string> {
  if (!src || !adjust || isNeutralAdjust(adjust)) return Promise.resolve(src);
  return bakeMemo(`${src}|${JSON.stringify(adjust)}`);
}
