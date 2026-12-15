import type {
  Frame,
  LabelBackground,
  Mm,
  ResolvedPrimitive,
  SheetConfig,
  SheetPreset,
} from '../types';
import { resolvePageSize } from './units';

export interface SheetCell {
  index: number;
  page: number;
  row: number;
  column: number;
  xMm: Mm;
  yMm: Mm;
  widthMm: Mm;
  heightMm: Mm;
}

/** Top-left of a label centred in its cell. Preview and PDF must share this. */
export function cellOrigin(
  cell: Pick<SheetCell, 'xMm' | 'yMm' | 'widthMm' | 'heightMm'>,
  widthMm: Mm,
  heightMm: Mm,
): { xMm: Mm; yMm: Mm } {
  return {
    xMm: cell.xMm + (cell.widthMm - widthMm) / 2,
    yMm: cell.yMm + (cell.heightMm - heightMm) / 2,
  };
}

export interface CropMarkSegment {
  x1Mm: Mm;
  y1Mm: Mm;
  x2Mm: Mm;
  y2Mm: Mm;
}

export interface SheetGrid {
  pageWidthMm: Mm;
  pageHeightMm: Mm;
  columns: number;
  rows: number;
  perPage: number;
  cellWidthMm: Mm;
  cellHeightMm: Mm;
  originXMm: Mm;
  originYMm: Mm;
  gutterXMm: Mm;
  gutterYMm: Mm;
  fits: boolean;
  warning?: string | undefined;
}

export interface SheetPlan {
  grid: SheetGrid;
  cells: SheetCell[];
  pageCount: number;
  /** Slots left blank at the start of page one, after clamping. */
  startSlot: number;
}

const FIT_EPSILON = 1e-6;

export const PRINT_OFFSET_LIMIT_MM = 10;
export const MAX_START_SLOT = 9_999;

function clampOffset(value: unknown): Mm {
  if (typeof value !== 'number' || !Number.isFinite(value)) return 0;
  return Math.min(PRINT_OFFSET_LIMIT_MM, Math.max(-PRINT_OFFSET_LIMIT_MM, value)) || 0;
}

/** The printer nudge, clamped to ±10 mm; absent or invalid is no nudge. */
export function sheetPrintOffsetMm(config: Pick<SheetConfig, 'printOffsetMm'>): { x: Mm; y: Mm } {
  return {
    x: clampOffset(config.printOffsetMm?.x),
    y: clampOffset(config.printOffsetMm?.y),
  };
}

/** The first slot used on page one, kept inside the page's slots. */
export function sheetStartSlot(config: Pick<SheetConfig, 'startSlot'>, perPage: number): number {
  const raw = config.startSlot;
  const slot = typeof raw === 'number' && Number.isFinite(raw) ? Math.floor(raw) : 0;
  const slots = Number.isFinite(perPage) ? Math.max(1, Math.floor(perPage)) : 1;
  return Math.min(Math.max(0, slot), slots - 1);
}

/** "1.5 mm right, 0.5 mm up"; null when the nudge is zero. */
export function describePrintOffset(offset: { x: Mm; y: Mm }): string | null {
  const amount = (value: number) => `${String(Number(Math.abs(value).toFixed(2)))} mm`;
  const parts: string[] = [];
  if (Math.abs(offset.x) >= 0.005)
    parts.push(`${amount(offset.x)} ${offset.x > 0 ? 'right' : 'left'}`);
  if (Math.abs(offset.y) >= 0.005)
    parts.push(`${amount(offset.y)} ${offset.y > 0 ? 'down' : 'up'}`);
  return parts.length > 0 ? parts.join(', ') : null;
}

const PHYSICAL_SHEET_KEYS = ['pageSizeId', 'presetId', 'orientation'] as const;

/**
 * Applies a sheet settings change. A different paper or label sheet has its own
 * slots, so the start slot returns to the first label unless the patch sets it.
 */
export function mergeSheetPatch(current: SheetConfig, patch: Partial<SheetConfig>): SheetConfig {
  const next = { ...current, ...patch };
  const newSheet = PHYSICAL_SHEET_KEYS.some((key) => key in patch && patch[key] !== current[key]);
  if (newSheet && !('startSlot' in patch) && (current.startSlot ?? 0) !== 0) next.startSlot = 0;
  return next;
}

function positive(value: number, fallback = 0): number {
  return Number.isFinite(value) && value > 0 ? value : fallback;
}

function nonNegative(value: number): number {
  return Number.isFinite(value) && value > 0 ? value : 0;
}

/** Bleed is a crop-mark setting: without marks it no longer spaces the grid. */
export function sheetBleedMm(config: Pick<SheetConfig, 'cropMarks' | 'bleedMm'>): Mm {
  return config.cropMarks ? nonNegative(config.bleedMm) : 0;
}

/** How far a label's artwork runs past each edge of its trim. */
export interface LabelBleed {
  left: Mm;
  top: Mm;
  right: Mm;
  bottom: Mm;
}

export const NO_BLEED: LabelBleed = { left: 0, top: 0, right: 0, bottom: 0 };

export function hasBleed(bleed: LabelBleed): boolean {
  return bleed.left > 0 || bleed.top > 0 || bleed.right > 0 || bleed.bottom > 0;
}

/** Artwork this close to a trim edge counts as touching it. */
const TRIM_TOUCH_MM = 0.01;

/**
 * The frame full-bleed artwork prints with under a sheet bleed, or null when
 * the primitive keeps its own. An unrotated, square-cornered filled
 * rectangle (solid or gradient, without outline or shadow) that touches a
 * trim edge grows past it by that edge's bleed, so a cut just outside the
 * mark leaves no paper-coloured sliver. Text, images, codes and rounded,
 * rotated or outlined shapes print as designed.
 */
export function bleedArtworkFrame(
  primitive: ResolvedPrimitive,
  label: { widthMm: Mm; heightMm: Mm },
  bleed: LabelBleed,
): Frame | null {
  if (primitive.kind !== 'rect' || !hasBleed(bleed)) return null;
  if ((primitive.frame.rotationDeg ?? 0) % 360 !== 0) return null;
  if (primitive.radiusMm > TRIM_TOUCH_MM) return null;
  if (primitive.stroke || primitive.shadow) return null;
  if (!primitive.gradient && !primitive.fill) return null;
  const { xMm, yMm, wMm, hMm } = primitive.frame;
  const right = xMm + wMm;
  const bottom = yMm + hMm;
  if (!(wMm > 0 && hMm > 0)) return null;
  if (right <= 0 || bottom <= 0) return null;
  if (xMm >= label.widthMm || yMm >= label.heightMm) return null;
  const left = xMm <= TRIM_TOUCH_MM ? Math.min(xMm, -bleed.left) : xMm;
  const top = yMm <= TRIM_TOUCH_MM ? Math.min(yMm, -bleed.top) : yMm;
  const grownRight =
    right >= label.widthMm - TRIM_TOUCH_MM ? Math.max(right, label.widthMm + bleed.right) : right;
  const grownBottom =
    bottom >= label.heightMm - TRIM_TOUCH_MM
      ? Math.max(bottom, label.heightMm + bleed.bottom)
      : bottom;
  if (left === xMm && top === yMm && grownRight === right && grownBottom === bottom) return null;
  return {
    xMm: left,
    yMm: top,
    wMm: grownRight - left,
    hMm: grownBottom - top,
  };
}

/**
 * How far a label on the sheet carries its background and artwork past its
 * trim. Each edge takes the sheet bleed, cut back to half the space before the
 * neighbouring label and to the page edge, so it never prints on another
 * label. A label with rounded corners keeps its trim outline and takes none.
 */
export function labelBleed(
  grid: SheetGrid,
  cell: Pick<SheetCell, 'row' | 'column' | 'xMm' | 'yMm' | 'widthMm' | 'heightMm'>,
  label: {
    widthMm: Mm;
    heightMm: Mm;
    background: Pick<LabelBackground, 'radiusMm'>;
  },
  bleedMm: Mm,
): LabelBleed {
  const bleed = nonNegative(bleedMm);
  const radius = label.background.radiusMm ?? 0;
  const rounded = Math.min(radius, label.widthMm / 2, label.heightMm / 2) > 0.01;
  if (bleed === 0 || rounded) return NO_BLEED;

  const origin = cellOrigin(cell, label.widthMm, label.heightMm);
  const halfGapX = (grid.cellWidthMm + grid.gutterXMm - label.widthMm) / 2;
  const halfGapY = (grid.cellHeightMm + grid.gutterYMm - label.heightMm) / 2;
  const reach = (room: number, neighbour: boolean, halfGap: number) =>
    Math.max(0, Math.min(bleed, room, neighbour ? halfGap : bleed)) || 0;
  return {
    left: reach(origin.xMm, cell.column > 0, halfGapX),
    right: reach(
      grid.pageWidthMm - origin.xMm - label.widthMm,
      cell.column < grid.columns - 1,
      halfGapX,
    ),
    top: reach(origin.yMm, cell.row > 0, halfGapY),
    bottom: reach(
      grid.pageHeightMm - origin.yMm - label.heightMm,
      cell.row < grid.rows - 1,
      halfGapY,
    ),
  };
}

function countFor(usable: number, pitch: number, gutter: number): number {
  const stride = pitch + gutter;
  if (stride <= 0) return 1;
  return Math.max(1, Math.floor((usable + gutter) / stride));
}

export function computeGrid(
  config: SheetConfig,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
  preset?: SheetPreset | null,
): SheetGrid {
  if (preset && config.presetId === preset.id) {
    const page = resolvePageSize({
      pageSizeId: preset.pageSizeId,
      customPageWidthMm: config.customPageWidthMm,
      customPageHeightMm: config.customPageHeightMm,
      orientation: preset.orientation,
    });
    const columns = Math.max(1, Math.floor(positive(preset.columns, 1)));
    const rows = Math.max(1, Math.floor(positive(preset.rows, 1)));
    const gutterXMm = nonNegative(preset.gutterXMm);
    const gutterYMm = nonNegative(preset.gutterYMm);
    const cellWidthMm = positive(preset.labelWidthMm);
    const cellHeightMm = positive(preset.labelHeightMm);
    const originXMm = nonNegative(preset.marginLeftMm);
    const originYMm = nonNegative(preset.marginTopMm);
    const spanW = columns * cellWidthMm + (columns - 1) * gutterXMm;
    const spanH = rows * cellHeightMm + (rows - 1) * gutterYMm;
    const fits =
      originXMm + spanW <= page.widthMm + FIT_EPSILON &&
      originYMm + spanH <= page.heightMm + FIT_EPSILON;
    const offset = sheetPrintOffsetMm(config);

    return {
      pageWidthMm: page.widthMm,
      pageHeightMm: page.heightMm,
      columns,
      rows,
      perPage: columns * rows,
      cellWidthMm,
      cellHeightMm,
      originXMm: originXMm + offset.x,
      originYMm: originYMm + offset.y,
      gutterXMm,
      gutterYMm,
      fits,
      ...(fits ? {} : { warning: `${preset.name} does not fit on the selected page` }),
    };
  }

  const page = resolvePageSize(config);
  const bleedMm = sheetBleedMm(config);
  const gutterX = nonNegative(config.gutterMm.x);
  const gutterY = nonNegative(config.gutterMm.y);
  const marginLeft = nonNegative(config.marginMm.left);
  const marginRight = nonNegative(config.marginMm.right);
  const marginTop = nonNegative(config.marginMm.top);
  const marginBottom = nonNegative(config.marginMm.bottom);

  const usableW = page.widthMm - marginLeft - marginRight;
  const usableH = page.heightMm - marginTop - marginBottom;

  const cellWidthMm = positive(labelWidthMm);
  const cellHeightMm = positive(labelHeightMm);
  const pitchW = cellWidthMm + 2 * bleedMm;
  const pitchH = cellHeightMm + 2 * bleedMm;

  const columns = countFor(usableW, pitchW, gutterX);
  const rows = countFor(usableH, pitchH, gutterY);

  const tooWide = pitchW > usableW + FIT_EPSILON;
  const tooTall = pitchH > usableH + FIT_EPSILON;
  const fits = !tooWide && !tooTall;

  let warning: string | undefined;
  if (tooWide && tooTall) warning = 'Label is larger than the printable area';
  else if (tooWide) warning = 'Label is wider than the printable area';
  else if (tooTall) warning = 'Label is taller than the printable area';

  let originXMm = marginLeft + bleedMm;
  let originYMm = marginTop + bleedMm;
  if (config.centerOnPage) {
    const leftoverX = usableW - (columns * pitchW + (columns - 1) * gutterX);
    const leftoverY = usableH - (rows * pitchH + (rows - 1) * gutterY);
    originXMm += Math.max(0, leftoverX) / 2;
    originYMm += Math.max(0, leftoverY) / 2;
  }
  const offset = sheetPrintOffsetMm(config);
  originXMm += offset.x;
  originYMm += offset.y;

  return {
    pageWidthMm: page.widthMm,
    pageHeightMm: page.heightMm,
    columns,
    rows,
    perPage: columns * rows,
    cellWidthMm,
    cellHeightMm,
    originXMm,
    originYMm,
    gutterXMm: gutterX + 2 * bleedMm,
    gutterYMm: gutterY + 2 * bleedMm,
    fits,
    ...(warning ? { warning } : {}),
  };
}

/** Where slot N of a page sits, counting left to right, top to bottom. */
export function slotRect(
  grid: SheetGrid,
  slot: number,
): Pick<SheetCell, 'row' | 'column' | 'xMm' | 'yMm' | 'widthMm' | 'heightMm'> {
  const columns = Math.max(1, grid.columns);
  const row = Math.floor(slot / columns);
  const column = slot % columns;
  return {
    row,
    column,
    xMm: grid.originXMm + column * (grid.cellWidthMm + grid.gutterXMm),
    yMm: grid.originYMm + row * (grid.cellHeightMm + grid.gutterYMm),
    widthMm: grid.cellWidthMm,
    heightMm: grid.cellHeightMm,
  };
}

/** The slot a planned cell occupies on its page. */
export function cellSlot(
  grid: Pick<SheetGrid, 'columns'>,
  cell: Pick<SheetCell, 'row' | 'column'>,
): number {
  return cell.row * Math.max(1, grid.columns) + cell.column;
}

export function planSheet(
  config: SheetConfig,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
  itemCount: number,
  preset?: SheetPreset | null,
): SheetPlan {
  const grid = computeGrid(config, labelWidthMm, labelHeightMm, preset);
  const total = Number.isFinite(itemCount) ? Math.max(0, Math.floor(itemCount)) : 0;
  const perPage = Math.max(1, grid.perPage);
  const startSlot = sheetStartSlot(config, perPage);

  const cells: SheetCell[] = [];
  for (let index = 0; index < total; index += 1) {
    const position = index + startSlot;
    cells.push({
      index,
      page: Math.floor(position / perPage),
      ...slotRect(grid, position % perPage),
    });
  }

  return {
    grid,
    cells,
    pageCount: Math.max(1, Math.ceil((total + startSlot) / perPage)),
    startSlot,
  };
}

/** The outer edges of every slot on a page, nudge included. */
export function gridBounds(grid: SheetGrid): {
  left: Mm;
  top: Mm;
  right: Mm;
  bottom: Mm;
} {
  const last = slotRect(grid, Math.max(1, grid.perPage) - 1);
  return {
    left: grid.originXMm,
    top: grid.originYMm,
    right: last.xMm + last.widthMm,
    bottom: last.yMm + last.heightMm,
  };
}

export function cropMarksForCell(
  cell: SheetCell,
  bleedMm: Mm,
  markLengthMm = 3,
  offsetMm = 1,
): CropMarkSegment[] {
  const gap = nonNegative(offsetMm) + nonNegative(bleedMm);
  const length = positive(markLengthMm, 3);
  const left = cell.xMm;
  const right = cell.xMm + cell.widthMm;
  const top = cell.yMm;
  const bottom = cell.yMm + cell.heightMm;

  const outerLeft = left - gap;
  const outerRight = right + gap;
  const outerTop = top - gap;
  const outerBottom = bottom + gap;

  return [
    { x1Mm: outerLeft - length, y1Mm: top, x2Mm: outerLeft, y2Mm: top },
    { x1Mm: left, y1Mm: outerTop - length, x2Mm: left, y2Mm: outerTop },
    { x1Mm: outerRight, y1Mm: top, x2Mm: outerRight + length, y2Mm: top },
    { x1Mm: right, y1Mm: outerTop - length, x2Mm: right, y2Mm: outerTop },
    { x1Mm: outerLeft - length, y1Mm: bottom, x2Mm: outerLeft, y2Mm: bottom },
    { x1Mm: left, y1Mm: outerBottom, x2Mm: left, y2Mm: outerBottom + length },
    { x1Mm: outerRight, y1Mm: bottom, x2Mm: outerRight + length, y2Mm: bottom },
    { x1Mm: right, y1Mm: outerBottom, x2Mm: right, y2Mm: outerBottom + length },
  ];
}

function dedupe(values: number[]): number[] {
  const seen = new Set<string>();
  const out: number[] = [];
  for (const value of values) {
    const key = (Math.round(value * 1000) / 1000).toFixed(3);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(value);
  }
  return out.sort((a, b) => a - b);
}

/** Full-length trim lines through the rows and columns the given cells use. */
export function cutLinesForCells(
  grid: SheetGrid,
  cells: ReadonlyArray<Pick<SheetCell, 'row' | 'column'>>,
): CropMarkSegment[] {
  if (cells.length === 0) return [];
  const strideX = grid.cellWidthMm + grid.gutterXMm;
  const strideY = grid.cellHeightMm + grid.gutterYMm;
  const columns = new Set(cells.map((cell) => cell.column));
  const rows = new Set(cells.map((cell) => cell.row));

  const xs: number[] = [];
  for (const column of columns) {
    const left = grid.originXMm + column * strideX;
    xs.push(left, left + grid.cellWidthMm);
  }
  const ys: number[] = [];
  for (const row of rows) {
    const top = grid.originYMm + row * strideY;
    ys.push(top, top + grid.cellHeightMm);
  }

  const uniqueXs = dedupe(xs);
  const uniqueYs = dedupe(ys);
  const minX = uniqueXs[0] ?? grid.originXMm;
  const maxX = uniqueXs[uniqueXs.length - 1] ?? grid.originXMm;
  const minY = uniqueYs[0] ?? grid.originYMm;
  const maxY = uniqueYs[uniqueYs.length - 1] ?? grid.originYMm;

  const segments: CropMarkSegment[] = [];
  for (const x of uniqueXs) {
    segments.push({ x1Mm: x, y1Mm: minY, x2Mm: x, y2Mm: maxY });
  }
  for (const y of uniqueYs) {
    segments.push({ x1Mm: minX, y1Mm: y, x2Mm: maxX, y2Mm: y });
  }
  return segments;
}

export const MAX_PRINT_COPIES = 999;

/** A usable copy count: a whole number from 1 to MAX_PRINT_COPIES. */
export function isPrintCopies(value: unknown): value is number {
  return (
    typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= MAX_PRINT_COPIES
  );
}

export function clampPrintCopies(value: number): number {
  return Number.isFinite(value) ? Math.min(MAX_PRINT_COPIES, Math.max(1, Math.floor(value))) : 1;
}

/**
 * Repeats each item by the sheet-wide count, unless `copiesOf` gives that item
 * its own count, which replaces the sheet-wide one rather than multiplying it.
 */
export function expandRunItems<T>(
  items: readonly T[],
  copiesPerProduct: number,
  copiesOf?: (item: T) => number | undefined,
): T[] {
  const fallback = clampPrintCopies(copiesPerProduct);
  const out: T[] = [];
  for (const item of items) {
    const own = copiesOf?.(item);
    const copies = own === undefined ? fallback : clampPrintCopies(own);
    for (let i = 0; i < copies; i += 1) out.push(item);
  }
  return out;
}
