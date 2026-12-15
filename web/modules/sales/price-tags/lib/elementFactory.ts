import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from '@linearbits/label-templates';
import type { ElementType, Frame, LabelElement, Mm, ShapeKind } from '../types';

export { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE };

let counter = 0;

export function makeId(prefix = 'el'): string {
  counter += 1;
  const random = Math.random().toString(36).slice(2, 8);
  return `${prefix}_${Date.now().toString(36)}${counter.toString(36)}${random}`;
}

function centeredFrame(widthMm: Mm, heightMm: Mm, wMm: Mm, hMm: Mm): Frame {
  return {
    xMm: Math.max(0, (widthMm - wMm) / 2),
    yMm: Math.max(0, (heightMm - hMm) / 2),
    wMm: Math.min(wMm, widthMm),
    hMm: Math.min(hMm, heightMm),
  };
}

export interface CreateElementOptions {
  labelWidthMm: Mm;
  labelHeightMm: Mm;
  /** A "path" needs vertices, so the insert menus never create one. */
  shape?: Exclude<ShapeKind, 'path'> | undefined;
  at?: { xMm: Mm; yMm: Mm } | undefined;
}

export function createElement(type: ElementType, options: CreateElementOptions): LabelElement {
  const { labelWidthMm: w, labelHeightMm: h } = options;
  const id = makeId(type);
  const place = (wMm: Mm, hMm: Mm): Frame => {
    const frame = centeredFrame(w, h, wMm, hMm);
    if (!options.at) return frame;
    return {
      ...frame,
      xMm: Math.min(Math.max(0, options.at.xMm - frame.wMm / 2), Math.max(0, w - frame.wMm)),
      yMm: Math.min(Math.max(0, options.at.yMm - frame.hMm / 2), Math.max(0, h - frame.hMm)),
    };
  };

  switch (type) {
    case 'text':
      return {
        id,
        type: 'text',
        name: 'Text',
        frame: place(Math.min(w * 0.8, 60), Math.min(h * 0.25, 10)),
        content: '{name}',
        style: {
          ...DEFAULT_TEXT_STYLE,
          sizePt: Math.max(7, Math.min(14, h * 0.22)),
        },
      };
    case 'price':
      return {
        id,
        type: 'price',
        name: 'Price',
        field: 'price',
        frame: place(Math.min(w * 0.8, 60), Math.min(h * 0.4, 24)),
        style: {
          ...DEFAULT_PRICE_STYLE,
          sizePt: Math.max(12, Math.min(48, h * 0.55)),
        },
      };
    case 'barcode':
      return {
        id,
        type: 'barcode',
        name: 'Barcode',
        frame: place(Math.min(w * 0.7, 40), Math.min(h * 0.35, 14)),
        symbology: 'EAN13',
        source: 'barcode',
        showText: true,
        color: '#000000',
        background: '#ffffff',
        quietZone: true,
      };
    case 'qrcode':
      return {
        id,
        type: 'qrcode',
        name: 'QR code',
        frame: place(Math.min(w * 0.35, 20), Math.min(h * 0.5, 20)),
        source: 'literal',
        literal: 'https://linearbits.com',
        ecLevel: 'M',
        color: '#000000',
        background: '#ffffff',
        margin: 4,
      };
    case 'image':
      return {
        id,
        type: 'image',
        name: 'Image',
        frame: place(Math.min(w * 0.4, 30), Math.min(h * 0.4, 30)),
        src: '',
        fit: 'contain',
      };
    case 'line':
      return {
        id,
        type: 'line',
        name: 'Divider',
        frame: place(Math.min(w * 0.8, 60), 1),
        orientation: 'horizontal',
        stroke: { color: '#111418', widthMm: 0.4, dash: 'solid' },
      };
    case 'shape':
    default: {
      const SHAPE_FILLS: Partial<Record<string, string>> = {
        starburst: '#e11d48',
        heart: '#e11d48',
        star: '#f59e0b',
        cloud: '#60a5fa',
        'speech-bubble': '#fbbf24',
        callout: '#fbbf24',
        ring: '#6366f1',
        pill: '#10b981',
        diamond: '#8b5cf6',
        rhombus: '#8b5cf6',
        kite: '#14b8a6',
        cross: '#ef4444',
        'arrow-right': '#374151',
        'arrow-left': '#374151',
        'arrow-up': '#374151',
        'arrow-down': '#374151',
        semicircle: '#3b82f6',
      };
      const shapeKind = options.shape ?? 'rect';
      const SHAPE_NAMES: Partial<Record<string, string>> = {
        starburst: 'Starburst',
        heart: 'Heart',
        star: 'Star',
        cloud: 'Cloud',
        'speech-bubble': 'Speech bubble',
        callout: 'Callout',
        ring: 'Ring',
        pill: 'Pill',
        diamond: 'Diamond',
        rhombus: 'Rhombus',
        kite: 'Kite',
        cross: 'Cross',
        'arrow-right': 'Arrow',
        'arrow-left': 'Arrow',
        'arrow-up': 'Arrow',
        'arrow-down': 'Arrow',
        semicircle: 'Semicircle',
        triangle: 'Triangle',
        hexagon: 'Hexagon',
        octagon: 'Octagon',
        pentagon: 'Pentagon',
        chevron: 'Chevron',
        ribbon: 'Ribbon',
        parallelogram: 'Parallelogram',
        trapezoid: 'Trapezoid',
        decagon: 'Decagon',
        heptagon: 'Heptagon',
      };
      return {
        id,
        type: 'shape',
        name: SHAPE_NAMES[shapeKind] ?? 'Shape',
        frame: place(Math.min(w * 0.5, 30), Math.min(h * 0.5, 30)),
        shape: shapeKind,
        fill: SHAPE_FILLS[shapeKind] ?? '#0b57d0',
        radiusMm: 1,
        points: 12,
      };
    }
  }
}

export function duplicateElement(element: LabelElement, offsetMm = 3): LabelElement {
  return {
    ...element,
    id: makeId(element.type),
    frame: {
      ...element.frame,
      xMm: element.frame.xMm + offsetMm,
      yMm: element.frame.yMm + offsetMm,
    },
  } as LabelElement;
}
