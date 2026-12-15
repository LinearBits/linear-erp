import {
  Fragment,
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import {
  AlertTriangle,
  ChevronLeft,
  ChevronRight,
  Crop,
  Info,
  LayoutGrid,
  Maximize2,
  Minus,
  MousePointerClick,
  Plus,
  RectangleHorizontal,
  RectangleVertical,
  Scissors,
} from 'lucide-react';
import type {
  LabelData,
  PageSizeId,
  Product,
  ProjectSettings,
  ResolvedLabel,
  SheetConfig,
} from '../../types';
import { useProjectStore } from '../../store/projectStore';
import {
  collectSheetItems,
  effectiveSheetScope,
  runBaseNode,
  type SheetItem,
  type SheetScope,
} from '../../lib/sheetItems';
import {
  cellOrigin,
  cropMarksForCell,
  cutLinesForCells,
  labelBleed,
  MAX_PRINT_COPIES,
  planSheet,
  PRINT_OFFSET_LIMIT_MM,
  sheetBleedMm,
  sheetPrintOffsetMm,
  slotRect,
  type CropMarkSegment,
  type LabelBleed,
  type SheetCell,
  type SheetGrid,
  type SheetPlan,
} from '../../lib/sheetMath';
import { SHEET_PRESETS, getSheetPreset } from '../../catalog/sheetPresets';
import { MM_TO_PX, PAGE_SIZES, PAGE_SIZE_OPTIONS } from '../../lib/units';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import { tooltipProps } from '../app/useTooltip';
import { LabelCanvas } from '../label/LabelCanvas';
import { AlignmentTestButton } from './AlignmentTestButton';
import { DraftNumberInput } from './DraftNumberInput';
import {
  MAX_ZOOM,
  MIN_ZOOM,
  SHEET_SPACING_FIELD,
  SLOT_CAP,
  canPickStartSlot,
  emptySlots,
  fitZoom,
  formatMm,
  nextSlot,
  occupiedSlots,
  pickStartBlockedReason,
  plural,
  previewPageCount,
  sheetNotices,
  sheetPresetPatch,
  sheetScopeOptions,
  skippedSlots,
  stepZoom,
  unboundItemCount,
  type SheetNotice,
} from './sheetPreviewModel';
import './sheetPreview.css';
import type { JSX } from 'react';

const CELL_CAP = 200;
const CAPTION_ALLOWANCE = 30;
/** Matches the PDF's MARK_WIDTH so the preview line weight reads the same. */
const PRINT_MARK_WIDTH_MM = 0.2;
const MARGIN_SIDES = [
  { side: 'top', short: 'T', name: 'Top' },
  { side: 'right', short: 'R', name: 'Right' },
  { side: 'bottom', short: 'B', name: 'Bottom' },
  { side: 'left', short: 'L', name: 'Left' },
] as const;

export interface ElementSize {
  width: number;
  height: number;
}

/** Content-box size of an element, tracked through a callback ref. */
export function useElementSize<T extends HTMLElement>(): [(node: T | null) => void, ElementSize] {
  const [node, setNode] = useState<T | null>(null);
  const [size, setSize] = useState<ElementSize>({ width: 0, height: 0 });
  useLayoutEffect(() => {
    if (!node || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver((entries) => {
      const rect = entries[0]?.contentRect;
      if (!rect) return;
      setSize((current) =>
        current.width === rect.width && current.height === rect.height
          ? current
          : { width: rect.width, height: rect.height },
      );
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [node]);
  return [setNode, size];
}

/** Memoised resolveLabel for sheet items; identical designs resolve once. */
export function useLabelResolver(
  items: readonly SheetItem[],
  settings: ProjectSettings,
): (item: SheetItem) => ResolvedLabel {
  const fontsVersion = useFontsVersion();
  return useMemo(() => {
    void items;
    void fontsVersion;
    const cache = new Map<LabelData, Map<Product | null, ResolvedLabel>>();
    return (item: SheetItem): ResolvedLabel => {
      let byProduct = cache.get(item.data);
      if (!byProduct) {
        byProduct = new Map();
        cache.set(item.data, byProduct);
      }
      let resolved = byProduct.get(item.product);
      if (!resolved) {
        resolved = resolveLabel(item.data, item.product, { settings });
        byProduct.set(item.product, resolved);
      }
      return resolved;
    };
  }, [items, settings, fontsVersion]);
}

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
        const Icon = notice.tone === 'warning' ? AlertTriangle : Info;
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

type LegendKind = 'crop' | 'cut' | 'margin' | 'slot' | 'skip';

function LegendSwatch({ kind }: { kind: LegendKind }) {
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

export function SheetPreview({
  testPageRequested = false,
  onTestPageRequestHandled,
}: {
  testPageRequested?: boolean | undefined;
  onTestPageRequestHandled?: (() => void) | undefined;
} = {}): JSX.Element {
  const nodes = useProjectStore((state) => state.nodes);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const sheet = useProjectStore((state) => state.sheet);
  const settings = useProjectStore((state) => state.settings);
  const setSheet = useProjectStore((state) => state.setSheet);

  const [scope, setScope] = useState<SheetScope>('all');
  const [runBaseId, setRunBaseId] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [zoomMode, setZoomMode] = useState<'fit' | number>('fit');
  const [choosingStart, setChoosingStart] = useState(false);
  const pickToggleRef = useRef<HTMLButtonElement>(null);
  const [stageRef, stageSize] = useElementSize<HTMLDivElement>();

  const runBaseValue = runBaseNode(nodes, runBaseId)?.id ?? '';
  const selectedCount = nodes.filter((node) => node.selected).length;
  const { items, mixedSizes, labelWidthMm, labelHeightMm, productsWithCopies, designCount } =
    useMemo(
      () => collectSheetItems({ nodes, products, productOrder, sheet }, scope, runBaseValue),
      [nodes, products, productOrder, sheet, scope, runBaseValue],
    );

  const activePreset = getSheetPreset(sheet.presetId);
  const autoGrid = !activePreset;

  const plan = useMemo(
    () => planSheet(sheet, labelWidthMm, labelHeightMm, items.length, activePreset),
    [sheet, labelWidthMm, labelHeightMm, items.length, activePreset],
  );
  const { grid } = plan;
  const pageCount = previewPageCount(plan);
  const lastPage = pageCount - 1;
  const safePage = Math.min(page, lastPage);
  const cellsOnPage = plan.cells.filter((cell) => cell.page === safePage).length;
  const skippedOnPage = safePage === 0 ? plan.startSlot : 0;
  const offset = sheetPrintOffsetMm(sheet);

  const resolveItem = useLabelResolver(items, settings);
  const unboundCount = useMemo(() => unboundItemCount(items), [items]);
  const notices = useMemo(
    () =>
      sheetNotices({
        sheet,
        plan,
        preset: activePreset,
        labelWidthMm,
        labelHeightMm,
        itemCount: items.length,
        mixedSizes,
        unboundCount,
      }),
    [
      sheet,
      plan,
      activePreset,
      labelWidthMm,
      labelHeightMm,
      items.length,
      mixedSizes,
      unboundCount,
    ],
  );

  const pageWidthPx = grid.pageWidthMm * MM_TO_PX;
  const pageHeightPx = grid.pageHeightMm * MM_TO_PX;
  const fit = fitZoom(
    pageWidthPx,
    pageHeightPx,
    stageSize.width,
    stageSize.height - CAPTION_ALLOWANCE,
    1.5,
  );
  const zoom = zoomMode === 'fit' ? fit : zoomMode;
  const zoomPercent = Math.round(zoom * 100);

  const presetsForPage = SHEET_PRESETS.filter((preset) => preset.pageSizeId === sheet.pageSizeId);
  const orientation = activePreset ? activePreset.orientation : sheet.orientation;
  const pageName = PAGE_SIZES[activePreset?.pageSizeId ?? sheet.pageSizeId]?.name;
  const freeSlots = Math.max(0, grid.perPage - cellsOnPage - skippedOnPage);
  const pickBlockedReason = pickStartBlockedReason(grid, items.length);
  const canPickStart = pickBlockedReason === null;
  const pickingStart = choosingStart && canPickStart && safePage === 0;

  const goToPage = (next: number) => {
    const target = Math.min(lastPage, Math.max(0, next));
    if (target !== 0) setChoosingStart(false);
    setPage(target);
  };

  const handlePageSize = (pageSizeId: PageSizeId) => {
    const patch: Partial<SheetConfig> = { pageSizeId };
    if (activePreset && activePreset.pageSizeId !== pageSizeId) patch.presetId = null;
    setSheet(patch);
    setPage(0);
  };

  const applyPatch = (patch: Partial<SheetConfig>) => {
    setSheet(patch);
    setPage(0);
  };

  const stopChoosingStart = useCallback(() => {
    setChoosingStart(false);
    pickToggleRef.current?.focus({ preventScroll: true });
  }, []);

  const pickStartSlot = useCallback(
    (slot: number) => {
      setSheet({ startSlot: slot });
      stopChoosingStart();
    },
    [setSheet, stopChoosingStart],
  );

  const toggleChoosingStart = () => {
    if (pickingStart) {
      setChoosingStart(false);
      return;
    }
    setPage(0);
    setChoosingStart(true);
  };

  const zoomBy = (direction: 1 | -1) => setZoomMode(stepZoom(zoom, direction));

  const handleStageKey = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    const paging = zoomMode === 'fit';
    const stage = event.currentTarget;
    const turnPage = (next: number) => {
      const target = Math.min(lastPage, Math.max(0, next));
      const fromPicker =
        event.target instanceof Element && event.target.closest('.sheet-page__picker') !== null;
      if (target !== safePage && fromPicker) stage.focus();
      goToPage(target);
    };
    let handled = true;
    switch (event.key) {
      case 'PageDown':
        turnPage(safePage + 1);
        break;
      case 'PageUp':
        turnPage(safePage - 1);
        break;
      case 'ArrowRight':
        if (paging) turnPage(safePage + 1);
        else handled = false;
        break;
      case 'ArrowLeft':
        if (paging) turnPage(safePage - 1);
        else handled = false;
        break;
      case 'Home':
        turnPage(0);
        break;
      case 'End':
        turnPage(lastPage);
        break;
      case '+':
      case '=':
        zoomBy(1);
        break;
      case '-':
      case '_':
        zoomBy(-1);
        break;
      case '0':
        setZoomMode('fit');
        break;
      case '1':
        setZoomMode(1);
        break;
      default:
        handled = false;
    }
    if (handled) {
      event.preventDefault();
      event.stopPropagation();
    }
  };

  const legend: Array<{ kind: LegendKind; label: string }> = [];
  if (sheet.cropMarks) legend.push({ kind: 'crop', label: 'Crop marks' });
  if (sheet.cutLines) legend.push({ kind: 'cut', label: 'Cut lines' });
  if (autoGrid) legend.push({ kind: 'margin', label: 'Margin guide' });
  if (freeSlots > 0 && grid.fits && grid.perPage <= SLOT_CAP)
    legend.push({ kind: 'slot', label: 'Free slot' });
  if (skippedOnPage > 0 && grid.fits && grid.perPage <= SLOT_CAP)
    legend.push({ kind: 'skip', label: 'Already used' });

  return (
    <div className="sheet-preview">
      <div className="sheet-toolbar" role="group" aria-label="Sheet settings">
        <div className="sheet-toolbar__group">
          <label className="sheet-toolbar__field">
            <span>Show</span>
            <select
              value={effectiveSheetScope(scope, nodes)}
              onChange={(event) => {
                setScope(event.target.value as SheetScope);
                setPage(0);
              }}
            >
              {sheetScopeOptions(selectedCount).map((option) => (
                <option
                  key={option.value}
                  value={option.value}
                  disabled={option.disabled}
                  title={option.title}
                >
                  {option.label}
                </option>
              ))}
            </select>
          </label>
          {scope === 'run' ? (
            <label className="sheet-toolbar__field">
              <span>Base design</span>
              <select value={runBaseValue} onChange={(event) => setRunBaseId(event.target.value)}>
                {nodes.map((node) => (
                  <option key={node.id} value={node.id}>
                    {node.data.name}
                  </option>
                ))}
              </select>
            </label>
          ) : null}
        </div>

        <span className="sheet-toolbar__divider" aria-hidden="true" />

        <div className="sheet-toolbar__group">
          <label className="sheet-toolbar__field">
            <span>Page</span>
            <select
              value={sheet.pageSizeId}
              onChange={(event) => handlePageSize(event.target.value as PageSizeId)}
            >
              {PAGE_SIZE_OPTIONS.map((id) => (
                <option key={id} value={id}>
                  {PAGE_SIZES[id].name}
                </option>
              ))}
            </select>
          </label>
          <div className="sheet-toolbar__segment" role="group" aria-label="Page orientation">
            {(['portrait', 'landscape'] as const).map((value) => {
              const Icon = value === 'portrait' ? RectangleVertical : RectangleHorizontal;
              const label = value === 'portrait' ? 'Portrait' : 'Landscape';
              return (
                <button
                  key={value}
                  type="button"
                  aria-pressed={orientation === value}
                  aria-label={label}
                  {...tooltipProps(autoGrid ? label : `${label} — fixed by the label sheet`)}
                  className={orientation === value ? 'is-active' : undefined}
                  disabled={!autoGrid}
                  onClick={() => setSheet({ orientation: value })}
                >
                  <Icon size={14} aria-hidden="true" />
                </button>
              );
            })}
          </div>
          {sheet.pageSizeId === 'CUSTOM' ? (
            <div className="sheet-toolbar__field">
              <span>Size</span>
              <DraftNumberInput
                min={10}
                max={2000}
                step={1}
                value={sheet.customPageWidthMm ?? PAGE_SIZES.CUSTOM.widthMm}
                onCommit={(next) => setSheet({ customPageWidthMm: next })}
                aria-label="Custom page width in millimetres"
              />
              <span aria-hidden="true" className="sheet-toolbar__times">
                ×
              </span>
              <DraftNumberInput
                min={10}
                max={2000}
                step={1}
                value={sheet.customPageHeightMm ?? PAGE_SIZES.CUSTOM.heightMm}
                onCommit={(next) => setSheet({ customPageHeightMm: next })}
                aria-label="Custom page height in millimetres"
              />
              <span className="sheet-toolbar__unit">mm</span>
            </div>
          ) : null}
          <label className="sheet-toolbar__field">
            <span>Sheet</span>
            <select
              value={sheet.presetId ?? ''}
              onChange={(event) => {
                const patch = sheetPresetPatch(event.target.value);
                if (patch) setSheet(patch);
                setPage(0);
              }}
            >
              <option value="">Auto grid</option>
              {presetsForPage.map((preset) => (
                <option key={preset.id} value={preset.id}>
                  {preset.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <span className="sheet-toolbar__divider" aria-hidden="true" />

        <div className="sheet-toolbar__group">
          <label
            className="sheet-toolbar__field"
            title="Default copies per product. Products with their own print copies use those instead."
          >
            <span>Default copies</span>
            <DraftNumberInput
              min={1}
              max={MAX_PRINT_COPIES}
              integer
              aria-label="Default copies per product"
              value={sheet.copiesPerProduct}
              onCommit={(next) => setSheet({ copiesPerProduct: next })}
            />
          </label>
          {autoGrid ? (
            <div
              className="sheet-toolbar__field"
              role="group"
              aria-label="Gap between designs in millimetres"
            >
              <span>Gap</span>
              <DraftNumberInput
                {...SHEET_SPACING_FIELD}
                value={sheet.gutterMm.x}
                onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, x: next } })}
                aria-label="Horizontal gutter"
                title="Horizontal gap"
              />
              <span aria-hidden="true" className="sheet-toolbar__times">
                ×
              </span>
              <DraftNumberInput
                {...SHEET_SPACING_FIELD}
                value={sheet.gutterMm.y}
                onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, y: next } })}
                aria-label="Vertical gutter"
                title="Vertical gap"
              />
              <span className="sheet-toolbar__unit">mm</span>
            </div>
          ) : null}
          {autoGrid ? (
            <div
              className="sheet-toolbar__field"
              role="group"
              aria-label="Page margins in millimetres"
              title="Space kept clear at each page edge, drawn as the dashed margin guide."
            >
              <span>Margins</span>
              {MARGIN_SIDES.map(({ side, short, name }) => (
                <Fragment key={side}>
                  <span aria-hidden="true" className="sheet-toolbar__unit">
                    {short}
                  </span>
                  <DraftNumberInput
                    {...SHEET_SPACING_FIELD}
                    value={sheet.marginMm[side]}
                    onCommit={(next) =>
                      setSheet({
                        marginMm: { ...sheet.marginMm, [side]: next },
                      })
                    }
                    aria-label={`${name} margin in millimetres`}
                    title={`${name} margin`}
                  />
                </Fragment>
              ))}
              <span className="sheet-toolbar__unit">mm</span>
            </div>
          ) : null}
        </div>

        <span className="sheet-toolbar__divider" aria-hidden="true" />

        <div className="sheet-toolbar__group" role="group" aria-label="Label sheet alignment">
          <label
            className="sheet-toolbar__field"
            title="Skip labels already peeled off a partly used sheet."
          >
            <span>Start at</span>
            <DraftNumberInput
              min={1}
              max={Math.max(1, grid.perPage)}
              integer
              value={plan.startSlot + 1}
              onCommit={(next) => setSheet({ startSlot: next - 1 })}
              aria-label="Start at label number"
            />
          </label>
          <button
            ref={pickToggleRef}
            type="button"
            className={`sheet-toggle sheet-toggle--pick${pickingStart ? ' is-active' : ''}`}
            aria-pressed={pickingStart}
            disabled={!canPickStart}
            title={pickBlockedReason ?? 'Click a label on page 1 to start printing there'}
            onClick={toggleChoosingStart}
          >
            <MousePointerClick size={13} aria-hidden="true" />
            Choose label
          </button>
          <div
            className="sheet-toolbar__field"
            role="group"
            aria-label="Printer nudge in millimetres"
            title="Shifts everything on the page to correct a printer that prints off-centre. Positive moves right and down."
          >
            <span>Nudge</span>
            <span aria-hidden="true" className="sheet-toolbar__unit">
              →
            </span>
            <DraftNumberInput
              min={-PRINT_OFFSET_LIMIT_MM}
              max={PRINT_OFFSET_LIMIT_MM}
              step={0.5}
              value={offset.x}
              onCommit={(next) => setSheet({ printOffsetMm: { ...offset, x: next } })}
              aria-label="Nudge right in millimetres"
            />
            <span aria-hidden="true" className="sheet-toolbar__unit">
              ↓
            </span>
            <DraftNumberInput
              min={-PRINT_OFFSET_LIMIT_MM}
              max={PRINT_OFFSET_LIMIT_MM}
              step={0.5}
              value={offset.y}
              onCommit={(next) => setSheet({ printOffsetMm: { ...offset, y: next } })}
              aria-label="Nudge down in millimetres"
            />
            <span className="sheet-toolbar__unit">mm</span>
          </div>
          <AlignmentTestButton
            sheet={sheet}
            labelWidthMm={labelWidthMm}
            labelHeightMm={labelHeightMm}
            preset={activePreset}
            label="Test page"
            className="sheet-toggle"
            statusClassName="sheet-toolbar__status"
            doneText="Downloaded"
            requested={testPageRequested}
            onRequestHandled={onTestPageRequestHandled}
          />
        </div>

        <span className="sheet-toolbar__divider" aria-hidden="true" />

        <div className="sheet-toolbar__toggles" role="group" aria-label="Print marks">
          <button
            type="button"
            className={sheet.cropMarks ? 'sheet-toggle is-active' : 'sheet-toggle'}
            aria-pressed={sheet.cropMarks}
            title="Corner marks that show where to trim each design"
            onClick={() => setSheet({ cropMarks: !sheet.cropMarks })}
          >
            <Crop size={13} aria-hidden="true" />
            Crop marks
          </button>
          {sheet.cropMarks ? (
            // Bleed only applies with crop marks, so it sits beside them.
            <label
              className="sheet-toolbar__field sheet-toolbar__bleed"
              title="How far the background and edge bands print past each trim line"
            >
              <span>Bleed</span>
              <DraftNumberInput
                min={0}
                max={20}
                step={0.5}
                value={sheet.bleedMm}
                onCommit={(next) => setSheet({ bleedMm: next })}
                aria-label="Bleed in millimetres"
              />
              <span className="sheet-toolbar__unit">mm</span>
            </label>
          ) : null}
          <button
            type="button"
            className={sheet.cutLines ? 'sheet-toggle is-active' : 'sheet-toggle'}
            aria-pressed={sheet.cutLines}
            title="Full-length guides for a guillotine or paper trimmer"
            onClick={() => setSheet({ cutLines: !sheet.cutLines })}
          >
            <Scissors size={13} aria-hidden="true" />
            Cut lines
          </button>
          {autoGrid ? (
            <button
              type="button"
              className={sheet.centerOnPage ? 'sheet-toggle is-active' : 'sheet-toggle'}
              aria-pressed={sheet.centerOnPage}
              title="Centre the grid on the page"
              onClick={() => setSheet({ centerOnPage: !sheet.centerOnPage })}
            >
              Centre
            </button>
          ) : null}
        </div>
      </div>

      {items.length > 0 ? (
        <SheetNoticeList
          notices={notices}
          onApply={applyPatch}
          className="sheet-preview__notices"
        />
      ) : null}

      <div className="sheet-preview__viewport">
        <div
          ref={stageRef}
          className="sheet-preview__stage"
          tabIndex={items.length > 0 ? 0 : undefined}
          aria-label={
            items.length > 0
              ? 'Print sheet preview. Page Up and Page Down change page; plus, minus and 0 zoom.'
              : undefined
          }
          onKeyDown={items.length > 0 ? handleStageKey : undefined}
        >
          {items.length === 0 ? (
            <div className="sheet-preview__empty">
              <span className="sheet-preview__empty-icon" aria-hidden="true">
                <LayoutGrid size={22} />
              </span>
              <h3>Nothing to print yet</h3>
              <p>
                Add a design on the canvas, or import products and run one design across all of
                them. Every tag lands here, laid out exactly as it will print.
              </p>
            </div>
          ) : (
            <div className="sheet-preview__sheet-wrap">
              <div className="sheet-preview__caption">
                <span className="sheet-preview__caption-page">
                  Page {safePage + 1} of {pageCount}
                </span>
                {pickingStart ? (
                  <span className="sheet-preview__caption-hint">
                    Click the first label to print. Esc cancels.
                  </span>
                ) : grid.fits ? (
                  <span>
                    {cellsOnPage} of {grid.perPage} slots used
                    {skippedOnPage > 0 ? `, ${skippedOnPage} skipped` : ''}
                  </span>
                ) : null}
                <span>
                  {pageName} {orientation} · {formatMm(grid.pageWidthMm)} ×{' '}
                  {formatMm(grid.pageHeightMm)} mm
                </span>
              </div>
              <SheetPage
                plan={plan}
                sheet={sheet}
                items={items}
                page={safePage}
                zoom={zoom}
                resolveItem={resolveItem}
                onPickSlot={pickingStart ? pickStartSlot : undefined}
                onCancelPick={stopChoosingStart}
              />
            </div>
          )}
        </div>
        {items.length > 0 && legend.length > 0 ? (
          <ul className="sheet-legend" aria-label="Legend">
            {legend.map((entry) => (
              <li key={entry.kind}>
                <LegendSwatch kind={entry.kind} />
                {entry.label}
              </li>
            ))}
          </ul>
        ) : null}
      </div>

      <div className="sheet-statusbar">
        <p className="sheet-statusbar__summary" aria-live="polite">
          <strong>{plural(designCount, 'design', 'designs')}</strong>
          {items.length !== designCount ? (
            <span>{plural(items.length, 'label', 'labels')}</span>
          ) : null}
          {productsWithCopies > 0 ? (
            <span>
              {plural(
                productsWithCopies,
                'product sets its own copies',
                'products set their own copies',
              )}
            </span>
          ) : null}
          {grid.fits ? (
            <>
              <span>
                {grid.columns} × {grid.rows}, {grid.perPage} per page
              </span>
              <span>{plural(plan.pageCount, 'page', 'pages')}</span>
            </>
          ) : (
            <span className="sheet-statusbar__nofit">Doesn’t fit the page</span>
          )}
          <span>
            {formatMm(labelWidthMm)} × {formatMm(labelHeightMm)} mm
          </span>
        </p>

        <div className="sheet-statusbar__pages" role="group" aria-label="Pages">
          <button
            type="button"
            className="sheet-icon-button"
            disabled={safePage === 0}
            onClick={() => goToPage(safePage - 1)}
            aria-label="Previous page"
            {...tooltipProps('Previous page', 'pageup')}
          >
            <ChevronLeft size={15} aria-hidden="true" className="pt-flip-rtl" />
          </button>
          {pageCount > 1 ? (
            <select
              className="sheet-statusbar__page-select"
              value={safePage}
              onChange={(event) => goToPage(Number(event.target.value))}
              aria-label="Go to page"
            >
              {Array.from({ length: pageCount }, (_, index) => (
                <option key={index} value={index}>
                  Page {index + 1} of {pageCount}
                </option>
              ))}
            </select>
          ) : (
            <span className="sheet-statusbar__page-label">Page 1 of 1</span>
          )}
          <button
            type="button"
            className="sheet-icon-button"
            disabled={safePage >= lastPage}
            onClick={() => goToPage(safePage + 1)}
            aria-label="Next page"
            {...tooltipProps('Next page', 'pagedown')}
          >
            <ChevronRight size={15} aria-hidden="true" className="pt-flip-rtl" />
          </button>
        </div>

        <div className="sheet-statusbar__zoom" role="group" aria-label="Zoom">
          <button
            type="button"
            className="sheet-icon-button"
            onClick={() => zoomBy(-1)}
            disabled={zoom <= MIN_ZOOM + 1e-3}
            aria-label="Zoom out"
            {...tooltipProps('Zoom out', 'minus')}
          >
            <Minus size={14} aria-hidden="true" />
          </button>
          <span className="sheet-statusbar__zoom-value" aria-live="polite">
            {zoomPercent}%
          </span>
          <button
            type="button"
            className="sheet-icon-button"
            onClick={() => zoomBy(1)}
            disabled={zoom >= MAX_ZOOM! - 1e-3}
            aria-label="Zoom in"
            {...tooltipProps('Zoom in', 'plus')}
          >
            <Plus size={14} aria-hidden="true" />
          </button>
          <button
            type="button"
            className={`sheet-icon-button sheet-icon-button--text${zoomMode === 'fit' ? ' is-active' : ''}`}
            aria-pressed={zoomMode === 'fit'}
            onClick={() => setZoomMode('fit')}
            {...tooltipProps('Fit page', '0')}
          >
            <Maximize2 size={13} aria-hidden="true" />
            Fit
          </button>
          <button
            type="button"
            className={`sheet-icon-button sheet-icon-button--text${zoomMode === 1 ? ' is-active' : ''}`}
            aria-pressed={zoomMode === 1}
            onClick={() => setZoomMode(1)}
            {...tooltipProps('Actual size', '1')}
          >
            1:1
          </button>
        </div>
      </div>
    </div>
  );
}
