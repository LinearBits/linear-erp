import type { JSX, MutableRefObject, RefObject } from 'react';
import {
  AlertCircleIcon,
  FileTextIcon,
  FileUpIcon,
  FolderOpenIcon,
  InfoIcon,
  XIcon,
} from 'lucide-react';
import { SAMPLE_CSV, type CsvEncoding } from '../../lib/csvImport';
import type { XlsxWorkbook } from '../../lib/xlsxImport';
import { tooltipProps } from '../app/useTooltip';
import {
  formatBytes,
  plural,
  PRICE_LIST_ACCEPT,
  PRICE_LIST_KIND_NAMES,
  type PriceListKind,
} from './importFlow';

const ENCODING_NAMES: Partial<Record<CsvEncoding, string>> = {
  'utf-16le': 'UTF-16',
  'utf-16be': 'UTF-16',
  'windows-1256': 'Arabic (Windows-1256)',
  'windows-1252': 'Western (Windows-1252)',
};

export interface ImportInputStepProps {
  baseId: string;
  modKey: string;
  dragOver: boolean;
  dragDepth: MutableRefObject<number>;
  fileError: string | null;
  reading: boolean;
  fileInfo: {
    name: string;
    size: number;
    kind: PriceListKind;
    encoding: CsvEncoding | null;
  } | null;
  rowEstimate: number;
  workbook: XlsxWorkbook | null;
  pickableSheets: readonly unknown[];
  sheetIndex: number;
  skippedNote: string | null;
  text: string;
  fileRef: RefObject<HTMLInputElement | null>;
  chooseRef: RefObject<HTMLButtonElement | null>;
  pasteRef: RefObject<HTMLTextAreaElement | null>;
  onDragOverChange(over: boolean): void;
  onReadFiles(files: readonly File[]): void;
  onReadFile(file: File): void;
  onRemoveFile(): void;
  onSheetIndexChange(index: number): void;
  onTextChange(text: string): void;
  onTrySample(): void;
}

export function ImportInputStep({
  baseId,
  modKey,
  dragOver,
  dragDepth,
  fileError,
  reading,
  fileInfo,
  rowEstimate,
  workbook,
  pickableSheets,
  sheetIndex,
  skippedNote,
  text,
  fileRef,
  chooseRef,
  pasteRef,
  onDragOverChange,
  onReadFiles,
  onReadFile,
  onRemoveFile,
  onSheetIndexChange,
  onTextChange,
  onTrySample,
}: ImportInputStepProps): JSX.Element {
  return (
    <>
      <div
        className={`import-drop${dragOver ? ' is-over' : ''}${fileError ? ' has-error' : ''}`}
        aria-busy={reading || undefined}
        onDragEnter={(event) => {
          event.preventDefault();
          dragDepth.current += 1;
          onDragOverChange(true);
        }}
        onDragOver={(event) => {
          event.preventDefault();
          event.dataTransfer.dropEffect = 'copy';
        }}
        onDragLeave={() => {
          dragDepth.current = Math.max(0, dragDepth.current - 1);
          if (dragDepth.current === 0) onDragOverChange(false);
        }}
        onDrop={(event) => {
          event.preventDefault();
          dragDepth.current = 0;
          onDragOverChange(false);
          onReadFiles([...event.dataTransfer.files]);
        }}
      >
        <span className="import-drop__icon" aria-hidden="true">
          <FileUpIcon size={20} />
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
          tabIndex={reading ? -1 : 0}
          ref={chooseRef}
          type="button"
          className="button button--small"
          disabled={reading}
          onClick={() => fileRef.current?.click()}
        >
          <FolderOpenIcon size={13} aria-hidden="true" />
          {reading ? 'Reading…' : 'Choose file'}
        </button>
        <input
          ref={fileRef}
          type="file"
          accept={PRICE_LIST_ACCEPT}
          hidden
          onChange={(event) => {
            const file = event.target.files?.[0];
            if (file) onReadFile(file);
            event.target.value = '';
          }}
        />
      </div>
      {fileError ? (
        <p className="lp-note lp-note--error" role="alert">
          <AlertCircleIcon className="lp-note__icon" size={14} aria-hidden="true" />
          <span className="lp-note__body">{fileError}</span>
        </p>
      ) : null}
      {fileInfo ? (
        <div className="import-file">
          <FileTextIcon size={16} aria-hidden="true" />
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
            tabIndex={0}
            {...tooltipProps('Remove file')}
            onClick={onRemoveFile}
          >
            <XIcon size={14} />
          </button>
        </div>
      ) : null}
      {workbook && pickableSheets.length > 1 ? (
        <label className="field import-sheet">
          <span>Sheet</span>
          <select
            value={sheetIndex}
            onChange={(event) => onSheetIndexChange(Number(event.target.value))}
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
          <InfoIcon className="lp-note__icon" size={14} aria-hidden="true" />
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
          onChange={(event) => onTextChange(event.target.value)}
        />
      </div>
      <div className="import-dialog__input-actions">
        <button tabIndex={0} type="button" className="button button--small" onClick={onTrySample}>
          Try sample data
        </button>
        <span className="import-dialog__kbd">
          <kbd>{modKey}</kbd>
          <kbd>↵</kbd> to continue
        </span>
      </div>
    </>
  );
}

export { SAMPLE_CSV };
