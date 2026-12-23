import type {
  DropShadow,
  ElementType,
  Gradient,
  ImageAdjust,
  LabelElement,
  PriceStyle,
  Stroke,
  TextElement,
  TextStyle,
} from '../types';

type TextBox = NonNullable<TextElement['background']>;

/**
 * The visual style lifted from one element. A group left undefined means the
 * source has no such property, so pasting skips it; null means the source has
 * the property switched off, so pasting clears it on the target.
 */
export interface StyleClip {
  sourceType: ElementType;
  opacity?: number | undefined;
  typography?: PriceStyle | TextStyle | undefined;
  textBox?: TextBox | null | undefined;
  paint?:
    | { fill: string; gradient?: Gradient | undefined; shadow?: DropShadow | undefined }
    | undefined;
  stroke?: Stroke | null | undefined;
  radiusMm?: number | null | undefined;
  /** Every Adjustments control, flips included, as the inspector groups them. */
  adjust?: ImageAdjust | null | undefined;
}

/** Typographic fields every text and price element shares. */
export const TYPOGRAPHY_KEYS = [
  'fontToken',
  'sizePt',
  'weight',
  'color',
  'align',
  'valign',
  'lineHeight',
  'uppercase',
  'textCase',
  'letterSpacing',
  'italic',
  'strikethrough',
  'underline',
  'autoFit',
  'stroke',
  'shadow',
] as const satisfies ReadonlyArray<keyof TextStyle>;

/**
 * Fields that travel only from a price to a price: the price formatting, and
 * the text direction, which otherwise follows each text's own language.
 */
export const PRICE_PAIR_KEYS = [
  'currencyDisplay',
  'currencyPosition',
  'centsStyle',
  'centsScale',
  'hideZeroCents',
  'arabicNumerals',
  'rtl',
] as const satisfies ReadonlyArray<keyof PriceStyle>;

function copyObject<T extends object>(value: T): T {
  return { ...value };
}

function copyTextStyle<T extends TextStyle>(style: T): T {
  return {
    ...style,
    ...(style.stroke ? { stroke: copyObject(style.stroke) } : {}),
    ...(style.shadow ? { shadow: copyObject(style.shadow) } : {}),
  };
}

/** Assigns value to key, or removes the key when the value is absent. */
function assign(target: Record<string, unknown>, key: string, value: unknown): void {
  if (value === undefined || value === null) delete target[key];
  else target[key] = typeof value === 'object' ? copyObject(value as object) : value;
}

export function extractStyle(element: LabelElement): StyleClip {
  const clip: StyleClip = { sourceType: element.type };
  if (element.opacity !== undefined) clip.opacity = element.opacity;
  switch (element.type) {
    case 'text':
    case 'price':
      clip.typography = copyTextStyle(element.style);
      clip.textBox = element.background ? copyObject(element.background) : null;
      break;
    case 'shape':
      clip.paint = { fill: element.fill };
      if (element.gradient) clip.paint.gradient = copyObject(element.gradient);
      if (element.shadow) clip.paint.shadow = copyObject(element.shadow);
      clip.stroke = element.stroke ? copyObject(element.stroke) : null;
      clip.radiusMm = element.radiusMm ?? null;
      break;
    case 'line':
      clip.stroke = copyObject(element.stroke);
      break;
    case 'image':
      clip.radiusMm = element.radiusMm ?? null;
      clip.adjust = element.adjust ? copyObject(element.adjust) : null;
      break;
  }
  return clip;
}

function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== 'object' || typeof b !== 'object') return false;
  if (a === null || b === null || Array.isArray(a) !== Array.isArray(b)) return false;
  const left = a as Record<string, unknown>;
  const right = b as Record<string, unknown>;
  const keys = new Set([...Object.keys(left), ...Object.keys(right)]);
  return [...keys].every((key) => sameValue(left[key], right[key]));
}

/**
 * Pastes a clip onto one element, type-aware: text and price share their
 * typography and text box, shapes and lines share strokes, shapes and images
 * share corner radius, images share every adjustment including flips, and
 * every element takes opacity. Content, geometry and bindings never change.
 * Returns the target itself when nothing would change, so a no-op paste adds
 * no undo step.
 */
export function applyStyleClip<T extends LabelElement>(clip: StyleClip, target: T): T {
  const next = { ...target } as LabelElement;
  const record = next as unknown as Record<string, unknown>;
  assign(record, 'opacity', clip.opacity);

  if ((next.type === 'text' || next.type === 'price') && clip.typography) {
    const style = { ...next.style } as unknown as Record<string, unknown>;
    const source = clip.typography as unknown as Record<string, unknown>;
    for (const key of TYPOGRAPHY_KEYS) assign(style, key, source[key]);
    if (next.type === 'price' && clip.sourceType === 'price')
      for (const key of PRICE_PAIR_KEYS) assign(style, key, source[key]);
    record.style = style;
    assign(record, 'background', clip.textBox);
  }

  if (next.type === 'shape') {
    if (clip.paint) {
      next.fill = clip.paint.fill;
      assign(record, 'gradient', clip.paint.gradient);
      assign(record, 'shadow', clip.paint.shadow);
    }
    if (clip.stroke !== undefined) assign(record, 'stroke', clip.stroke);
    if (clip.radiusMm !== undefined) assign(record, 'radiusMm', clip.radiusMm);
  }

  if (next.type === 'line' && clip.stroke) next.stroke = { ...clip.stroke };

  if (next.type === 'image') {
    if (clip.radiusMm !== undefined) assign(record, 'radiusMm', clip.radiusMm);
    if (clip.adjust !== undefined) assign(record, 'adjust', clip.adjust);
  }

  return sameValue(next, target) ? target : (next as T);
}

const STYLE_CLIPBOARD_KEY = 'lb.erp.price-tags.style-clipboard:v1';

export function copyStyleToClipboard(element: LabelElement): StyleClip {
  const clip = extractStyle(element);
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.setItem(STYLE_CLIPBOARD_KEY, JSON.stringify(clip));
    }
  } catch {
    // Private mode or blocked storage: ignore.
  }
  return clip;
}

export function styleOnClipboard(): StyleClip | null {
  try {
    if (typeof sessionStorage === 'undefined') return null;
    const raw = sessionStorage.getItem(STYLE_CLIPBOARD_KEY);
    return raw ? (JSON.parse(raw) as StyleClip) : null;
  } catch {
    return null;
  }
}

export function clearStyleClipboard(): void {
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.removeItem(STYLE_CLIPBOARD_KEY);
    }
  } catch {
    // Private mode or blocked storage: ignore.
  }
}
