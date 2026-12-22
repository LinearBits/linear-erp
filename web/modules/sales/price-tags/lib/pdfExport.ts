import type { jsPDF } from 'jspdf';
import type { Mm, ResolvedLabel, SheetConfig, SheetPreset } from '../types';
import type { LabelStock } from '../catalog/labelPrinters';
import { getSheetPreset } from '../catalog/sheetPresets';
import { importChunk } from './chunkLoad';
import { IDENTITY_AFFINE, placeLabel, type LabelPlacementOptions } from './labelPrinterLayout';
import type { SheetItem } from './sheetItems';
import {
  cellOrigin,
  computeGrid,
  cropMarksForCell,
  cutLinesForCells,
  describePrintOffset,
  gridBounds,
  labelBleed,
  planSheet,
  sheetBleedMm,
  sheetPrintOffsetMm,
  slotRect,
  type CropMarkSegment,
  type SheetGrid,
} from './sheetMath';
import { ptToMm } from './units';
import {
  ALIGN_CROSS,
  ALIGN_FOOTER_PT,
  ALIGN_INK,
  MARK_COLOR,
  MARK_WIDTH,
  resetDash,
} from './pdf/pdfGraphics';
import { openPdf, orientationFor, resolveForPdf, type ExportContext } from './pdf/pdfPrep';
import { drawLabel, drawLabelPage, type LabelPage } from './pdf/pdfPrimitives';

export { withRotation } from './pdf/pdfGraphics';
export {
  bindPdfBidiEngine,
  bindPdfKerning,
  collectFontTokens,
  labelDropsCharacters,
  pdfGlyphCheck,
} from './pdf/pdfText';
export {
  bakeLabelImages,
  bakeLabelShadows,
  resolveLabelsForExport,
  type ExportContext,
} from './pdf/pdfPrep';
export { drawImagePrimitive, drawLabel, drawLabelPage, type LabelPage } from './pdf/pdfPrimitives';

async function exportLabelPages(
  items: readonly SheetItem[],
  ctx: ExportContext,
  pageFor: (label: ResolvedLabel) => LabelPage,
): Promise<Blob> {
  const resolved = await resolveForPdf(items, ctx);
  const pages = resolved.map(pageFor);
  const doc = await openPdf(resolved, pages[0]!.pageWidthMm, pages[0]!.pageHeightMm);
  resolved.forEach((label, index) => {
    const page = pages[index];
    if (index > 0) {
      doc.addPage(
        [page!.pageWidthMm, page!.pageHeightMm],
        orientationFor(page!.pageWidthMm, page!.pageHeightMm),
      );
    }
    drawLabelPage(doc, label, page!);
  });
  return doc.output('blob');
}

export function exportSingleLabelsPdf(
  items: readonly SheetItem[],
  ctx: ExportContext,
): Promise<Blob> {
  return exportLabelPages(items, ctx, (label) => ({
    pageWidthMm: label.widthMm,
    pageHeightMm: label.heightMm,
    transform: IDENTITY_AFFINE,
  }));
}

/** One page per label at the roll's size, for Brother QL, DYMO and thermal printers. */
export function exportLabelPrinterPdf(
  items: readonly SheetItem[],
  stock: LabelStock,
  options: LabelPlacementOptions,
  ctx: ExportContext,
): Promise<Blob> {
  return exportLabelPages(items, ctx, (label) => placeLabel(stock, label, options));
}

export async function exportSheetPdf(
  items: readonly SheetItem[],
  sheet: SheetConfig,
  ctx: ExportContext,
): Promise<Blob> {
  const resolved = await resolveForPdf(items, ctx);
  const labelW = items[0]!.data.size.widthMm;
  const labelH = items[0]!.data.size.heightMm;
  const plan = planSheet(sheet, labelW, labelH, items.length, getSheetPreset(sheet.presetId));
  const { grid, cells } = plan;
  const orientation = orientationFor(grid.pageWidthMm, grid.pageHeightMm);
  const doc = await openPdf(resolved, grid.pageWidthMm, grid.pageHeightMm);
  const bleedMm = sheetBleedMm(sheet);

  for (let page = 0; page < plan.pageCount; page += 1) {
    if (page > 0) doc.addPage([grid.pageWidthMm, grid.pageHeightMm], orientation);
    const pageCells = cells.filter((cell) => cell.page === page);
    for (const cell of pageCells) {
      const label = resolved[cell.index];
      if (!label) continue;
      const origin = cellOrigin(cell, label.widthMm, label.heightMm);
      drawLabel(doc, label, origin.xMm, origin.yMm, labelBleed(grid, cell, label, bleedMm));
    }

    const marks: CropMarkSegment[] = [];
    if (sheet.cropMarks) {
      for (const cell of pageCells) marks.push(...cropMarksForCell(cell, sheet.bleedMm));
    }
    if (sheet.cutLines) marks.push(...cutLinesForCells(grid, pageCells));
    if (marks.length > 0) {
      doc.setDrawColor(MARK_COLOR[0], MARK_COLOR[1], MARK_COLOR[2]);
      doc.setLineWidth(MARK_WIDTH);
      resetDash(doc);
      for (const mark of marks) {
        doc.line(mark.x1Mm, mark.y1Mm, mark.x2Mm, mark.y2Mm);
      }
    }
  }

  return doc.output('blob');
}

/**
 * One sheet page of cell outlines, slot numbers and a page-centre crosshair,
 * all at the calibrated nudge, to hold against the label stock before a run.
 */
export function drawAlignmentPage(doc: jsPDF, grid: SheetGrid, offsetMm: { x: Mm; y: Mm }): void {
  const perPage = Math.max(1, grid.perPage);
  const shortSide = Math.max(0, Math.min(grid.cellWidthMm, grid.cellHeightMm));
  const numberPt = Math.min(12, Math.max(4, (shortSide * 0.3 * 72) / 25.4));
  const inset = Math.min(1.5, shortSide * 0.1);

  doc.setDrawColor(ALIGN_INK[0], ALIGN_INK[1], ALIGN_INK[2]);
  doc.setTextColor(ALIGN_INK[0], ALIGN_INK[1], ALIGN_INK[2]);
  doc.setLineWidth(MARK_WIDTH);
  resetDash(doc);
  doc.setFont('helvetica', 'normal');
  doc.setFontSize(numberPt);
  for (let slot = 0; slot < perPage; slot += 1) {
    const cell = slotRect(grid, slot);
    doc.rect(cell.xMm, cell.yMm, cell.widthMm, cell.heightMm, 'S');
    doc.text(String(slot + 1), cell.xMm + inset, cell.yMm + inset, {
      baseline: 'top',
    });
  }

  const cx = grid.pageWidthMm / 2 + offsetMm.x;
  const cy = grid.pageHeightMm / 2 + offsetMm.y;
  const arm = Math.max(2, Math.min(10, grid.pageWidthMm / 4, grid.pageHeightMm / 4));
  doc.setDrawColor(ALIGN_CROSS[0], ALIGN_CROSS[1], ALIGN_CROSS[2]);
  doc.setLineWidth(0.3);
  doc.line(cx - arm, cy, cx + arm, cy);
  doc.line(cx, cy - arm, cx, cy + arm);
  doc.circle(cx, cy, arm * 0.4, 'S');

  const bounds = gridBounds(grid);
  const below = grid.pageHeightMm - bounds.bottom;
  const above = bounds.top;
  const room = Math.max(below, above);
  const footerHeight = ptToMm(ALIGN_FOOTER_PT) * 1.6;
  if (room < footerHeight) return;
  const footer = `Alignment test · print at 100% (actual size) · nudge ${describePrintOffset(offsetMm) ?? 'none'}`;
  doc.setFontSize(ALIGN_FOOTER_PT);
  const widthMm = doc.getTextWidth(footer);
  const maxWidthMm = grid.pageWidthMm - 4;
  if (widthMm > maxWidthMm && widthMm > 0)
    doc.setFontSize((ALIGN_FOOTER_PT * maxWidthMm) / widthMm);
  doc.text(
    footer,
    grid.pageWidthMm / 2 + offsetMm.x,
    below >= above ? bounds.bottom + below / 2 : above / 2,
    { align: 'center', baseline: 'middle' },
  );
}

export async function exportAlignmentPdf(
  sheet: SheetConfig,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
  preset: SheetPreset | null = getSheetPreset(sheet.presetId),
): Promise<Blob> {
  const grid = computeGrid(sheet, labelWidthMm, labelHeightMm, preset);
  const { jsPDF } = await importChunk(() => import('jspdf'));
  const doc = new jsPDF({
    unit: 'mm',
    format: [grid.pageWidthMm, grid.pageHeightMm],
    orientation: orientationFor(grid.pageWidthMm, grid.pageHeightMm),
    compress: true,
  });
  drawAlignmentPage(doc, grid, sheetPrintOffsetMm(sheet));
  return doc.output('blob');
}
