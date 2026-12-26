import { useEffect, useRef, useState, type RefObject } from 'react';
import type {
  ProjectSettings,
  Product,
  ResolvedLabel,
  SheetConfig,
  LabelNodeShape,
} from '../../lib/types';
import type { getDigitalSize } from '../../catalog/digitalSizes';
import { downloadBlob, openPrintWindow, printPdfBlob } from '../../lib/download';
import { fontFaceCss } from '../../lib/fontLoader';
import type { LabelPrintSetup, resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import {
  exportLabelPrinterPdf,
  exportSheetPdf,
  exportSingleLabelsPdf,
  resolveLabelsForExport,
} from '../../lib/pdfExport';
import { exportLabelImage, exportLabelImageExact } from '../../lib/pngExport';
import type { RasterFormat } from '../../lib/rasterFormat';
import { copyImageBlob, shareFiles } from '../../lib/shareExport';
import type { SheetItem } from '../../lib/sheetItems';
import { labelToSvg } from '../../lib/svgExport';
import { buildZip } from '../../lib/zipExport';
import { importProjectFile } from '../../dashboard/importProject';
import { exportProjectJson } from '../../store/persistence';
import { docFromState, useProjectStore } from '../../store/projectStore';
import { plural } from '../sheet/sheetPreviewModel';
import {
  PRINTABLE_FORMATS,
  formatNoun,
  joinDistinct,
  phaseFocusTarget,
  zipEntryExtension,
  zipEntryNames,
  type ErrorAction,
  type ExportFormat,
} from './exportDialogModel';
import { describeBatchFailure } from './exportSizeGuard';
import { EXPORT_DPI_OPTIONS, type ExportPrefs } from './exportPrefs';
import {
  ACTION_NOTE_MS,
  shareableFile,
  yieldToBrowser,
  type ActionNote,
  type Phase,
} from './ExportDialogHelpers';

export interface ExportDialogError {
  message: string;
  action: ErrorAction;
  rescuableTags?: number;
}

interface UseExportDialogRunnerArgs {
  format: ExportFormat;
  items: readonly SheetItem[];
  sheet: SheetConfig;
  settings: ProjectSettings;
  labelPrinter: ReturnType<typeof resolveLabelPrinter>;
  labelSetup: LabelPrintSetup;
  activeNode: LabelNodeShape | null;
  activeProduct: Product | null;
  activeResolved: ResolvedLabel | null;
  dpi: ExportPrefs['dpi'];
  zipItemFormat: ExportPrefs['zipItemFormat'];
  raster: RasterFormat;
  quality: number;
  transparent: boolean;
  imageTransparent: boolean;
  digitalSize: NonNullable<ReturnType<typeof getDigitalSize>>;
  canExport: boolean;
  copySupported: boolean;
  previewFileName: string;
  exportShareTitle: string;
  successDetail: string;
  workingLabel: string;
  activeRadioRef: RefObject<HTMLButtonElement | null>;
  doneButtonRef: RefObject<HTMLButtonElement | null>;
  onClose: () => void;
}

/** Runs PDF, batch ZIP, PNG/SVG/JSON export, printing, clipboard copy, sharing, and project import. */
export function useExportDialogRunner({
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
  digitalSize,
  canExport,
  copySupported,
  previewFileName,
  exportShareTitle,
  successDetail,
  workingLabel,
  activeRadioRef,
  doneButtonRef,
  onClose,
}: UseExportDialogRunnerArgs) {
  const [phase, setPhase] = useState<Phase>({ kind: 'idle' });
  const [error, setError] = useState<ExportDialogError | null>(null);
  const [actionNote, setActionNote] = useState<ActionNote | null>(null);

  const runRef = useRef(0);
  const copyRunRef = useRef(0);
  /** Tags rendered before a batch gave up, kept so the person can keep them. */
  const partialZipRef = useRef<{
    entries: Array<{ name: string; blob: Blob }>;
    total: number;
  } | null>(null);
  const renderedTags = () => partialZipRef.current?.entries.length ?? 0;

  useEffect(() => {
    const runs = runRef;
    const copies = copyRunRef;
    return () => {
      runs.current += 1;
      copies.current += 1;
    };
  }, []);

  const focusedPhaseRef = useRef<Phase['kind']>(phase.kind);
  useEffect(() => {
    const target = phaseFocusTarget(focusedPhaseRef.current, phase.kind);
    focusedPhaseRef.current = phase.kind;
    if (target === 'done') doneButtonRef.current?.focus();
    else if (target === 'format') activeRadioRef.current?.focus();
  }, [phase.kind, activeRadioRef, doneButtonRef]);

  useEffect(() => {
    if (actionNote === null || actionNote === 'copying') return;
    const timer = window.setTimeout(() => setActionNote(null), ACTION_NOTE_MS);
    return () => window.clearTimeout(timer);
  }, [actionNote]);

  const busy = phase.kind === 'working';
  const succeeded = phase.kind === 'done' ? phase : null;
  const copying = actionNote === 'copying';

  const generatePdf = async (): Promise<Blob> => {
    if (!PRINTABLE_FORMATS.has(format)) throw new Error('Choose a PDF format before printing.');
    if (items.length === 0) throw new Error('There are no designs to export.');
    if (format === 'roll')
      return exportLabelPrinterPdf(items, labelPrinter.stock, labelSetup, {
        settings,
      });
    return format === 'sheet'
      ? exportSheetPdf(items, sheet, { settings })
      : exportSingleLabelsPdf(items, { settings });
  };

  const generateZip = async (runId: number): Promise<Blob> => {
    if (items.length === 0) throw new Error('There are no designs to export.');
    const names = zipEntryNames(items, zipEntryExtension(zipItemFormat, raster));
    const entries: Array<{ name: string; blob: Blob }> = [];
    const total = items.length;
    // A stopped run still finishes the file it is on; it must not report that.
    const report = (done: number, label: string) => {
      if (runRef.current !== runId) return;
      setPhase({ kind: 'working', action: 'download', done, total, label });
    };
    for (const [index, item] of items.entries()) {
      if (runRef.current !== runId) throw new Error('Export cancelled.');
      const designName = joinDistinct([item.data.name, item.product?.name]);
      let blob: Blob;
      try {
        blob =
          zipItemFormat === 'image'
            ? await exportLabelImage((await resolveLabelsForExport([item], settings))[0]!, dpi, {
                format: raster,
                quality,
                transparent,
                designName,
                dpiOptions: EXPORT_DPI_OPTIONS.map((option) => option.value),
              })
            : await exportSingleLabelsPdf([item], { settings });
      } catch (cause) {
        if (runRef.current !== runId) throw new Error('Export cancelled.');
        // The ones already rendered are still good; the footer offers them.
        partialZipRef.current = { entries: [...entries], total };
        throw new Error(
          `${describeBatchFailure(designName, index, total)} ${
            cause instanceof Error && cause.message ? cause.message : 'It couldn’t be rendered.'
          }`,
        );
      }
      entries.push({ name: names[index]!, blob });
      report(entries.length, `Rendered ${entries.length} of ${total} files`);
      await yieldToBrowser();
    }
    report(total, 'Compressing the archive…');
    return buildZip(entries);
  };

  const runExport = async () => {
    if (busy || !canExport) return;
    const runId = (runRef.current += 1);
    partialZipRef.current = null;
    const fileName = previewFileName;
    const exportedFormat = format;
    const noun = formatNoun(format, raster);
    const detail = successDetail;
    const title = exportShareTitle;
    setError(null);
    setPhase({
      kind: 'working',
      action: 'download',
      done: 0,
      total: format === 'zip' ? items.length : 0,
      label: workingLabel,
    });
    try {
      let blob: Blob;
      if (format === 'json') {
        blob = new Blob([exportProjectJson(docFromState(useProjectStore.getState()))], {
          type: 'application/json',
        });
      } else if (PRINTABLE_FORMATS.has(format)) {
        blob = await generatePdf();
      } else if (format === 'zip') {
        blob = await generateZip(runId);
      } else {
        if (!activeResolved || !activeNode) throw new Error('There is no design to export.');
        const [resolved] = await resolveLabelsForExport(
          [{ data: activeNode.data, product: activeProduct }],
          settings,
        );
        const designName = joinDistinct([activeNode.data.name, activeProduct?.name]);
        if (format === 'png') {
          blob = await exportLabelImage(resolved!, dpi, {
            format: raster,
            quality,
            transparent,
            designName,
            dpiOptions: EXPORT_DPI_OPTIONS.map((option) => option.value),
          });
        } else if (format === 'social') {
          blob = await exportLabelImageExact(resolved!, digitalSize, {
            format: raster,
            quality,
            transparent,
            designName,
          });
        } else {
          const fontCss = await fontFaceCss([resolved!]);
          blob = new Blob([labelToSvg(resolved!, { fontCss, background: true })], {
            type: 'image/svg+xml',
          });
        }
      }
      if (runRef.current !== runId) return;
      downloadBlob(blob, fileName);
      setActionNote(null);
      setPhase({
        kind: 'done',
        action: 'download',
        format: exportedFormat,
        noun,
        fileName,
        blob,
        detail,
        shareFile: shareableFile(blob, fileName),
        shareTitle: title,
      });
    } catch (cause) {
      if (runRef.current !== runId) return;
      setPhase({ kind: 'idle' });
      setError({
        message: cause instanceof Error ? cause.message : 'Export failed. Please try again.',
        action: 'download',
        rescuableTags: renderedTags(),
      });
    }
  };

  const runPrint = () => {
    if (busy || !canExport) return;
    setError(null);
    const printWindow = openPrintWindow();
    if (!printWindow) {
      setError({
        message: 'Your browser blocked the print window.',
        action: 'print',
      });
      return;
    }
    const runId = (runRef.current += 1);
    const fileName = previewFileName;
    const exportedFormat = format;
    const noun = formatNoun(format, raster);
    const detail = successDetail;
    const title = exportShareTitle;
    setPhase({
      kind: 'working',
      action: 'print',
      done: 0,
      total: 0,
      label: 'Preparing the print preview…',
    });
    void (async () => {
      try {
        const blob = await generatePdf();
        if (runRef.current !== runId) {
          if (!printWindow.closed) printWindow.close();
          return;
        }
        await printPdfBlob(printWindow, blob);
        if (runRef.current !== runId) return;
        setActionNote(null);
        setPhase({
          kind: 'done',
          action: 'print',
          format: exportedFormat,
          noun,
          fileName,
          blob,
          detail,
          shareFile: shareableFile(blob, fileName),
          shareTitle: title,
        });
      } catch (cause) {
        if (!printWindow.closed) printWindow.close();
        if (runRef.current !== runId) return;
        setPhase({ kind: 'idle' });
        setError({
          message: cause instanceof Error ? cause.message : 'Printing failed. Please try again.',
          action: 'print',
        });
      }
    })();
  };

  const renderCopyPng = async (): Promise<Blob> => {
    if (!activeNode) throw new Error('There is no design to copy.');
    const [resolved] = await resolveLabelsForExport(
      [{ data: activeNode.data, product: activeProduct }],
      settings,
    );
    return format === 'social'
      ? exportLabelImageExact(resolved!, digitalSize, {
          format: 'png',
          transparent: imageTransparent,
        })
      : exportLabelImage(resolved!, dpi, {
          format: 'png',
          transparent: imageTransparent,
        });
  };

  const runCopy = () => {
    if (!copySupported || copying) return;
    const done = phase.kind === 'done' ? phase : null;
    const reuse = done?.action === 'download' && done.blob?.type === 'image/png' ? done.blob : null;
    if (!reuse && (busy || !activeResolved)) return;
    const runId = (copyRunRef.current += 1);
    setError(null);
    setActionNote('copying');
    void copyImageBlob(reuse ?? renderCopyPng()).then((outcome) => {
      if (copyRunRef.current !== runId) return;
      if (outcome.status === 'copied') {
        setActionNote('copied');
        return;
      }
      setActionNote(null);
      setError({ message: outcome.message, action: 'copy' });
    });
  };

  const runShare = () => {
    const file = succeeded?.shareFile;
    if (!file) return;
    setError(null);
    if (!copying) setActionNote(null);
    void shareFiles([file], { title: succeeded.shareTitle }).then((outcome) => {
      if (outcome.status === 'shared') setActionNote('shared');
      else if (outcome.status === 'failed') setError({ message: outcome.message, action: 'share' });
    });
  };

  const stopWork = () => {
    runRef.current += 1;
    setPhase({ kind: 'idle' });
  };

  /** Downloads the tags a failed batch had already rendered. */
  const keepRenderedTags = () => {
    const partial = partialZipRef.current;
    if (!partial || partial.entries.length === 0) return;
    const runId = (runRef.current += 1);
    setError(null);
    setPhase({
      kind: 'working',
      action: 'download',
      done: partial.entries.length,
      total: partial.total,
      label: 'Compressing the archive…',
    });
    void buildZip(partial.entries).then(
      (blob) => {
        if (runRef.current !== runId) return;
        partialZipRef.current = null;
        downloadBlob(blob, previewFileName);
        setPhase({
          kind: 'done',
          action: 'download',
          format,
          noun: formatNoun(format, raster),
          fileName: previewFileName,
          blob,
          detail: `${plural(partial.entries.length, 'file', 'files')} of ${partial.total}`,
          shareFile: shareableFile(blob, previewFileName),
          shareTitle: exportShareTitle,
        });
      },
      (cause: unknown) => {
        if (runRef.current !== runId) return;
        setPhase({ kind: 'idle' });
        setError({
          message: cause instanceof Error ? cause.message : 'The archive couldn’t be built.',
          action: 'download',
          rescuableTags: renderedTags(),
        });
      },
    );
  };

  const importProject = async (file: File) => {
    setError(null);
    try {
      const result = await importProjectFile(file);
      if (result.ok) onClose();
      else if (result.error) setError({ message: result.error, action: 'import' });
    } catch (importError) {
      setError({
        message:
          importError instanceof Error && importError.message
            ? importError.message
            : 'Couldn’t open that project file.',
        action: 'import',
      });
    }
  };

  const exportAnother = () => {
    // Retire any copy still in flight so it can't report on the
    // export the user just moved on from.
    copyRunRef.current += 1;
    setActionNote(null);
    setPhase({ kind: 'idle' });
  };

  return {
    phase,
    error,
    setError,
    actionNote,
    setActionNote,
    busy,
    succeeded,
    copying,
    runExport,
    runPrint,
    runCopy,
    runShare,
    stopWork,
    keepRenderedTags,
    importProject,
    exportAnother,
  };
}
