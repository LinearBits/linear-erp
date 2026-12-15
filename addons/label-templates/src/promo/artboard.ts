import type { Frame, Gradient, LabelBackground } from '../model.js';
import type { TemplateDefaults, TemplateSizeContext, TemplateTheme } from '../types.js';
import { TEMPLATE_PT_PER_MM } from '../elements.js';

export type Pt = { x: number; y: number };

export interface Ink {
  color: string;
  /** Width in reference px. */
  px: number;
}

export interface HardShadow {
  dx?: number | undefined;
  dy?: number | undefined;
  blur?: number | undefined;
  color: string;
}

export type Box = readonly [
  x: number,
  y: number,
  w: number,
  h: number,
  rotationDeg?: number | undefined,
];

export interface Pin {
  cx: number;
  cy: number;
  w: number;
  h: number;
  /** Clockwise degrees about the centre. */
  rotationDeg?: number | undefined;
}

export type Place = Box | Pin | Frame;

export interface Artboard {
  readonly size: TemplateSizeContext;
  readonly refW: number;
  readonly refH: number;
  /** Millimetres per reference px along x. */
  readonly sx: number;
  /** Millimetres per reference px along y. */
  readonly sy: number;
  /** Millimetres per reference px for type, strokes, radii and shadows. */
  readonly px: number;
  /** Maps a reference-px box to a label frame clipped inside the label. */
  frame(x: number, y: number, w: number, h: number, rotationDeg?: number): Frame;
  /** A Box or Pin (reference px) or a Frame (mm), clipped inside the label. */
  place(place: Place): Frame;
  /** Point size for type whose em is `refPx` tall on the reference artboard. */
  fontPt(refPx: number): number;
  /** Reference px to mm at the type scale. */
  mm(refPx: number): number;
}

export const EDGE_EPSILON_MM = 1e-9;

export const finite = (value: number, fallback = 0): number => (Number.isFinite(value) ? value : fallback);

export function clamp(value: number, min: number, max: number): number {
  if (value < min) return min;
  if (value > max) return max;
  return value;
}

export function toVertices(points: readonly Pt[], w: number, h: number): Pt[] {
  return points.map((point) => ({
    x: w > 0 ? clamp(point.x / w, 0, 1) : 0,
    y: h > 0 ? clamp(point.y / h, 0, 1) : 0,
  }));
}

export function shadowMm(ab: Artboard, shadow: HardShadow) {
  return {
    dxMm: ab.mm(shadow.dx ?? 0),
    dyMm: ab.mm(shadow.dy ?? 0),
    blurMm: ab.mm(shadow.blur ?? 0),
    color: shadow.color,
  };
}

export function clampFrame(frame: Frame, size: TemplateSizeContext): Frame {
  const width = Math.max(0, finite(size.widthMm));
  const height = Math.max(0, finite(size.heightMm));
  const x1 = clamp(finite(frame.xMm), 0, width);
  const y1 = clamp(finite(frame.yMm), 0, height);
  const x2 = clamp(finite(frame.xMm) + Math.max(0, finite(frame.wMm)), 0, width);
  const y2 = clamp(finite(frame.yMm) + Math.max(0, finite(frame.hMm)), 0, height);
  let wMm = Math.max(0, x2 - x1);
  let hMm = Math.max(0, y2 - y1);
  if (x1 + wMm > width) wMm = Math.max(0, width - x1 - EDGE_EPSILON_MM);
  if (y1 + hMm > height) hMm = Math.max(0, height - y1 - EDGE_EPSILON_MM);
  const rotationDeg = finite(frame.rotationDeg ?? 0);
  return {
    xMm: x1,
    yMm: y1,
    wMm,
    hMm,
    ...(rotationDeg ? { rotationDeg } : {}),
  };
}

export function isBox(place: Place): place is Box {
  return Array.isArray(place);
}

export function isPin(place: Place): place is Pin {
  return !isBox(place) && 'cx' in place;
}

export function withRotation(frame: Frame, rotationDeg: number | undefined): Frame {
  return rotationDeg ? { ...frame, rotationDeg } : frame;
}

export function unclippedFrame(ab: Artboard, place: Place): Frame {
  if (isBox(place)) {
    const [x, y, w, h, rotationDeg] = place;
    return withRotation(
      { xMm: x * ab.sx, yMm: y * ab.sy, wMm: w * ab.sx, hMm: h * ab.sy },
      rotationDeg,
    );
  }
  if (isPin(place)) {
    const wMm = place.w * ab.px;
    const hMm = place.h * ab.px;
    return withRotation(
      {
        xMm: place.cx * ab.sx - wMm / 2,
        yMm: place.cy * ab.sy - hMm / 2,
        wMm,
        hMm,
      },
      place.rotationDeg,
    );
  }
  return place;
}

export function artboard(size: TemplateSizeContext, refW: number, refH: number): Artboard {
  const sx = size.widthMm / refW;
  const sy = size.heightMm / refH;
  const px = Math.min(sx, sy);
  const board: Artboard = {
    size,
    refW,
    refH,
    sx,
    sy,
    px,
    frame: (x, y, w, h, rotationDeg) => board.place([x, y, w, h, rotationDeg]),
    place: (place) => clampFrame(unclippedFrame(board, place), size),
    fontPt: (refPx) => refPx * px * TEMPLATE_PT_PER_MM,
    mm: (refPx) => refPx * px,
  };
  return board;
}

export function gradient(from: string, to: string, angleDeg = 90): Gradient {
  return { from, to, angleDeg };
}

export function backdrop(paint: string | Gradient): LabelBackground {
  return typeof paint === 'string' ? { fill: paint } : { fill: paint.from, gradient: { ...paint } };
}

export function theme(
  id: string,
  name: string,
  colors: Omit<TemplateTheme, 'id' | 'name'>,
): TemplateTheme {
  return { id, name, ...colors };
}

export function hexMix(from: string, to: string, t: number): string {
  const channel = (hex: string, i: number) => parseInt(hex.slice(1 + i * 2, 3 + i * 2), 16);
  return `#${[0, 1, 2]
    .map((i) =>
      Math.round(channel(from, i) + (channel(to, i) - channel(from, i)) * t)
        .toString(16)
        .padStart(2, '0'),
    )
    .join('')}`;
}

export function palette<P>(entries: Readonly<Record<string, P>>): (theme: TemplateTheme) => P {
  const first = Object.values(entries)[0];
  return (t) => entries[t.id] ?? first!;
}

export const BASMATI_RICE_DEFAULTS: TemplateDefaults = {
  locale: 'ar-EG',
  currency: 'EGP',
  product: {
    name: 'Basmati rice',
    nameAr: 'الأرز البسمتي',
    price: 6000,
    oldPrice: 10000,
    packQty: 1,
    unit: 'kg',
    brand: 'عطارة النور',
    category: 'أرز',
    note: 'خصم على الأرز البسمتي',
    validUntil: 'نهاية الأسبوع',
  },
};

export const SPICE_BOX_DEFAULTS: TemplateDefaults = {
  locale: 'ar-EG',
  currency: 'EGP',
  product: {
    name: 'Al Nour spice box',
    nameAr: 'علبة بهارات عطارة النور',
    price: 15000,
    oldPrice: 30000,
    unit: 'pack',
    brand: 'عطارة النور',
    category: 'بهارات',
    note: 'تسوق الآن',
    validUntil: 'نفاد الكمية',
  },
};
