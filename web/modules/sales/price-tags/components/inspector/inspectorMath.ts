import type {
  DropShadow,
  ElementType,
  Frame,
  LabelElement,
  ProjectSettings,
  TextElement,
  TextStroke,
} from '../../lib/types';
import { ELEMENT_TYPE_LABELS } from '../../lib/elementNames';
import { moveToIndex, sameOrder, stepInStack } from '../../lib/layerOrder';
import { clampGroupTranslation, isAspectLocked } from '../../lib/snapping';
import { roundMm } from '../../lib/units';

export function formatNumber(value: number, decimals = 3): string {
  if (!Number.isFinite(value)) return '0';
  return String(Number(value.toFixed(decimals)));
}

export function clampNumber(value: number, min?: number, max?: number): number {
  let next = value;
  if (min !== undefined && next < min) next = min;
  if (max !== undefined && next > max) next = max;
  return next;
}

function decimalsOf(value: number): number {
  if (!Number.isFinite(value)) return 0;
  const text = String(Number(Math.abs(value).toFixed(3)));
  const dot = text.indexOf('.');
  return dot === -1 ? 0 : text.length - dot - 1;
}

/** NumberField's step unless told otherwise, as the X, Y, W and H fields are. */
export const DEFAULT_FIELD_STEP = 0.5;

const SCRUB_PX_PER_STEP = 2;
export const SCRUB_THRESHOLD_PX = 3;

export interface StepOptions {
  step: number;
  min?: number | undefined;
  max?: number | undefined;
  /** Shift: ten steps at a time. */
  fast?: boolean | undefined;
  /** Alt: a tenth of a step. */
  fine?: boolean | undefined;
}

export function stepMultiplier(options: Pick<StepOptions, 'fast' | 'fine'>) {
  if (options.fast) return 10;
  if (options.fine) return 0.1;
  return 1;
}

export function offsetBySteps(start: number, ticks: number, options: StepOptions): number {
  const unit = options.step * stepMultiplier(options);
  const decimals = Math.min(Math.max(decimalsOf(unit), decimalsOf(start)), 3);
  const raw = start + ticks * unit;
  return clampNumber(Number(raw.toFixed(decimals)), options.min, options.max);
}

const UNIT_DECIMAL_CAP: Readonly<Record<string, number>> = {
  mm: 2,
  pt: 1,
  '%': 0,
};
const DEFAULT_DECIMAL_CAP = 2;

/**
 * A field shows the precision of its finest step (Alt nudges by a tenth), so
 * computed values like 33.612 pt read as 33.6 without being rewritten.
 */
export function fieldDecimals(step: number, unit?: string): number {
  const cap = (unit === undefined ? undefined : UNIT_DECIMAL_CAP[unit]) ?? DEFAULT_DECIMAL_CAP;
  return Math.min(decimalsOf(step * stepMultiplier({ fine: true })), cap);
}

export function formatFieldValue(value: number, step: number, unit?: string): string {
  return formatNumber(value, fieldDecimals(step, unit));
}

export interface ShownNumber {
  text: string;
  value: number;
}

/** Untouched text stands for the exact value behind it, not its rounding. */
export function resolveDraft(text: string, shown: ShownNumber): number | null {
  return text === shown.text ? shown.value : evaluateNumericInput(text);
}

/**
 * The value a typed draft commits, or null to leave the field as it was. On a
 * mixed field untouched text stands for "leave each value", and any typed
 * value commits even when it matches the first element's.
 */
export function draftCommit(
  text: string,
  shown: ShownNumber,
  current: number,
  mixed = false,
): number | null {
  if (mixed && text === shown.text) return null;
  const parsed = resolveDraft(text, shown);
  if (parsed === null || (parsed === current && !mixed)) return null;
  return parsed;
}

export function scrubValue(
  start: number,
  deltaPx: number,
  options: StepOptions & { pxPerStep?: number | undefined },
): number {
  const ticks = Math.trunc(deltaPx / (options.pxPerStep ?? SCRUB_PX_PER_STEP));
  return offsetBySteps(start, ticks, options);
}

const UNIT_SUFFIX = /(mm|pt|deg|°|%|×)/gi;

/**
 * Parses what someone types into a numeric field: plain numbers, a comma
 * decimal, a trailing unit, or simple arithmetic like "12*2" or "(40-4)/2".
 */
export function evaluateNumericInput(text: string): number | null {
  const source = text.replace(UNIT_SUFFIX, '').replace(/,/g, '.').trim();
  if (source === '') return null;
  let index = 0;

  const peek = (): string => {
    while (source[index] === ' ') index += 1;
    return source[index] ?? '';
  };

  const parseNumber = (): number | null => {
    peek();
    const match = /^(\d+\.?\d*|\.\d+)/.exec(source.slice(index));
    if (!match) return null;
    index += match[0].length;
    return Number(match[0]);
  };

  const parseFactor = (): number | null => {
    const char = peek();
    if (char === '-' || char === '+') {
      index += 1;
      const inner = parseFactor();
      if (inner === null) return null;
      return char === '-' ? -inner : inner;
    }
    if (char === '(') {
      index += 1;
      const inner = parseExpression();
      if (inner === null || peek() !== ')') return null;
      index += 1;
      return inner;
    }
    return parseNumber();
  };

  const parseTerm = (): number | null => {
    let value = parseFactor();
    while (value !== null) {
      const char = peek();
      if (char !== '*' && char !== '/' && char !== 'x') break;
      index += 1;
      const right = parseFactor();
      if (right === null) return null;
      if (char === '/') {
        if (right === 0) return null;
        value /= right;
      } else {
        value *= right;
      }
    }
    return value;
  };

  const parseExpression = (): number | null => {
    let value = parseTerm();
    while (value !== null) {
      const char = peek();
      if (char !== '+' && char !== '-') break;
      index += 1;
      const right = parseTerm();
      if (right === null) return null;
      value = char === '+' ? value + right : value - right;
    }
    return value;
  };

  const result = parseExpression();
  if (result === null || peek() !== '' || !Number.isFinite(result)) return null;
  return result;
}

const HEX6 = /^#?([0-9a-f]{6})$/i;
const HEX3 = /^#?([0-9a-f])([0-9a-f])([0-9a-f])$/i;

/** A hex draft that no amount of further typing can make valid. */
export function isBadHexDraft(value: string): boolean {
  return !/^#?[0-9a-f]{0,6}$/i.test(value.trim());
}

export function parseHex(value: string): string | null {
  const trimmed = value.trim();
  const long = HEX6.exec(trimmed);
  if (long) return `#${long[1]!.toLowerCase()}`;
  const short = HEX3.exec(trimmed);
  if (short)
    return `#${short[1]}${short[1]}${short[2]}${short[2]}${short[3]}${short[3]}`.toLowerCase();
  return null;
}

const HEX_ANY = /^#?([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
const RGB_FUNCTION =
  /^rgba?\(\s*(\d*\.?\d+)[\s,]+(\d*\.?\d+)[\s,]+(\d*\.?\d+)\s*(?:[,/]\s*(\d*\.?\d+)(%?)\s*)?\)$/i;

/** Splits a stored colour into its opaque #rrggbb and its alpha. */
function parseColor(value: string): { hex: string; alpha: number } | null {
  const trimmed = value.trim();
  const hex = HEX_ANY.exec(trimmed);
  if (hex) {
    const digits = hex[1]!.length <= 4 ? hex[1]!.replace(/./g, '$&$&') : hex[1];
    return {
      hex: `#${digits!.slice(0, 6).toLowerCase()}`,
      alpha: digits!.length === 8 ? parseInt(digits!.slice(6), 16) / 255 : 1,
    };
  }
  const rgb = RGB_FUNCTION.exec(trimmed);
  if (!rgb) return null;
  const channel = (raw: string) =>
    Math.round(Math.min(255, Number(raw)))
      .toString(16)
      .padStart(2, '0');
  const alpha = rgb[4] === undefined ? 1 : Number(rgb[4]) / (rgb[5] ? 100 : 1);
  return {
    hex: `#${channel(rgb[1]!)}${channel(rgb[2]!)}${channel(rgb[3]!)}`,
    alpha: clampNumber(alpha, 0, 1),
  };
}

/** The opaque #rrggbb of any hex or rgb() colour; black when unreadable. */
export function normalizeHex(value: string): string {
  return parseColor(value)?.hex ?? '#000000';
}

export function colorOpacity(value: string): number {
  return parseColor(value)?.alpha ?? 1;
}

/** Plain hex when opaque, rgba() otherwise — every renderer reads both. */
export function withColorOpacity(color: string, opacity: number): string {
  const hex = normalizeHex(color);
  const alpha = Math.round(clampNumber(opacity, 0, 1) * 1000) / 1000;
  if (alpha >= 1) return hex;
  const [r, g, b] = [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16));
  return `rgba(${r},${g},${b},${alpha})`;
}

/** Whether a check mark drawn on this colour should be dark or light. */
export function markToneOn(hex: string): 'dark' | 'light' {
  const normalized = normalizeHex(hex);
  const channel = (offset: number) => {
    const value = parseInt(normalized.slice(offset, offset + 2), 16) / 255;
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  const luminance = 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
  return luminance > 0.4 ? 'dark' : 'light';
}

export const RECENT_COLOR_LIMIT = 8;

export function pushRecentColor(
  list: readonly string[],
  color: string,
  limit = RECENT_COLOR_LIMIT,
): readonly string[] {
  const hex = parseHex(color);
  if (!hex) return list;
  if (list[0] === hex) return list;
  return [hex, ...list.filter((entry) => entry !== hex)].slice(0, limit);
}

export function normalizeRecentColors(raw: unknown): string[] {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  for (const entry of raw) {
    if (typeof entry !== 'string') continue;
    const hex = parseHex(entry);
    if (hex) seen.add(hex);
    if (seen.size >= RECENT_COLOR_LIMIT) break;
  }
  return [...seen];
}

export interface Swatch {
  color: string;
  label: string;
}

export function quickSwatches(
  brand: ProjectSettings['brandColors'],
  recent: readonly string[],
  recentLimit = 6,
): { brand: Swatch[]; recent: Swatch[] } {
  const brandSwatches: Swatch[] = [];
  if (brand) {
    const entries: Array<[string, string]> = [
      ['Brand primary', brand.primary],
      ['Brand ink', brand.secondary],
      ['Brand offer', brand.accent],
    ];
    for (const [label, value] of entries) {
      const color = parseHex(value);
      if (color && !brandSwatches.some((swatch) => swatch.color === color))
        brandSwatches.push({ color, label });
    }
  }
  const taken = new Set(brandSwatches.map((swatch) => swatch.color));
  const recentSwatches = recent
    .filter((color) => !taken.has(color))
    .slice(0, recentLimit)
    .map((color) => ({ color, label: 'Recent colour' }));
  return { brand: brandSwatches, recent: recentSwatches };
}

export type SectionState = Readonly<Record<string, boolean>>;

export function normalizeSectionState(raw: unknown): Record<string, boolean> {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return {};
  const state: Record<string, boolean> = {};
  for (const [key, value] of Object.entries(raw)) {
    if (typeof value === 'boolean') state[key] = value;
  }
  return state;
}

export function isSectionOpen(state: SectionState, id: string, defaultOpen = true): boolean {
  return state[id] ?? defaultOpen;
}

/** Stores only the sections that differ from their default. */
export function setSectionOpen(
  state: SectionState,
  id: string,
  open: boolean,
  defaultOpen = true,
): Record<string, boolean> {
  const next = { ...state };
  if (open === defaultOpen) delete next[id];
  else next[id] = open;
  return next;
}

export {
  ELEMENT_TYPE_LABELS,
  SHAPE_LABELS,
  elementDisplayName,
  elementFallbackName,
} from '../../lib/elementNames';

/** Why a Delete affordance is off while the whole selection is locked. */
export function lockedDeleteTitle(count: number): string {
  return `Unlock ${count === 1 ? 'it' : 'these'} first — a lock also blocks deleting`;
}

/**
 * Undo key for one discrete control of one element. Arrowing through a
 * picker's options coalesces into one step; a toggle's key carries its new
 * state, so flipping it straight back is a step of its own.
 */
export function controlKey(control: string, elementId: string, state?: boolean): string {
  return state === undefined
    ? `${control}:${elementId}`
    : `${control}:${state ? 'on' : 'off'}:${elementId}`;
}

/** Whether the renderer draws this text outline (it skips a zero width). */
export function drawsStroke(stroke: TextStroke | undefined): boolean {
  return stroke !== undefined && Number.isFinite(stroke.widthMm) && stroke.widthMm > 0;
}

/** Whether the renderer draws this shadow (it skips one with no offset or blur). */
export function drawsShadow(shadow: DropShadow | undefined): boolean {
  return shadow !== undefined && (shadow.dxMm !== 0 || shadow.dyMm !== 0 || shadow.blurMm > 0);
}

export type TextBox = NonNullable<TextElement['background']>;

/** A new background box that the text colour stays readable on. */
export function defaultTextBox(textColor: string): TextBox {
  return {
    fill: markToneOn(textColor) === 'dark' ? '#16191d' : '#ffffff',
    radiusMm: 1,
    paddingMm: 1,
  };
}

export function formatDimensions(wMm: number, hMm: number): string {
  const format = (value: number) => String(Number(value.toFixed(1)));
  return `${format(wMm)} × ${format(hMm)} mm`;
}

/** Catalog size names already spell out their dimensions, written with "x". */
export function labelSizeMeta(sizeName: string, wMm: number, hMm: number): string {
  const dims = formatDimensions(wMm, hMm);
  return sizeName.replace(/ x /g, ' × ').includes(dims) ? sizeName : `${dims} · ${sizeName}`;
}

export function summarizeSelection(elements: readonly LabelElement[]): string {
  const counts = new Map<ElementType, number>();
  for (const element of elements) counts.set(element.type, (counts.get(element.type) ?? 0) + 1);
  return [...counts]
    .map(([type, count]) => `${count} ${ELEMENT_TYPE_LABELS[type].toLowerCase()}`)
    .join(' · ');
}

/**
 * The frame changes an align or distribute may apply: locked elements stay put
 * and frames already in place are dropped, so a no-op adds no history.
 */
export function movableFrameUpdates(
  elements: readonly LabelElement[],
  placed: ReadonlyArray<{ id: string; frame: Frame }>,
): Array<{ id: string; frame: Frame }> {
  const byId = new Map(elements.map((element) => [element.id, element]));
  return placed.filter(({ id, frame }) => {
    const element = byId.get(id);
    return (
      element !== undefined &&
      !element.locked &&
      (['xMm', 'yMm', 'wMm', 'hMm', 'rotationDeg'] as const).some(
        (key) => frame[key] !== element.frame[key],
      )
    );
  });
}

export function distributeFrames(
  entries: ReadonlyArray<{ id: string; frame: Frame }>,
  axis: 'x' | 'y',
): Array<{ id: string; frame: Frame }> | null {
  if (entries.length < 3) return null;
  const sorted = [...entries].sort((a, b) =>
    axis === 'x' ? a.frame.xMm - b.frame.xMm : a.frame.yMm - b.frame.yMm,
  );
  const first = sorted[0]!.frame;
  const last = sorted[sorted.length - 1]!.frame;
  const start = axis === 'x' ? first.xMm : first.yMm;
  const end = axis === 'x' ? last.xMm + last.wMm : last.yMm + last.hMm;
  const total = sorted.reduce(
    (sum, entry) => sum + (axis === 'x' ? entry.frame.wMm : entry.frame.hMm),
    0,
  );
  const gap = (end - start - total) / (sorted.length - 1);
  let cursor = start;
  return sorted.map((entry) => {
    const frame: Frame =
      axis === 'x'
        ? { ...entry.frame, xMm: roundMm(cursor) }
        : { ...entry.frame, yMm: roundMm(cursor) };
    cursor += (axis === 'x' ? entry.frame.wMm : entry.frame.hMm) + gap;
    return { id: entry.id, frame };
  });
}

export const MIN_FIELD_SIZE_MM = 1;

/**
 * Width and height after typing one of them. With the aspect lock on, the
 * other side follows at the frame's current ratio (kept to 4 decimals so a
 * scrub does not drift), and a side that would fall under the minimum holds
 * the minimum and pushes the typed side up instead of bending the ratio.
 */
export function sizeFieldPatch(
  frame: Frame,
  side: 'wMm' | 'hMm',
  value: number,
  locked: boolean,
): Pick<Frame, 'wMm' | 'hMm'> {
  const typed = Math.max(MIN_FIELD_SIZE_MM, roundMm(value));
  if (!locked || !(frame.wMm > 0) || !(frame.hMm > 0))
    return side === 'wMm' ? { wMm: typed, hMm: frame.hMm } : { wMm: frame.wMm, hMm: typed };
  const ratio = side === 'wMm' ? frame.hMm / frame.wMm : frame.wMm / frame.hMm;
  const follower = typed * ratio;
  const [lead, other] =
    follower < MIN_FIELD_SIZE_MM
      ? [roundMm(MIN_FIELD_SIZE_MM / ratio, 0.0001), MIN_FIELD_SIZE_MM]
      : [typed, roundMm(follower, 0.0001)];
  return side === 'wMm' ? { wMm: lead, hMm: other } : { wMm: other, hMm: lead };
}

interface Range {
  min?: number | undefined;
  max?: number | undefined;
}

const limit = (value: number): number | undefined =>
  Number.isFinite(value) ? roundMm(value, 0.0001) : undefined;

/**
 * How far typed X and Y may place a frame: the same 2 mm overhang drags and
 * nudges allow, and never further out than it already sits.
 */
export function positionLimits(
  frame: Frame,
  labelWidthMm: number,
  labelHeightMm: number,
): { x: Range; y: Range } {
  const reach = (dxMm: number, dyMm: number) =>
    clampGroupTranslation([frame], dxMm, dyMm, labelWidthMm, labelHeightMm);
  return {
    x: {
      min: limit(frame.xMm + reach(-Infinity, 0).dxMm),
      max: limit(frame.xMm + reach(Infinity, 0).dxMm),
    },
    y: {
      min: limit(frame.yMm + reach(0, -Infinity).dyMm),
      max: limit(frame.yMm + reach(0, Infinity).dyMm),
    },
  };
}

/** A typed position, rounded, then held inside `positionLimits`. */
export function typedPosition(value: number, limits: Range): number {
  return clampNumber(roundMm(value), limits.min, limits.max);
}

type StackMove = 'up' | 'down' | 'front' | 'back';

/** Whether an arrange command would change the stack for these elements. */
export function selectionCanMove(
  elements: readonly LabelElement[],
  ids: readonly string[],
  to: StackMove,
): boolean {
  const next =
    to === 'up' || to === 'down'
      ? stepInStack(elements, ids, to)
      : moveToIndex(elements, ids, to === 'front' ? elements.length : 0);
  return !sameOrder(next, elements);
}

/** The stored lockAspect after a toggle; the type default is stored as absent. */
export function toggledAspectLock(
  element: Pick<LabelElement, 'type' | 'lockAspect'>,
): boolean | undefined {
  const next = !isAspectLocked(element);
  return next === isAspectLocked({ type: element.type }) ? undefined : next;
}
