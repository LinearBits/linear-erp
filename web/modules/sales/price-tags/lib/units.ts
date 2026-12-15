import type { PageSizeId } from '../types';

/** CSS reference pixel: 96 dpi. */
export const MM_TO_PX = 3.7795275590551185;
export const PX_TO_MM = 1 / MM_TO_PX;
export const PT_TO_MM = 25.4 / 72;

export function mmToPx(mm: number, zoom = 1): number {
  return mm * MM_TO_PX * zoom;
}

export function pxToMm(px: number, zoom = 1): number {
  return (px / zoom) * PX_TO_MM;
}

export function ptToMm(pt: number): number {
  return pt * PT_TO_MM;
}

export function mmToPxAtDpi(mm: number, dpi: number): number {
  return mm * (dpi / 25.4);
}

export function roundMm(mm: number, step = 0.1): number {
  if (!Number.isFinite(mm)) return 0;
  if (!Number.isFinite(step) || step <= 0) return Number(mm.toFixed(4));
  return Number((Math.round(mm / step) * step).toFixed(4));
}

/** Millimetres for display: at most one decimal, no trailing zero. */
export function formatMm(value: number): string {
  return String(Number(value.toFixed(1)));
}

export interface PageSizeDef {
  id: PageSizeId;
  name: string;
  widthMm: number;
  heightMm: number;
}

export const PAGE_SIZES: Record<PageSizeId, PageSizeDef> = {
  A3: { id: 'A3', name: 'A3', widthMm: 297, heightMm: 420 },
  A4: { id: 'A4', name: 'A4', widthMm: 210, heightMm: 297 },
  A5: { id: 'A5', name: 'A5', widthMm: 148, heightMm: 210 },
  A6: { id: 'A6', name: 'A6', widthMm: 105, heightMm: 148 },
  LETTER: { id: 'LETTER', name: 'US Letter', widthMm: 215.9, heightMm: 279.4 },
  LEGAL: { id: 'LEGAL', name: 'US Legal', widthMm: 215.9, heightMm: 355.6 },
  CUSTOM: { id: 'CUSTOM', name: 'Custom', widthMm: 210, heightMm: 297 },
};

export const PAGE_SIZE_OPTIONS: readonly PageSizeId[] = [
  'A4',
  'A3',
  'A5',
  'A6',
  'LETTER',
  'LEGAL',
  'CUSTOM',
];

export interface PageSizeConfig {
  pageSizeId: PageSizeId;
  customPageWidthMm?: number | undefined;
  customPageHeightMm?: number | undefined;
  orientation: 'portrait' | 'landscape';
}

export function resolvePageSize(config: PageSizeConfig): {
  widthMm: number;
  heightMm: number;
} {
  const base = PAGE_SIZES[config.pageSizeId] ?? PAGE_SIZES.A4;
  let widthMm = base.widthMm;
  let heightMm = base.heightMm;

  if (config.pageSizeId === 'CUSTOM') {
    const customW = config.customPageWidthMm;
    const customH = config.customPageHeightMm;
    if (typeof customW === 'number' && Number.isFinite(customW) && customW > 0) widthMm = customW;
    if (typeof customH === 'number' && Number.isFinite(customH) && customH > 0) heightMm = customH;
  }

  if (config.orientation === 'landscape') {
    return { widthMm: heightMm, heightMm: widthMm };
  }
  return { widthMm, heightMm };
}
