import type {
  LabelElement,
  PriceElement,
  ShapeElement,
  Stroke,
  TextElement,
  TextStyle,
} from '../types';

const BULK_TEXT_KEYS = [
  'fontToken',
  'sizePt',
  'weight',
  'italic',
  'uppercase',
  'textCase',
  'align',
  'valign',
  'color',
  'letterSpacing',
  'lineHeight',
] as const;

type BulkTextKey = (typeof BULK_TEXT_KEYS)[number];

/** The shared typography of a text or price element, optional keys filled in. */
export type BulkTextValues = {
  [K in BulkTextKey]-?: NonNullable<TextStyle[K]>;
};

interface ShapePaintPatch {
  /** A solid fill; replaces any gradient. */
  fill?: string | undefined;
  /** True adds the default outline where one is missing, false removes it. */
  outline?: boolean | undefined;
  /** Only restyles outlines that exist. */
  strokeColor?: string | undefined;
  strokeWidthMm?: number | undefined;
}

export interface BulkStylePatch {
  text?: { [K in BulkTextKey]?: BulkTextValues[K] | undefined } | undefined;
  shape?: ShapePaintPatch | undefined;
  opacity?: number | undefined;
}

export interface SharedValue<T> {
  /** The common value, or the first element's when mixed. */
  value: T;
  mixed: boolean;
}

export type SharedFields<T> = { [K in keyof T]: SharedValue<T[K]> };

type StyledTextElement = TextElement | PriceElement;

export const DEFAULT_SHAPE_STROKE: Stroke = {
  color: '#16191d',
  widthMm: 0.3,
  dash: 'solid',
};

function isStyledText(element: LabelElement): element is StyledTextElement {
  return element.type === 'text' || element.type === 'price';
}

function isShape(element: LabelElement): element is ShapeElement {
  return element.type === 'shape';
}

function sameColor(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase();
}

function sameEntry(a: unknown, b: unknown): boolean {
  return typeof a === 'string' && typeof b === 'string' ? sameColor(a, b) : a === b;
}

export function sharedValue<T, V>(
  items: readonly T[],
  read: (item: T) => V,
  same: (a: V, b: V) => boolean = sameEntry,
): SharedValue<V> | null {
  if (items.length === 0) return null;
  const value = read(items[0]!);
  return {
    value,
    mixed: items.some((item) => !same(read(item), value)),
  };
}

function bulkTextValues(style: TextStyle): BulkTextValues {
  return {
    fontToken: style.fontToken,
    sizePt: style.sizePt,
    weight: style.weight,
    italic: style.italic ?? false,
    uppercase: style.uppercase ?? false,
    textCase: style.textCase ?? (style.uppercase ? 'uppercase' : 'none'),
    align: style.align,
    valign: style.valign,
    color: style.color,
    letterSpacing: style.letterSpacing ?? 0,
    lineHeight: style.lineHeight,
  };
}

/** Locked elements keep their style, like they keep their place on the canvas. */
export interface BulkTargets {
  text: StyledTextElement[];
  shapes: ShapeElement[];
  all: LabelElement[];
  locked: { text: number; shapes: number; all: number };
}

export function bulkTargets(elements: readonly LabelElement[]): BulkTargets {
  const open = elements.filter((element) => element.locked !== true);
  const locked = elements.filter((element) => element.locked === true);
  return {
    text: open.filter(isStyledText),
    shapes: open.filter(isShape),
    all: open,
    locked: {
      text: locked.filter(isStyledText).length,
      shapes: locked.filter(isShape).length,
      all: locked.length,
    },
  };
}

export function sharedTextStyle(
  elements: readonly LabelElement[],
): SharedFields<BulkTextValues> | null {
  const values = elements.filter(isStyledText).map((element) => bulkTextValues(element.style));
  if (values.length === 0) return null;
  const entries = BULK_TEXT_KEYS.map((key) => [key, sharedValue(values, (entry) => entry[key])]);
  return Object.fromEntries(entries) as SharedFields<BulkTextValues>;
}

export function mixedKeys<T>(fields: SharedFields<T>): Set<keyof T> {
  return new Set((Object.keys(fields) as Array<keyof T>).filter((key) => fields[key].mixed));
}

export function sharedValues<T>(fields: SharedFields<T>): T {
  return Object.fromEntries(
    Object.entries(fields).map(([key, field]) => [key, (field as SharedValue<unknown>).value]),
  ) as T;
}

export interface SharedShapePaint {
  fill: SharedValue<string>;
  /** Mixed when only some shapes have an outline. */
  outline: SharedValue<boolean>;
  /** How many of the shapes paint a gradient instead of their fill. */
  gradients: number;
  /** Over the shapes that have an outline; null when none has one. */
  strokeColor: SharedValue<string> | null;
  strokeWidthMm: SharedValue<number> | null;
}

export function sharedShapePaint(elements: readonly LabelElement[]): SharedShapePaint | null {
  const shapes = elements.filter(isShape);
  const fill = sharedValue(
    shapes,
    (shape) => shape.gradient ?? shape.fill,
    (a, b) =>
      typeof a === 'string' && typeof b === 'string'
        ? sameColor(a, b)
        : typeof a !== 'string' &&
          typeof b !== 'string' &&
          sameColor(a.from, b.from) &&
          sameColor(a.to, b.to) &&
          a.angleDeg === b.angleDeg,
  );
  const outline = sharedValue(shapes, (shape) => Boolean(shape.stroke));
  if (!fill || !outline) return null;
  const strokes = shapes.flatMap((shape) => (shape.stroke ? [shape.stroke] : []));
  const first = shapes[0];
  return {
    fill: {
      value: first!.gradient ? first!.gradient.from : first!.fill,
      mixed: fill.mixed,
    },
    outline,
    gradients: shapes.filter((shape) => shape.gradient).length,
    strokeColor: sharedValue(strokes, (stroke) => stroke.color),
    strokeWidthMm: sharedValue(strokes, (stroke) => stroke.widthMm),
  };
}

export function sharedOpacity(elements: readonly LabelElement[]): SharedValue<number> | null {
  return sharedValue(elements, (element) => element.opacity ?? 1);
}

function patchTextStyle<S extends TextStyle>(
  style: S,
  patch: NonNullable<BulkStylePatch['text']>,
): S {
  const current = bulkTextValues(style);
  let next: S | null = null;
  for (const key of BULK_TEXT_KEYS) {
    const value = patch[key];
    if (value === undefined || sameEntry(current[key], value)) continue;
    next = { ...(next ?? style), [key]: value };
  }
  return next ?? style;
}

function patchShapePaint(shape: ShapeElement, patch: ShapePaintPatch): ShapeElement {
  let next = shape;
  if (patch.fill !== undefined && (next.gradient || !sameColor(next.fill, patch.fill))) {
    const { gradient: _gradient, ...solid } = next;
    next = { ...solid, fill: patch.fill };
  }
  if (patch.outline === true && !next.stroke) {
    next = { ...next, stroke: { ...DEFAULT_SHAPE_STROKE } };
  } else if (patch.outline === false && next.stroke) {
    const { stroke: _stroke, ...bare } = next;
    next = bare;
  }
  const stroke = next.stroke;
  if (stroke) {
    const color =
      patch.strokeColor !== undefined && !sameColor(stroke.color, patch.strokeColor)
        ? patch.strokeColor
        : stroke.color;
    const widthMm = patch.strokeWidthMm ?? stroke.widthMm;
    if (color !== stroke.color || widthMm !== stroke.widthMm)
      next = { ...next, stroke: { ...stroke, color, widthMm } };
  }
  return next;
}

/**
 * Restyles one element with the parts of the patch that apply to its type.
 * Locked elements and elements the patch would not change come back as-is.
 */
export function applyBulkStyle(element: LabelElement, patch: BulkStylePatch): LabelElement {
  if (element.locked === true) return element;
  let next = element;
  if (patch.opacity !== undefined && (next.opacity ?? 1) !== patch.opacity) {
    next = { ...next, opacity: patch.opacity };
  }
  if (patch.text && isStyledText(next)) {
    const style = patchTextStyle(next.style, patch.text);
    if (style !== next.style) next = { ...next, style } as StyledTextElement;
  }
  if (patch.shape && isShape(next)) {
    next = patchShapePaint(next, patch.shape);
  }
  return next;
}

const CONTINUOUS_FIELDS = new Set([
  'text.sizePt',
  'text.color',
  'text.letterSpacing',
  'text.lineHeight',
  'shape.fill',
  'shape.strokeColor',
  'shape.strokeWidthMm',
  'opacity',
]);

function patchFields(patch: BulkStylePatch): string[] {
  const fields: string[] = [];
  if (patch.opacity !== undefined) fields.push('opacity');
  for (const [group, values] of [
    ['text', patch.text],
    ['shape', patch.shape],
  ] as const) {
    for (const [key, value] of Object.entries(values ?? {}))
      if (value !== undefined) fields.push(`${group}.${key}`);
  }
  return fields.sort();
}

/**
 * Scrubs, drags and typed values on one field of one selection coalesce into
 * a single undo step. Discrete toggles and pickers get a step each.
 */
export function bulkStyleCommitKey(
  elementIds: readonly string[],
  patch: BulkStylePatch,
): string | undefined {
  const fields = patchFields(patch);
  if (fields.length === 0 || !fields.every((f) => CONTINUOUS_FIELDS.has(f))) return undefined;
  return `bulk:${fields.join('+')}:${[...elementIds].sort().join(',')}`;
}

export interface BulkSectionCounts {
  /** Unlocked elements the section restyles. */
  applies: number;
  /** Locked elements the section would otherwise restyle. */
  locked: number;
  selected: number;
}

/** Says which part of the selection a section edits, or null when all of it. */
export function bulkSectionNote(
  { applies, locked, selected }: BulkSectionCounts,
  [one, many]: readonly [string, string],
  action = 'restyle',
): string | null {
  const count = (n: number) => `${n} ${n === 1 ? one : many}`;
  if (applies === 0 && locked > 0)
    return locked === 1
      ? `The ${one} is locked. Unlock it to ${action}.`
      : `All ${count(locked)} are locked. Unlock them to ${action}.`;
  if (locked > 0)
    return `Applies to ${count(applies)}; ${locked === 1 ? '1 locked one is' : `${locked} locked ones are`} left unchanged.`;
  if (applies > 0 && applies < selected)
    return `Applies to the ${applies === 1 ? one : count(applies)} only.`;
  return null;
}
