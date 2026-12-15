import { pixelSizeFor } from '../catalog/digitalSizes';
import type { ResolvedLabel } from '../types';
import {
  canvasFit,
  canvasHoldsPixels,
  highestSafeDpi,
  oversizeError,
  releaseCanvas,
} from './canvasLimits';
import { fontFaceCss } from './fontLoader';
import { canvasToBlob, effectiveTransparent, type RasterFormat } from './rasterFormat';
import { labelToSvg } from './svgExport';
import { mmToPxAtDpi } from './units';

export interface RasterExportOptions {
  format?: RasterFormat | undefined;
  /** 0.5–1, used by JPEG and WebP only. */
  quality?: number | undefined;
  transparent?: boolean | undefined;
  /** Named in the error when this one design is what failed. */
  designName?: string | undefined;
  /** Resolutions the caller could offer instead when this box is too big. */
  dpiOptions?: readonly number[] | undefined;
}

export function pngPixelSize(
  resolved: ResolvedLabel,
  dpi: number,
): { width: number; height: number } {
  return {
    width: Math.max(1, Math.round(mmToPxAtDpi(resolved.widthMm, dpi))),
    height: Math.max(1, Math.round(mmToPxAtDpi(resolved.heightMm, dpi))),
  };
}

function named(designName: string | undefined, sentence: string): string {
  return designName ? `“${designName}”: ${sentence}` : sentence;
}

async function renderLabelImage(
  resolved: ResolvedLabel,
  background: boolean,
  designName?: string,
): Promise<HTMLImageElement> {
  const fontCss = await fontFaceCss([resolved]);
  const svg = labelToSvg(resolved, { fontCss, background });

  const image = new Image();
  image.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
  try {
    await image.decode();
  } catch {
    throw new Error(
      named(
        designName,
        'the design could not be drawn as an image for export. A photo in it may be damaged or in a format this browser can’t read.',
      ),
    );
  }
  return image;
}

function canvasContext(
  width: number,
  height: number,
): { canvas: HTMLCanvasElement; context: CanvasRenderingContext2D } {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext('2d');
  if (!context) throw new Error('Canvas 2D rendering is not available in this browser');
  return { canvas, context };
}

/**
 * The browser accepts a canvas past what it can hold and quietly hands back
 * nothing, so the far corner is marked and read before anything is drawn.
 */
function usableCanvas(
  width: number,
  height: number,
  designName?: string,
): { canvas: HTMLCanvasElement; context: CanvasRenderingContext2D } {
  const made = canvasContext(width, height);
  if (!canvasHoldsPixels(made.canvas, width, height)) {
    releaseCanvas(made.canvas);
    throw new Error(
      named(
        designName,
        `this browser ran out of room for a ${width} × ${height} pixel image. Choose a lower resolution, or export a PDF.`,
      ),
    );
  }
  made.context.clearRect(0, 0, width, height);
  return made;
}

/** Refuses a box no browser can draw, naming the resolution that would work. */
function guardSize(
  widthPx: number,
  heightPx: number,
  dpi: number,
  resolved: ResolvedLabel,
  dpiOptions: readonly number[] | undefined,
): void {
  const fit = canvasFit(widthPx, heightPx);
  if (fit.fits) return;
  throw oversizeError(
    fit,
    dpi,
    dpiOptions ? highestSafeDpi(resolved.widthMm, resolved.heightMm, dpiOptions) : null,
  );
}

/** Draws an SVG document into an exact pixel box as a PNG data URL. */
export async function rasterizeSvg(
  svg: string,
  widthPx: number,
  heightPx: number,
): Promise<string> {
  const image = new Image();
  image.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
  await image.decode();
  const { canvas, context } = canvasContext(widthPx, heightPx);
  context.drawImage(image, 0, 0, widthPx, heightPx);
  const url = canvas.toDataURL('image/png');
  releaseCanvas(canvas);
  return url;
}

export async function exportLabelImage(
  resolved: ResolvedLabel,
  dpi: number,
  opts?: RasterExportOptions,
): Promise<Blob> {
  const format = opts?.format ?? 'png';
  const transparent = effectiveTransparent(format, opts?.transparent ?? false);
  const { width, height } = pngPixelSize(resolved, dpi);
  guardSize(width, height, dpi, resolved, opts?.dpiOptions);
  const image = await renderLabelImage(resolved, !transparent, opts?.designName);
  const { canvas, context } = usableCanvas(width, height, opts?.designName);

  try {
    if (!transparent) {
      context.fillStyle = '#ffffff';
      context.fillRect(0, 0, width, height);
    }
    context.drawImage(image, 0, 0, width, height);

    return await canvasToBlob(canvas, format, opts?.quality);
  } finally {
    // A batch of 300 tags would otherwise hold 300 canvases until the
    // garbage collector got round to them, which on a big sheet it won't.
    releaseCanvas(canvas);
  }
}

/**
 * Renders to an exact pixel box for social and web slots: the design is scaled
 * to fit and centred, and the leftover strips take the background colour.
 */
export async function exportLabelImageExact(
  resolved: ResolvedLabel,
  target: { widthPx: number; heightPx: number },
  opts?: RasterExportOptions & { background?: string | undefined },
): Promise<Blob> {
  const format = opts?.format ?? 'png';
  const transparent = effectiveTransparent(format, opts?.transparent ?? false);
  const fit = pixelSizeFor(target, resolved);
  const box = canvasFit(fit.widthPx, fit.heightPx);
  if (!box.fits) throw oversizeError(box, null, null);
  const image = await renderLabelImage(resolved, !transparent, opts?.designName);
  const { canvas, context } = usableCanvas(fit.widthPx, fit.heightPx, opts?.designName);

  try {
    if (!transparent) {
      context.fillStyle = opts?.background ?? '#ffffff';
      context.fillRect(0, 0, fit.widthPx, fit.heightPx);
    }
    context.drawImage(image, fit.offsetXPx, fit.offsetYPx, fit.drawWidthPx, fit.drawHeightPx);

    return await canvasToBlob(canvas, format, opts?.quality);
  } finally {
    releaseCanvas(canvas);
  }
}
