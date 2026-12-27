import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { CheckIcon, ShieldCheckIcon, XIcon } from 'lucide-react';
import { useUnsavedChanges } from '@linearbits/sdk/ui';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import {
  decodeCsvBytes,
  parseCsvText,
  PRODUCT_FIELDS,
  SAMPLE_CSV,
  type ColumnMapping,
  type CsvEncoding,
  type ParsedCsv,
  type ProductField,
} from '../../lib/csvImport';
import { buildParsedProducts } from '../../lib/importProducts';
import { parseProductsJson } from '../../lib/jsonImport';
import {
  defaultSheet,
  readXlsx,
  sheetToParsed,
  sheetsWithData,
  type XlsxWorkbook,
} from '../../lib/xlsxImport';
import { makeId } from '../../lib/elementFactory';
import {
  loadImportProfiles,
  rememberImportProfile,
  resetToAutomaticMapping,
  restoreRememberedMapping,
  startColumnMapping,
  type ColumnMappingState,
} from '../../lib/importProfiles';
import { useModalDialog } from '../../hooks/useModalDialog';
import { detectShortcutPlatform } from '../editor/editorChrome';
import { tooltipProps } from '../app/useTooltip';
import {
  estimateDataRows,
  groupIssues,
  importFileProblem,
  importFocusTarget,
  importNotice,
  importShortcutAction,
  keepFocusInside,
  matchExistingProducts,
  pickDroppedPriceList,
  priceListKind,
  skippedFilesNote,
  type ImportStep,
  type PriceListKind,
  type ProductMatch,
} from './importFlow';
import { ImportInputStep } from './ImportInputStep';
import { ImportDialogFooter, ImportMappingStep, ImportPreviewStep } from './ImportSteps';
import '../design/designPanel.css';
import './products.css';
import type { JSX } from 'react';

type Step = ImportStep;

const MOD_KEY = detectShortcutPlatform() === 'mac' ? '⌘' : 'Ctrl';

const STEP_LABELS: Array<{ id: Step; label: string }> = [
  { id: 'input', label: 'Paste or drop' },
  { id: 'mapping', label: 'Map columns' },
  { id: 'preview', label: 'Review & import' },
];

const EMPTY_MAPPING: ColumnMappingState = {
  mapping: {},
  source: 'automatic',
  remembered: null,
};

/**
 * Adds and updates the products as one undo step, remembers the mapping for
 * this file layout, then reports the result, so an Undo offered with it
 * reverts exactly this import.
 */
export function finishImport(
  match: ProductMatch,
  headers: readonly string[] | undefined,
  mapping: ColumnMapping,
  onImported?: (notice: string) => void,
): void {
  useProjectStore.getState().upsertProducts(match.products);
  if (headers) rememberImportProfile(headers, mapping);
  onImported?.(importNotice(match));
}

export function ImportDialog({
  open,
  initialFiles,
  onClose,
  onImported,
}: {
  open: boolean;
  /** Price lists dropped outside the dialog; they load as if dropped here. */
  initialFiles?: readonly File[] | undefined;
  onClose(): void;
  /** Receives the result line once the products are in. */
  onImported?: ((notice: string) => void) | undefined;
}): JSX.Element | null {
  const baseId = useId();
  const currency = useProjectStore((state) => state.settings.currency);
  const locale = useProjectStore((state) => state.settings.locale);
  const existingProducts = useProjectStore((state) => state.products);
  const existingOrder = useProjectStore((state) => state.productOrder);

  const [step, setStep] = useState<Step>('input');
  const [text, setText] = useState('');
  const [parsed, setParsed] = useState<ParsedCsv | null>(null);
  const [parsedKind, setParsedKind] = useState<PriceListKind>('csv');
  const [mappingState, setMappingState] = useState<ColumnMappingState>(EMPTY_MAPPING);
  const mapping = mappingState.mapping;
  const [parseError, setParseError] = useState<string | null>(null);
  // A workbook and a JSON list keep their own loaded form; the paste box holds
  // only the text a CSV or a spreadsheet copy arrives as.
  const [workbook, setWorkbook] = useState<XlsxWorkbook | null>(null);
  const [sheetIndex, setSheetIndex] = useState(0);
  const [jsonParsed, setJsonParsed] = useState<ParsedCsv | null>(null);
  // A file dropped before the dialog opened starts the first step the way a
  // drop on the drop zone does: explained if it can't be used, else reading.
  const [start] = useState(() => {
    const { file, skipped } = pickDroppedPriceList(initialFiles ?? []);
    const problem = file ? importFileProblem(file) : null;
    return {
      problem,
      file: problem === null ? file : null,
      note: skippedFilesNote(skipped),
    };
  });
  const [fileError, setFileError] = useState<string | null>(start.problem);
  const [skippedNote, setSkippedNote] = useState<string | null>(start.note);
  const [fileInfo, setFileInfo] = useState<{
    name: string;
    size: number;
    kind: PriceListKind;
    encoding: CsvEncoding | null;
  } | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const [reading, setReading] = useState(start.file !== null);
  const dragDepth = useRef(0);
  const fileRef = useRef<HTMLInputElement>(null);
  const chooseRef = useRef<HTMLButtonElement>(null);
  const pasteRef = useRef<HTMLTextAreaElement>(null);
  const startedWith = useRef<File | null>(null);

  /** Clears whatever a file left behind, so the three sources never mix. */
  const clearLoaded = () => {
    setWorkbook(null);
    setSheetIndex(0);
    setJsonParsed(null);
  };

  const pasted = text.trim() !== '' && text !== SAMPLE_CSV && fileInfo === null;
  const { guard, prompt } = useUnsavedChanges(open && (step !== 'input' || pasted), {
    body: 'This price list has not been imported.',
  });
  const close = () => guard(reset);
  const reset = () => {
    setStep('input');
    setText('');
    clearLoaded();
    setParsed(null);
    setMappingState(EMPTY_MAPPING);
    setParseError(null);
    setFileError(null);
    setSkippedNote(null);
    setFileInfo(null);
    setDragOver(false);
    setReading(false);
    dragDepth.current = 0;
    onClose();
  };
  const dialogRef = useModalDialog<HTMLDivElement>(
    open,
    close,
    importFocusTarget('input', {
      reading: start.file !== null,
      pasted: false,
    }) === 'paste'
      ? pasteRef
      : chooseRef,
  );

  // Each step swaps the controls out from under the focus, and a file being
  // read disables its button; either would drop focus to the page, where the
  // dialog's ⌘↵ never hears it.
  const focusTarget = importFocusTarget(step, {
    reading,
    pasted: text.trim() !== '' && fileInfo === null,
  });
  const focusMoment = `${step} ${reading} ${fileInfo !== null}`;
  const focusedMoment = useRef(focusMoment);
  useEffect(() => {
    if (focusedMoment.current === focusMoment) return;
    focusedMoment.current = focusMoment;
    const dialog = dialogRef.current;
    if (!open || !dialog) return;
    keepFocusInside(
      dialog,
      document.activeElement,
      focusTarget === 'choose'
        ? chooseRef.current
        : focusTarget === 'paste'
          ? pasteRef.current
          : focusTarget === 'firstColumn'
            ? dialog.querySelector<HTMLSelectElement>('.import-map select')
            : null,
    );
  }, [open, focusMoment, focusTarget, dialogRef]);

  useEffect(() => {
    if (!open) return;
    const prevent = (event: DragEvent) => event.preventDefault();
    window.addEventListener('dragover', prevent);
    window.addEventListener('drop', prevent);
    return () => {
      window.removeEventListener('dragover', prevent);
      window.removeEventListener('drop', prevent);
    };
  }, [open]);

  const result = useMemo(() => {
    if (step !== 'preview' || !parsed) return null;
    return buildParsedProducts(parsed, mapping, currency, () => makeId('prod'), locale);
  }, [step, parsed, mapping, currency, locale]);

  const issueSummary = useMemo(() => (result ? groupIssues(result.issues) : null), [result]);

  const match = useMemo(
    () =>
      result
        ? matchExistingProducts(
            result,
            orderedProducts({
              products: existingProducts,
              productOrder: existingOrder,
            }),
            mapping,
          )
        : null,
    [result, existingProducts, existingOrder, mapping],
  );

  const activeSheet =
    workbook === null ? null : (workbook.sheets[sheetIndex] ?? workbook.sheets[0]);
  const pickableSheets = useMemo(
    () => (workbook === null ? [] : sheetsWithData(workbook)),
    [workbook],
  );

  const rowEstimate = useMemo(() => {
    if (activeSheet) return Math.max(0, activeSheet.filledRows - 1);
    if (jsonParsed) return jsonParsed.rows.length;
    return estimateDataRows(text);
  }, [activeSheet, jsonParsed, text]);

  /** Reads a usable file; the caller has already shown that it is reading. */
  const loadFile = (file: File) => {
    const fail = (message: string) => {
      setReading(false);
      setFileError(message);
    };
    const unreadable = `Could not read “${file.name}”. Try saving it again.`;
    const kind = priceListKind(file) ?? 'csv';
    const reader = new FileReader();
    reader.onload = () => {
      if (!(reader.result instanceof ArrayBuffer)) {
        fail(unreadable);
        return;
      }
      const buffer = reader.result;
      const landed = (encoding: CsvEncoding | null) => {
        setReading(false);
        setFileInfo({ name: file.name, size: file.size, kind, encoding });
        setParseError(null);
        setFileError(null);
      };
      if (kind === 'xlsx') {
        void readXlsx(buffer)
          .then((read) => {
            setText('');
            setJsonParsed(null);
            setWorkbook(read);
            setSheetIndex(read.sheets.indexOf(defaultSheet(read)));
            landed(null);
          })
          .catch((cause: unknown) => {
            fail(cause instanceof Error ? cause.message : unreadable);
          });
        return;
      }
      const decoded =
        kind === 'json'
          ? { text: new TextDecoder('utf-8').decode(buffer), encoding: null }
          : decodeCsvBytes(buffer);
      if (kind === 'json') {
        try {
          const rows = parseProductsJson(decoded.text);
          setText('');
          setWorkbook(null);
          setJsonParsed(rows);
        } catch (cause) {
          fail(cause instanceof Error ? cause.message : unreadable);
          return;
        }
      } else {
        clearLoaded();
        setText(decoded.text);
      }
      landed(decoded.encoding as CsvEncoding | null);
    };
    reader.onerror = () => fail(unreadable);
    reader.onabort = () => fail(`Reading “${file.name}” was stopped.`);
    reader.readAsArrayBuffer(file);
  };

  /** Reads the price list among dropped or chosen files, noting the rest. */
  const readFiles = (files: readonly File[]) => {
    if (reading) return;
    const { file, skipped } = pickDroppedPriceList(files);
    if (!file) return;
    setSkippedNote(skippedFilesNote(skipped));
    readFile(file);
  };

  const readFile = (file: File) => {
    if (reading) return;
    const problem = importFileProblem(file);
    if (problem) {
      setFileError(problem);
      return;
    }
    // A big price list takes hundreds of milliseconds to decode, so say so —
    // and leave no failure path that silently keeps the dialog waiting.
    setFileError(null);
    setReading(true);
    loadFile(file);
  };

  useEffect(() => {
    // Once per file, though development renders run effects twice.
    if (!open || !start.file || startedWith.current === start.file) return;
    startedWith.current = start.file;
    loadFile(start.file);
    // Once per started file; loadFile is a fresh closure every render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, start.file]);

  if (!open) return null;

  const activeIndex = STEP_LABELS.findIndex((entry) => entry.id === step);

  const hasInput = activeSheet !== null || jsonParsed !== null || text.trim() !== '';

  const continueFromInput = () => {
    const next = activeSheet ? sheetToParsed(activeSheet) : (jsonParsed ?? parseCsvText(text));
    if (next.error || next.headers.length === 0) {
      setParseError(next.error ?? 'Could not read any rows.');
      return;
    }
    setParsed(next);
    setParsedKind(activeSheet ? 'xlsx' : jsonParsed ? 'json' : 'csv');
    setMappingState(startColumnMapping(next.headers, loadImportProfiles()));
    setParseError(null);
    setStep('mapping');
  };

  const setColumnField = (column: number, field: ProductField | '') => {
    setMappingState((current) => {
      const next: ColumnMapping = { ...current.mapping };
      for (const key of Object.keys(next) as ProductField[]) {
        if (next[key] === column) delete next[key];
      }
      if (field !== '') next[field] = column;
      return { ...current, mapping: next };
    });
  };

  const fieldForColumn = (column: number): ProductField | '' => {
    for (const field of PRODUCT_FIELDS) {
      if (mapping[field.id] === column) return field.id;
    }
    return '';
  };

  const importNow = () => {
    if (!match || match.products.length === 0) return;
    finishImport(match, parsed?.headers, mapping, onImported);
    reset();
  };

  const nameUnmapped = mapping.name === undefined;
  const priceUnmapped = mapping.price === undefined;
  const rowIssueCount = issueSummary?.groups.reduce((total, group) => total + group.count, 0) ?? 0;

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide import-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${baseId}-title`}
        aria-describedby={`${baseId}-subtitle`}
        tabIndex={-1}
        onKeyDown={(event) => {
          if (event.key !== 'Enter' || !(event.metaKey || event.ctrlKey)) {
            return;
          }
          const action = importShortcutAction(step, {
            hasText: hasInput,
            nameMapped: !nameUnmapped,
            importCount: match?.products.length ?? 0,
          });
          if (action === null) return;
          event.preventDefault();
          if (action === 'continue') continueFromInput();
          else if (action === 'review') setStep('preview');
          else importNow();
        }}
      >
        <div className="dialog__header">
          <div className="import-dialog__heading">
            <h2 id={`${baseId}-title`}>Import products</h2>
            <p id={`${baseId}-subtitle`}>
              <ShieldCheckIcon size={12} aria-hidden="true" />
              Your price list stays in this browser.
            </p>
          </div>
          <button
            type="button"
            className="dialog__close"
            aria-label="Close product import"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
            onClick={close}
          >
            <XIcon size={18} />
          </button>
        </div>
        <div className="dialog__body">
          <ol className="import-steps" aria-label="Import steps">
            {STEP_LABELS.map((entry, index) => {
              const status =
                index < activeIndex ? 'done' : index === activeIndex ? 'current' : 'upcoming';
              const content = (
                <>
                  <span className="import-steps__marker" aria-hidden="true">
                    {status === 'done' ? <CheckIcon size={12} strokeWidth={3} /> : index + 1}
                  </span>
                  <span className="import-steps__label">
                    {entry.label}
                    {status === 'done' ? <span className="lp-sr-only"> (done)</span> : null}
                  </span>
                </>
              );
              return (
                <li
                  key={entry.id}
                  className={`import-steps__item is-${status}`}
                  aria-current={status === 'current' ? 'step' : undefined}
                >
                  {status === 'done' ? (
                    <button
                      tabIndex={0}
                      type="button"
                      className="import-steps__button"
                      title={`Back to ${entry.label.toLowerCase()}`}
                      onClick={() => setStep(entry.id)}
                    >
                      {content}
                    </button>
                  ) : (
                    <span className="import-steps__button">{content}</span>
                  )}
                </li>
              );
            })}
          </ol>

          {step === 'input' && (
            <ImportInputStep
              baseId={baseId}
              modKey={MOD_KEY}
              dragOver={dragOver}
              dragDepth={dragDepth}
              fileError={fileError}
              reading={reading}
              fileInfo={fileInfo}
              rowEstimate={rowEstimate}
              workbook={workbook}
              pickableSheets={pickableSheets}
              sheetIndex={sheetIndex}
              skippedNote={skippedNote}
              text={text}
              fileRef={fileRef}
              chooseRef={chooseRef}
              pasteRef={pasteRef}
              onDragOverChange={setDragOver}
              onReadFiles={readFiles}
              onReadFile={readFile}
              onRemoveFile={() => {
                setFileInfo(null);
                setSkippedNote(null);
                setText('');
                clearLoaded();
              }}
              onSheetIndexChange={setSheetIndex}
              onTextChange={(next) => {
                setText(next);
                setParseError(null);
                if (fileInfo) setFileInfo(null);
                if (workbook || jsonParsed) clearLoaded();
              }}
              onTrySample={() => {
                setText(SAMPLE_CSV);
                setFileInfo(null);
                clearLoaded();
                setParseError(null);
              }}
            />
          )}

          {step === 'mapping' && parsed && (
            <ImportMappingStep
              parsed={parsed}
              mapping={mapping}
              mappingState={mappingState}
              nameUnmapped={nameUnmapped}
              priceUnmapped={priceUnmapped}
              fieldForColumn={fieldForColumn}
              onSetColumnField={setColumnField}
              onResetAutomatic={() =>
                setMappingState((current) => resetToAutomaticMapping(current, parsed.headers))
              }
              onRestoreRemembered={() => setMappingState(restoreRememberedMapping)}
            />
          )}

          {step === 'preview' && result && issueSummary && match && (
            <ImportPreviewStep
              result={result}
              issueSummary={issueSummary}
              match={match}
              rowIssueCount={rowIssueCount}
              currency={currency}
              locale={locale}
            />
          )}
        </div>
        <ImportDialogFooter
          step={step}
          parseError={parseError}
          hasInput={hasInput}
          parsed={parsed}
          parsedKind={parsedKind}
          activeSheetName={activeSheet?.name ?? ''}
          nameUnmapped={nameUnmapped}
          matchCount={match ? match.products.length : null}
          onClose={close}
          onContinueFromInput={continueFromInput}
          onSetStep={setStep}
          onImportNow={importNow}
        />
      </div>
      {prompt}
    </div>
  );
}
