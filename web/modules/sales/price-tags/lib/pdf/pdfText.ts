import type { jsPDF, TextOptionsLight } from 'jspdf';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type {
  FontToken,
  Mm,
  ResolvedLabel,
  ResolvedModulesPrimitive,
  ResolvedTextPrimitive,
  TextRun,
} from '../../types';
import { shapeCairoForPdf, type PdfShapedText } from '../arabicPdfShaping';
import { importChunk } from '../chunkLoad';
import { pdfFontStyle, registerPdfFonts, type PdfFontStyle } from '../fontLoader';
import { containsArabic, getFont } from '../fonts';
import { setPdfGlyphText } from '../pdfToUnicode';
import { visualRuns } from '../runOrder';
import {
  baselineInLineBox,
  CAPTION_LINE_HEIGHT,
  CAPTION_TRACKING_EM,
  DECORATION_THICKNESS_EM,
  textBaselines,
} from '../textLayout';
import { defaultMeasurer, type MeasureSpec, type TextMeasurer } from '../textMeasure';
import { ptToMm } from '../units';
import {
  colorAlpha,
  colorRgb,
  drawFrameRect,
  drawShadowImage,
  resetDash,
  TEXT_FALLBACK,
  withAlpha,
  type Rgb,
  type ShadowBaked,
} from './pdfGraphics';

interface RunMetrics {
  run: TextRun;
  rtl: boolean;
  shaped: PdfShapedText;
  /** Pair kerning in ems after each character but the last; null when none. */
  kerns: number[] | null;
  widthMm: Mm;
}

type PairKerning = NonNullable<TextMeasurer['kerningEm']>;
type BidiEngineClass = new (options: TextOptionsLight) => {
  doBidiReorder(text: string, visualToLogical: number[]): string;
};
interface PdfTextState {
  boundKerning: PairKerning | null | undefined;
  bidiEngineClass: BidiEngineClass | null;
  glyphProbeDoc: Promise<jsPDF> | null;
}
const PDF_TEXT_TOKEN = createRuntimeToken<PdfTextState>('erp:price-tags:pdf-text');
const getPdfTextState = (runtime: AppRuntime): PdfTextState =>
  runtime.get(PDF_TEXT_TOKEN, () => ({
    boundKerning: undefined,
    bidiEngineClass: null,
    glyphProbeDoc: null,
  }));

/** Tests bind a table; null sets text unkerned; undefined uses the screen's measurer. */
export function bindPdfKerning(
  kerning: PairKerning | null | undefined,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  if (runtime) getPdfTextState(runtime).boundKerning = kerning;
}

function pdfKerning(runtime: AppRuntime = currentAppRuntime()): PairKerning | null {
  const bound = getPdfTextState(runtime).boundKerning;
  if (bound !== undefined) return bound;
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

/**
 * jsPDF keeps its bidi engine on the class, out of a document's reach. Marks
 * lifted out of shaped Arabic need it to find where their base glyph lands.
 */
export function bindPdfBidiEngine(
  jsPDFClass: unknown,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const engine =
    (jsPDFClass as { __bidiEngine__?: BidiEngineClass | undefined }).__bidiEngine__ ?? null;
  if (runtime) getPdfTextState(runtime).bidiEngineClass = engine;
}

function bidiEngineFor(
  doc: jsPDF,
  runtime: AppRuntime = currentAppRuntime(),
): BidiEngineClass | null {
  if (runtime) {
    const bound = getPdfTextState(runtime).bidiEngineClass;
    if (bound) return bound;
  }
  return (
    (doc.constructor as { __bidiEngine__?: BidiEngineClass | undefined }).__bidiEngine__ ?? null
  );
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
  runtime: AppRuntime = currentAppRuntime(),
): void {
  if (shaped.marks.length === 0) return;
  const visualToLogical: number[] = [];
  const BidiEngineCtor = bidiEngineFor(doc, runtime);
  const visual = BidiEngineCtor
    ? new BidiEngineCtor(options).doBidiReorder(shaped.text, visualToLogical)
    : shaped.text;
  if (!BidiEngineCtor) {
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

export function drawTextPrimitive(
  doc: jsPDF,
  p: ResolvedTextPrimitive & ShadowBaked,
  ox: Mm,
  oy: Mm,
  runtime: AppRuntime = currentAppRuntime(),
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
  const kerning = pdfKerning(runtime);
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
          drawPdfMarks(
            doc,
            shaped,
            strokeOptions,
            x + offsetX,
            y + offsetY,
            ptToMm(sizePt),
            runtime,
          );
        }
        drawKernedText(doc, shaped.text, x + offsetX, y + offsetY, options, kerns);
        drawPdfMarks(doc, shaped, options, x + offsetX, y + offsetY, ptToMm(sizePt), runtime);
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

export function drawModulesPrimitive(
  doc: jsPDF,
  p: ResolvedModulesPrimitive,
  ox: Mm,
  oy: Mm,
  runtime: AppRuntime = currentAppRuntime(),
): void {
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
      pdfKerning(runtime),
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

export function collectItalicFontTokens(resolved: ResolvedLabel[]): FontToken[] {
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

/** Loads the faces these labels print with and returns a dropped-character check. */
export async function pdfGlyphCheck(
  labels: readonly ResolvedLabel[],
  runtime: AppRuntime = currentAppRuntime(),
): Promise<(label: ResolvedLabel) => boolean> {
  const createDoc = () =>
    importChunk(() => import('jspdf')).then(
      ({ jsPDF }) => new jsPDF({ unit: 'mm', compress: true }),
    );
  const state = getPdfTextState(runtime);
  const pending = state ? (state.glyphProbeDoc ??= createDoc()) : createDoc();
  const doc = await pending.catch((error) => {
    if (state) state.glyphProbeDoc = null;
    throw error;
  });
  await registerPdfFonts(doc, collectFontTokens([...labels]), collectItalicFontTokens([...labels]));
  return (label) => labelDropsCharacters(doc, label);
}
