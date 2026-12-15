import { formatCount, formatDecimal } from '@erp/kit/format';
import { mmToPxAtDpi } from './units';

/**
 * Every browser refuses a canvas past a point, and none of them say so: the
 * canvas is created, the draw calls are accepted, and what comes back is
 * blank or `toBlob` hands over null. A 600 dpi A3 poster is 8 268 × 11 693 px
 * — 97 megapixels — which is already past what Safari on an iPad will keep.
 *
 * So the size is judged before anything is rendered, and, when it is too
 * big, the export offers the highest resolution that does fit rather than
 * producing a blank file. What is actually allocated is then checked with a
 * marker pixel, because the published limits are a floor, not a promise.
 */

/** Chrome, Firefox and Safari all stop at 16 384 px on a side. */
export const CANVAS_MAX_SIDE_PX = 16_384;

/** Chrome's and Firefox's area cap: 2^28 px, about 268 megapixels. */
const CANVAS_MAX_AREA_PX = 268_435_456;

/**
 * Safari's, and every iPhone's and iPad's, is far lower — as little as 2^24 px
 * on the devices with the least memory. Warning at that number would nag
 * about ordinary print work (A3 at 300 dpi is 17 megapixels and draws fine
 * on a laptop), so the warning threshold sits at 2^26: high enough to leave
 * print sizes alone, low enough to catch the 600 dpi poster-class art that
 * defeats every browser. A device that gives up sooner than that is caught
 * for real by `canvasHoldsPixels` when the canvas is allocated.
 */
const SAFE_CANVAS_AREA_PX = 67_108_864;

export interface CanvasLimits {
  maxSidePx: number;
  maxAreaPx: number;
}

export const DEFAULT_CANVAS_LIMITS: CanvasLimits = {
  maxSidePx: CANVAS_MAX_SIDE_PX,
  maxAreaPx: CANVAS_MAX_AREA_PX,
};

export const SAFE_CANVAS_LIMITS: CanvasLimits = {
  maxSidePx: CANVAS_MAX_SIDE_PX,
  maxAreaPx: SAFE_CANVAS_AREA_PX,
};

type CanvasFitReason = 'side' | 'area';

export interface CanvasFit {
  fits: boolean;
  reason: CanvasFitReason | null;
  megapixels: number;
}

export function canvasFit(
  widthPx: number,
  heightPx: number,
  limits: CanvasLimits = SAFE_CANVAS_LIMITS,
): CanvasFit {
  const width = Math.max(1, Math.round(widthPx));
  const height = Math.max(1, Math.round(heightPx));
  const megapixels = (width * height) / 1e6;
  if (!Number.isFinite(width) || !Number.isFinite(height))
    return { fits: false, reason: 'side', megapixels: 0 };
  if (width > limits.maxSidePx || height > limits.maxSidePx)
    return { fits: false, reason: 'side', megapixels };
  if (width * height > limits.maxAreaPx) return { fits: false, reason: 'area', megapixels };
  return { fits: true, reason: null, megapixels };
}

export function pixelBoxAtDpi(
  widthMm: number,
  heightMm: number,
  dpi: number,
): { width: number; height: number } {
  return {
    width: Math.max(1, Math.round(mmToPxAtDpi(widthMm, dpi))),
    height: Math.max(1, Math.round(mmToPxAtDpi(heightMm, dpi))),
  };
}

/**
 * The highest of `options` whose pixel box fits, or null when even the
 * lowest does not — a design so large that no raster export of it is safe.
 */
export function highestSafeDpi(
  widthMm: number,
  heightMm: number,
  options: readonly number[],
  limits: CanvasLimits = SAFE_CANVAS_LIMITS,
): number | null {
  const sorted = [...options].sort((a, b) => b - a);
  for (const dpi of sorted) {
    const box = pixelBoxAtDpi(widthMm, heightMm, dpi);
    if (canvasFit(box.width, box.height, limits).fits) return dpi;
  }
  return null;
}

function round(value: number): string {
  return value >= 100 ? formatCount(Math.round(value)) : formatDecimal(value, 1);
}

/**
 * What the person is told before the export runs. `alternative` is the
 * resolution the dialog can offer instead; null when there isn't one.
 */
export function oversizeNotice(
  fit: CanvasFit,
  /** The resolution asked for, or null where the size is fixed in pixels. */
  dpi: number | null,
  alternative: number | null,
): { title: string; detail: string } | null {
  if (fit.fits) return null;
  const at = dpi === null ? 'That size' : `At ${dpi} dpi this design`;
  const title =
    fit.reason === 'side'
      ? 'Too large for an image export'
      : `${round(fit.megapixels)} megapixels is more than browsers can draw`;
  const cause =
    fit.reason === 'side'
      ? `${at} is more than ${formatCount(CANVAS_MAX_SIDE_PX)} pixels along one side, which no browser can draw.`
      : `${at} would be ${round(fit.megapixels)} megapixels. Browsers give up well before that and hand back a blank picture.`;
  return {
    title,
    detail:
      alternative === null
        ? `${cause} Export a PDF instead — it prints at full size at any resolution.`
        : `${cause} Export at ${alternative} dpi instead, or export a PDF, which prints at full size at any resolution.`,
  };
}

/** The error thrown when an export is asked for a canvas that cannot exist. */
export function oversizeError(
  fit: CanvasFit,
  dpi: number | null,
  alternative: number | null,
): Error {
  const notice = oversizeNotice(fit, dpi, alternative);
  return new Error(notice ? `${notice.title}. ${notice.detail}` : 'The image is too large.');
}

interface ProbeCanvas {
  width: number;
  height: number;
  getContext(id: '2d'): ProbeContext | null;
}

interface ProbeContext {
  fillStyle: unknown;
  fillRect(x: number, y: number, w: number, h: number): void;
  getImageData(x: number, y: number, w: number, h: number): { data: ArrayLike<number> };
}

/**
 * Published limits are a floor: a device short of memory refuses smaller
 * canvases than the spec allows, and says nothing. Marking the far corner
 * and reading it back is the only answer the browser gives honestly.
 */
export function canvasHoldsPixels(canvas: ProbeCanvas, width: number, height: number): boolean {
  try {
    const context = canvas.getContext('2d');
    if (!context) return false;
    context.fillStyle = '#ff0000';
    context.fillRect(width - 1, height - 1, 1, 1);
    const { data } = context.getImageData(width - 1, height - 1, 1, 1);
    return data[3] !== 0;
  } catch {
    return false;
  }
}

/** Frees the memory a finished export canvas holds, rather than waiting for GC. */
export function releaseCanvas(canvas: { width: number; height: number }): void {
  try {
    canvas.width = 1;
    canvas.height = 1;
  } catch {
    // A canvas that refuses to shrink is nothing to fail an export over.
  }
}
