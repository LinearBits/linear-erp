import { DEFAULT_SIZE_ID, getLabelSize, makeLabelSize } from '../../catalog/sizes';
import { usedTokens } from '../../lib/bindings';
import type { LabelData, Product } from '../../lib/types';
import { DEFAULT_FIELD_STEP, formatFieldValue } from '../inspector/inspectorMath';

export type ZoomBand = 'near' | 'mid' | 'far';

/** Below "near" there is no room for full design chips between grid rows. */
export function zoomBand(zoom: number): ZoomBand {
  if (!Number.isFinite(zoom) || zoom >= 0.42) return 'near';
  if (zoom >= 0.3) return 'mid';
  return 'far';
}

export function formatZoomPercent(zoom: number): string {
  if (!Number.isFinite(zoom) || zoom <= 0) return '100%';
  const percent = zoom * 100;
  if (percent >= 10) return `${Math.round(percent)}%`;
  return `${Math.round(percent * 10) / 10}%`;
}

/** One name for ⇧2 on the strip, in menus, the palette and the key list. */
export const ZOOM_SELECTION_LABEL = 'Zoom to selection';

/**
 * The designs Zoom to selection frames: the selected ones, else the design
 * being edited, which the inspector already treats as the selection.
 */
export function zoomSelectionIds(
  nodes: ReadonlyArray<{ id: string; selected?: boolean | undefined }>,
  editingLabelId: string | null,
): string[] {
  const selected = nodes.filter((node) => node.selected).map((node) => node.id);
  if (selected.length > 0) return selected;
  return nodes.some((node) => node.id === editingLabelId) ? [editingLabelId as string] : [];
}

/** canvas.css hides the minimap, and its toggle, at this width. */
export const MINIMAP_HIDDEN_QUERY = '(max-width: 600px)';

/**
 * Room a fit leaves around the designs: the toolbar above, the zoom bar below,
 * and the minimap's corner only while the minimap is on screen.
 */
export function fitPadding({
  showMinimap,
  minimapHidden,
}: {
  showMinimap: boolean;
  /** The viewport is narrow enough for canvas.css to hide the minimap. */
  minimapHidden: boolean;
}) {
  return {
    top: '76px',
    right: '24px',
    bottom: showMinimap && !minimapHidden ? '150px' : '64px',
    left: '24px',
  } as const;
}

export function formatMm(value: number): string {
  if (!Number.isFinite(value)) return '0';
  const rounded = Math.round(value * 10) / 10;
  return String(Object.is(rounded, -0) ? 0 : rounded);
}

/** A frame value to the precision the inspector's X, Y, W and H fields show. */
function formatFrameMm(value: number): string {
  return formatFieldValue(value, DEFAULT_FIELD_STEP, 'mm');
}

/** The inspector's W and H, as the size chip shows them. */
export function formatMmSize(widthMm: number, heightMm: number): string {
  return `${formatFrameMm(widthMm)} × ${formatFrameMm(heightMm)} mm`;
}

/** The inspector's X and Y, as a drag shows them. */
export function formatMmPosition(xMm: number, yMm: number): string {
  return `X ${formatFrameMm(xMm)} · Y ${formatFrameMm(yMm)} mm`;
}

export function warningSummary(count: number): string {
  return `${count} ${count === 1 ? 'warning' : 'warnings'}`;
}

interface Rgb {
  r: number;
  g: number;
  b: number;
}

export function parseCssColor(input: string): Rgb | null {
  const value = input.trim();
  const hex = /^#([0-9a-f]+)$/i.exec(value);
  if (hex) {
    const digits = hex[1];
    let full: string;
    if (digits!.length === 3 || digits!.length === 4) {
      full = [...digits!.slice(0, 3)].map((digit) => digit + digit).join('');
    } else if (digits!.length === 6 || digits!.length === 8) {
      full = digits!.slice(0, 6);
    } else {
      return null;
    }
    return {
      r: parseInt(full.slice(0, 2), 16),
      g: parseInt(full.slice(2, 4), 16),
      b: parseInt(full.slice(4, 6), 16),
    };
  }
  const rgb = /^rgba?\(\s*(\d+(?:\.\d+)?)[\s,]+(\d+(?:\.\d+)?)[\s,]+(\d+(?:\.\d+)?)/i.exec(value);
  if (rgb) {
    const channel = (raw: string) => Math.min(255, Math.max(0, Number(raw)));
    return { r: channel(rgb[1]!), g: channel(rgb[2]!), b: channel(rgb[3]!) };
  }
  return null;
}

function relativeLuminance({ r, g, b }: Rgb): number {
  const linear = (channel: number) => {
    const scaled = channel / 255;
    return scaled <= 0.03928 ? scaled / 12.92 : ((scaled + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b);
}

export function contrastRatio(first: string, second: string): number | null {
  const a = parseCssColor(first);
  const b = parseCssColor(second);
  if (!a || !b) return null;
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

export const EDITOR_BACKDROP_LIGHT = '#ffffff';
export const EDITOR_BACKDROP_DARK = '#1c1f24';

/**
 * The inline text editor shows artwork text in its true colour, so its
 * backdrop follows the artwork (never the app theme): the label fill when the
 * text reads on it, otherwise whichever of white or near-black reads better.
 */
export function editorBackdrop(textColor: string, labelFill: string): string {
  const onFill = contrastRatio(textColor, labelFill);
  if (onFill !== null && onFill >= 3) return labelFill;
  const onLight = contrastRatio(textColor, EDITOR_BACKDROP_LIGHT) ?? 21;
  const onDark = contrastRatio(textColor, EDITOR_BACKDROP_DARK) ?? 0;
  return onLight >= onDark ? EDITOR_BACKDROP_LIGHT : EDITOR_BACKDROP_DARK;
}

export interface MenuPlacement {
  left: number;
  top: number;
  originX: 'left' | 'right';
  originY: 'top' | 'bottom';
}

export function placeContextMenu(
  anchor: { x: number; y: number },
  size: { width: number; height: number },
  viewport: { width: number; height: number },
  marginPx = 8,
): MenuPlacement {
  const fitsRight = anchor.x + size.width <= viewport.width - marginPx;
  const fitsBelow = anchor.y + size.height <= viewport.height - marginPx;
  const clampTo = (value: number, max: number) =>
    Math.min(Math.max(value, marginPx), Math.max(marginPx, max));
  return {
    left: clampTo(
      fitsRight ? anchor.x : anchor.x - size.width,
      viewport.width - marginPx - size.width,
    ),
    top: clampTo(
      fitsBelow ? anchor.y : anchor.y - size.height,
      viewport.height - marginPx - size.height,
    ),
    originX: fitsRight ? 'left' : 'right',
    originY: fitsBelow ? 'top' : 'bottom',
  };
}

/** Next enabled item whose label starts with `char`, cycling past the active one. */
export function typeaheadIndex(
  labels: readonly string[],
  enabled: readonly number[],
  activeIndex: number,
  char: string,
): number {
  const needle = char.toLocaleLowerCase();
  if (needle.trim() === '' || enabled.length === 0) return -1;
  const start = enabled.indexOf(activeIndex);
  for (let offset = 1; offset <= enabled.length; offset += 1) {
    const index = enabled[(start + offset + enabled.length) % enabled.length];
    if (labels[index!]?.toLocaleLowerCase().startsWith(needle)) return index!;
  }
  return -1;
}

export const BLANK_DESIGN_PRESETS = [
  { sizeId: 'shelf-60x30', label: 'Shelf label', name: 'Untitled shelf label' },
  { sizeId: 'hangtag-50x90', label: 'Hang tag', name: 'Untitled hang tag' },
  { sizeId: 'sign-a4', label: 'A4 sign', name: 'Untitled A4 sign' },
] as const;

export function blankPresetSize(sizeId: string): {
  widthMm: number;
  heightMm: number;
} {
  const size = makeLabelSize(sizeId);
  return { widthMm: size.widthMm, heightMm: size.heightMm };
}

export function blankDesign(sizeId: string): LabelData {
  const preset = BLANK_DESIGN_PRESETS.find((candidate) => candidate.sizeId === sizeId);
  const known = getLabelSize(sizeId) !== null;
  return {
    name: preset?.name ?? 'Untitled design',
    templateId: null,
    size: makeLabelSize(known ? sizeId : DEFAULT_SIZE_ID),
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  };
}

/**
 * What the canvas calls a design: the product name the artwork prints — the
 * Arabic one only when {nameAr} is the only product-name token on the label —
 * or the design's own name when nothing is bound. Arabic anywhere else on the
 * design (a badge, a slogan) says nothing about the name it prints.
 */
export function designDisplayName(
  data: Pick<LabelData, 'name' | 'elements'>,
  product: Pick<Product, 'name' | 'nameAr'> | null | undefined,
): string {
  if (!product) return data.name;
  let printsName = false;
  let printsArabicName = false;
  for (const element of data.elements) {
    if (element.type !== 'text') continue;
    const tokens = usedTokens(element.content);
    if (tokens.includes('name')) printsName = true;
    if (tokens.includes('nameAr')) printsArabicName = true;
  }
  return printsArabicName && !printsName ? product.nameAr?.trim() || product.name : product.name;
}
