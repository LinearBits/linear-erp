import {
  ArchiveIcon,
  FileJsonIcon,
  ImageIcon,
  LayoutGridIcon,
  PenToolIcon,
  PrinterIcon,
  SmartphoneIcon,
  TagIcon,
  type LucideIcon,
} from 'lucide-react';
import type { LabelData } from '../../lib/types';
import { getLabelSize } from '../../catalog/sizes';
import { getTemplate } from '@linearbits/label-templates';
import { rasterExtension, rasterLabel, type RasterFormat } from '../../lib/rasterFormat';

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
    icon: LayoutGridIcon,
  },
  roll: {
    id: 'roll',
    title: 'Label printer',
    description: 'One label per page for Brother QL, DYMO and thermal printers.',
    ext: 'PDF',
    noun: 'Label printer PDF',
    icon: PrinterIcon,
  },
  tags: {
    id: 'tags',
    title: 'Print-ready designs',
    description: 'One page per design at its exact trim size.',
    ext: 'PDF',
    noun: 'Print-ready PDF',
    icon: TagIcon,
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
    icon: SmartphoneIcon,
  },
  svg: {
    id: 'svg',
    title: 'Vector',
    description: 'Editable artwork for design tools and print shops.',
    ext: 'SVG',
    noun: 'SVG file',
    icon: PenToolIcon,
  },
  zip: {
    id: 'zip',
    title: 'File per product',
    description: 'An image or PDF for every tag, bundled in one archive.',
    ext: 'ZIP',
    noun: 'ZIP archive',
    icon: ArchiveIcon,
  },
  json: {
    id: 'json',
    title: 'Project backup',
    description: 'Everything in this project, to restore or move devices.',
    ext: 'JSON',
    noun: 'Project file',
    icon: FileJsonIcon,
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

/** Image and social exports can also be copied to the clipboard as a PNG. */
export function copiesAsImage(format: ExportFormat): boolean {
  return format === 'png' || format === 'social';
}
