import {
  Archive,
  FileJson,
  Image as ImageIcon,
  LayoutGrid,
  PenTool,
  Printer,
  Smartphone,
  Tag,
  type LucideIcon,
} from 'lucide-react';
import { formatDecimal } from '@erp/kit/format';
import type { LabelData, SheetConfig } from '../../types';
import { DEFAULT_DIGITAL_SIZE_ID } from '../../catalog/digitalSizes';
import { getLabelSize } from '../../catalog/sizes';
import { getTemplate } from '@linearbits/label-templates';
import { slugify } from '../../lib/download';
import type { SheetItem, SheetItemsOptions } from '../../lib/sheetItems';
import {
  effectiveTransparent,
  formatRasterQuality,
  isLossyRaster,
  rasterExtension,
  rasterLabel,
  type RasterFormat,
} from '../../lib/rasterFormat';
import { describePrintOffset } from '../../lib/sheetMath';
import { MM_TO_PX } from '../../lib/units';
import { uniqueEntryName } from '../../lib/zipExport';
import { fitZoom, formatMm, plural } from '../sheet/sheetPreviewModel';

export type ExportFormat = 'sheet' | 'roll' | 'tags' | 'png' | 'social' | 'svg' | 'zip' | 'json';

/** A ZIP holds images (in the chosen raster format) or single-page PDFs. */
export type ZipItemFormat = 'image' | 'pdf';

export type BusyAction = 'download' | 'print';
export type ErrorAction = BusyAction | 'import' | 'copy' | 'share';
export type ExportPhaseKind = 'idle' | 'working' | 'done';

/**
 * Where keyboard focus goes when the dialog changes phase: onto Done once an
 * export finishes, and back onto the chosen format when "Export another"
 * swaps the success screen for the options, so focus never drops to the page.
 */
export function phaseFocusTarget(
  previous: ExportPhaseKind,
  next: ExportPhaseKind,
): 'done' | 'format' | null {
  if (next === previous) return null;
  if (next === 'done') return 'done';
  return previous === 'done' && next === 'idle' ? 'format' : null;
}

export type ExportIntent = 'print';

/** Ads open on the image export; a print request opens on a PDF instead. */
export function initialExportFormat(isAd: boolean, intent?: ExportIntent): ExportFormat {
  if (!isAd) return 'sheet';
  return intent === 'print' ? 'tags' : 'png';
}

/** A box the dialog draws a whole design into, in CSS px. */
export interface PreviewBox {
  width: number;
  height: number;
  /** Cap for small designs, so a 60 x 30 mm tag is not blown up past this. */
  max: number;
}

/** The file card thumbnail on the “File per product · ZIP” stage. */
export const ZIP_THUMB_BOX: PreviewBox = { width: 112, height: 76, max: 1.5 };

/** One design thumbnail on the “Project backup · JSON” card. */
export const PROJECT_THUMB_BOX: PreviewBox = {
  width: 84,
  height: 60,
  max: 1,
};

/**
 * Scale that draws a whole design inside a preview box. Page-sized designs
 * need far less than the sheet zoom control's 0.1 floor — an A4 portrait fits
 * a ZIP thumbnail at 0.068 — so this fit has no floor; with one, the artwork
 * overflows the box and `overflow: hidden` crops the bottom off.
 */
export function previewScale(widthMm: number, heightMm: number, box: PreviewBox): number {
  return fitZoom(widthMm * MM_TO_PX, heightMm * MM_TO_PX, box.width, box.height, box.max, 0);
}

/** Copies per product tile a print sheet; a ZIP holds one file per tag. */
export function sheetConfigForFormat(format: ExportFormat, sheet: SheetConfig): SheetConfig {
  return format === 'zip' ? { ...sheet, copiesPerProduct: 1 } : sheet;
}

/** A product's own print copies tile sheets and pages, never ZIP files. */
export function sheetItemsOptionsForFormat(format: ExportFormat): SheetItemsOptions {
  return { productCopies: format !== 'zip' };
}

interface FormatDef {
  id: ExportFormat;
  title: string;
  description: string;
  ext: string;
  noun: string;
  icon: LucideIcon;
}

export const FORMATS: Record<ExportFormat, FormatDef> = {
  sheet: {
    id: 'sheet',
    title: 'Print sheet',
    description: 'Tile tags and labels onto printer paper or label sheets.',
    ext: 'PDF',
    noun: 'Sheet PDF',
    icon: LayoutGrid,
  },
  roll: {
    id: 'roll',
    title: 'Label printer',
    description: 'One label per page for Brother QL, DYMO and thermal printers.',
    ext: 'PDF',
    noun: 'Label printer PDF',
    icon: Printer,
  },
  tags: {
    id: 'tags',
    title: 'Print-ready designs',
    description: 'One page per design at its exact trim size.',
    ext: 'PDF',
    noun: 'Print-ready PDF',
    icon: Tag,
  },
  png: {
    id: 'png',
    title: 'Image',
    description: 'A high-resolution image of one design.',
    ext: 'PNG',
    noun: 'PNG image',
    icon: ImageIcon,
  },
  social: {
    id: 'social',
    title: 'Social & web',
    description: 'Exact pixel sizes for Instagram, stories and banners.',
    ext: 'PNG',
    noun: 'Social image',
    icon: Smartphone,
  },
  svg: {
    id: 'svg',
    title: 'Vector',
    description: 'Editable artwork for design tools and print shops.',
    ext: 'SVG',
    noun: 'SVG file',
    icon: PenTool,
  },
  zip: {
    id: 'zip',
    title: 'File per product',
    description: 'An image or PDF for every tag, bundled in one archive.',
    ext: 'ZIP',
    noun: 'ZIP archive',
    icon: Archive,
  },
  json: {
    id: 'json',
    title: 'Project backup',
    description: 'Everything in this project, to restore or move devices.',
    ext: 'JSON',
    noun: 'Project file',
    icon: FileJson,
  },
};

/** The rail badge and download button name: image formats follow the raster choice. */
export function formatExt(format: ExportFormat, raster: RasterFormat): string {
  return format === 'png' || format === 'social' ? rasterLabel(raster) : FORMATS[format].ext;
}

export function formatNoun(format: ExportFormat, raster: RasterFormat): string {
  return format === 'png' ? `${rasterLabel(raster)} image` : FORMATS[format].noun;
}

export function zipEntryExtension(zipItemFormat: ZipItemFormat, raster: RasterFormat): string {
  return zipItemFormat === 'pdf' ? 'pdf' : rasterExtension(raster);
}

export const FORMAT_GROUPS: ReadonlyArray<{
  id: 'print' | 'digital' | 'data';
  title: string;
  formats: readonly ExportFormat[];
}> = [
  { id: 'print', title: 'Print', formats: ['sheet', 'roll', 'tags'] },
  { id: 'digital', title: 'Digital', formats: ['png', 'social', 'svg'] },
  { id: 'data', title: 'Data', formats: ['zip', 'json'] },
];

const FORMAT_ORDER: readonly ExportFormat[] = FORMAT_GROUPS.flatMap((group) => group.formats);

/** Formats that come out as a PDF and so can go straight to the print dialog. */
export const PRINTABLE_FORMATS: ReadonlySet<ExportFormat> = new Set(
  FORMAT_GROUPS.find((group) => group.id === 'print')?.formats,
);

/** Ads open on an image, roll-sized designs on the label printer, the rest on a sheet. */
export function defaultExportFormat(design: LabelData | null): ExportFormat {
  if (!design) return 'sheet';
  if (getTemplate(design.templateId).category === 'ads') return 'png';
  return getLabelSize(design.size.sizeId)?.labelStockId ? 'roll' : 'sheet';
}

/**
 * The format the dialog opens on: the design's own default, except that a
 * print request on an ad swaps the image export for a PDF one.
 */
export function openingExportFormat(design: LabelData | null, intent?: ExportIntent): ExportFormat {
  const format = defaultExportFormat(design);
  return format === 'png' ? initialExportFormat(true, intent) : format;
}

/** Arrow-key movement through the format rail, wrapping at both ends. */
export function nextFormat(current: ExportFormat, key: string): ExportFormat | null {
  const index = FORMAT_ORDER.indexOf(current);
  const count = FORMAT_ORDER.length;
  switch (key) {
    case 'ArrowDown':
    case 'ArrowRight':
      return FORMAT_ORDER[(index + 1) % count]!;
    case 'ArrowUp':
    case 'ArrowLeft':
      return FORMAT_ORDER[(index - 1 + count) % count]!;
    case 'Home':
      return FORMAT_ORDER[0]!;
    case 'End':
      return FORMAT_ORDER[count - 1]!;
    default:
      return null;
  }
}

export function exportFileName(input: {
  format: ExportFormat;
  projectName: string;
  stamp: string;
  digitalSizeId?: string | undefined;
  raster?: RasterFormat | undefined;
}): string {
  const base = slugify(input.projectName, 'retail-campaign');
  const { stamp } = input;
  const image = rasterExtension(input.raster ?? 'png');
  switch (input.format) {
    case 'json':
      return `${base}-project-${stamp}.json`;
    case 'sheet':
      return `${base}-sheet-${stamp}.pdf`;
    case 'roll':
      return `${base}-labels-${stamp}.pdf`;
    case 'tags':
      return `${base}-designs-${stamp}.pdf`;
    case 'zip':
      return `${base}-tags-${stamp}.zip`;
    case 'png':
      return `${base}-design-${stamp}.${image}`;
    case 'social':
      return `${base}-${input.digitalSizeId ?? DEFAULT_DIGITAL_SIZE_ID}-${stamp}.${image}`;
    case 'svg':
      return `${base}-design-${stamp}.svg`;
  }
}

export function alignmentFileName(projectName: string, stamp: string): string {
  return `${slugify(projectName, 'retail-campaign')}-alignment-test-${stamp}.pdf`;
}

/** The bound product's name as a file name, or "" when it can't name one. */
function productEntryBase(item: SheetItem): string {
  return slugify(item.product?.name ?? '', '');
}

/** Entry names inside the ZIP: the bound product's name, else the design's. */
export function zipEntryNames(items: readonly SheetItem[], ext: string): string[] {
  const taken = new Set<string>();
  return items.map((item) =>
    uniqueEntryName(taken, productEntryBase(item) || slugify(item.data.name, 'design'), ext),
  );
}

/** How many ZIP entries fall back to the design's name. */
export function designNamedEntryCount(items: readonly SheetItem[]): number {
  return items.filter((item) => productEntryBase(item) === '').length;
}

/** The ZIP note for entries named after their design, or null for none. */
export function designNamedNotice(count: number): {
  title: string;
  detail: string;
} | null {
  if (count <= 0) return null;
  return count === 1
    ? {
        title: '1 file is named after its design',
        detail: 'Its design has no named product bound, so the design name is used instead.',
      }
    : {
        title: `${plural(count, 'file', 'files')} are named after their designs`,
        detail: 'Their designs have no named product bound, so the design names are used instead.',
      };
}

/**
 * The note for designs whose PDF would lose characters its fonts lack, or
 * null for none.
 */
export function droppedCharactersNotice(designCount: number): {
  title: string;
  detail: string;
} | null {
  if (designCount <= 0) return null;
  const subject = plural(designCount, 'design has', 'designs have');
  return {
    title: `${subject} characters PDF fonts can’t print`,
    detail:
      'They’re left out of the PDF — usually emoji or symbols. Remove them, or export an image, which keeps them.',
  };
}

/** Image and social exports can also be copied to the clipboard as a PNG. */
export function copiesAsImage(format: ExportFormat): boolean {
  return format === 'png' || format === 'social';
}

/** The share-sheet title: one design is named after its product, a batch after the project. */
export function shareTitle(input: {
  format: ExportFormat;
  projectName: string;
  designName?: string | null | undefined;
  productName?: string | null | undefined;
}): string {
  const single = input.format === 'png' || input.format === 'social' || input.format === 'svg';
  const title = joinDistinct(
    single ? [input.productName || input.designName, input.projectName] : [input.projectName],
  );
  return title || 'Retail campaign';
}

/** Joins caption parts, skipping blanks and repeats (a batch names designs after products). */
export function joinDistinct(parts: ReadonlyArray<string | null | undefined>): string {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of parts) {
    const text = part?.trim();
    if (!text || seen.has(text.toLowerCase())) continue;
    seen.add(text.toLowerCase());
    out.push(text);
  }
  return out.join(' · ');
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb < 10 ? formatDecimal(kb, 1) : Math.round(kb)} KB`;
  const mb = kb / 1024;
  return `${mb < 10 ? formatDecimal(mb, 1) : Math.round(mb)} MB`;
}

export function describeExportError(
  message: string,
  action: ErrorAction,
): { title: string; detail: string; hint: string } {
  const detail = message.trim() || 'Something went wrong.';
  if (action === 'copy')
    return {
      title: 'The image wasn’t copied',
      detail,
      hint: /secure|https/i.test(detail)
        ? 'Open the studio over https, or download the image instead.'
        : 'You can download the image instead.',
    };
  if (action === 'share')
    return {
      title: 'Sharing didn’t work',
      detail,
      hint: 'Download the file and share it from your downloads instead.',
    };
  const title =
    action === 'print'
      ? 'Printing didn’t start'
      : action === 'import'
        ? 'That file couldn’t be imported'
        : 'Export didn’t finish';
  let hint =
    'Nothing was downloaded. Try again — if it keeps failing, export fewer designs at once.';
  if (action === 'import') hint = 'Choose a .json project file saved from PriceTag Studio.';
  else if (/couldn[’']t load part of/i.test(detail))
    hint = 'Reload the page, then try the export again.';
  else if (/megapixels|too large for an image export|ran out of room/i.test(detail))
    hint =
      'Lower the resolution above, or export a PDF — a PDF prints at full size whatever the resolution.';
  else if (/stopped the export/i.test(detail))
    hint = 'Fix or remove that design, or keep the tags that were rendered before it.';
  else if (/couldn[’']t load the font/i.test(detail))
    hint = 'Nothing was downloaded. Try the export again when you are back online.';
  else if (/^png encoding failed/i.test(detail))
    // PNG is already the safe format; a canvas too big to encode is the cause.
    hint =
      'The image may be too large for this browser. Choose a lower resolution, or export a PDF instead.';
  else if (/can[’']t save|encoding failed/i.test(detail))
    hint = 'Choose PNG under File type — every browser can save it.';
  else if (/pop-?up|blocked the print window/i.test(detail))
    hint =
      'Allow pop-ups for this site from the address bar, then try again — or download the PDF and print it from your PDF viewer.';
  else if (/timed out|closed before|did not load/i.test(detail))
    hint =
      'Big sheets take longer to open. Try again, or download the PDF and print it from your PDF viewer.';
  else if (/no (labels|designs|files)/i.test(detail))
    hint = 'Add a design to the canvas, or change “Which designs” to include some.';
  else if (/font/i.test(detail))
    hint = 'A font couldn’t load. Check your connection and try again.';
  else if (/image|render|canvas|png/i.test(detail))
    hint =
      'A photo couldn’t be drawn. Try a lower resolution, re-upload the photo, or export a PDF instead.';
  return { title, detail, hint };
}

export interface ExportSpecRow {
  label: string;
  value: string;
}

export interface ExportSpecInput {
  format: ExportFormat;
  /** Tags to print, copies included. */
  itemCount: number;
  /** Distinct designs before copies repeat them; defaults to itemCount. */
  designCount?: number | undefined;
  labelSize: { widthMm: number; heightMm: number } | null;
  mixedSizes: boolean;
  sheet: {
    pageName: string;
    orientation: string;
    widthMm: number;
    heightMm: number;
    columns: number;
    rows: number;
    perPage: number;
    pageCount: number;
    /** False when the designs don't fit the page, so there is no layout yet. */
    fits?: boolean | undefined;
    startSlot?: number | undefined;
    printOffsetMm?: { x: number; y: number } | undefined;
  } | null;
  labelPrinter: {
    printer: string;
    roll: string;
    page: string;
    placement: string;
  } | null;
  pixels: { width: number; height: number } | null;
  art: { width: number; height: number } | null;
  dpi: number;
  zipItemFormat: ZipItemFormat;
  /** Image formats, ZIP images: defaults to PNG. */
  raster?: RasterFormat | undefined;
  quality?: number | undefined;
  transparent: boolean;
  project: { designs: number; products: number };
  /** Sheet default copies, and how many products in scope set their own. */
  copies?: { perDesign: number; productsWithCopies: number } | null | undefined;
}

/** `total` adds the label count where no other fact gives it. */
function copiesRow(input: ExportSpecInput, total = false): ExportSpecRow[] {
  const copies = input.copies;
  if (!copies || (copies.perDesign <= 1 && copies.productsWithCopies === 0)) return [];
  const value =
    copies.productsWithCopies === 0
      ? `${copies.perDesign} of each design`
      : `${plural(copies.productsWithCopies, 'product sets its own', 'products set their own')} · default ${copies.perDesign}`;
  return [
    {
      label: 'Copies',
      value: total ? `${value} · ${plural(input.itemCount, 'label', 'labels')}` : value,
    },
  ];
}

function alignmentRows(sheet: ExportSpecInput['sheet']): ExportSpecRow[] {
  if (!sheet) return [];
  const rows: ExportSpecRow[] = [];
  const startSlot = sheet.startSlot ?? 0;
  if (startSlot > 0 && sheet.fits !== false)
    rows.push({
      label: 'Starts at',
      value: `Label ${startSlot + 1} of ${sheet.perPage}`,
    });
  const nudge = sheet.printOffsetMm ? describePrintOffset(sheet.printOffsetMm) : null;
  if (nudge) rows.push({ label: 'Printer nudge', value: nudge });
  return rows;
}

/**
 * The line under a finished export: the facts that matter for its format,
 * each worded so it reads without the label it has in the facts.
 */
export function exportSuccessDetail(input: ExportSpecInput): string {
  const rows = exportSpecRows(input);
  const fact = (label: string) => rows.find((row) => row.label === label)?.value;
  const line = (...parts: Array<string | undefined>) =>
    parts.filter((part): part is string => Boolean(part) && part !== '—').join(' · ');
  switch (input.format) {
    case 'sheet':
      return line(fact('Pages'), fact('Paper'));
    case 'roll':
      return line(fact('Labels'), fact('Printer'));
    case 'tags':
      return line(fact('Pages'), fact('Trim size'));
    case 'png':
      return line(fact('Pixels'), fact('Resolution'));
    case 'social':
      return line(fact('Canvas'), input.art ? 'Artwork centred' : undefined);
    case 'svg':
      return line(fact('Size'), 'Fonts embedded');
    case 'zip':
      return line(
        fact('Files')?.replace(/^1 ZIP · /, ''),
        input.zipItemFormat === 'pdf' ? 'One page each at trim size' : fact('Each file'),
      );
    case 'json':
      return line(fact('Contains'), 'Sheet setup and settings included');
  }
}

/** The facts shown before export: what file, how many pages, what size. */
export function exportSpecRows(input: ExportSpecInput): ExportSpecRow[] {
  const size = input.labelSize
    ? `${formatMm(input.labelSize.widthMm)} × ${formatMm(input.labelSize.heightMm)} mm`
    : '—';
  const px = (value: { width: number; height: number } | null) =>
    value ? `${value.width} × ${value.height} px` : '—';
  const raster = input.raster ?? 'png';
  const imageLabel = rasterLabel(raster);
  const background =
    raster === 'jpeg'
      ? 'Design fill on white'
      : effectiveTransparent(raster, input.transparent)
        ? 'Transparent'
        : 'Design fill';
  const quality = {
    label: 'Quality',
    value: isLossyRaster(raster) ? formatRasterQuality(input.quality ?? Number.NaN) : 'Lossless',
  };

  switch (input.format) {
    case 'sheet': {
      const sheet = input.sheet;
      const laidOut = sheet !== null && sheet.fits !== false;
      return [
        { label: 'Files', value: '1 PDF' },
        {
          label: 'Pages',
          value: laidOut ? plural(sheet.pageCount, 'page', 'pages') : '—',
        },
        {
          label: 'Paper',
          value: sheet
            ? `${sheet.pageName} ${sheet.orientation} · ${formatMm(sheet.widthMm)} × ${formatMm(sheet.heightMm)} mm`
            : '—',
        },
        {
          label: 'Layout',
          value: laidOut
            ? `${sheet.columns} × ${sheet.rows} · ${sheet.perPage} per page`
            : sheet
              ? 'Doesn’t fit the page'
              : '—',
        },
        {
          label: 'Designs',
          value: `${plural(input.designCount ?? input.itemCount, 'design', 'designs')} · ${input.mixedSizes ? 'mixed sizes' : size}`,
        },
        ...copiesRow(input, true),
        ...alignmentRows(sheet),
      ];
    }
    case 'roll': {
      const printer = input.labelPrinter;
      return [
        { label: 'Files', value: '1 PDF' },
        { label: 'Labels', value: plural(input.itemCount, 'label', 'labels') },
        ...copiesRow(input),
        { label: 'Printer', value: printer?.printer ?? '—' },
        { label: 'Roll', value: printer?.roll ?? '—' },
        { label: 'Page size', value: printer?.page ?? '—' },
        { label: 'Placement', value: printer?.placement ?? '—' },
      ];
    }
    case 'tags':
      return [
        { label: 'Files', value: '1 PDF' },
        { label: 'Pages', value: plural(input.itemCount, 'page', 'pages') },
        {
          label: 'Trim size',
          value: input.mixedSizes ? 'Each design’s own size' : size,
        },
        ...copiesRow(input),
      ];
    case 'png':
      return [
        { label: 'Files', value: `1 ${imageLabel}` },
        { label: 'Pixels', value: px(input.pixels) },
        { label: 'Resolution', value: `${input.dpi} dpi` },
        { label: 'Print size', value: size },
        quality,
        { label: 'Background', value: background },
      ];
    case 'social':
      return [
        { label: 'Files', value: `1 ${imageLabel}` },
        { label: 'Canvas', value: px(input.pixels) },
        {
          label: 'Artwork',
          value: input.art ? `${px(input.art)}, centred` : '—',
        },
        quality,
        { label: 'Background', value: background },
      ];
    case 'svg':
      return [
        { label: 'Files', value: '1 SVG' },
        { label: 'Size', value: size },
        { label: 'Fonts', value: 'Embedded' },
      ];
    case 'zip': {
      const inner = input.zipItemFormat === 'pdf' ? 'PDF' : imageLabel;
      return [
        {
          label: 'Files',
          value: `1 ZIP · ${plural(input.itemCount, inner, `${inner}s`)} inside`,
        },
        {
          label: 'Each file',
          value:
            input.zipItemFormat === 'pdf'
              ? 'One page at trim size'
              : input.mixedSizes
                ? `Varies · ${input.dpi} dpi`
                : `${px(input.pixels)} · ${input.dpi} dpi`,
        },
        { label: 'Named after', value: 'Product, else design' },
        ...(input.zipItemFormat === 'pdf'
          ? []
          : [quality, { label: 'Background', value: background }]),
      ];
    }
    case 'json':
      return [
        { label: 'Files', value: '1 JSON' },
        {
          label: 'Contains',
          value: `${plural(input.project.designs, 'design', 'designs')} · ${plural(input.project.products, 'product', 'products')}`,
        },
        { label: 'Also', value: 'Sheet setup and settings' },
      ];
  }
}
