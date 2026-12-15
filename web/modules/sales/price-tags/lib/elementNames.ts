import type { ElementType, LabelElement, ShapeKind } from '../types';

export const ELEMENT_TYPE_LABELS: Record<ElementType, string> = {
  text: 'Text',
  price: 'Price',
  barcode: 'Barcode',
  qrcode: 'QR code',
  image: 'Image',
  shape: 'Shape',
  line: 'Line',
};

export const SHAPE_LABELS: Record<ShapeKind, string> = {
  rect: 'Rectangle',
  ellipse: 'Ellipse',
  starburst: 'Starburst',
  ribbon: 'Ribbon',
  triangle: 'Triangle',
  path: 'Custom shape',
  hexagon: 'Hexagon',
  octagon: 'Octagon',
  pentagon: 'Pentagon',
  chevron: 'Chevron',
  star: 'Star',
  diamond: 'Diamond',
  cross: 'Cross',
  'arrow-right': 'Arrow right',
  'arrow-left': 'Arrow left',
  'arrow-up': 'Arrow up',
  'arrow-down': 'Arrow down',
  parallelogram: 'Parallelogram',
  trapezoid: 'Trapezoid',
  heart: 'Heart',
  cloud: 'Cloud',
  'speech-bubble': 'Speech bubble',
  pill: 'Pill',
  ring: 'Ring',
  semicircle: 'Semicircle',
  callout: 'Callout',
  kite: 'Kite',
  rhombus: 'Rhombus',
  decagon: 'Decagon',
  heptagon: 'Heptagon',
};

const NAME_PREVIEW_LIMIT = 32;

/** Cuts a name to the length the inspector header and warnings show. */
export function shortName(text: string, limit = NAME_PREVIEW_LIMIT): string {
  const flat = text.replace(/\s+/g, ' ').trim();
  return flat.length > limit ? `${flat.slice(0, limit - 1).trimEnd()}…` : flat;
}

/** What a nameless element is called in the inspector header. */
export function elementFallbackName(element: LabelElement): string {
  if (element.type === 'shape') return SHAPE_LABELS[element.shape];
  if (element.type === 'text') {
    const preview = shortName(element.content);
    if (preview !== '') return preview;
  }
  return ELEMENT_TYPE_LABELS[element.type];
}

const SLUG_NAME = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/**
 * The name the Layers panel, the inspector and design warnings give an
 * element: template slugs such as "header-text" read "Header text".
 */
export function elementDisplayName(element: LabelElement): string {
  const name = element.name?.trim() ?? '';
  if (name === '') return elementFallbackName(element);
  if (!SLUG_NAME.test(name)) return name;
  const words = name.replace(/-/g, ' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}
