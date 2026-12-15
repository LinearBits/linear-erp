export const MAX_IMAGE_BYTES = 600_000;
export const MAX_IMAGE_EDGE = 1_800;
/** Tighter caps for photos imported in bulk, so a catalogue of them still fits in browser storage. */
export const BULK_PHOTO_MAX_EDGE = 1_000;
export const BULK_PHOTO_MAX_BYTES = 120_000;

export interface ImportedImage {
  src: string;
  widthPx: number;
  heightPx: number;
  bytes: number;
  downscaled: boolean;
}

const ALPHA_TYPES = new Set(['image/png', 'image/webp', 'image/gif', 'image/svg+xml']);
const IMAGE_QUALITIES = [0.9, 0.8, 0.68, 0.55, 0.42];

/**
 * The next smaller size to encode an image at, never taking its longest
 * side below `minEdge`; the same size once it is there.
 */
export function nextImageSize(
  width: number,
  height: number,
  bytes: number,
  maxBytes: number,
  minEdge = 1,
): { width: number; height: number } {
  const pressure = Math.sqrt(maxBytes / Math.max(bytes, 1)) * 0.92;
  const floor = Math.min(1, minEdge / Math.max(width, height));
  const factor = Math.max(floor, Math.min(0.85, Math.max(0.35, pressure)));
  return {
    width: Math.max(1, Math.floor(width * factor + 1e-9)),
    height: Math.max(1, Math.floor(height * factor + 1e-9)),
  };
}

export function estimateDataUrlBytes(dataUrl: string): number {
  const comma = dataUrl.indexOf(',');
  if (comma < 0) return dataUrl.length;
  const header = dataUrl.slice(0, comma);
  const payload = dataUrl.slice(comma + 1);
  if (header.includes(';base64')) {
    const padding = payload.endsWith('==') ? 2 : payload.endsWith('=') ? 1 : 0;
    return Math.max(0, Math.floor((payload.length * 3) / 4) - padding);
  }
  try {
    return decodeURIComponent(payload).length;
  } catch {
    return payload.length;
  }
}

interface DecodedImage {
  source: CanvasImageSource;
  width: number;
  height: number;
  close: () => void;
}

async function decodeViaImage(file: File): Promise<DecodedImage> {
  const url = URL.createObjectURL(file);
  try {
    const image = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error('Could not read that image.'));
      el.src = url;
    });
    return {
      source: image,
      width: image.naturalWidth,
      height: image.naturalHeight,
      close: () => URL.revokeObjectURL(url),
    };
  } catch (err) {
    URL.revokeObjectURL(url);
    throw err;
  }
}

async function decodeImage(file: File): Promise<DecodedImage> {
  if (typeof createImageBitmap === 'function') {
    try {
      const bitmap = await createImageBitmap(file);
      return {
        source: bitmap,
        width: bitmap.width,
        height: bitmap.height,
        close: () => bitmap.close(),
      };
    } catch {
      return decodeViaImage(file);
    }
  }
  return decodeViaImage(file);
}

export async function importImageFile(
  file: File,
  opts?: {
    maxEdge?: number | undefined;
    maxBytes?: number | undefined;
    /**
     * The longest side the image may be shrunk to on the way to `maxBytes`;
     * an image that still does not fit there is refused.
     */
    minEdge?: number | undefined;
    /** Advice when even the smallest encoding is over `maxBytes`. */
    tooBigMessage?: string | undefined;
  },
): Promise<ImportedImage> {
  if (!file.type.startsWith('image/')) {
    throw new Error('Please choose an image file (PNG, JPG or WebP).');
  }
  const maxEdge = opts?.maxEdge ?? MAX_IMAGE_EDGE;
  const maxBytes = opts?.maxBytes ?? MAX_IMAGE_BYTES;

  const decoded = await decodeImage(file);
  try {
    if (decoded.width <= 0 || decoded.height <= 0) {
      throw new Error('Could not read that image.');
    }
    const scale = Math.min(1, maxEdge / Math.max(decoded.width, decoded.height));
    let widthPx = Math.max(1, Math.round(decoded.width * scale));
    let heightPx = Math.max(1, Math.round(decoded.height * scale));
    const preserveAlpha = ALPHA_TYPES.has(file.type);
    let downscaled = scale < 1;
    let src = '';
    let bytes = Number.POSITIVE_INFINITY;

    for (let resizePass = 0; resizePass < 10; resizePass += 1) {
      const canvas = document.createElement('canvas');
      canvas.width = widthPx;
      canvas.height = heightPx;
      const ctx = canvas.getContext('2d');
      if (ctx === null) throw new Error('Could not read that image.');

      if (!preserveAlpha) {
        ctx.fillStyle = '#ffffff';
        ctx.fillRect(0, 0, widthPx, heightPx);
      }
      ctx.drawImage(decoded.source, 0, 0, widthPx, heightPx);

      if (preserveAlpha) {
        src = canvas.toDataURL('image/png');
        bytes = estimateDataUrlBytes(src);
      } else {
        for (const quality of IMAGE_QUALITIES) {
          src = canvas.toDataURL('image/jpeg', quality);
          bytes = estimateDataUrlBytes(src);
          if (bytes <= maxBytes) break;
          downscaled = true;
        }
      }

      if (bytes <= maxBytes) break;
      const next = nextImageSize(widthPx, heightPx, bytes, maxBytes, opts?.minEdge);
      if (next.width === widthPx && next.height === heightPx) break;
      widthPx = next.width;
      heightPx = next.height;
      downscaled = true;
    }

    if (bytes > maxBytes) {
      throw new Error(
        opts?.tooBigMessage ??
          'That image could not be optimised for this project. Try a smaller JPG or WebP file.',
      );
    }

    return { src, widthPx, heightPx, bytes, downscaled };
  } finally {
    decoded.close();
  }
}
