import { countLabel as plural } from '@/lib/utils/plural';
import type { LabelData, PageSizeId, SheetConfig, SheetPreset } from '../../lib/types';
import { getSheetPreset } from '../../catalog/sheetPresets';
import type { SheetItem, SheetScope } from '../../lib/sheetItems';
import {
  cellSlot,
  computeGrid,
  describePrintOffset,
  gridBounds,
  sheetBleedMm,
  sheetPrintOffsetMm,
  slotRect,
  type SheetGrid,
  type SheetPlan,
} from '../../lib/sheetMath';
import { BINDING_TOKENS, usedTokens } from '../../lib/bindings';
import { PAGE_SIZES, PAGE_SIZE_OPTIONS, formatMm } from '../../lib/units';

export const SLOT_CAP = 400;
/** cropMarksForCell's default offset plus mark length. */
const CROP_MARK_REACH_MM = 1 + 3;
const SIZE_TOLERANCE_MM = 0.5;

const ZOOM_STEPS = [0.1, 0.25, 0.33, 0.5, 0.67, 0.75, 1, 1.25, 1.5, 2, 3, 4] as const;
export const MIN_ZOOM = ZOOM_STEPS[0];
export const MAX_ZOOM = ZOOM_STEPS[ZOOM_STEPS.length - 1];

export { formatMm };

export { plural };

export interface NumberBounds {
  min: number;
  max: number;
  integer?: boolean | undefined;
}

/**
 * Page margins and gaps as typed in the print sheet view and the export
 * dialog: the range a saved project keeps them in.
 */
export const SHEET_SPACING_FIELD = { min: 0, max: 2000, step: 0.5 } as const;

/**
 * The sheet change for choosing a label sheet, "" being the auto grid. A
 * preset brings its orientation along, so the auto grid keeps it afterwards.
 */
export function sheetPresetPatch(id: string): Partial<SheetConfig> | null {
  if (id === '') return { presetId: null };
  const preset = getSheetPreset(id);
  return preset ? { presetId: preset.id, orientation: preset.orientation } : null;
}

export interface SheetScopeOption {
  value: SheetScope;
  label: string;
  disabled: boolean;
  title?: string | undefined;
}

/** The "which designs" choices, worded alike in the sheet view and the export dialog. */
export function sheetScopeOptions(selectedCount: number): SheetScopeOption[] {
  const none = selectedCount === 0;
  return [
    { value: 'all', label: 'Everything on canvas', disabled: false },
    {
      value: 'selected',
      label: none ? 'Selected designs' : `Selected designs (${selectedCount})`,
      disabled: none,
      title: none ? 'Select designs on the canvas first' : undefined,
    },
    { value: 'run', label: 'One design × every product', disabled: false },
  ];
}

function parseNumberDraft(raw: string, bounds: NumberBounds): number | null {
  if (raw.trim() === '') return null;
  const parsed = Number(raw);
  if (!Number.isFinite(parsed)) return null;
  return bounds.integer ? Math.round(parsed) : parsed;
}

/**
 * What a sheet field commits while someone is still typing: nothing until the
 * text is in range, so the "8" of "80" is never rewritten to the minimum.
 */
export function liveNumberDraft(raw: string, bounds: NumberBounds): number | null {
  const value = parseNumberDraft(raw, bounds);
  return value !== null && value >= bounds.min && value <= bounds.max ? value : null;
}

/** What a sheet field commits on blur or Enter: the typed value, clamped. */
export function settleNumberDraft(raw: string, bounds: NumberBounds): number | null {
  const value = parseNumberDraft(raw, bounds);
  return value === null ? null : Math.min(bounds.max, Math.max(bounds.min, value));
}

/** Next preset zoom level above (1) or below (-1) the current one. */
export function stepZoom(current: number, direction: 1 | -1): number {
  if (direction > 0) return ZOOM_STEPS.find((step) => step > current + 1e-3) ?? MAX_ZOOM!;
  return [...ZOOM_STEPS].reverse().find((step) => step < current - 1e-3) ?? MIN_ZOOM;
}

/**
 * Largest zoom that shows the whole content inside the box, capped at max.
 * The floor defaults to the zoom control's lowest step, which is what the
 * sheet preview snaps to; callers that only fit artwork into a fixed box —
 * a thumbnail far smaller than a page-sized design — pass `min: 0`, or the
 * floor scales the artwork past the box and the overflow crops it.
 */
export function fitZoom(
  contentWidth: number,
  contentHeight: number,
  boxWidth: number,
  boxHeight: number,
  max: number,
  min: number = MIN_ZOOM,
): number {
  if (!(contentWidth > 0 && contentHeight > 0)) return 1;
  if (!(boxWidth > 0 && boxHeight > 0)) return 1;
  const zoom = Math.min(boxWidth / contentWidth, boxHeight / contentHeight);
  return Math.min(max, Math.max(min, zoom));
}

export interface SheetSlot {
  xMm: number;
  yMm: number;
  widthMm: number;
  heightMm: number;
}

function slotBox(grid: SheetGrid, slot: number): SheetSlot {
  const { xMm, yMm, widthMm, heightMm } = slotRect(grid, slot);
  return { xMm, yMm, widthMm, heightMm };
}

/** The unused label positions left on a page: every slot not in the occupied set. */
export function emptySlots(
  grid: SheetGrid,
  occupied: ReadonlySet<number>,
  cap = SLOT_CAP,
): SheetSlot[] {
  const perPage = Math.max(1, grid.perPage);
  if (perPage > cap) return [];
  const slots: SheetSlot[] = [];
  for (let slot = 0; slot < perPage; slot += 1) {
    if (!occupied.has(slot)) slots.push(slotBox(grid, slot));
  }
  return slots;
}

/** The slots a page of a plan fills, counting page one's skipped slots. */
export function occupiedSlots(plan: SheetPlan, page: number): Set<number> {
  const occupied = new Set<number>();
  for (const cell of plan.cells) {
    if (cell.page === page) occupied.add(cellSlot(plan.grid, cell));
  }
  if (page === 0) for (let slot = 0; slot < plan.startSlot; slot += 1) occupied.add(slot);
  return occupied;
}

/** Whether page one's slots can be shown as clickable start positions. */
export function canPickStartSlot(grid: SheetGrid, cap = SLOT_CAP): boolean {
  return grid.fits && grid.perPage <= cap;
}

/** Why a sheet can't be printed or downloaded yet, or null when it can. */
export function sheetBlockedReason(
  grid: Pick<SheetGrid, 'fits'>,
  itemCount: number,
): string | null {
  if (itemCount === 0) return 'Add a design to print first';
  if (!grid.fits) return 'The design doesn’t fit on the page yet — fix that first';
  return null;
}

/**
 * The pages a sheet preview offers. A layout that doesn't fit has no real
 * page count, so only its first page is shown, to show what spills over.
 */
export function previewPageCount(plan: Pick<SheetPlan, 'grid' | 'pageCount'>) {
  return plan.grid.fits ? plan.pageCount : 1;
}

/** Why the first label can't be picked on the preview, or null when it can. */
export function pickStartBlockedReason(
  grid: SheetGrid,
  itemCount: number,
  cap = SLOT_CAP,
): string | null {
  const blocked = sheetBlockedReason(grid, itemCount);
  if (blocked) return blocked;
  if (grid.perPage > cap)
    return 'Too many labels on this page to pick from — type the label number instead';
  return null;
}

/** The slot boxes page one leaves blank for labels already used. */
export function skippedSlots(
  plan: SheetPlan,
  page: number,
  cap = SLOT_CAP,
): Array<SheetSlot & { slot: number }> {
  if (page !== 0 || plan.grid.perPage > cap) return [];
  return Array.from({ length: plan.startSlot }, (_, slot) => ({
    slot,
    ...slotBox(plan.grid, slot),
  }));
}

/** Arrow-key movement through a page's slots in reading order, or null. */
export function nextSlot(
  grid: Pick<SheetGrid, 'columns' | 'perPage'>,
  current: number,
  key: string,
): number | null {
  const perPage = Math.max(1, grid.perPage);
  const columns = Math.max(1, grid.columns);
  const clamp = (slot: number) => Math.min(perPage - 1, Math.max(0, slot));
  switch (key) {
    case 'ArrowRight':
      return clamp(current + 1);
    case 'ArrowLeft':
      return clamp(current - 1);
    case 'ArrowDown':
      return current + columns < perPage ? current + columns : current;
    case 'ArrowUp':
      return current - columns >= 0 ? current - columns : current;
    case 'Home':
      return 0;
    case 'End':
      return perPage - 1;
    default:
      return null;
  }
}

const PRODUCT_TOKENS = new Set(
  BINDING_TOKENS.filter((token) => token.group === 'product' || token.group === 'price')
    .map((token) => token.id)
    .filter((id) => id !== 'currency'),
);

/** True when a design shows product fields that print empty without a product. */
export function needsProductBinding(data: LabelData): boolean {
  return data.elements.some((element) => {
    if (element.hidden) return false;
    if (element.type === 'price' || element.type === 'barcode' || element.type === 'qrcode') {
      return element.type === 'price' || element.source !== 'literal';
    }
    return (
      element.type === 'text' &&
      usedTokens(element.content).some((token) => PRODUCT_TOKENS.has(token))
    );
  });
}

export function unboundItemCount(items: readonly SheetItem[]): number {
  return items.filter((item) => item.product === null && needsProductBinding(item.data)).length;
}

interface SheetNoticeAction<Patch = Partial<SheetConfig>> {
  label: string;
  patch: Patch;
}

export interface SheetNotice<Patch = Partial<SheetConfig>> {
  id: string;
  tone: 'warning' | 'info';
  title: string;
  detail: string;
  actions: SheetNoticeAction<Patch>[];
}

function ceilHalf(value: number): number {
  return Math.ceil(value * 2 - 1e-9) / 2;
}

function autoGridFits(
  sheet: SheetConfig,
  patch: Partial<SheetConfig>,
  widthMm: number,
  heightMm: number,
): boolean {
  return computeGrid({ ...sheet, ...patch, presetId: null }, widthMm, heightMm).fits;
}

function fitActions(sheet: SheetConfig, widthMm: number, heightMm: number): SheetNoticeAction[] {
  const actions: SheetNoticeAction[] = [];
  const flipped: SheetConfig['orientation'] =
    sheet.orientation === 'portrait' ? 'landscape' : 'portrait';
  const orientations: SheetConfig['orientation'][] = [sheet.orientation, flipped];
  if (autoGridFits(sheet, { orientation: flipped }, widthMm, heightMm))
    actions.push({
      label: `Switch to ${flipped}`,
      patch: { orientation: flipped },
    });

  const current = PAGE_SIZES[sheet.pageSizeId] ?? PAGE_SIZES.A4;
  const area = (id: PageSizeId) => PAGE_SIZES[id].widthMm * PAGE_SIZES[id].heightMm;
  const larger = PAGE_SIZE_OPTIONS.filter(
    (id) =>
      id !== 'CUSTOM' && id !== sheet.pageSizeId && area(id) > current.widthMm * current.heightMm,
  ).sort((a, b) => area(a) - area(b));
  for (const id of larger) {
    const orientation = orientations.find((candidate) =>
      autoGridFits(sheet, { pageSizeId: id, orientation: candidate }, widthMm, heightMm),
    );
    if (orientation) {
      actions.push({
        label: `Use ${PAGE_SIZES[id].name} ${orientation}`,
        patch: { pageSizeId: id, orientation },
      });
      break;
    }
  }

  const margins = sheet.marginMm;
  const tightMargins = { top: 5, right: 5, bottom: 5, left: 5 };
  if (
    actions.length < 2 &&
    Math.max(margins.top, margins.right, margins.bottom, margins.left) > 5 &&
    autoGridFits(sheet, { marginMm: tightMargins }, widthMm, heightMm)
  )
    actions.push({
      label: 'Narrow margins to 5 mm',
      patch: { marginMm: tightMargins },
    });

  if (
    actions.length < 2 &&
    sheetBleedMm(sheet) > 0 &&
    autoGridFits(sheet, { bleedMm: 0 }, widthMm, heightMm)
  )
    actions.push({ label: 'Remove bleed', patch: { bleedMm: 0 } });

  return actions.slice(0, 2);
}

/**
 * Plain-language checks for a print sheet, each with the one-click fixes that
 * resolve it. Shared by the Print sheet view and the export dialog.
 */
export function sheetNotices(input: {
  sheet: SheetConfig;
  plan: SheetPlan;
  preset: SheetPreset | null;
  labelWidthMm: number;
  labelHeightMm: number;
  itemCount: number;
  mixedSizes: boolean;
  unboundCount: number;
}): SheetNotice[] {
  const { sheet, plan, preset, labelWidthMm, labelHeightMm, itemCount } = input;
  if (itemCount === 0) return [];
  const { grid } = plan;
  const notices: SheetNotice[] = [];
  const size = `${formatMm(labelWidthMm)} × ${formatMm(labelHeightMm)} mm`;

  if (!grid.fits) {
    if (preset) {
      notices.push({
        id: 'preset-fit',
        tone: 'warning',
        title: grid.warning ?? `${preset.name} does not fit on its page`,
        detail:
          'The label sheet is larger than its paper. Switch to the auto grid to lay the designs out yourself.',
        actions: [{ label: 'Use auto grid', patch: { presetId: null } }],
      });
    } else {
      const usableW = grid.pageWidthMm - sheet.marginMm.left - sheet.marginMm.right;
      const usableH = grid.pageHeightMm - sheet.marginMm.top - sheet.marginMm.bottom;
      const actions = fitActions(sheet, labelWidthMm, labelHeightMm);
      const bleedMm = sheetBleedMm(sheet);
      const bleed = bleedMm > 0 ? ` plus ${formatMm(bleedMm)} mm bleed` : '';
      notices.push({
        id: 'fit',
        tone: 'warning',
        title: grid.warning ?? 'The design does not fit on the page',
        detail: `A ${size} design${bleed} needs more room than the ${formatMm(Math.max(0, usableW))} × ${formatMm(Math.max(0, usableH))} mm printable area.${actions.length === 0 ? ' Choose a larger or custom page size.' : ''}`,
        actions,
      });
    }
  }

  if (preset && grid.fits) {
    const wider = labelWidthMm - preset.labelWidthMm > SIZE_TOLERANCE_MM;
    const taller = labelHeightMm - preset.labelHeightMm > SIZE_TOLERANCE_MM;
    const presetSize = `${formatMm(preset.labelWidthMm)} × ${formatMm(preset.labelHeightMm)} mm`;
    if (wider || taller) {
      notices.push({
        id: 'preset-overflow',
        tone: 'warning',
        title: 'Designs are bigger than this sheet’s labels',
        detail: `A ${size} design spills past the ${presetSize} labels and prints onto its neighbours. Resize the design, or switch to the auto grid.`,
        actions: [{ label: 'Use auto grid', patch: { presetId: null } }],
      });
    } else if (
      preset.labelWidthMm - labelWidthMm > SIZE_TOLERANCE_MM ||
      preset.labelHeightMm - labelHeightMm > SIZE_TOLERANCE_MM
    ) {
      notices.push({
        id: 'preset-underfill',
        tone: 'info',
        title: 'Designs are smaller than the labels',
        detail: `Each ${size} design is centred on a ${presetSize} label, leaving a white border around it.`,
        actions: [],
      });
    }
  }

  if (sheet.cropMarks && grid.fits) {
    const reach = CROP_MARK_REACH_MM + Math.max(0, sheet.bleedMm);
    const crowdedX = grid.columns > 1 && grid.gutterXMm < reach - 1e-6;
    const crowdedY = grid.rows > 1 && grid.gutterYMm < reach - 1e-6;
    if (crowdedX || crowdedY) {
      const gap = Math.min(
        crowdedX ? grid.gutterXMm : Infinity,
        crowdedY ? grid.gutterYMm : Infinity,
      );
      const actions: SheetNoticeAction[] = [
        {
          label: 'Use cut lines instead',
          patch: { cropMarks: false, cutLines: true },
        },
      ];
      if (!preset) {
        const needed = ceilHalf(Math.max(0, reach - 2 * Math.max(0, sheet.bleedMm)));
        actions.push({
          label: `Widen gap to ${formatMm(needed)} mm`,
          patch: {
            gutterMm: {
              x: crowdedX ? Math.max(sheet.gutterMm.x, needed) : sheet.gutterMm.x,
              y: crowdedY ? Math.max(sheet.gutterMm.y, needed) : sheet.gutterMm.y,
            },
          },
        });
      }
      notices.push({
        id: 'crop-overlap',
        tone: 'warning',
        title: 'Crop marks will print over neighbouring designs',
        detail: `Crop marks need ${formatMm(reach)} mm of clear space between designs, but the gap is ${formatMm(gap)} mm.`,
        actions,
      });
    }
  }

  const nudge = describePrintOffset(sheetPrintOffsetMm(sheet));
  if (grid.fits && nudge) {
    const bounds = gridBounds(grid);
    const edge = 1e-6;
    if (
      bounds.left < -edge ||
      bounds.top < -edge ||
      bounds.right > grid.pageWidthMm + edge ||
      bounds.bottom > grid.pageHeightMm + edge
    )
      notices.push({
        id: 'offset-clip',
        tone: 'warning',
        title: 'The printer nudge pushes designs off the paper',
        detail: `Moving everything ${nudge} puts the outer designs past the page edge, where they are cut off.`,
        actions: [{ label: 'Remove nudge', patch: { printOffsetMm: { x: 0, y: 0 } } }],
      });
  }

  if (plan.startSlot > 0) {
    notices.push({
      id: 'start-slot',
      tone: 'info',
      title: `Printing starts at label ${plan.startSlot + 1}`,
      detail: `${plan.startSlot === 1 ? 'The first label on page 1 stays' : `The first ${plan.startSlot} labels on page 1 stay`} blank for a partly used sheet.`,
      actions: [{ label: 'Start at label 1', patch: { startSlot: 0 } }],
    });
  }

  if (input.mixedSizes) {
    notices.push({
      id: 'mixed',
      tone: 'warning',
      title: 'Designs come in different sizes',
      detail: `The grid is sized for the first design (${size}), so larger ones overlap. Print one size at a time, or export “Print-ready designs” for exact trim sizes.`,
      actions: [],
    });
  }

  if (input.unboundCount > 0) {
    notices.push({
      id: 'unbound',
      tone: 'info',
      title: `${plural(input.unboundCount, 'design has', 'designs have')} no product`,
      detail:
        'Product fields such as the name and price will print empty. Bind a product from the Products panel.',
      actions: [],
    });
  }

  return notices;
}
