import { useEffect, useId, useMemo, useRef, useState } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  Check,
  CircleCheck,
  CircleMinus,
  FileText,
  FileUp,
  FolderOpen,
  History,
  Info,
  ShieldCheck,
  X,
} from 'lucide-react';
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
import { formatMoney } from '../../lib/pricing';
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
  columnLetter,
  columnSamples,
  estimateDataRows,
  formatBytes,
  groupIssues,
  importFileProblem,
  importFocusTarget,
  importNotice,
  importShortcutAction,
  importSummary,
  keepFocusInside,
  mappedFieldCount,
  matchExistingProducts,
  pickDroppedPriceList,
  plural,
  priceListKind,
  skippedFilesNote,
  PRICE_LIST_ACCEPT,
  PRICE_LIST_KIND_NAMES,
  type ImportStep,
  type PriceListKind,
  type ProductMatch,
} from './importFlow';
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

const ENCODING_NAMES: Partial<Record<CsvEncoding, string>> = {
  'utf-16le': 'UTF-16',
  'utf-16be': 'UTF-16',
  'windows-1256': 'Arabic (Windows-1256)',
  'windows-1252': 'Western (Windows-1252)',
};

const EMPTY_MAPPING: ColumnMappingState = {
  mapping: {},
  source: 'automatic',
  remembered: null,
};

const LARGE_IMPORT_THRESHOLD = 2000;
const PREVIEW_ROWS = 5;
const ISSUES_PER_GROUP = 6;

function delimiterName(delimiter: string): string {
  if (delimiter === '\t') return 'Tab';
  if (delimiter === ';') return 'Semicolon';
  if (delimiter === ',') return 'Comma';
  return `"${delimiter}"`;
}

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

  const close = () => {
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
    close();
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
              <ShieldCheck size={12} aria-hidden="true" />
              Your price list stays in this browser.
            </p>
          </div>
          <button
            type="button"
            className="dialog__close"
            aria-label="Close product import"
            {...tooltipProps('Close', 'esc')}
            onClick={close}
          >
            <X size={18} />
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
                    {status === 'done' ? <Check size={12} strokeWidth={3} /> : index + 1}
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
            <>
              <div
                className={`import-drop${dragOver ? ' is-over' : ''}${fileError ? ' has-error' : ''}`}
                aria-busy={reading || undefined}
                onDragEnter={(event) => {
                  event.preventDefault();
                  dragDepth.current += 1;
                  setDragOver(true);
                }}
                onDragOver={(event) => {
                  event.preventDefault();
                  event.dataTransfer.dropEffect = 'copy';
                }}
                onDragLeave={() => {
                  dragDepth.current = Math.max(0, dragDepth.current - 1);
                  if (dragDepth.current === 0) setDragOver(false);
                }}
                onDrop={(event) => {
                  event.preventDefault();
                  dragDepth.current = 0;
                  setDragOver(false);
                  readFiles([...event.dataTransfer.files]);
                }}
              >
                <span className="import-drop__icon" aria-hidden="true">
                  <FileUp size={20} />
                </span>
                <strong>
                  {reading
                    ? 'Reading your price list…'
                    : dragOver
                      ? 'Drop to load your price list'
                      : 'Drop a .csv, .xlsx or .json file here'}
                </strong>
                <span className="import-drop__hint">
                  From Excel, Google Sheets or your POS — a workbook, a CSV or TSV, or a JSON list
                </span>
                <button
                  ref={chooseRef}
                  type="button"
                  className="button button--small"
                  disabled={reading}
                  onClick={() => fileRef.current?.click()}
                >
                  <FolderOpen size={13} aria-hidden="true" />
                  {reading ? 'Reading…' : 'Choose file'}
                </button>
                <input
                  ref={fileRef}
                  type="file"
                  accept={PRICE_LIST_ACCEPT}
                  hidden
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    if (file) readFile(file);
                    event.target.value = '';
                  }}
                />
              </div>
              {fileError ? (
                <p className="lp-note lp-note--error" role="alert">
                  <AlertCircle className="lp-note__icon" size={14} aria-hidden="true" />
                  <span className="lp-note__body">{fileError}</span>
                </p>
              ) : null}
              {fileInfo ? (
                <div className="import-file">
                  <FileText size={16} aria-hidden="true" />
                  <span className="import-file__copy">
                    <strong title={fileInfo.name}>{fileInfo.name}</strong>
                    <small>
                      {formatBytes(fileInfo.size)} · {plural(rowEstimate, 'row')}
                      {fileInfo.kind === 'csv'
                        ? fileInfo.encoding && ENCODING_NAMES[fileInfo.encoding]
                          ? ` · ${ENCODING_NAMES[fileInfo.encoding]}`
                          : ''
                        : ` · ${PRICE_LIST_KIND_NAMES[fileInfo.kind]}`}
                    </small>
                  </span>
                  <button
                    type="button"
                    className="import-file__remove"
                    aria-label={`Remove ${fileInfo.name}`}
                    {...tooltipProps('Remove file')}
                    onClick={() => {
                      setFileInfo(null);
                      setSkippedNote(null);
                      setText('');
                      clearLoaded();
                    }}
                  >
                    <X size={14} />
                  </button>
                </div>
              ) : null}
              {workbook && pickableSheets.length > 1 ? (
                <label className="field import-sheet">
                  <span>Sheet</span>
                  <select
                    value={sheetIndex}
                    onChange={(event) => setSheetIndex(Number(event.target.value))}
                  >
                    {workbook.sheets.map((sheet, index) => (
                      <option key={`${sheet.name}-${index}`} value={index}>
                        {sheet.name} · {plural(Math.max(0, sheet.filledRows - 1), 'row')}
                      </option>
                    ))}
                  </select>
                </label>
              ) : null}
              {skippedNote ? (
                <p className="lp-note lp-note--neutral" role="status">
                  <Info className="lp-note__icon" size={14} aria-hidden="true" />
                  <span className="lp-note__body">{skippedNote}</span>
                </p>
              ) : null}
              <div className="import-paste">
                <div className="import-paste__head">
                  <label htmlFor={`${baseId}-paste`}>…or paste rows</label>
                  <span>
                    {rowEstimate > 0
                      ? `${plural(rowEstimate, 'row')} · first line is the header`
                      : 'Copy cells straight from a spreadsheet'}
                  </span>
                </div>
                <textarea
                  ref={pasteRef}
                  id={`${baseId}-paste`}
                  className="import-dialog__textarea"
                  spellCheck={false}
                  placeholder={'Name,Price,Was Price\nBasmati Rice 5kg,289.95,325.00'}
                  value={text}
                  onChange={(event) => {
                    setText(event.target.value);
                    setParseError(null);
                    if (fileInfo) setFileInfo(null);
                    if (workbook || jsonParsed) clearLoaded();
                  }}
                />
              </div>
              <div className="import-dialog__input-actions">
                <button
                  type="button"
                  className="button button--small"
                  onClick={() => {
                    setText(SAMPLE_CSV);
                    setFileInfo(null);
                    clearLoaded();
                    setParseError(null);
                  }}
                >
                  Try sample data
                </button>
                <span className="import-dialog__kbd">
                  <kbd>{MOD_KEY}</kbd>
                  <kbd>↵</kbd> to continue
                </span>
              </div>
            </>
          )}

          {step === 'mapping' && parsed && (
            <>
              <div className="import-map__summary">
                <span className={`lp-chip ${nameUnmapped ? 'lp-chip--red' : 'lp-chip--green'}`}>
                  {nameUnmapped ? (
                    <AlertCircle size={11} aria-hidden="true" />
                  ) : (
                    <Check size={11} strokeWidth={3} aria-hidden="true" />
                  )}
                  Name {nameUnmapped ? 'required' : 'mapped'}
                </span>
                <span className={`lp-chip ${priceUnmapped ? 'lp-chip--amber' : 'lp-chip--green'}`}>
                  {priceUnmapped ? (
                    <AlertTriangle size={11} aria-hidden="true" />
                  ) : (
                    <Check size={11} strokeWidth={3} aria-hidden="true" />
                  )}
                  Price {priceUnmapped ? 'not mapped' : 'mapped'}
                </span>
                <span className="import-map__count">
                  {mappedFieldCount(mapping)} of {plural(parsed.headers.length, 'column')} will
                  import
                </span>
              </div>
              {mappingState.remembered ? (
                <div className="lp-note lp-note--neutral import-map__profile" role="status">
                  <History className="lp-note__icon" size={14} aria-hidden="true" />
                  <div className="lp-note__body">
                    {mappingState.source === 'profile' ? (
                      <>
                        <span>
                          Using the column mapping from your last import of this file layout
                        </span>
                        <button
                          type="button"
                          className="lp-note__action"
                          onClick={() =>
                            setMappingState((current) =>
                              resetToAutomaticMapping(current, parsed.headers),
                            )
                          }
                        >
                          Reset to automatic
                        </button>
                      </>
                    ) : (
                      <>
                        <span>Columns mapped automatically</span>
                        <button
                          type="button"
                          className="lp-note__action"
                          onClick={() => setMappingState(restoreRememberedMapping)}
                        >
                          Use your last import’s mapping
                        </button>
                      </>
                    )}
                  </div>
                </div>
              ) : null}
              <div className="import-dialog__table-wrap">
                <table className="import-map">
                  <thead>
                    <tr>
                      <th scope="col">Column in your file</th>
                      <th scope="col" className="import-map__samples-head">
                        Sample values
                      </th>
                      <th scope="col">Imports as</th>
                    </tr>
                  </thead>
                  <tbody>
                    {parsed.headers.map((header, column) => {
                      const field = fieldForColumn(column);
                      const definition = PRODUCT_FIELDS.find((entry) => entry.id === field);
                      const samples = columnSamples(parsed.rows, column);
                      const letter = columnLetter(column);
                      return (
                        <tr key={column} className={field ? 'is-mapped' : 'is-skipped'}>
                          <th scope="row">
                            <span className="import-map__column">
                              <span className="import-map__letter">{letter}</span>
                              <span className="import-map__header" title={header}>
                                {header || 'Untitled column'}
                              </span>
                            </span>
                            <span className="import-map__samples-inline" title={samples[0]}>
                              {samples[0] ?? 'Empty'}
                            </span>
                          </th>
                          <td className="import-map__samples">
                            {samples.length > 0 ? (
                              samples.map((sample) => (
                                <span key={sample} title={sample}>
                                  {sample}
                                </span>
                              ))
                            ) : (
                              <em>Empty</em>
                            )}
                          </td>
                          <td className="import-map__target">
                            <select
                              value={field}
                              aria-label={`Import column ${letter} (${header || 'untitled'}) as`}
                              onChange={(event) =>
                                setColumnField(column, event.target.value as ProductField | '')
                              }
                            >
                              <option value="">Skip column</option>
                              {PRODUCT_FIELDS.map((entry) => (
                                <option key={entry.id} value={entry.id}>
                                  {entry.label}
                                  {entry.required ? ' *' : ''}
                                </option>
                              ))}
                            </select>
                            {definition ? (
                              <small title={definition.hint}>{definition.hint}</small>
                            ) : null}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              {nameUnmapped && (
                <p className="lp-note lp-note--warning" role="status">
                  <AlertTriangle className="lp-note__icon" size={14} aria-hidden="true" />
                  <span className="lp-note__body">
                    <span>
                      Map a column to <strong>Name</strong> to continue — every product needs one.
                    </span>
                  </span>
                </p>
              )}
            </>
          )}

          {step === 'preview' && result && issueSummary && match && (
            <>
              <div className="import-stats">
                <div className="import-stat import-stat--ready">
                  <CircleCheck size={16} aria-hidden="true" />
                  <strong>{match.products.length}</strong>
                  <span>Ready to import</span>
                </div>
                <div
                  className={`import-stat${result.issues.length > 0 ? ' import-stat--warn' : ''}`}
                >
                  <AlertTriangle size={16} aria-hidden="true" />
                  <strong>{result.issues.length}</strong>
                  <span>Issues</span>
                </div>
                <div className="import-stat">
                  <CircleMinus size={16} aria-hidden="true" />
                  <strong>{result.skipped}</strong>
                  <span>Skipped rows</span>
                </div>
              </div>
              {match.products.length > 0 ? (
                <p className="import-dialog__muted">{importSummary(match)}</p>
              ) : null}
              {issueSummary.fileIssues.map((issue) => (
                <p key={issue.message} className="lp-note lp-note--warning" role="status">
                  <AlertTriangle className="lp-note__icon" size={14} aria-hidden="true" />
                  <span className="lp-note__body">{issue.message}</span>
                </p>
              ))}
              {result.skipped > 0 ? (
                <p className="import-dialog__muted">
                  {result.skipped} row{result.skipped === 1 ? ' has' : 's have'} no name and will be
                  skipped.
                </p>
              ) : null}
              {result.products.length > LARGE_IMPORT_THRESHOLD && (
                <p className="lp-note lp-note--warning" role="status">
                  <AlertTriangle className="lp-note__icon" size={14} aria-hidden="true" />
                  <span className="lp-note__body">
                    Large import — the canvas works best with under a few hundred products. You can
                    still import, but consider splitting the file or filtering it first.
                  </span>
                </p>
              )}
              {match.products.length > 0 ? (
                <div className="import-dialog__table-wrap">
                  <table className="import-preview">
                    <caption className="lp-sr-only">
                      First {plural(Math.min(PREVIEW_ROWS, match.products.length), 'product')}
                    </caption>
                    <thead>
                      <tr>
                        <th scope="col">Product</th>
                        <th scope="col" className="is-num">
                          Price
                        </th>
                        <th scope="col" className="is-num">
                          Was price
                        </th>
                        <th scope="col" className="import-preview__category">
                          Category
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {match.products.slice(0, PREVIEW_ROWS).map((product) => (
                        <tr key={product.id}>
                          <td>
                            <span className="import-preview__name" title={product.name}>
                              {product.name}
                            </span>
                            {product.nameAr ? (
                              <span
                                className="import-preview__ar"
                                dir="rtl"
                                lang="ar"
                                title={product.nameAr}
                              >
                                {product.nameAr}
                              </span>
                            ) : null}
                          </td>
                          <td className="is-num">
                            {formatMoney(product.price, currency, { locale })}
                          </td>
                          <td className="is-num">
                            {product.oldPrice !== undefined ? (
                              <s>
                                {formatMoney(product.oldPrice, currency, {
                                  locale,
                                })}
                              </s>
                            ) : (
                              <span className="import-preview__none">—</span>
                            )}
                          </td>
                          <td className="import-preview__category">
                            {product.category ?? <span className="import-preview__none">—</span>}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {match.products.length > PREVIEW_ROWS ? (
                    <p className="import-preview__more">
                      +{plural(match.products.length - PREVIEW_ROWS, 'more product')}
                    </p>
                  ) : null}
                </div>
              ) : null}
              {issueSummary.groups.length > 0 && (
                <div className="import-issues">
                  <h3>
                    Rows to check
                    <span className="lp-chip lp-chip--amber">{rowIssueCount}</span>
                  </h3>
                  {issueSummary.groups.map((group) => (
                    <div key={group.field} className="import-issues__group">
                      <p className="import-issues__field">
                        {group.label}
                        <span>{plural(group.count, 'row')}</span>
                      </p>
                      <ul className="import-dialog__issues">
                        {group.issues.slice(0, ISSUES_PER_GROUP).map((issue, index) => (
                          <li key={`${issue.row}-${index}`}>
                            <span className="import-dialog__issue-row">Row {issue.row}</span>
                            {issue.message}
                          </li>
                        ))}
                        {group.count > ISSUES_PER_GROUP && (
                          <li className="import-dialog__issue-more">
                            …and {group.count - ISSUES_PER_GROUP} more
                          </li>
                        )}
                      </ul>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
        <div className="dialog__footer">
          {step === 'input' && (
            <>
              {parseError && (
                <span className="dialog__error" role="alert">
                  {parseError}
                </span>
              )}
              <button type="button" className="button" onClick={close}>
                Cancel
              </button>
              <button
                type="button"
                className="button button--primary"
                disabled={!hasInput}
                {...tooltipProps('Continue', 'mod+enter')}
                onClick={continueFromInput}
              >
                Continue
              </button>
            </>
          )}
          {step === 'mapping' && parsed && (
            <>
              <span className="dialog__hint">
                {plural(parsed.rows.length, 'row')}
                {parsedKind === 'xlsx'
                  ? ` · Sheet: ${activeSheet?.name ?? ''}`
                  : parsedKind === 'json'
                    ? ' · JSON'
                    : ` · Delimiter: ${delimiterName(parsed.delimiter)}`}
              </span>
              <button type="button" className="button" onClick={() => setStep('input')}>
                Back
              </button>
              <button
                type="button"
                className="button button--primary"
                disabled={nameUnmapped}
                {...tooltipProps('Continue', 'mod+enter')}
                onClick={() => setStep('preview')}
              >
                Continue
              </button>
            </>
          )}
          {step === 'preview' && match && (
            <>
              <button type="button" className="button" onClick={() => setStep('mapping')}>
                Back
              </button>
              <button
                type="button"
                className="button button--primary"
                disabled={match.products.length === 0}
                {...tooltipProps('Import', 'mod+enter')}
                onClick={importNow}
              >
                Import {plural(match.products.length, 'product')}
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
