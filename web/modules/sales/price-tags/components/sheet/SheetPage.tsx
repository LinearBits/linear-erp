import {
  memo,
  useEffect,
  useMemo,
  useRef,
  useState,
  type JSX,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import { AlertTriangleIcon, InfoIcon } from 'lucide-react';
import type { ResolvedLabel, SheetConfig } from '../../lib/types';
import type { SheetItem } from '../../lib/sheetItems';
import {
  cellOrigin,
  cropMarksForCell,
  cutLinesForCells,
  labelBleed,
  sheetBleedMm,
  sheetPrintOffsetMm,
  slotRect,
  type CropMarkSegment,
  type LabelBleed,
  type SheetCell,
  type SheetGrid,
  type SheetPlan,
} from '../../lib/sheetMath';
import { getSheetPreset } from '../../catalog/sheetPresets';
import { MM_TO_PX } from '../../lib/units';
import { LabelCanvas } from '../label/LabelCanvas';
import {
  canPickStartSlot,
  emptySlots,
  formatMm,
  nextSlot,
  occupiedSlots,
  plural,
  previewPageCount,
  skippedSlots,
  type SheetNotice,
} from './sheetPreviewModel';

const CELL_CAP = 200;
/** Matches the PDF's MARK_WIDTH so the preview line weight reads the same. */
const PRINT_MARK_WIDTH_MM = 0.2;

function markLines(segments: CropMarkSegment[], k: number, className: string, prefix: string) {
  return segments.map((segment, index) => (
    <line
      key={`${prefix}-${index}`}
      className={className}
      x1={segment.x1Mm * k}
      y1={segment.y1Mm * k}
      x2={segment.x2Mm * k}
      y2={segment.y2Mm * k}
    />
  ));
}

function SlotPicker({
  grid,
  startSlot,
  k,
  onPick,
  onCancel,
}: {
  grid: SheetGrid;
  startSlot: number;
  k: number;
  onPick(slot: number): void;
  onCancel?: (() => void) | undefined;
}) {
  const perPage = Math.max(1, grid.perPage);
  const [focusSlot, setFocusSlot] = useState<number | null>(null);
  const buttons = useRef(new Map<number, HTMLButtonElement>());
  const tabStop = focusSlot !== null && focusSlot < perPage ? focusSlot : startSlot;

  const initialSlot = useRef(startSlot);
  useEffect(() => {
    buttons.current.get(initialSlot.current)?.focus();
  }, []);

  const handleKey = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (event.key === 'Escape' && onCancel) {
      event.preventDefault();
      event.stopPropagation();
      onCancel();
      return;
    }
    const next = nextSlot(grid, tabStop, event.key);
    if (next === null) return;
    event.preventDefault();
    event.stopPropagation();
    setFocusSlot(next);
    buttons.current.get(next)?.focus();
  };

  return (
    <div
      className="sheet-page__picker"
      role="group"
      aria-label="First label to print. Arrow keys move, Enter starts printing there, Escape cancels."
      onKeyDown={handleKey}
    >
      {Array.from({ length: perPage }, (_, slot) => {
        const rect = slotRect(grid, slot);
        const current = slot === startSlot;
        return (
          <button
            key={slot}
            ref={(node) => {
              if (node) buttons.current.set(slot, node);
              else buttons.current.delete(slot);
            }}
            type="button"
            className="sheet-page__pick"
            style={{
              left: rect.xMm * k,
              top: rect.yMm * k,
              width: rect.widthMm * k,
              height: rect.heightMm * k,
            }}
            tabIndex={slot === tabStop ? 0 : -1}
            aria-label={`Start at label ${slot + 1}`}
            aria-pressed={current}
            title={current ? 'Printing starts here' : 'Start printing here'}
            data-hint={current ? 'Starts here' : 'Start here'}
            onFocus={() => setFocusSlot(slot)}
            onClick={() => (current ? onCancel?.() : onPick(slot))}
          />
        );
      })}
    </div>
  );
}

export interface SheetPageProps {
  plan: SheetPlan;
  sheet: SheetConfig;
  items: readonly SheetItem[];
  page: number;
  zoom: number;
  resolveItem(item: SheetItem): ResolvedLabel;
  showGuides?: boolean | undefined;
  cellCap?: number | undefined;
  /** Draw a code's error box, which no export prints; the view keeps it as a flag. */
  showCodeErrors?: boolean | undefined;
  /**
   * Pick mode: page one's slots become buttons that choose where printing
   * starts. Pass it only while the person has asked to choose a slot.
   */
  onPickSlot?: ((slot: number) => void) | undefined;
  onCancelPick?: (() => void) | undefined;
}

/**
 * One physical page exactly as the PDF lays it out: the paper, every design at
 * its cell origin, and the printed crop marks and cut lines. Margin and free
 * slot outlines are on-screen guides only.
 */
export const SheetPage = memo(function SheetPage({
  plan,
  sheet,
  items,
  page,
  zoom,
  resolveItem,
  showGuides = true,
  cellCap = CELL_CAP,
  showCodeErrors = true,
  onPickSlot,
  onCancelPick,
}: SheetPageProps) {
  const { grid } = plan;
  const k = MM_TO_PX * zoom;
  const width = grid.pageWidthMm * k;
  const height = grid.pageHeightMm * k;
  const autoGrid = getSheetPreset(sheet.presetId) === null;
  const offset = sheetPrintOffsetMm(sheet);
  const bleedMm = sheetBleedMm(sheet);
  // Equal bleeds share one object, so a sheet change that leaves a cell's
  // bleed alone does not redraw its memoised canvas.
  const [bleeds] = useState(() => new Map<string, LabelBleed>());
  const cellBleed = (cell: SheetCell, resolved: ResolvedLabel) => {
    const bleed = labelBleed(grid, cell, resolved, bleedMm);
    const key = `${bleed.left} ${bleed.top} ${bleed.right} ${bleed.bottom}`;
    const kept = bleeds.get(key) ?? bleed;
    bleeds.set(key, kept);
    return kept;
  };

  const pageCells = useMemo(() => plan.cells.filter((cell) => cell.page === page), [plan, page]);
  const shownCells = useMemo(() => pageCells.slice(0, cellCap), [pageCells, cellCap]);
  const truncated = pageCells.length > cellCap;

  const cutSegments = useMemo(
    () => (sheet.cutLines ? cutLinesForCells(grid, pageCells) : []),
    [sheet.cutLines, grid, pageCells],
  );
  const cropSegments = useMemo(
    () =>
      sheet.cropMarks ? shownCells.flatMap((cell) => cropMarksForCell(cell, sheet.bleedMm)) : [],
    [sheet.cropMarks, sheet.bleedMm, shownCells],
  );
  const guides = showGuides && grid.fits;
  const slots = useMemo(
    () => (guides ? emptySlots(grid, occupiedSlots(plan, page)) : []),
    [guides, grid, plan, page],
  );
  const skipped = useMemo(() => (guides ? skippedSlots(plan, page) : []), [guides, plan, page]);
  const markWidth = Math.max(1, PRINT_MARK_WIDTH_MM * k);
  const picking = onPickSlot !== undefined && showGuides && page === 0 && canPickStartSlot(grid);

  return (
    <div
      className="sheet-page"
      style={{ width, height }}
      role={picking ? 'group' : 'img'}
      aria-label={`Page ${page + 1} of ${previewPageCount(plan)}: ${plural(pageCells.length, 'design', 'designs')} on ${formatMm(grid.pageWidthMm)} × ${formatMm(grid.pageHeightMm)} mm paper`}
    >
      {showGuides && autoGrid ? (
        <div
          className="sheet-page__margins"
          style={{
            left: (sheet.marginMm.left + offset.x) * k,
            top: (sheet.marginMm.top + offset.y) * k,
            right: (sheet.marginMm.right - offset.x) * k,
            bottom: (sheet.marginMm.bottom - offset.y) * k,
          }}
        />
      ) : null}
      {skipped.map((slot) => (
        <div
          key={`skip-${slot.slot}`}
          className="sheet-page__skip"
          style={{
            left: slot.xMm * k,
            top: slot.yMm * k,
            width: slot.widthMm * k,
            height: slot.heightMm * k,
          }}
        />
      ))}
      {slots.map((slot, index) => (
        <div
          key={`slot-${index}`}
          className="sheet-page__slot"
          style={{
            left: slot.xMm * k,
            top: slot.yMm * k,
            width: slot.widthMm * k,
            height: slot.heightMm * k,
          }}
        />
      ))}
      {shownCells.map((cell) => {
        const item = items[cell.index];
        if (!item) return null;
        const resolved = resolveItem(item);
        const origin = cellOrigin(cell, resolved.widthMm, resolved.heightMm);
        return (
          <div
            key={cell.index}
            className="sheet-page__cell"
            style={{ left: origin.xMm * k, top: origin.yMm * k }}
          >
            <LabelCanvas
              resolved={resolved}
              scale={zoom}
              showImagePlaceholders={false}
              showCodeErrors={showCodeErrors}
              bleed={cellBleed(cell, resolved)}
            />
          </div>
        );
      })}
      {cutSegments.length > 0 || cropSegments.length > 0 ? (
        <svg
          className="sheet-page__marks"
          width={width}
          height={height}
          viewBox={`0 0 ${width} ${height}`}
          style={{ strokeWidth: markWidth }}
          aria-hidden="true"
        >
          {markLines(cutSegments, k, 'sheet-page__cut', 'cut')}
          {markLines(cropSegments, k, 'sheet-page__crop', 'crop')}
        </svg>
      ) : null}
      {picking ? (
        <SlotPicker
          grid={grid}
          startSlot={plan.startSlot}
          k={k}
          onPick={onPickSlot}
          onCancel={onCancelPick}
        />
      ) : null}
      {truncated ? (
        <div className="sheet-page__truncated">
          Showing the first {cellCap} of {pageCells.length} designs on this page. All of them print.
        </div>
      ) : null}
    </div>
  );
});

export function SheetNoticeList<Patch = Partial<SheetConfig>>({
  notices,
  onApply,
  className,
}: {
  notices: readonly SheetNotice<Patch>[];
  onApply(patch: Patch): void;
  className?: string | undefined;
}): JSX.Element | null {
  if (notices.length === 0) return null;
  return (
    <ul className={`sheet-notices${className ? ` ${className}` : ''}`} aria-label="Print checks">
      {notices.map((notice) => {
        const Icon = notice.tone === 'warning' ? AlertTriangleIcon : InfoIcon;
        return (
          <li key={notice.id} className={`sheet-notice sheet-notice--${notice.tone}`}>
            <Icon size={15} aria-hidden="true" className="sheet-notice__icon" />
            <div className="sheet-notice__body">
              <strong>
                <span className="sheet-visually-hidden">
                  {notice.tone === 'warning' ? 'Warning: ' : 'Note: '}
                </span>
                {notice.title}
              </strong>
              <span>{notice.detail}</span>
            </div>
            {notice.actions.length > 0 ? (
              <div className="sheet-notice__actions">
                {notice.actions.map((action) => (
                  <button
                    tabIndex={0}
                    key={action.label}
                    type="button"
                    className="button button--small"
                    onClick={() => onApply(action.patch)}
                  >
                    {action.label}
                  </button>
                ))}
              </div>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}

export type LegendKind = 'crop' | 'cut' | 'margin' | 'slot' | 'skip';

export function LegendSwatch({ kind }: { kind: LegendKind }): JSX.Element {
  return (
    <svg
      className={`sheet-legend__swatch sheet-legend__swatch--${kind}`}
      width={18}
      height={12}
      viewBox="0 0 18 12"
      aria-hidden="true"
    >
      {kind === 'crop' ? (
        <path d="M0 4h5M8 0v3M13 4h5M10 12V9" />
      ) : kind === 'cut' ? (
        <path d="M0 6h18M9 0v12" />
      ) : kind === 'skip' ? (
        <>
          <rect x={1.5} y={1.5} width={15} height={9} rx={1} />
          <path d="M4 10.5l5-9M9.5 10.5l5-9" />
        </>
      ) : (
        <rect x={1.5} y={1.5} width={15} height={9} rx={1} />
      )}
    </svg>
  );
}
