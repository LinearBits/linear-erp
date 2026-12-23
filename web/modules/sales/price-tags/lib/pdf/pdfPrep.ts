import type { jsPDF } from 'jspdf';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { Mm, ProjectSettings, ResolvedLabel, ResolvedPrimitive } from '../../types';
import { importChunk } from '../chunkLoad';
import { fontFaceCss, registerPdfFonts } from '../fontLoader';
import { labelFontRequests, loadFonts } from '../fontReadiness';
import { bakeAdjustedImage } from '../imageAdjust';
import { resolveLabel } from '../labelRender';
import { rasterizeSvg } from '../pngExport';
import type { SheetItem } from '../sheetItems';
import { SHADOW_RASTER_MIN_BLUR_MM, blurredShadowSvg } from '../svgExport';
import { bindPdfBidiEngine, collectFontTokens, collectItalicFontTokens } from './pdfText';

export interface ExportContext {
  settings: ProjectSettings;
}

export type PageOrientation = 'portrait' | 'landscape';

export function orientationFor(widthMm: Mm, heightMm: Mm): PageOrientation {
  return widthMm > heightMm ? 'landscape' : 'portrait';
}

/**
 * Resolves labels for export once the web fonts they draw with have loaded: the
 * first pass finds the faces and scripts in use, and the second measures and
 * fits the text with real metrics instead of a fallback's.
 */
export async function resolveLabelsForExport(
  items: readonly SheetItem[],
  settings: ProjectSettings,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<ResolvedLabel[]> {
  const resolveAll = () => items.map((item) => resolveLabel(item.data, item.product, { settings }));
  await loadFonts(labelFontRequests(resolveAll()), undefined, runtime);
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

export async function resolveForPdf(
  items: readonly SheetItem[],
  ctx: ExportContext,
): Promise<ResolvedLabel[]> {
  if (items.length === 0) throw new Error('There are no labels to export');
  return bakeLabelShadows(await bakeLabelImages(await resolveLabelsForExport(items, ctx.settings)));
}

export async function openPdf(
  resolved: ResolvedLabel[],
  widthMm: Mm,
  heightMm: Mm,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<jsPDF> {
  const { jsPDF } = await importChunk(() => import('jspdf'));
  bindPdfBidiEngine(jsPDF, runtime);
  const doc = new jsPDF({
    unit: 'mm',
    format: [widthMm, heightMm],
    orientation: orientationFor(widthMm, heightMm),
    compress: true,
  });
  await registerPdfFonts(doc, collectFontTokens(resolved), collectItalicFontTokens(resolved));
  return doc;
}
