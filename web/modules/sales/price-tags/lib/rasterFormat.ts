export type RasterFormat = 'png' | 'jpeg' | 'webp';

interface RasterFormatDef {
  id: RasterFormat;
  label: string;
  mime: string;
  extension: string;
  lossy: boolean;
  transparency: boolean;
}

export const RASTER_FORMATS: Record<RasterFormat, RasterFormatDef> = {
  png: {
    id: 'png',
    label: 'PNG',
    mime: 'image/png',
    extension: 'png',
    lossy: false,
    transparency: true,
  },
  jpeg: {
    id: 'jpeg',
    label: 'JPEG',
    mime: 'image/jpeg',
    extension: 'jpg',
    lossy: true,
    transparency: false,
  },
  webp: {
    id: 'webp',
    label: 'WebP',
    mime: 'image/webp',
    extension: 'webp',
    lossy: true,
    transparency: true,
  },
};

export const RASTER_FORMAT_ORDER: readonly RasterFormat[] = ['png', 'jpeg', 'webp'];

export const DEFAULT_RASTER_QUALITY = 0.92;
export const MIN_RASTER_QUALITY = 0.5;
export const MAX_RASTER_QUALITY = 1;

export function isRasterFormat(value: unknown): value is RasterFormat {
  return value === 'png' || value === 'jpeg' || value === 'webp';
}

export function rasterExtension(format: RasterFormat): string {
  return RASTER_FORMATS[format].extension;
}

export function rasterLabel(format: RasterFormat): string {
  return RASTER_FORMATS[format].label;
}

export function isLossyRaster(format: RasterFormat): boolean {
  return RASTER_FORMATS[format].lossy;
}

/** JPEG has no alpha channel, so a transparent export is flattened onto white. */
export function effectiveTransparent(format: RasterFormat, transparent: boolean): boolean {
  return transparent && RASTER_FORMATS[format].transparency;
}

export function clampRasterQuality(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return DEFAULT_RASTER_QUALITY;
  const clamped = Math.min(MAX_RASTER_QUALITY, Math.max(MIN_RASTER_QUALITY, value));
  return Math.round(clamped * 100) / 100;
}

export function formatRasterQuality(value: number): string {
  return `${Math.round(clampRasterQuality(value) * 100)}%`;
}

/** The format actually written: WebP falls back to PNG where it can't be encoded. */
export function usableRasterFormat(format: RasterFormat, webpSupported: boolean): RasterFormat {
  return format === 'webp' && !webpSupported ? 'png' : format;
}

interface EncodableCanvas {
  width: number;
  height: number;
  toDataURL(type?: string): string;
}

export function detectWebpEncode(createCanvas: () => EncodableCanvas | null): boolean {
  try {
    const canvas = createCanvas();
    if (!canvas) return false;
    canvas.width = 1;
    canvas.height = 1;
    const url = canvas.toDataURL('image/webp');
    return typeof url === 'string' && url.startsWith('data:image/webp');
  } catch {
    return false;
  }
}

let webpSupportMemo: boolean | null = null;

export function supportsWebpEncode(): boolean {
  if (webpSupportMemo === null)
    webpSupportMemo = detectWebpEncode(() =>
      typeof document === 'undefined' ? null : document.createElement('canvas'),
    );
  return webpSupportMemo;
}

export function canvasToBlob(
  canvas: Pick<HTMLCanvasElement, 'toBlob'>,
  format: RasterFormat,
  quality?: number,
): Promise<Blob> {
  const { mime, label } = RASTER_FORMATS[format];
  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob(
      (blob) => {
        if (!blob) reject(new Error(`${label} encoding failed`));
        else if (blob.type !== '' && blob.type !== mime)
          reject(new Error(`This browser can’t save ${label} images.`));
        else resolve(blob);
      },
      mime,
      isLossyRaster(format) ? clampRasterQuality(quality) : undefined,
    );
  });
}
