import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type JSX,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import { useQuery } from '@tanstack/react-query';
import { XIcon } from 'lucide-react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import type { PageSizeId, SheetConfig } from '../../lib/types';
import { getLabelSize } from '../../catalog/sizes';
import { useModalDialog } from '../../hooks/useModalDialog';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import {
  adoptLabelStock,
  loadLabelPrintSetup,
  resolveLabelPrinter,
  saveLabelPrintSetup,
  type LabelPrintSetup,
} from '../../lib/labelPrinterSetup';
import { pdfGlyphCheck } from '../../lib/pdfExport';
import {
  effectiveTransparent,
  supportsWebpEncode,
  usableRasterFormat,
} from '../../lib/rasterFormat';
import { collectSheetItems, type SheetItem, type SheetScope } from '../../lib/sheetItems';
import { unprintableCodeCount } from '../../lib/preflight';
import { useProjectStore } from '../../store/projectStore';
import { useElementSize, useLabelResolver } from '../sheet/SheetPreview';
import { plural, sheetPresetPatch } from '../sheet/sheetPreviewModel';
import { tooltipProps } from '../app/useTooltip';
import {
  PRINTABLE_FORMATS,
  describeExportError,
  nextFormat,
  openingExportFormat,
  sheetConfigForFormat,
  sheetItemsOptionsForFormat,
  zipEntryExtension,
  zipEntryNames,
  type ExportFormat,
  type ExportIntent,
} from './exportDialogModel';
import {
  mergeExportPrefs,
  readExportPrefs,
  writeExportPrefs,
  type ExportPrefs,
} from './exportPrefs';
import { placeDesignSizes } from './labelPrinterModel';
import {
  ActionNoteStatus,
  EMPTY_ITEMS,
  ImageFileTypeFields,
  ZIP_PREVIEW_CAP,
  pickDefaultNode,
  type ActionNote,
} from './ExportDialogHelpers';
import { ExportDialogFooter, ExportErrorBanner, ExportSuccessView } from './ExportDialogViews';
import { computeExportDialogMetrics, countEdgeDesigns } from './exportDialogMetrics';
import { ExportDialogOptionsPanel } from './ExportDialogOptionsPanel';
import { ExportDialogFormatRail, ExportDialogOutputSection } from './ExportDialogOutputSection';
import { useExportDialogRunner } from './useExportDialogRunner';
import './exportDialog.css';

export { ActionNoteStatus, ImageFileTypeFields };

export function ExportDialog({
  open,
  intent,
  onClose,
}: {
  open: boolean;
  intent?: ExportIntent | undefined;
  onClose(): void;
}): JSX.Element | null {
  const nodes = useProjectStore((state) => state.nodes);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const sheet = useProjectStore((state) => state.sheet);
  const settings = useProjectStore((state) => state.settings);
  const projectName = useProjectStore((state) => state.meta.name);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const setSheet = useProjectStore((state) => state.setSheet);

  const [format, setFormat] = useState<ExportFormat>(() =>
    openingExportFormat(pickDefaultNode(nodes, editingLabelId)?.data ?? null, intent),
  );
  const [labelSetup, setLabelSetup] = useState<LabelPrintSetup>(() => {
    const stockId = getLabelSize(
      pickDefaultNode(nodes, editingLabelId)?.data.size.sizeId ?? null,
    )?.labelStockId;
    const stored = loadLabelPrintSetup();
    return stockId ? adoptLabelStock(stored, stockId) : stored;
  });
  const [scope, setScope] = useState<SheetScope>('all');
  const [runBaseId, setRunBaseId] = useState<string | null>(null);
  const [singleId, setSingleId] = useState<string | null>(null);
  const [prefs, setPrefs] = useState<ExportPrefs>(readExportPrefs);
  const prefsTouchedRef = useRef(false);
  const [previewPage, setPreviewPage] = useState(0);
  const [choosingStart, setChoosingStart] = useState(false);

  const importInputRef = useRef<HTMLInputElement>(null);
  const activeRadioRef = useRef<HTMLButtonElement | null>(null);
  const formatRefs = useRef(new Map<ExportFormat, HTMLButtonElement>());
  const doneButtonRef = useRef<HTMLButtonElement>(null);
  const pickToggleRef = useRef<HTMLButtonElement>(null);
  const exportShortcutRef = useRef<() => void>(() => {});
  const escapeRef = useRef<() => void>(onClose);
  const stopChoosingStart = useCallback(() => {
    setChoosingStart(false);
    pickToggleRef.current?.focus({ preventScroll: true });
  }, []);
  const dialogRef = useModalDialog<HTMLDivElement>(open, () => escapeRef.current(), activeRadioRef);
  const [stageRef, stageBox] = useElementSize<HTMLDivElement>();

  // Said once per dialog: a full or blocked storage stays that way while the
  // person keeps adjusting settings.
  const unsavedNotedRef = useRef(false);
  const setActionNoteRef = useRef<
    (next: ActionNote | null | ((c: ActionNote | null) => ActionNote | null)) => void
  >(() => {});
  const noteUnsaved = useCallback(() => {
    if (unsavedNotedRef.current) return;
    unsavedNotedRef.current = true;
    setActionNoteRef.current((current) => (current === 'copying' ? current : 'unsaved'));
  }, []);
  const updatePrefs = useCallback((patch: Partial<ExportPrefs>) => {
    prefsTouchedRef.current = true;
    setPrefs((current) => mergeExportPrefs(current, patch));
  }, []);
  useEffect(() => {
    if (prefsTouchedRef.current && !writeExportPrefs(prefs)) noteUnsaved();
  }, [prefs, noteUnsaved]);
  const { dpi, transparent, zipItemFormat, quality } = prefs;
  const webpSupported = supportsWebpEncode();
  const raster = usableRasterFormat(prefs.raster, webpSupported);
  const imageTransparent = effectiveTransparent(raster, transparent);

  const effectiveRunId = useMemo(() => {
    if (runBaseId && nodes.some((node) => node.id === runBaseId)) return runBaseId;
    if (editingLabelId && nodes.some((node) => node.id === editingLabelId)) return editingLabelId;
    return nodes[0]?.id ?? null;
  }, [runBaseId, editingLabelId, nodes]);

  const usesScope = PRINTABLE_FORMATS.has(format) || format === 'zip';
  const usesActiveDesign = format === 'png' || format === 'svg' || format === 'social';

  const sheetItems = useMemo(() => {
    if (!open || !usesScope) return null;
    return collectSheetItems(
      {
        nodes,
        products,
        productOrder,
        sheet: sheetConfigForFormat(format, sheet),
      },
      scope,
      effectiveRunId,
      sheetItemsOptionsForFormat(format),
    );
  }, [open, usesScope, format, nodes, products, productOrder, sheet, scope, effectiveRunId]);
  const items = sheetItems?.items ?? EMPTY_ITEMS;
  const resolveItem = useLabelResolver(items, settings);

  const labelPrinter = useMemo(() => resolveLabelPrinter(labelSetup), [labelSetup]);
  const labelSizes = useMemo(
    () => (format === 'roll' ? placeDesignSizes(items, labelPrinter.stock, labelSetup) : []),
    [format, items, labelPrinter.stock, labelSetup],
  );

  const defaultNode = useMemo(
    () => (open ? pickDefaultNode(nodes, editingLabelId) : null),
    [open, nodes, editingLabelId],
  );
  const activeNode =
    (singleId ? nodes.find((node) => node.id === singleId) : undefined) ?? defaultNode;

  const defaultFormat = openingExportFormat(defaultNode?.data ?? null, intent);
  const defaultStockId = getLabelSize(defaultNode?.data.size.sizeId ?? null)?.labelStockId ?? null;

  useEffect(() => {
    if (open) setFormat(defaultFormat);
  }, [open, defaultFormat]);

  useEffect(() => {
    if (open && defaultStockId)
      setLabelSetup((current) => adoptLabelStock(current, defaultStockId));
  }, [open, defaultStockId]);

  useEffect(() => {
    if (!open) setChoosingStart(false);
  }, [open]);

  const activeProduct = activeNode?.data.productId
    ? (products[activeNode.data.productId] ?? null)
    : null;
  const fontsVersion = useFontsVersion();
  const activeResolved = useMemo(() => {
    void fontsVersion;
    if (!open || !activeNode || !usesActiveDesign) return null;
    return resolveLabel(activeNode.data, activeProduct, { settings });
  }, [open, activeNode, activeProduct, usesActiveDesign, settings, fontsVersion]);

  const zipNames = useMemo(
    () =>
      format === 'zip'
        ? zipEntryNames(items.slice(0, ZIP_PREVIEW_CAP), zipEntryExtension(zipItemFormat, raster))
        : [],
    [format, items, zipItemFormat, raster],
  );

  const projectThumbs = useMemo(() => {
    void fontsVersion;
    if (!open || format !== 'json') return [];
    return nodes.slice(0, 6).map((node) => ({
      id: node.id,
      resolved: resolveLabel(
        node.data,
        node.data.productId ? (products[node.data.productId] ?? null) : null,
        { settings },
      ),
    }));
  }, [open, format, nodes, products, settings, fontsVersion]);

  const pickStartSlot = useCallback(
    (slot: number) => {
      setSheet({ startSlot: slot });
      stopChoosingStart();
    },
    [setSheet, stopChoosingStart],
  );

  const checkedDesigns = useMemo((): SheetItem[] => {
    if (!open) return [];
    if (usesScope) {
      return items.filter(
        (item, index) =>
          items.findIndex(
            (candidate) =>
              candidate.data === item.data && candidate.product?.id === item.product?.id,
          ) === index,
      );
    }
    return usesActiveDesign && activeNode
      ? [{ data: activeNode.data, product: activeProduct }]
      : [];
  }, [open, usesScope, usesActiveDesign, items, activeNode, activeProduct]);
  const unprintableCodes = useMemo(
    () =>
      checkedDesigns.reduce(
        (total, design) => total + unprintableCodeCount(design.data, design.product, settings),
        0,
      ),
    [checkedDesigns, settings],
  );
  // PDFs leave out characters their fonts lack, such as emoji; the check needs
  // the faces loaded, so it answers a moment after the designs change.
  const pdfOutput = PRINTABLE_FORMATS.has(format) || (format === 'zip' && zipItemFormat === 'pdf');
  const pdfLabels = useMemo(
    () => (open && pdfOutput ? checkedDesigns.map(resolveItem) : []),
    [open, pdfOutput, checkedDesigns, resolveItem],
  );
  const runtime = useAppRuntime();
  const { queryClient } = runtime;
  const pdfLabelsKey = useMemo(() => JSON.stringify(pdfLabels), [pdfLabels]);
  const glyphQuery = useQuery(
    {
      queryKey: ['erp', 'price-tags', 'glyph-check', pdfLabelsKey],
      queryFn: () => pdfGlyphCheck(pdfLabels, runtime),
      enabled: pdfLabels.length > 0,
      ...LIVE_QUERY,
    },
    queryClient,
  );
  const glyphCheck = pdfLabels.length > 0 && glyphQuery.data ? { drops: glyphQuery.data } : null;
  const glyphDesignCount = useMemo(
    () => (glyphCheck ? pdfLabels.filter((label) => glyphCheck.drops(label)).length : 0),
    [glyphCheck, pdfLabels],
  );
  /** Distinct designs whose content reaches the strip the printer can't reach. */
  const edgeDesignCount = useMemo(
    () => countEdgeDesigns(format, checkedDesigns, resolveItem, labelPrinter.stock, labelSetup),
    [format, checkedDesigns, resolveItem, labelPrinter.stock, labelSetup],
  );

  const metrics = computeExportDialogMetrics({
    open,
    format,
    usesScope,
    usesActiveDesign,
    nodes,
    products,
    productOrder,
    sheet,
    sheetItems,
    items,
    resolveItem,
    labelSetup,
    labelPrinter,
    labelSizes,
    activeNode,
    activeProduct,
    activeResolved,
    prefs,
    raster,
    settings,
    projectName,
    checkedDesigns,
    unprintableCodes,
    glyphDesignCount,
    edgeDesignCount,
    previewPage,
    choosingStart,
  });

  const runner = useExportDialogRunner({
    format,
    items,
    sheet,
    settings,
    labelPrinter,
    labelSetup,
    activeNode,
    activeProduct,
    activeResolved,
    dpi,
    zipItemFormat,
    raster,
    quality,
    transparent,
    imageTransparent,
    digitalSize: metrics.digitalSize,
    canExport: metrics.canExport,
    copySupported: metrics.copySupported,
    previewFileName: metrics.previewFileName,
    exportShareTitle: metrics.exportShareTitle,
    successDetail: metrics.successDetail,
    workingLabel: metrics.workingLabel,
    activeRadioRef,
    doneButtonRef,
    onClose,
  });
  setActionNoteRef.current = runner.setActionNote;

  if (!open) return null;

  const selectedCount = nodes.filter((node) => node.selected).length;

  const chooseFormat = (next: ExportFormat) => {
    setFormat(next);
    setPreviewPage(0);
    setChoosingStart(false);
    runner.setError(null);
    if (runner.actionNote !== 'copying') runner.setActionNote(null);
  };

  const choosePageSize = (id: PageSizeId) => {
    if (metrics.preset && metrics.preset.pageSizeId !== id)
      setSheet({ pageSizeId: id, presetId: null });
    else setSheet({ pageSizeId: id });
    setPreviewPage(0);
  };

  const choosePreset = (id: string) => {
    setPreviewPage(0);
    const patch = sheetPresetPatch(id);
    if (patch) setSheet(patch);
  };

  const applyPatch = (patch: Partial<SheetConfig>) => {
    setSheet(patch);
    setPreviewPage(0);
  };

  const updateLabelSetup = (patch: Partial<LabelPrintSetup>) => {
    const next = { ...labelSetup, ...patch };
    setLabelSetup(next);
    if (!saveLabelPrintSetup(next)) noteUnsaved();
  };

  const handleRailKey = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const next = nextFormat(format, event.key);
    if (!next) return;
    event.preventDefault();
    chooseFormat(next);
    formatRefs.current.get(next)?.focus();
  };

  exportShortcutRef.current = () => {
    if (runner.phase.kind === 'idle') void runner.runExport();
  };

  const handleDialogKey = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
      event.preventDefault();
      // A number field settles its typed draft on this same Enter; export
      // after that value has rendered instead of with the sheet from before.
      window.setTimeout(() => exportShortcutRef.current(), 0);
    }
  };

  const errorInfo = runner.error
    ? describeExportError(runner.error.message, runner.error.action)
    : null;
  const rescuableTags = runner.error?.rescuableTags ?? 0;

  escapeRef.current = metrics.pickingStart ? stopChoosingStart : onClose;

  const artBox = {
    width: Math.max(0, stageBox.width - 36),
    height: Math.max(0, stageBox.height - 36),
  };

  const headingDetail = `${projectName} · ${plural(nodes.length, 'design', 'designs')} · ${plural(productOrder.length, 'product', 'products')}`;

  return (
    <div
      className="dialog-backdrop export-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide export-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="export-dialog-title"
        aria-busy={runner.busy}
        tabIndex={-1}
        onKeyDown={handleDialogKey}
      >
        <div className="dialog__header export-dialog__header">
          <div className="export-dialog__heading">
            <h2 id="export-dialog-title">Export</h2>
            <p dir="auto" title={headingDetail}>
              {headingDetail}
            </p>
          </div>
          <button
            type="button"
            className="dialog__close export-dialog__close"
            onClick={onClose}
            aria-label="Close export"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} aria-hidden="true" />
          </button>
        </div>

        {runner.succeeded ? (
          <ExportSuccessView
            succeeded={runner.succeeded}
            labelPrinter={labelPrinter}
            copySupported={metrics.copySupported}
            copying={runner.copying}
            onCopy={runner.runCopy}
            onShare={runner.runShare}
          />
        ) : (
          <div className="export-dialog__body">
            <ExportDialogFormatRail
              format={format}
              raster={raster}
              busy={runner.busy}
              formatRefs={formatRefs}
              activeRadioRef={activeRadioRef}
              onRailKey={handleRailKey}
              onChooseFormat={chooseFormat}
            />

            <ExportDialogOutputSection
              format={format}
              metrics={metrics}
              items={items}
              sheet={sheet}
              stageRef={stageRef}
              stageBox={stageBox}
              artBox={artBox}
              resolveItem={resolveItem}
              pickStartSlot={pickStartSlot}
              stopChoosingStart={stopChoosingStart}
              labelPrinter={labelPrinter}
              labelSetup={labelSetup}
              usesActiveDesign={usesActiveDesign}
              activeResolved={activeResolved}
              imageTransparent={imageTransparent}
              zipNames={zipNames}
              projectName={projectName}
              designCount={nodes.length}
              productCount={productOrder.length}
              projectThumbs={projectThumbs}
              setPreviewPage={setPreviewPage}
              setChoosingStart={setChoosingStart}
              updatePrefs={updatePrefs}
              updateLabelSetup={updateLabelSetup}
              applyPatch={applyPatch}
            />

            <ExportDialogOptionsPanel
              format={format}
              formatTitle={metrics.formatDef.title}
              busy={runner.busy}
              nodes={nodes}
              selectedCount={selectedCount}
              scope={scope}
              effectiveRunId={effectiveRunId}
              activeNode={activeNode}
              sheet={sheet}
              orientation={metrics.orientation}
              preset={metrics.preset}
              pagePresets={metrics.pagePresets}
              plan={metrics.plan}
              pickingStart={metrics.pickingStart}
              canPickStart={metrics.canPickStart}
              pickBlockedReason={metrics.pickBlockedReason}
              pickToggleRef={pickToggleRef}
              printOffset={metrics.printOffset}
              sheetItems={sheetItems}
              labelSetup={labelSetup}
              labelPrinter={labelPrinter}
              dpi={dpi}
              raster={raster}
              quality={quality}
              imageTransparent={imageTransparent}
              webpSupported={webpSupported}
              pixelSize={metrics.pixelSize}
              digitalSize={metrics.digitalSize}
              zipItemFormat={zipItemFormat}
              importInputRef={importInputRef}
              setScope={setScope}
              setPreviewPage={setPreviewPage}
              setRunBaseId={setRunBaseId}
              setSingleId={setSingleId}
              setSheet={setSheet}
              choosePageSize={choosePageSize}
              choosePreset={choosePreset}
              setChoosingStart={setChoosingStart}
              updateLabelSetup={updateLabelSetup}
              updatePrefs={updatePrefs}
              onImportProject={runner.importProject}
            />
          </div>
        )}

        {errorInfo ? (
          <ExportErrorBanner
            error={runner.error}
            errorInfo={errorInfo}
            rescuableTags={rescuableTags}
            copySupported={metrics.copySupported}
            hasShareFile={Boolean(runner.succeeded?.shareFile)}
            onKeepRenderedTags={runner.keepRenderedTags}
            onRetry={(action) => {
              if (action === 'print') runner.runPrint();
              else if (action === 'copy') runner.runCopy();
              else if (action === 'share') runner.runShare();
              else void runner.runExport();
            }}
            onDismiss={() => runner.setError(null)}
          />
        ) : null}

        <ExportDialogFooter
          phase={runner.phase}
          actionNote={runner.actionNote}
          succeeded={runner.succeeded}
          busy={runner.busy}
          canExport={metrics.canExport}
          format={format}
          sheetBlocked={metrics.sheetBlocked}
          copySupported={metrics.copySupported}
          copying={runner.copying}
          actionLabel={metrics.actionLabel}
          doneButtonRef={doneButtonRef}
          onExportAnother={runner.exportAnother}
          onClose={onClose}
          onStopWork={runner.stopWork}
          onRunPrint={runner.runPrint}
          onRunCopy={runner.runCopy}
          onRunExport={() => void runner.runExport()}
        />
      </div>
    </div>
  );
}
