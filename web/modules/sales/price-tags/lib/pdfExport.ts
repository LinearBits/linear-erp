import type { PatternData, jsPDF, TextOptionsLight } from 'jspdf';
import type {
  DropShadow,
  FontToken,
  Frame,
  Gradient,
  Mm,
  ProjectSettings,
  SheetPreset,
  ResolvedImagePrimitive,
  ResolvedLabel,
  ResolvedModulesPrimitive,
  ResolvedPrimitive,
  ResolvedRectPrimitive,
  ResolvedTextPrimitive,
  SheetConfig,
  Stroke,
  TextRun,
} from '../types';
import type { LabelStock } from '../catalog/labelPrinters';
import { getSheetPreset } from '../catalog/sheetPresets';
import { importChunk } from './chunkLoad';
import { shapeCairoForPdf, type PdfShapedText } from './arabicPdfShaping';
import { fontFaceCss, pdfFontStyle, registerPdfFonts, type PdfFontStyle } from './fontLoader';
import { labelFontRequests, loadFonts } from './fontReadiness';
import { containsArabic, getFont } from './fonts';
import { gradientVector } from './gradient';
import { bakeAdjustedImage } from './imageAdjust';
import {
  IDENTITY_AFFINE,
  isIdentityAffine,
  placeLabel,
  type LabelPlacement,
  type LabelPlacementOptions,
} from './labelPrinterLayout';
import { resolveLabel } from './labelRender';
import { setPdfGlyphText } from './pdfToUnicode';
import { rasterizeSvg } from './pngExport';
import { visualRuns } from './runOrder';
import type { SheetItem } from './sheetItems';
import {
  bleedArtworkFrame,
  cellOrigin,
  computeGrid,
  cropMarksForCell,
  cutLinesForCells,
  describePrintOffset,
  gridBounds,
  hasBleed,
  labelBleed,
  NO_BLEED,
  planSheet,
  sheetBleedMm,
  sheetPrintOffsetMm,
  slotRect,
  type CropMarkSegment,
  type LabelBleed,
  type SheetGrid,
} from './sheetMath';
import { SHADOW_RASTER_MIN_BLUR_MM, blurredShadowSvg } from './svgExport';
import {
  baselineInLineBox,
  CAPTION_LINE_HEIGHT,
  CAPTION_TRACKING_EM,
  DECORATION_THICKNESS_EM,
  textBaselines,
} from './textLayout';
import { defaultMeasurer, type MeasureSpec, type TextMeasurer } from './textMeasure';
import { ptToMm } from './units';

export interface ExportContext {
  settings: ProjectSettings;
}

type Rgb = [number, number, number];
type PageOrientation = 'portrait' | 'landscape';

const TEXT_FALLBACK: Rgb = [17, 20, 24];
const MARK_COLOR: Rgb = [154, 164, 176];
const MARK_WIDTH: Mm = 0.2;
const ALIGN_INK: Rgb = [92, 101, 112];
const ALIGN_CROSS: Rgb = [11, 87, 208];
const ALIGN_FOOTER_PT = 7;

function colorRgb(color: string | undefined): Rgb | null {
  if (!color) return null;
  const value = color.trim().toLowerCase();
  if (value === '' || value === 'none' || value === 'transparent') return null;
  if (value.startsWith('#')) {
    const hex = value.slice(1);
    if (hex.length === 3 || hex.length === 4) {
      const r = parseInt(hex.charAt(0) + hex.charAt(0), 16);
      const g = parseInt(hex.charAt(1) + hex.charAt(1), 16);
      const b = parseInt(hex.charAt(2) + hex.charAt(2), 16);
      if ([r, g, b].some(Number.isNaN)) return null;
      if (hex.length === 4 && parseInt(hex.charAt(3) + hex.charAt(3), 16) === 0) return null;
      return [r, g, b];
    }
    if (hex.length === 6 || hex.length === 8) {
      const r = parseInt(hex.slice(0, 2), 16);
      const g = parseInt(hex.slice(2, 4), 16);
      const b = parseInt(hex.slice(4, 6), 16);
      if ([r, g, b].some(Number.isNaN)) return null;
      if (hex.length === 8 && parseInt(hex.slice(6, 8), 16) === 0) return null;
      return [r, g, b];
    }
    return null;
  }
  const match = value.match(
    /^rgba?\(\s*([\d.]+)\s*[,\s]\s*([\d.]+)\s*[,\s]\s*([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/,
  );
  if (match) {
    if (match[4] !== undefined && parseFloat(match[4]) === 0) return null;
    return [Math.round(+match[1]!), Math.round(+match[2]!), Math.round(+match[3]!)];
  }
  if (value === 'white') return [255, 255, 255];
  if (value === 'black') return [0, 0, 0];
  return null;
}

function colorAlpha(color: string | undefined): number {
  if (!color) return 1;
  const value = color.trim().toLowerCase();
  if (value.startsWith('#')) {
    const hex = value.slice(1);
    if (hex.length === 4) {
      return parseInt(hex.charAt(3) + hex.charAt(3), 16) / 255;
    }
    if (hex.length === 8) return parseInt(hex.slice(6, 8), 16) / 255;
    return 1;
  }
  const match = value.match(/^rgba?\([^,/]+[,\s][^,/]+[,\s][^,/]+[,/]\s*([\d.]+%?)\s*\)$/);
  if (!match) return 1;
  const raw = match[1];
  const parsed = raw!.endsWith('%') ? parseFloat(raw!) / 100 : parseFloat(raw!);
  return Number.isFinite(parsed) ? Math.min(1, Math.max(0, parsed)) : 1;
}

function dashPattern(dash: Stroke['dash']): number[] {
  if (dash === 'dashed') return [1.5, 1];
  if (dash === 'dotted') return [0.4, 0.8];
  return [];
}

function setOpacity(doc: jsPDF, opacity: number): void {
  const host = doc as unknown as {
    GState: new (options: Record<string, number>) => unknown;
    setGState: (state: unknown) => void;
  };
  try {
    host.setGState(new host.GState({ opacity, 'stroke-opacity': opacity }));
  } catch {
    return;
  }
}

function withOpacity(doc: jsPDF, opacity: number, draw: () => void): void {
  const faded = opacity < 1;
  if (faded) setOpacity(doc, opacity);
  draw();
  if (faded) setOpacity(doc, 1);
}

function withAlpha(doc: jsPDF, base: number, alpha: number, draw: () => void): void {
  if (alpha >= 1) {
    draw();
    return;
  }
  setOpacity(doc, base * alpha);
  draw();
  setOpacity(doc, base);
}

function shapeStyle(hasFill: boolean, hasStroke: boolean): 'F' | 'S' | 'FD' | null {
  if (hasFill && hasStroke) return 'FD';
  if (hasFill) return 'F';
  if (hasStroke) return 'S';
  return null;
}

let gradientSeq = 0;

/**
 * jsPDF only exposes addShadingPattern in advanced API mode, so the
 * registration is fenced off and the painting stays in compatibility mode.
 */
function registerGradient(
  doc: jsPDF,
  gradient: Gradient,
  frame: Frame,
  ox: Mm,
  oy: Mm,
): PatternData {
  const axis = gradientVector(gradient, {
    ...frame,
    xMm: frame.xMm + ox,
    yMm: frame.yMm + oy,
  });
  const k = doc.internal.scaleFactor;
  const pageHeight = doc.internal.pageSize.getHeight();
  const key = `pricetag-gradient-${(gradientSeq += 1)}`;
  const from = colorRgb(gradient.from) ?? [255, 255, 255];
  const to = colorRgb(gradient.to) ?? [255, 255, 255];
  doc.advancedAPI(() => {
    doc.addShadingPattern(
      key,
      doc.ShadingPattern(
        'axial',
        [axis.x1 * k, (pageHeight - axis.y1) * k, axis.x2 * k, (pageHeight - axis.y2) * k],
        [
          { offset: 0, color: from },
          { offset: 1, color: to },
        ],
      ),
    );
  });
  return { key, matrix: doc.unitMatrix };
}

/** A blurred shadow rasterised before drawing, placed in label mm. */
interface ShadowImage {
  src: string;
  frame: Frame;
}

type ShadowBaked = { shadowImage?: ShadowImage | undefined };

function drawShadowImage(doc: jsPDF, image: ShadowImage | undefined, ox: Mm, oy: Mm): boolean {
  if (!image) return false;
  try {
    doc.addImage(
      image.src,
      'PNG',
      ox + image.frame.xMm,
      oy + image.frame.yMm,
      image.frame.wMm,
      image.frame.hMm,
      undefined,
      'FAST',
    );
    return true;
  } catch {
    return false;
  }
}

function applyStroke(doc: jsPDF, stroke: Stroke): void {
  const color = colorRgb(stroke.color) ?? TEXT_FALLBACK;
  doc.setDrawColor(color[0], color[1], color[2]);
  doc.setLineWidth(Math.max(0.05, stroke.widthMm));
  doc.setLineDashPattern(dashPattern(stroke.dash), 0);
}

function resetDash(doc: jsPDF): void {
  doc.setLineDashPattern([], 0);
}

function drawFrameRect(
  doc: jsPDF,
  x: Mm,
  y: Mm,
  w: Mm,
  h: Mm,
  radiusMm: Mm,
  style: 'F' | 'S' | 'FD' | null,
): void {
  const radius = Math.max(0, Math.min(radiusMm, Math.min(w, h) / 2));
  if (radius > 0.01) doc.roundedRect(x, y, w, h, radius, radius, style);
  else doc.rect(x, y, w, h, style);
}

interface RunMetrics {
  run: TextRun;
  rtl: boolean;
  shaped: PdfShapedText;
  /** Pair kerning in ems after each character but the last; null when none. */
  kerns: number[] | null;
  widthMm: Mm;
}

type PairKerning = NonNullable<TextMeasurer['kerningEm']>;

let boundKerning: PairKerning | null | undefined;

/**
 * The pair kerning PDF text is placed with: tests bind a table, null sets
 * text unkerned, and undefined returns to the screen's own, read through the
 * measurer the layout uses (none outside a browser).
 */
export function bindPdfKerning(kerning: PairKerning | null | undefined): void {
  boundKerning = kerning;
}

function pdfKerning(): PairKerning | null {
  if (boundKerning !== undefined) return boundKerning;
  const measurer = defaultMeasurer();
  return measurer.kerningEm?.bind(measurer) ?? null;
}

/**
 * The screen's kerning between each character of `text` and the next, in
 * ems; null when no pair is kerned.
 */
function pairKerns(text: string, spec: MeasureSpec, kerning: PairKerning | null): number[] | null {
  if (!kerning || text.length < 2) return null;
  const kerns: number[] = [];
  let kerned = false;
  for (let i = 1; i < text.length; i += 1) {
    const em = kerning(text[i - 1]!, text[i]!, spec);
    if (em !== 0) kerned = true;
    kerns.push(em);
  }
  return kerned ? kerns : null;
}

const kernsMm = (kerns: readonly number[] | null, emMm: Mm): Mm =>
  kerns ? kerns.reduce((total, em) => total + em * emMm, 0) : 0;

/** A TJ adjustment: thousandths of an em, positive pulling the next glyph back. */
function tjAdjustment(em: number): string {
  const thousandths = Math.round(-em * 1e6) / 1e3;
  return String(thousandths === 0 ? 0 : thousandths);
}

/**
 * Draws a string, moving each kerned pair by the screen's kerning. jsPDF shows
 * a string with Tj, glyph after glyph; its show operator is rewritten as a TJ
 * array carrying the kerns, so the run stays one text object: tracking,
 * outlines and an enclosing shear apply as before, and readers extract the
 * text as they would unkerned. A face drawn without glyph ids (a standard
 * font) keeps the plain string.
 */
function drawKernedText(
  doc: jsPDF,
  text: string,
  x: Mm,
  y: Mm,
  options: TextOptionsLight,
  kerns: readonly number[] | null,
): void {
  doc.text(text, x, y, options);
  if (!kerns) return;
  const pages = (doc.internal as unknown as { pages: string[][] }).pages;
  const content = pages[doc.getCurrentPageInfo().pageNumber];
  const last = content ? content.length - 1 : -1;
  const shown = last >= 0 ? /<([0-9a-f]*)> Tj\nET$/.exec(content![last]!) : null;
  // Left-to-right text maps one glyph id, four hex digits, to each character.
  if (!shown || shown[1]!.length !== text.length * 4) return;
  let array = '';
  for (let i = 0; i < text.length; i += 1) {
    array += shown[1]!.slice(i * 4, i * 4 + 4);
    const kern = kerns[i] ?? 0;
    if (kern !== 0 && i + 1 < text.length) {
      array += `> ${tjAdjustment(kern)} <`;
    }
  }
  content![last] = `${content![last]!.slice(0, shown.index)}[<${array}>] TJ\nET`;
}

interface BidiEngine {
  doBidiReorder(text: string, visualToLogical: number[]): string;
}

type BidiEngineClass = new (options: TextOptionsLight) => BidiEngine;

let bidiEngineClass: BidiEngineClass | null = null;

/**
 * jsPDF keeps its bidi engine on the class, out of a document's reach. Marks
 * lifted out of shaped Arabic need it to find where their base glyph lands.
 */
export function bindPdfBidiEngine(jsPDFClass: unknown): void {
  bidiEngineClass =
    (jsPDFClass as { __bidiEngine__?: BidiEngineClass | undefined }).__bidiEngine__ ?? null;
}

/**
 * Draws each mark at its anchor over the glyph it attaches to, which sits
 * wherever jsPDF's bidi pass put that glyph in the run it just drew.
 */
function drawPdfMarks(
  doc: jsPDF,
  shaped: PdfShapedText,
  options: TextOptionsLight,
  x: Mm,
  y: Mm,
  emMm: Mm,
): void {
  if (shaped.marks.length === 0) return;
  const visualToLogical: number[] = [];
  const visual = bidiEngineClass
    ? new bidiEngineClass(options).doBidiReorder(shaped.text, visualToLogical)
    : shaped.text;
  if (!bidiEngineClass) {
    for (let i = 0; i < visual.length; i += 1) {
      visualToLogical.push(options.isInputRtl ? visual.length - 1 - i : i);
    }
  }
  const charSpace = options.charSpace ?? 0;
  const glyphX: Mm[] = [];
  let cursor = 0;
  for (let i = 0; i < visual.length; i += 1) {
    glyphX[visualToLogical[i]!] = cursor;
    cursor += doc.getTextWidth(visual[i]!) + charSpace;
  }
  for (const mark of shaped.marks) {
    doc.text(mark.text, x + (glyphX[mark.base] ?? 0) + mark.x * emMm, y - mark.y * emMm, {
      baseline: 'alphabetic',
      isInputVisual: true,
      isOutputVisual: true,
      ...(options.renderingMode ? { renderingMode: options.renderingMode } : {}),
    });
  }
}

interface GlyphLookup {
  characterToGlyph?: ((code: number) => number) | undefined;
}

const SPACE_SEPARATOR = /\p{Zs}/u;

/**
 * The part of `text` the document's current face can draw. jsPDF cuts a
 * string at a character below U+0100 its face has no glyph for, and drops any
 * other while still measuring it, where the screen draws such characters from
 * a fallback font. A missing space becomes a plain one; the rest go, so what
 * is measured is what is drawn.
 */
function drawableText(doc: jsPDF, text: string): string {
  const metadata = (doc.getFont() as { metadata?: GlyphLookup | undefined }).metadata;
  if (!metadata?.characterToGlyph) return text;
  let drawable = '';
  for (const character of text) {
    const code = character.codePointAt(0) ?? 0;
    // jsPDF encodes UTF-16 units, so nothing past the BMP is drawable.
    if (code <= 0xffff && metadata.characterToGlyph(code) !== 0) {
      drawable += character;
    } else if (SPACE_SEPARATOR.test(character)) {
      drawable += ' ';
    }
  }
  return drawable;
}

/**
 * Slant applied to families that ship no italic face, the quarter skew (about
 * 14°) Chrome and WebKit synthesise on screen; shear keeps advances.
 */
const OBLIQUE_TAN = 0.25;

/**
 * jsPDF silently substitutes Times for a style slot nobody registered, so the
 * document itself — not the registry — decides whether italic is selectable.
 */
function docHasStyle(doc: jsPDF, family: string, style: string): boolean {
  const list = doc.getFontList() as Record<string, string[] | undefined>;
  const styles = list[family] ?? list[family.toLowerCase()];
  return styles?.includes(style) ?? false;
}

function drawTextPrimitive(
  doc: jsPDF,
  p: ResolvedTextPrimitive & ShadowBaked,
  ox: Mm,
  oy: Mm,
): void {
  const font = getFont(p.fontToken);
  const realItalic = p.italic && docHasStyle(doc, font.pdfFamily, pdfFontStyle(p.weight, true));
  const oblique = p.italic && !realItalic;
  const fontStyle = pdfFontStyle(p.weight, realItalic);
  const frameX = ox + p.frame.xMm;
  const frameY = oy + p.frame.yMm;
  const padding = p.background?.paddingMm ?? 0;
  const innerX = frameX + padding;
  const innerY = frameY + padding;
  const innerW = Math.max(0.1, p.frame.wMm - padding * 2);
  const innerH = Math.max(0.1, p.frame.hMm - padding * 2);

  if (p.background) {
    const bg = colorRgb(p.background.fill);
    if (bg) {
      doc.setFillColor(bg[0], bg[1], bg[2]);
      drawFrameRect(doc, frameX, frameY, p.frame.wMm, p.frame.hMm, p.background.radiusMm, 'F');
    }
  }

  const color = colorRgb(p.color) ?? TEXT_FALLBACK;
  doc.setFont(font.pdfFamily, fontStyle);

  const emMm = ptToMm(p.sizePt);
  const baselines = textBaselines(p, innerY, innerH);

  // CSS and SVG resolve the tracking once on the element and runs inherit that
  // length, so raised cents and suffixes track by the element's em.
  const charSpace: Mm = (emMm * p.letterSpacing) / 1000;

  const withOblique = (baselineY: Mm, draw: () => void): void => {
    if (!oblique) {
      draw();
      return;
    }
    const k = doc.internal.scaleFactor;
    const pivot = (doc.internal.pageSize.getHeight() - baselineY) * k;
    doc.saveGraphicsState();
    doc.setCurrentTransformationMatrix(doc.Matrix(1, 0, OBLIQUE_TAN, 1, -OBLIQUE_TAN * pivot, 0));
    draw();
    doc.restoreGraphicsState();
  };

  // Cairo is shaped up front; every other family is Latin-only.
  const shapeRun = (run: TextRun): PdfShapedText => {
    const text = drawableText(doc, run.text);
    return p.fontToken === 'cairo'
      ? shapeCairoForPdf(text, p.weight)
      : { text, marks: [], toUnicode: new Map() };
  };

  // Latin runs are placed at the screen's kerned offsets; Cairo's shaping
  // already carries the kerning of Arabic, and an RTL run keeps jsPDF's bidi.
  const kerning = pdfKerning();
  const kernRun = (run: TextRun, rtl: boolean, shaped: PdfShapedText): number[] | null =>
    rtl || shaped.marks.length > 0 || containsArabic(shaped.text)
      ? null
      : pairKerns(
          shaped.text,
          {
            fontToken: p.fontToken,
            weight: p.weight,
            italic: p.italic,
            sizePt: p.sizePt * run.scale,
            letterSpacing: 0,
          },
          kerning,
        );

  const measureRun = (run: TextRun, shaped: PdfShapedText, kerns: number[] | null): Mm => {
    const sizePt = p.sizePt * run.scale;
    doc.setFontSize(sizePt);
    return (
      doc.getTextWidth(shaped.text) +
      charSpace * shaped.text.length +
      kernsMm(kerns, ptToMm(sizePt))
    );
  };

  const paintPass = (offsetX: Mm, offsetY: Mm, rgb: Rgb, outline: Rgb | null): void => {
    doc.setTextColor(rgb[0], rgb[1], rgb[2]);

    const drawRun = (metrics: RunMetrics, x: Mm, baselineY: Mm): void => {
      const { run, rtl, shaped, kerns, widthMm } = metrics;
      const sizePt = p.sizePt * run.scale;
      doc.setFontSize(sizePt);
      const y = baselineY - ptToMm(run.riseP);
      // Logical text in, left-to-right glyphs out, with the run's own bidi base.
      // isInputRtl without isInputVisual: false would treat the input as visual
      // and reverse Arabic twice.
      const options: TextOptionsLight = {
        baseline: 'alphabetic',
        isInputVisual: false,
        isOutputVisual: true,
        isInputRtl: rtl,
        isOutputRtl: false,
      };
      if (charSpace !== 0) options.charSpace = charSpace;
      const strokeFirst = Boolean(outline && p.stroke);
      setPdfGlyphText(doc, shaped.toUnicode);
      withOblique(y + offsetY, () => {
        if (strokeFirst && outline && p.stroke) {
          // Stroke pass under the fill, not fillThenStroke over it: the centred
          // stroke's inner half is then covered, which is what paint-order:
          // stroke does on screen and in SVG.
          doc.setDrawColor(outline[0], outline[1], outline[2]);
          doc.setLineWidth(Math.max(0.02, p.stroke.widthMm));
          resetDash(doc);
          const strokeOptions: TextOptionsLight = {
            ...options,
            renderingMode: 'stroke',
          };
          drawKernedText(doc, shaped.text, x + offsetX, y + offsetY, strokeOptions, kerns);
          drawPdfMarks(doc, shaped, strokeOptions, x + offsetX, y + offsetY, ptToMm(sizePt));
        }
        drawKernedText(doc, shaped.text, x + offsetX, y + offsetY, options, kerns);
        drawPdfMarks(doc, shaped, options, x + offsetX, y + offsetY, ptToMm(sizePt));
      });
      if (run.strikethrough && widthMm > 0) {
        // Chrome's line-through on the run: a tenth of its em thick, centred
        // a third of the face's ascent above the baseline, and upright under
        // a synthesised slant.
        const runEmMm = ptToMm(sizePt);
        doc.setDrawColor(rgb[0], rgb[1], rgb[2]);
        doc.setLineWidth(runEmMm * DECORATION_THICKNESS_EM);
        resetDash(doc);
        const strikeY = y + offsetY - (runEmMm * font.ascent) / 3;
        doc.line(x + offsetX, strikeY, x + offsetX + widthMm, strikeY);
      }
    };

    for (let index = 0; index < p.lines.length; index += 1) {
      const line = p.lines[index];
      const baselineY = baselines[index];
      const metrics: RunMetrics[] = visualRuns(line!.runs, p.rtl).map(({ run, rtl }) => {
        const shaped = shapeRun(run);
        const kerns = kernRun(run, rtl, shaped);
        return {
          run,
          rtl,
          shaped,
          kerns,
          widthMm: measureRun(run, shaped, kerns),
        };
      });
      const totalW = metrics.reduce((sum, m) => sum + m.widthMm, 0);
      const startX =
        p.align === 'left'
          ? innerX
          : p.align === 'right'
            ? innerX + innerW - totalW
            : innerX + (innerW - totalW) / 2;

      // Under the glyphs, as CSS paints an underline.
      if (p.underline && totalW > 0) {
        doc.setDrawColor(rgb[0], rgb[1], rgb[2]);
        doc.setLineWidth(emMm * DECORATION_THICKNESS_EM);
        resetDash(doc);
        const underY = baselineY! + offsetY + emMm * DECORATION_THICKNESS_EM;
        doc.line(startX + offsetX, underY, startX + offsetX + totalW, underY);
      }

      let cursor = startX;
      for (const m of metrics) {
        drawRun(m, cursor, baselineY!);
        cursor += m.widthMm;
      }
    }
  };

  const outline = p.stroke ? (colorRgb(p.stroke.color) ?? TEXT_FALLBACK) : null;
  const shadow = p.shadow;
  const shadowRgb = shadow ? colorRgb(shadow.color) : null;
  // A PDF text run cannot carry a blur: a blurred shadow comes baked as an
  // image, and any other is a hard offset copy.
  if (!drawShadowImage(doc, p.shadowImage, ox, oy) && shadow && shadowRgb) {
    withAlpha(doc, p.opacity, colorAlpha(shadow.color), () =>
      paintPass(shadow.dxMm, shadow.dyMm, shadowRgb, shadowRgb),
    );
  }
  paintPass(0, 0, color, outline);
}

function drawModulesPrimitive(doc: jsPDF, p: ResolvedModulesPrimitive, ox: Mm, oy: Mm): void {
  if (p.error) return;
  const bg = colorRgb(p.background);
  if (bg) {
    doc.setFillColor(bg[0], bg[1], bg[2]);
    doc.rect(ox + p.frame.xMm, oy + p.frame.yMm, p.frame.wMm, p.frame.hMm, 'F');
  }
  const color = colorRgb(p.color) ?? TEXT_FALLBACK;
  doc.setFillColor(color[0], color[1], color[2]);
  if (p.rects.length > 0) {
    // One fill for every bar and module: viewers anti-alias each fill on its
    // own, so separate fills leave a light seam where two of them meet.
    for (const rect of p.rects) {
      doc.rect(ox + rect.xMm, oy + rect.yMm, Math.max(0.05, rect.wMm), rect.hMm, null);
    }
    doc.fill();
  }
  if (p.caption) {
    const captionFont = getFont(p.caption.fontToken);
    doc.setFont(captionFont.pdfFamily, 'normal');
    doc.setFontSize(p.caption.sizePt);
    doc.setTextColor(color[0], color[1], color[2]);
    const centerX = ox + p.frame.xMm + p.frame.wMm / 2;
    const baselineY =
      oy +
      p.caption.yMm +
      baselineInLineBox(p.caption.fontToken, ptToMm(p.caption.sizePt), CAPTION_LINE_HEIGHT);
    // Tracked like the canvas's 0.12em caption, centred with its trailing
    // space, and kerned as the screen kerns it.
    const charSpace = ptToMm(p.caption.sizePt) * CAPTION_TRACKING_EM;
    const kerns = pairKerns(
      p.caption.text,
      {
        fontToken: p.caption.fontToken,
        weight: 400,
        italic: false,
        sizePt: p.caption.sizePt,
        letterSpacing: 0,
      },
      pdfKerning(),
    );
    const rowMm =
      doc.getTextWidth(p.caption.text) +
      charSpace * p.caption.text.length +
      kernsMm(kerns, ptToMm(p.caption.sizePt));
    drawKernedText(
      doc,
      p.caption.text,
      centerX - rowMm / 2,
      baselineY,
      { baseline: 'alphabetic', charSpace },
      kerns,
    );
  }
}

function imageFrameForFit(
  frame: Frame,
  fit: ResolvedImagePrimitive['fit'],
  sourceWidth: number,
  sourceHeight: number,
): Frame {
  if (
    fit === 'fill' ||
    !Number.isFinite(sourceWidth) ||
    !Number.isFinite(sourceHeight) ||
    sourceWidth <= 0 ||
    sourceHeight <= 0 ||
    frame.wMm <= 0 ||
    frame.hMm <= 0
  ) {
    return { ...frame, rotationDeg: undefined };
  }

  const sourceRatio = sourceWidth / sourceHeight;
  const frameRatio = frame.wMm / frame.hMm;
  const matchWidth = fit === 'contain' ? sourceRatio >= frameRatio : sourceRatio < frameRatio;
  const wMm = matchWidth ? frame.wMm : frame.hMm * sourceRatio;
  const hMm = matchWidth ? frame.wMm / sourceRatio : frame.hMm;
  return {
    xMm: frame.xMm + (frame.wMm - wMm) / 2,
    yMm: frame.yMm + (frame.hMm - hMm) / 2,
    wMm,
    hMm,
  };
}

export function drawImagePrimitive(doc: jsPDF, p: ResolvedImagePrimitive, ox: Mm, oy: Mm): void {
  if (!p.src) return;
  const format = p.src.startsWith('data:image/png')
    ? 'PNG'
    : p.src.startsWith('data:image/webp')
      ? 'WEBP'
      : 'JPEG';
  try {
    const properties = doc.getImageProperties(p.src);
    const imageFrame = imageFrameForFit(
      p.frame,
      p.fit,
      Number(properties.width),
      Number(properties.height),
    );
    const radius = Math.max(0, Math.min(p.radiusMm, p.frame.wMm / 2, p.frame.hMm / 2));

    doc.saveGraphicsState();
    try {
      if (radius > 0.01) {
        doc.roundedRect(
          ox + p.frame.xMm,
          oy + p.frame.yMm,
          p.frame.wMm,
          p.frame.hMm,
          radius,
          radius,
          null,
        );
      } else {
        doc.rect(ox + p.frame.xMm, oy + p.frame.yMm, p.frame.wMm, p.frame.hMm, null);
      }
      doc.clip();
      doc.discardPath();
      doc.addImage(
        p.src,
        format,
        ox + imageFrame.xMm,
        oy + imageFrame.yMm,
        imageFrame.wMm,
        imageFrame.hMm,
        undefined,
        'FAST',
      );
    } finally {
      doc.restoreGraphicsState();
    }
  } catch {
    return;
  }
}

export function withRotation(
  doc: jsPDF,
  frame: Frame | null,
  ox: Mm,
  oy: Mm,
  draw: () => void,
): void {
  const deg = frame?.rotationDeg;
  if (!deg) {
    draw();
    return;
  }
  const k = doc.internal.scaleFactor;
  const cx = (ox + frame.xMm + frame.wMm / 2) * k;
  const cy = (doc.internal.pageSize.getHeight() - (oy + frame.yMm + frame.hMm / 2)) * k;
  // PDF space is y-up, so negate to keep positive degrees clockwise on paper.
  const rad = (-deg * Math.PI) / 180;
  const cos = Math.cos(rad);
  const sin = Math.sin(rad);
  doc.saveGraphicsState();
  doc.setCurrentTransformationMatrix(
    doc.Matrix(cos, sin, -sin, cos, cx - cx * cos + cy * sin, cy - cx * sin - cy * cos),
  );
  draw();
  doc.restoreGraphicsState();
}

type ShapePath = (dx: Mm, dy: Mm, style: 'F' | 'S' | 'FD' | null) => void;

interface ShapePaintable extends ShadowBaked {
  frame: Frame;
  fill?: string | undefined;
  gradient?: Gradient | undefined;
  stroke?: Stroke | undefined;
  shadow?: DropShadow | undefined;
  opacity: number;
}

/** The offset copy takes the shape's own paint, so an outline casts a ring. */
function paintShapeShadow(
  doc: jsPDF,
  shape: ShapePaintable,
  style: 'F' | 'S' | 'FD',
  path: ShapePath,
  ox: Mm,
  oy: Mm,
): void {
  if (drawShadowImage(doc, shape.shadowImage, ox, oy)) return;
  const { shadow, stroke } = shape;
  if (!shadow) return;
  const rgb = colorRgb(shadow.color);
  if (!rgb) return;
  withAlpha(doc, shape.opacity, colorAlpha(shadow.color), () => {
    doc.setFillColor(rgb[0], rgb[1], rgb[2]);
    if (stroke) applyStroke(doc, { ...stroke, color: shadow.color });
    path(shadow.dxMm, shadow.dyMm, style);
  });
}

/**
 * The canvas and SVG fade a shape as one group, so its fill hides the shadow
 * beneath it. PDF fades every paint on its own, so a faded filled shape casts
 * its shadow only outside its outline: through an even-odd clip of the outline
 * inside a box the shadow cannot reach past.
 */
function paintShadowOutside(
  doc: jsPDF,
  shape: ShapePaintable,
  style: 'F' | 'FD',
  path: ShapePath,
  ox: Mm,
  oy: Mm,
): void {
  const { frame, shadow, stroke } = shape;
  // Outline points stay inside the frame, and neither the offset, the blur
  // nor a mitred outline carries the shadow further than this.
  const reach =
    frame.wMm +
    frame.hMm +
    1 +
    (shadow ? Math.abs(shadow.dxMm) + Math.abs(shadow.dyMm) + 2 * Math.max(0, shadow.blurMm) : 0) +
    (stroke ? 2 * Math.max(0.05, stroke.widthMm) : 0);
  doc.saveGraphicsState();
  doc.rect(
    ox + frame.xMm - reach,
    oy + frame.yMm - reach,
    frame.wMm + reach * 2,
    frame.hMm + reach * 2,
    null,
  );
  path(0, 0, null);
  doc.clipEvenOdd();
  doc.discardPath();
  paintShapeShadow(doc, shape, style, path, ox, oy);
  doc.restoreGraphicsState();
}

function paintShape(doc: jsPDF, shape: ShapePaintable, path: ShapePath, ox: Mm, oy: Mm): void {
  const fill = colorRgb(shape.fill);
  const style = shapeStyle(
    fill !== null || shape.gradient !== undefined,
    shape.stroke !== undefined,
  );
  if (!style) return;

  withOpacity(doc, shape.opacity, () => {
    // An outline alone hides nothing, so its shadow is not cut back.
    if (shape.shadow && shape.opacity < 1 && style !== 'S') {
      paintShadowOutside(doc, shape, style, path, ox, oy);
    } else {
      paintShapeShadow(doc, shape, style, path, ox, oy);
    }
    if (shape.gradient) {
      const pattern = registerGradient(doc, shape.gradient, shape.frame, ox, oy);
      path(0, 0, null);
      doc.fill(pattern);
      if (shape.stroke) {
        applyStroke(doc, shape.stroke);
        path(0, 0, 'S');
      }
    } else {
      if (fill) doc.setFillColor(fill[0], fill[1], fill[2]);
      if (shape.stroke) applyStroke(doc, shape.stroke);
      path(0, 0, style);
    }
    resetDash(doc);
  });
}

function drawPrimitive(doc: jsPDF, primitive: ResolvedPrimitive, ox: Mm, oy: Mm): void {
  withRotation(doc, primitive.frame, ox, oy, () => drawPrimitiveBody(doc, primitive, ox, oy));
}

function drawPrimitiveBody(doc: jsPDF, primitive: ResolvedPrimitive, ox: Mm, oy: Mm): void {
  switch (primitive.kind) {
    case 'text':
      withOpacity(doc, primitive.opacity, () => drawTextPrimitive(doc, primitive, ox, oy));
      return;
    case 'rect': {
      const path: ShapePath = (dx, dy, style) =>
        drawFrameRect(
          doc,
          ox + primitive.frame.xMm + dx,
          oy + primitive.frame.yMm + dy,
          primitive.frame.wMm,
          primitive.frame.hMm,
          primitive.radiusMm,
          style,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'ellipse': {
      const path: ShapePath = (dx, dy, style) =>
        doc.ellipse(
          ox + primitive.frame.xMm + primitive.frame.wMm / 2 + dx,
          oy + primitive.frame.yMm + primitive.frame.hMm / 2 + dy,
          primitive.frame.wMm / 2,
          primitive.frame.hMm / 2,
          style,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'polygon': {
      if (primitive.points.length < 2) return;
      const segments = primitive.points
        .slice(1)
        .map((point, i) => [
          point.xMm - primitive.points[i]!.xMm,
          point.yMm - primitive.points[i]!.yMm,
        ]);
      const path: ShapePath = (dx, dy, style) =>
        doc.lines(
          segments,
          ox + primitive.points[0]!.xMm + dx,
          oy + primitive.points[0]!.yMm + dy,
          [1, 1],
          style,
          true,
        );
      paintShape(doc, primitive, path, ox, oy);
      return;
    }
    case 'line':
      withOpacity(doc, primitive.opacity, () => {
        applyStroke(doc, primitive.stroke);
        doc.line(
          ox + primitive.x1Mm,
          oy + primitive.y1Mm,
          ox + primitive.x2Mm,
          oy + primitive.y2Mm,
        );
        resetDash(doc);
      });
      return;
    case 'image':
      withOpacity(doc, primitive.opacity, () => drawImagePrimitive(doc, primitive, ox, oy));
      return;
    case 'modules':
      withOpacity(doc, primitive.opacity, () => drawModulesPrimitive(doc, primitive, ox, oy));
      return;
  }
}

/** Full-bleed artwork grown into a sheet bleed; a gradient keeps its axis. */
function drawBledRect(
  doc: jsPDF,
  primitive: ResolvedRectPrimitive,
  grown: Frame,
  ox: Mm,
  oy: Mm,
): void {
  const path: ShapePath = (dx, dy, style) =>
    drawFrameRect(doc, ox + grown.xMm + dx, oy + grown.yMm + dy, grown.wMm, grown.hMm, 0, style);
  paintShape(doc, primitive, path, ox, oy);
}

/**
 * Draws a label with its top-left at the origin, clipped to its outline. A
 * sheet bleed grows a square label's clip, background and full-bleed bands
 * past the trim, so a cut just outside the mark leaves no paper edge; the
 * border stays on the trim.
 */
export function drawLabel(
  doc: jsPDF,
  resolved: ResolvedLabel,
  originX: Mm,
  originY: Mm,
  bleed: LabelBleed = NO_BLEED,
): void {
  doc.saveGraphicsState();
  try {
    // Skia cuts mitred joins off at 4 on screen, where PDF's default of 10
    // lets a thin join in a stroked glyph spike. jsPDF scales it like a length.
    doc.setLineMiterLimit(4 / doc.internal.scaleFactor);
    const { background } = resolved;
    const radius = background.radiusMm ?? 0;
    const trim = (style: 'F' | 'S' | null) =>
      drawFrameRect(doc, originX, originY, resolved.widthMm, resolved.heightMm, radius, style);
    const bled = hasBleed(bleed);
    const outline = bled
      ? (style: 'F' | null) =>
          doc.rect(
            originX - bleed.left,
            originY - bleed.top,
            resolved.widthMm + bleed.left + bleed.right,
            resolved.heightMm + bleed.top + bleed.bottom,
            style,
          )
      : trim;
    outline(null);
    doc.clip();
    doc.discardPath();

    const fill = colorRgb(background.fill);
    if (fill) {
      doc.setFillColor(fill[0], fill[1], fill[2]);
      outline('F');
    }
    if (background.gradient) {
      const frame: Frame = {
        xMm: 0,
        yMm: 0,
        wMm: resolved.widthMm,
        hMm: resolved.heightMm,
      };
      // The axis stays on the trim; the shading extends its end colours
      // into the bleed.
      const pattern = registerGradient(doc, background.gradient, frame, originX, originY);
      outline(null);
      doc.fill(pattern);
    }
    const border = colorRgb(background.borderColor);
    if (border) {
      // Only the border's inner half shows, as on the canvas, bleed or not.
      if (bled) {
        doc.saveGraphicsState();
        trim(null);
        doc.clip();
        doc.discardPath();
      }
      doc.setDrawColor(border[0], border[1], border[2]);
      doc.setLineWidth(Math.max(0.05, background.borderWidthMm ?? 0.3));
      resetDash(doc);
      trim('S');
      if (bled) doc.restoreGraphicsState();
    }

    for (const primitive of resolved.primitives) {
      const grown = bled ? bleedArtworkFrame(primitive, resolved, bleed) : null;
      if (grown && primitive.kind === 'rect') drawBledRect(doc, primitive, grown, originX, originY);
      else drawPrimitive(doc, primitive, originX, originY);
    }

    if (resolved.punchHole) {
      const hole = resolved.punchHole;
      const r = hole.diameterMm / 2;
      const cx =
        hole.align === 'left'
          ? originX + 4 + r
          : hole.align === 'right'
            ? originX + resolved.widthMm - 4 - r
            : originX + resolved.widthMm / 2;
      const cy = originY + hole.offsetMm;
      doc.setFillColor(255, 255, 255);
      setOpacity(doc, 0.7);
      doc.circle(cx, cy, r, 'F');
      doc.setDrawColor(17, 20, 24);
      doc.setLineWidth(0.2);
      doc.setLineDashPattern([1, 1], 0);
      setOpacity(doc, 0.45);
      doc.circle(cx, cy, r, 'S');
      setOpacity(doc, 1);
      resetDash(doc);
    }

    if (resolved.foldLine) {
      doc.setDrawColor(17, 20, 24);
      doc.setLineWidth(0.2);
      doc.setLineDashPattern([1.5, 1], 0);
      setOpacity(doc, 0.35);
      const x = originX + resolved.widthMm / 2;
      doc.line(x, originY, x, originY + resolved.heightMm);
      setOpacity(doc, 1);
      resetDash(doc);
    }
  } finally {
    doc.restoreGraphicsState();
  }
}

/**
 * Resolves labels for export once the web fonts they draw with have loaded: the
 * first pass finds the faces and scripts in use, and the second measures and
 * fits the text with real metrics instead of a fallback's.
 */
export async function resolveLabelsForExport(
  items: readonly SheetItem[],
  settings: ProjectSettings,
): Promise<ResolvedLabel[]> {
  const resolveAll = () => items.map((item) => resolveLabel(item.data, item.product, { settings }));
  await loadFonts(labelFontRequests(resolveAll()));
  return resolveAll();
}

/** jsPDF cannot filter an image, so adjusted photos are rasterised beforehand. */
export async function bakeLabelImages(labels: ResolvedLabel[]): Promise<ResolvedLabel[]> {
  return Promise.all(
    labels.map(async (label) => ({
      ...label,
      primitives: await Promise.all(
        label.primitives.map(async (primitive) => {
          if (primitive.kind !== 'image' || !primitive.adjust) return primitive;
          const src = await bakeAdjustedImage(primitive.src, primitive.adjust);
          return { ...primitive, src, adjust: undefined };
        }),
      ),
    })),
  );
}

type SvgRasterizer = (svg: string, widthPx: number, heightPx: number) => Promise<string>;

/**
 * PDF has no blur, so each blurred shadow is rasterised up front; a shadow
 * that cannot be keeps the hard offset copy drawLabel falls back to.
 */
export async function bakeLabelShadows(
  labels: ResolvedLabel[],
  rasterize: SvgRasterizer = rasterizeSvg,
  loadFontCss: typeof fontFaceCss = fontFaceCss,
): Promise<ResolvedLabel[]> {
  const blurred = (primitive: ResolvedPrimitive) =>
    'shadow' in primitive && (primitive.shadow?.blurMm ?? 0) >= SHADOW_RASTER_MIN_BLUR_MM;
  const rasters = new Map<string, Promise<string | null>>();
  const baked: ResolvedLabel[] = [];
  for (const label of labels) {
    if (!label.primitives.some(blurred)) {
      baked.push(label);
      continue;
    }
    const texts = label.primitives.filter(
      (primitive) => primitive.kind === 'text' && blurred(primitive),
    );
    const fontCss =
      texts.length > 0
        ? await loadFontCss([{ ...label, primitives: texts }]).catch(() => null)
        : undefined;
    const primitives = await Promise.all(
      label.primitives.map(async (primitive) => {
        // Glyphs in a fallback face would cast the wrong silhouette.
        if (primitive.kind === 'text' && fontCss === null) return primitive;
        const raster = blurredShadowSvg(primitive, fontCss ?? undefined);
        if (!raster) return primitive;
        let task = rasters.get(raster.svg);
        if (!task) {
          task = Promise.resolve()
            .then(() => rasterize(raster.svg, raster.widthPx, raster.heightPx))
            .catch(() => null);
          rasters.set(raster.svg, task);
        }
        const src = await task;
        return src ? { ...primitive, shadowImage: { src, frame: raster.frame } } : primitive;
      }),
    );
    baked.push({ ...label, primitives });
  }
  return baked;
}

function collectItalicFontTokens(resolved: ResolvedLabel[]): FontToken[] {
  const tokens = new Set<FontToken>();
  for (const label of resolved) {
    for (const primitive of label.primitives) {
      if (primitive.kind === 'text' && primitive.italic) {
        tokens.add(primitive.fontToken);
      }
    }
  }
  return [...tokens];
}

export function collectFontTokens(resolved: ResolvedLabel[]): FontToken[] {
  const tokens = new Set<FontToken>();
  for (const label of resolved) {
    for (const primitive of label.primitives) {
      if (primitive.kind === 'text') tokens.add(primitive.fontToken);
      else if (primitive.kind === 'modules' && primitive.caption) {
        tokens.add(primitive.caption.fontToken);
      }
    }
  }
  return [...tokens];
}

const INVISIBLE_CHARACTER = /[\p{Default_Ignorable_Code_Point}\p{White_Space}]/u;

/** Whether the current face lacks a character of `text` that shows on screen. */
function dropsVisibleCharacter(doc: jsPDF, text: string): boolean {
  const metadata = (doc.getFont() as { metadata?: GlyphLookup | undefined }).metadata;
  if (!metadata?.characterToGlyph) return false;
  for (const character of text) {
    const code = character.codePointAt(0) ?? 0;
    // Mirrors drawableText: nothing past the BMP, nothing the face lacks.
    const drawable = code <= 0xffff && metadata.characterToGlyph(code) !== 0;
    if (!drawable && !INVISIBLE_CHARACTER.test(character)) return true;
  }
  return false;
}

/**
 * Whether the PDF leaves out a character of the label that the screen and
 * images draw from a fallback font, such as an emoji. The label's faces must
 * be registered on `doc`; text in a face that isn't counts as drawable.
 */
export function labelDropsCharacters(doc: jsPDF, label: ResolvedLabel): boolean {
  const selectFace = (family: string, style: PdfFontStyle): boolean => {
    if (!docHasStyle(doc, family, style)) return false;
    doc.setFont(family, style);
    return true;
  };
  for (const primitive of label.primitives) {
    // Code captions are ASCII or digits, which every face draws.
    if (primitive.kind !== 'text') continue;
    const font = getFont(primitive.fontToken);
    const italic =
      primitive.italic && docHasStyle(doc, font.pdfFamily, pdfFontStyle(primitive.weight, true));
    if (!selectFace(font.pdfFamily, pdfFontStyle(primitive.weight, italic))) continue;
    const dropped = primitive.lines.some((line) =>
      line.runs.some((run) => dropsVisibleCharacter(doc, run.text)),
    );
    if (dropped) return true;
  }
  return false;
}

let glyphProbeDoc: Promise<jsPDF> | null = null;

/**
 * Loads the faces these labels print with into a document kept for the
 * session, and returns a check for labels that would lose characters in a
 * PDF, so an export can say so before anything is downloaded.
 */
export async function pdfGlyphCheck(
  labels: readonly ResolvedLabel[],
): Promise<(label: ResolvedLabel) => boolean> {
  glyphProbeDoc ??= importChunk(() => import('jspdf')).then(
    ({ jsPDF }) => new jsPDF({ unit: 'mm', compress: true }),
  );
  let doc: jsPDF;
  try {
    doc = await glyphProbeDoc;
  } catch (error) {
    glyphProbeDoc = null;
    throw error;
  }
  await registerPdfFonts(doc, collectFontTokens([...labels]), collectItalicFontTokens([...labels]));
  return (label) => labelDropsCharacters(doc, label);
}

function orientationFor(widthMm: Mm, heightMm: Mm): PageOrientation {
  return widthMm > heightMm ? 'landscape' : 'portrait';
}

export type LabelPage = Pick<LabelPlacement, 'pageWidthMm' | 'pageHeightMm' | 'transform'>;

async function resolveForPdf(
  items: readonly SheetItem[],
  ctx: ExportContext,
): Promise<ResolvedLabel[]> {
  if (items.length === 0) throw new Error('There are no labels to export');
  return bakeLabelShadows(await bakeLabelImages(await resolveLabelsForExport(items, ctx.settings)));
}

async function openPdf(resolved: ResolvedLabel[], widthMm: Mm, heightMm: Mm): Promise<jsPDF> {
  const { jsPDF } = await importChunk(() => import('jspdf'));
  bindPdfBidiEngine(jsPDF);
  const doc = new jsPDF({
    unit: 'mm',
    format: [widthMm, heightMm],
    orientation: orientationFor(widthMm, heightMm),
    compress: true,
  });
  await registerPdfFonts(doc, collectFontTokens(resolved), collectItalicFontTokens(resolved));
  return doc;
}

/**
 * Draws a label through its page transform. The design keeps its own
 * coordinates and one cm operator turns and scales the lot, so rotated
 * primitives, clips and shadings stay exactly as they draw unplaced.
 */
export function drawLabelPage(doc: jsPDF, label: ResolvedLabel, page: LabelPage): void {
  const t = page.transform;
  if (isIdentityAffine(t)) {
    drawLabel(doc, label, 0, 0);
    return;
  }
  // The transform maps y-down mm; PDF space is y-up points on this page.
  const k = doc.internal.scaleFactor;
  const h = page.pageHeightMm;
  doc.saveGraphicsState();
  doc.setCurrentTransformationMatrix(
    doc.Matrix(t.a, -t.b, -t.c, t.d, (t.c * h + t.e) * k, (h - t.d * h - t.f) * k),
  );
  drawLabel(doc, label, 0, 0);
  doc.restoreGraphicsState();
}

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

export function exportSingleLabelsPdf(items: SheetItem[], ctx: ExportContext): Promise<Blob> {
  return exportLabelPages(items, ctx, (label) => ({
    pageWidthMm: label.widthMm,
    pageHeightMm: label.heightMm,
    transform: IDENTITY_AFFINE,
  }));
}

/** One page per label at the roll's size, for Brother QL, DYMO and thermal printers. */
export function exportLabelPrinterPdf(
  items: SheetItem[],
  stock: LabelStock,
  options: LabelPlacementOptions,
  ctx: ExportContext,
): Promise<Blob> {
  return exportLabelPages(items, ctx, (label) => placeLabel(stock, label, options));
}

export async function exportSheetPdf(
  items: SheetItem[],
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
