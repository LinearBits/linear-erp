import type { LabelElement, Mm } from '../types';
import { duplicateElement } from './elementFactory';
import { frameBounds } from './snapping';

const DEFAULT_PASTE_OFFSET_MM = 3;

let elements: LabelElement[] = [];
let pasteCount = 0;

function cloneElement(source: LabelElement): LabelElement {
  const frame = { ...source.frame };
  const element = source.showWhen ? { ...source, showWhen: { ...source.showWhen } } : source;
  switch (element.type) {
    case 'text':
      return {
        ...element,
        frame,
        style: { ...element.style },
        background: element.background ? { ...element.background } : undefined,
      };
    case 'price':
      return {
        ...element,
        frame,
        style: { ...element.style },
        background: element.background ? { ...element.background } : undefined,
      };
    case 'shape':
      return {
        ...element,
        frame,
        stroke: element.stroke ? { ...element.stroke } : undefined,
        gradient: element.gradient ? { ...element.gradient } : undefined,
        shadow: element.shadow ? { ...element.shadow } : undefined,
        vertices: element.vertices?.map((vertex) => ({ ...vertex })),
      };
    case 'line':
      return { ...element, frame, stroke: { ...element.stroke } };
    default:
      return { ...element, frame };
  }
}

export function copyElementsToClipboard(selected: LabelElement[]): number {
  elements = selected.map(cloneElement);
  pasteCount = 0;
  return elements.length;
}

export function hasElementsOnClipboard(): boolean {
  return elements.length > 0;
}

export function pasteElementsFromClipboard(offsetMm = DEFAULT_PASTE_OFFSET_MM): LabelElement[] {
  if (elements.length === 0) return [];
  pasteCount += 1;
  const offset = offsetMm * pasteCount;
  return elements.map((element) => duplicateElement(cloneElement(element), offset));
}

/**
 * Pastes the clipboard with its bounding box centred on a label point, pulled
 * back inside the label when the group fits there. It leaves the keyboard
 * paste cascade untouched.
 */
export function pasteElementsFromClipboardAt(
  point: { xMm: Mm; yMm: Mm },
  labelWidthMm: Mm,
  labelHeightMm: Mm,
): LabelElement[] {
  if (elements.length === 0) return [];
  const { minX, maxX, minY, maxY } = frameBounds(elements.map((element) => element.frame));
  const shift = (centre: Mm, min: Mm, max: Mm, labelSize: Mm): Mm => {
    const span = max - min;
    const start = centre - span / 2;
    return span <= labelSize ? Math.min(Math.max(start, 0), labelSize - span) - min : start - min;
  };
  const dx = shift(point.xMm, minX, maxX, labelWidthMm);
  const dy = shift(point.yMm, minY, maxY, labelHeightMm);
  return elements.map((element) => {
    const copy = duplicateElement(cloneElement(element), 0);
    return {
      ...copy,
      frame: {
        ...copy.frame,
        xMm: copy.frame.xMm + dx,
        yMm: copy.frame.yMm + dy,
      },
    };
  });
}
