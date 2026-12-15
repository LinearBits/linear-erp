import { canvasFit, highestSafeDpi, oversizeNotice, pixelBoxAtDpi } from '../../lib/canvasLimits';
import type { SheetItem } from '../../lib/sheetItems';
import type { SheetNotice } from '../sheet/sheetPreviewModel';
import type { ExportFormat, ZipItemFormat } from './exportDialogModel';
import type { ExportPrefs } from './exportPrefs';

/**
 * The export dialog's half of the canvas-size guard: it says so before the
 * person presses Download, and offers the resolution that would work, rather
 * than letting them wait through a render that ends in a blank file.
 */

export interface RasterSizeInput {
  format: ExportFormat;
  zipItemFormat: ZipItemFormat;
  dpi: number;
  dpiOptions: readonly number[];
  /** The largest trim size among the designs this export would draw. */
  largestMm: { widthMm: number; heightMm: number } | null;
  /** A social slot's fixed pixel box, which no resolution can change. */
  fixedPx: { width: number; height: number } | null;
}

/**
 * Which tag in a batch gave up. A run of 300 that fails on one design has to
 * say which one, or the person has no way to find and fix it.
 */
export function describeBatchFailure(designName: string, index: number, total: number): string {
  const which = designName.trim() === '' ? 'one design' : `“${designName}”`;
  return `${which} — tag ${index + 1} of ${total} — stopped the export.`;
}

/** The biggest trim size in the batch — the one that decides whether it fits. */
export function largestTrimMm(
  items: readonly SheetItem[],
): { widthMm: number; heightMm: number } | null {
  let widthMm = 0;
  let heightMm = 0;
  for (const item of items) {
    const size = item.data.size;
    if (Number.isFinite(size.widthMm)) widthMm = Math.max(widthMm, size.widthMm);
    if (Number.isFinite(size.heightMm)) heightMm = Math.max(heightMm, size.heightMm);
  }
  return widthMm > 0 && heightMm > 0 ? { widthMm, heightMm } : null;
}

/** Whether this format rasterises at all: PDFs and SVGs have no pixel box. */
export function rasterisesToPixels(format: ExportFormat, zipItemFormat: ZipItemFormat): boolean {
  if (format === 'png' || format === 'social') return true;
  return format === 'zip' && zipItemFormat === 'image';
}

export function rasterSizeNotice(input: RasterSizeInput): SheetNotice<Partial<ExportPrefs>> | null {
  if (!rasterisesToPixels(input.format, input.zipItemFormat)) return null;

  if (input.format === 'social') {
    if (!input.fixedPx) return null;
    const fit = canvasFit(input.fixedPx.width, input.fixedPx.height);
    const notice = oversizeNotice(fit, null, null);
    return notice ? { id: 'canvas-size', tone: 'warning', ...notice, actions: [] } : null;
  }

  if (!input.largestMm) return null;
  const box = pixelBoxAtDpi(input.largestMm.widthMm, input.largestMm.heightMm, input.dpi);
  const fit = canvasFit(box.width, box.height);
  if (fit.fits) return null;
  const alternative = highestSafeDpi(
    input.largestMm.widthMm,
    input.largestMm.heightMm,
    input.dpiOptions.filter((value) => value < input.dpi),
  );
  const notice = oversizeNotice(fit, input.dpi, alternative);
  if (!notice) return null;
  return {
    id: 'canvas-size',
    tone: 'warning',
    ...notice,
    actions:
      alternative === null
        ? []
        : [{ label: `Use ${alternative} dpi`, patch: { dpi: alternative } }],
  };
}
