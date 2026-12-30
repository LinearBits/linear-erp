import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type JSX,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import type {
  LabelData,
  PageSizeId,
  Product,
  ProjectSettings,
  ResolvedLabel,
  SheetConfig,
} from '../../lib/types';
import { EmptySheet } from './EmptySheet';
import { useProjectStore } from '../../store/projectStore';
import {
  collectSheetItems,
  runBaseNode,
  type SheetItem,
  type SheetScope,
} from '../../lib/sheetItems';
import { planSheet, sheetPrintOffsetMm } from '../../lib/sheetMath';
import { SHEET_PRESETS, getSheetPreset } from '../../catalog/sheetPresets';
import { MM_TO_PX, PAGE_SIZES } from '../../lib/units';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import {
  SLOT_CAP,
  fitZoom,
  formatMm,
  pickStartBlockedReason,
  previewPageCount,
  sheetNotices,
  stepZoom,
  unboundItemCount,
} from './sheetPreviewModel';
import { LegendSwatch, SheetNoticeList, SheetPage, type LegendKind } from './SheetPage';
import { SheetStatusBar } from './SheetStatusBar';
import { SheetToolbar } from './SheetToolbar';
import './sheetPreview.css';

export { SheetNoticeList, SheetPage, type SheetPageProps } from './SheetPage';

const CAPTION_ALLOWANCE = 30;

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
  const [zoomMode, setZoomMode] = useState<'fit' | 'width' | number>('fit');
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
  if (safePage !== page) setPage(safePage);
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
  const zoom =
    zoomMode === 'fit'
      ? fit
      : zoomMode === 'width'
        ? fitZoom(pageWidthPx, pageHeightPx, stageSize.width, Number.POSITIVE_INFINITY, 1.5)
        : zoomMode;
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
      <SheetToolbar
        scope={scope}
        setScope={setScope}
        setPage={setPage}
        nodes={nodes}
        selectedCount={selectedCount}
        runBaseValue={runBaseValue}
        setRunBaseId={(id) => {
          setRunBaseId(id);
          setPage(0);
        }}
        sheet={sheet}
        setSheet={applyPatch}
        handlePageSize={handlePageSize}
        orientation={orientation}
        autoGrid={autoGrid}
        presetsForPage={presetsForPage}
        grid={grid}
        plan={plan}
        pickToggleRef={pickToggleRef}
        pickingStart={pickingStart}
        canPickStart={canPickStart}
        pickBlockedReason={pickBlockedReason}
        toggleChoosingStart={toggleChoosingStart}
        offset={offset}
        labelWidthMm={labelWidthMm}
        labelHeightMm={labelHeightMm}
        activePreset={activePreset}
        testPageRequested={testPageRequested}
        onTestPageRequestHandled={onTestPageRequestHandled}
      />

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
            <EmptySheet />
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

      <SheetStatusBar
        designCount={designCount}
        itemCount={items.length}
        productsWithCopies={productsWithCopies}
        plan={plan}
        labelWidthMm={labelWidthMm}
        labelHeightMm={labelHeightMm}
        safePage={safePage}
        pageCount={pageCount}
        lastPage={lastPage}
        zoom={zoom}
        zoomPercent={zoomPercent}
        zoomMode={zoomMode}
        goToPage={goToPage}
        zoomBy={zoomBy}
        setZoomMode={setZoomMode}
        fitWidth={() => setZoomMode('width')}
      />
    </div>
  );
}
