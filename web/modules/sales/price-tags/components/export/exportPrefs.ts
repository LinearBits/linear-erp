import { DEFAULT_DIGITAL_SIZE_ID, getDigitalSize } from '../../catalog/digitalSizes';
import {
  DEFAULT_RASTER_QUALITY,
  clampRasterQuality,
  isRasterFormat,
  type RasterFormat,
} from '../../lib/rasterFormat';
import { STORAGE_PREFIX, readJson, writeJson } from '../../lib/storage';
import type { ZipItemFormat } from './exportDialogModel';

/** Image export choices, remembered per device rather than per project. */
export interface ExportPrefs {
  dpi: number;
  transparent: boolean;
  digitalSizeId: string;
  zipItemFormat: ZipItemFormat;
  raster: RasterFormat;
  quality: number;
}

export const EXPORT_PREFS_KEY = `${STORAGE_PREFIX}.export-prefs:v1`;

export const EXPORT_DPI_OPTIONS: ReadonlyArray<{
  value: number;
  label: string;
  hint: string;
}> = [
  { value: 150, label: '150 dpi', hint: 'Screens' },
  { value: 300, label: '300 dpi', hint: 'Print' },
  { value: 600, label: '600 dpi', hint: 'Large print' },
];

export const DEFAULT_EXPORT_PREFS: ExportPrefs = {
  dpi: 300,
  transparent: false,
  digitalSizeId: DEFAULT_DIGITAL_SIZE_ID,
  zipItemFormat: 'image',
  raster: 'png',
  quality: DEFAULT_RASTER_QUALITY,
};

export function normalizeExportPrefs(raw: unknown): ExportPrefs {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw))
    return { ...DEFAULT_EXPORT_PREFS };
  const value = raw as Record<string, unknown>;
  return {
    dpi:
      typeof value.dpi === 'number' &&
      EXPORT_DPI_OPTIONS.some((option) => option.value === value.dpi)
        ? value.dpi
        : DEFAULT_EXPORT_PREFS.dpi,
    transparent:
      typeof value.transparent === 'boolean' ? value.transparent : DEFAULT_EXPORT_PREFS.transparent,
    digitalSizeId:
      typeof value.digitalSizeId === 'string' && getDigitalSize(value.digitalSizeId)
        ? value.digitalSizeId
        : DEFAULT_EXPORT_PREFS.digitalSizeId,
    zipItemFormat:
      value.zipItemFormat === 'pdf' || value.zipItemFormat === 'image'
        ? value.zipItemFormat
        : DEFAULT_EXPORT_PREFS.zipItemFormat,
    raster: isRasterFormat(value.raster) ? value.raster : DEFAULT_EXPORT_PREFS.raster,
    quality: clampRasterQuality(value.quality),
  };
}

export function mergeExportPrefs(prefs: ExportPrefs, patch: Partial<ExportPrefs>): ExportPrefs {
  return normalizeExportPrefs({ ...prefs, ...patch });
}

export function readExportPrefs(): ExportPrefs {
  return readJson(EXPORT_PREFS_KEY, normalizeExportPrefs);
}

export function writeExportPrefs(prefs: ExportPrefs): boolean {
  return writeJson(EXPORT_PREFS_KEY, normalizeExportPrefs(prefs));
}
