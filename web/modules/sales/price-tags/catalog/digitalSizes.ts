import type { Mm } from '../lib/types';

/** Social artwork is authored at 300 dpi so the mm canvas maps 1:1 to pixels. */
export const DIGITAL_DPI = 300;

export interface DigitalSizeDef {
  id: string;
  name: string;
  widthPx: number;
  heightPx: number;
  widthMm: Mm;
  heightMm: Mm;
  description: string;
}

export interface DigitalFit {
  widthPx: number;
  heightPx: number;
  drawWidthPx: number;
  drawHeightPx: number;
  offsetXPx: number;
  offsetYPx: number;
  pxPerMm: number;
}

export function pxToMmAtDigitalDpi(px: number): Mm {
  return (px * 25.4) / DIGITAL_DPI;
}

const DIGITAL_SIZE_SOURCE: ReadonlyArray<{
  id: string;
  name: string;
  widthPx: number;
  heightPx: number;
  description: string;
}> = [
  {
    id: 'ig-post',
    name: 'Instagram post',
    widthPx: 1080,
    heightPx: 1080,
    description: 'Square feed post for Instagram and Facebook.',
  },
  {
    id: 'ig-story',
    name: 'Instagram story',
    widthPx: 1080,
    heightPx: 1920,
    description: 'Full-screen vertical story or reel cover.',
  },
  {
    id: 'fb-feed',
    name: 'Facebook feed',
    widthPx: 1200,
    heightPx: 628,
    description: 'Wide link image for Facebook and LinkedIn feeds.',
  },
  {
    id: 'whatsapp-status',
    name: 'WhatsApp status',
    widthPx: 1080,
    heightPx: 1920,
    description: 'Vertical status update shared with customers.',
  },
  {
    id: 'x-post',
    name: 'X / Twitter post',
    widthPx: 1200,
    heightPx: 675,
    description: '16:9 timeline image for X and Twitter.',
  },
  {
    id: 'web-banner',
    name: 'Web banner',
    widthPx: 1456,
    heightPx: 180,
    description: 'Wide strip for a shop homepage or newsletter header.',
  },
  {
    id: 'square-2048',
    name: 'Square 2048',
    widthPx: 2048,
    heightPx: 2048,
    description: 'Large square master to downsize for any channel.',
  },
];

export const DIGITAL_SIZES: readonly DigitalSizeDef[] = DIGITAL_SIZE_SOURCE.map((entry) => ({
  ...entry,
  widthMm: pxToMmAtDigitalDpi(entry.widthPx),
  heightMm: pxToMmAtDigitalDpi(entry.heightPx),
}));

export const DEFAULT_DIGITAL_SIZE_ID = 'ig-post';

export function getDigitalSize(id: string | null): DigitalSizeDef | null {
  if (!id) return null;
  return DIGITAL_SIZES.find((size) => size.id === id) ?? null;
}

function positive(value: number, fallback: number): number {
  return Number.isFinite(value) && value > 0 ? value : fallback;
}

/**
 * Contain fit: the label keeps its aspect ratio and is centred inside the
 * target pixel box, so the remaining strips are letterboxed rather than filled
 * by stretching the artwork.
 */
export function pixelSizeFor(
  size: Pick<DigitalSizeDef, 'widthPx' | 'heightPx'>,
  resolved: { widthMm: Mm; heightMm: Mm },
): DigitalFit {
  const widthPx = Math.max(1, Math.round(positive(size.widthPx, 1)));
  const heightPx = Math.max(1, Math.round(positive(size.heightPx, 1)));
  const labelWidthMm = positive(resolved.widthMm, 1);
  const labelHeightMm = positive(resolved.heightMm, 1);

  const pxPerMm = Math.min(widthPx / labelWidthMm, heightPx / labelHeightMm);
  const drawWidthPx = Math.min(widthPx, Math.max(1, Math.round(labelWidthMm * pxPerMm)));
  const drawHeightPx = Math.min(heightPx, Math.max(1, Math.round(labelHeightMm * pxPerMm)));

  return {
    widthPx,
    heightPx,
    drawWidthPx,
    drawHeightPx,
    offsetXPx: Math.round((widthPx - drawWidthPx) / 2),
    offsetYPx: Math.round((heightPx - drawHeightPx) / 2),
    pxPerMm,
  };
}
