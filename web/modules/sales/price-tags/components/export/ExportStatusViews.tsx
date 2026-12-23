import type { RefObject } from 'react';
import {
  CheckIcon,
  CircleAlertIcon,
  ClipboardCopyIcon,
  DownloadIcon,
  FileTextIcon,
  Loader2Icon,
  PrinterIcon,
  RotateCcwIcon,
  Share2Icon,
  XIcon,
} from 'lucide-react';
import { downloadBlob } from '../../lib/download';
import type { resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import { tooltipProps } from '../app/useTooltip';
import {
  describeExportError,
  formatBytes,
  PRINTABLE_FORMATS,
  type ErrorAction,
  type ExportFormat,
} from './exportDialogModel';
import { printDialogHint } from './labelPrinterModel';
import {
  ActionNoteStatus,
  MOD_KEY,
  type ActionNote,
  type Phase,
  type SucceededPhase,
} from './ExportDialogHelpers';

type LabelPrinterResolved = ReturnType<typeof resolveLabelPrinter>;
type ExportErrorInfo = ReturnType<typeof describeExportError>;

export function ExportSuccessView({
  succeeded,
  labelPrinter,
  copySupported,
  copying,
  onCopy,
  onShare,
}: {
  succeeded: SucceededPhase;
  labelPrinter: LabelPrinterResolved;
  copySupported: boolean;
  copying: boolean;
  onCopy: () => void;
  onShare: () => void;
}) {
  const SuccessIcon = succeeded.action === 'print' ? PrinterIcon : CheckIcon;
  return (
    <div className="export-dialog__body export-dialog__body--done">
      <div className="export-success" role="status">
        <span className="export-success__icon" aria-hidden="true">
          <SuccessIcon size={26} strokeWidth={2.25} />
        </span>
        <h3>
          {succeeded.action === 'print' ? 'Print preview is open' : `${succeeded.noun} downloaded`}
        </h3>
        <p className="export-success__file">
          <FileTextIcon size={15} aria-hidden="true" />
          <span dir="auto" title={succeeded.fileName}>
            {succeeded.fileName}
          </span>
          {succeeded.blob ? (
            <span className="export-success__size">{formatBytes(succeeded.blob.size)}</span>
          ) : null}
        </p>
        {succeeded.detail ? <p className="export-success__detail">{succeeded.detail}</p> : null}
        <p className="export-success__hint">
          {succeeded.action === 'print'
            ? succeeded.format === 'roll'
              ? printDialogHint(labelPrinter.printer, labelPrinter.stock)
              : 'In the print dialog, set Scale to 100% (Actual size) so every tag lines up with your paper or label sheet.'
            : 'It’s in your browser’s downloads. Didn’t see it?'}
        </p>
        <div className="export-success__actions">
          {succeeded.blob ? (
            <button
              tabIndex={0}
              type="button"
              className="button button--small"
              onClick={() => succeeded.blob && downloadBlob(succeeded.blob, succeeded.fileName)}
            >
              <DownloadIcon size={14} aria-hidden="true" />
              {succeeded.action === 'print' ? 'Download the PDF instead' : 'Download again'}
            </button>
          ) : null}
          {copySupported && succeeded.action === 'download' ? (
            <button
              tabIndex={copying ? -1 : 0}
              type="button"
              className="button button--small"
              disabled={copying}
              aria-busy={copying || undefined}
              title="Put this image on the clipboard as a PNG"
              onClick={onCopy}
            >
              {copying ? (
                <Loader2Icon size={14} className="export-spin" aria-hidden="true" />
              ) : (
                <ClipboardCopyIcon size={14} aria-hidden="true" />
              )}
              Copy image
            </button>
          ) : null}
          {succeeded.shareFile ? (
            <button
              tabIndex={0}
              type="button"
              className="button button--small"
              title="Send the file to another app"
              onClick={onShare}
            >
              <Share2Icon size={14} aria-hidden="true" />
              Share…
            </button>
          ) : null}
        </div>
      </div>
    </div>
  );
}

export function ExportErrorBanner({
  error,
  errorInfo,
  rescuableTags,
  copySupported,
  hasShareFile,
  onKeepRenderedTags,
  onRetry,
  onDismiss,
}: {
  error: { message: string; action: ErrorAction } | null;
  errorInfo: ExportErrorInfo;
  rescuableTags: number;
  copySupported: boolean;
  hasShareFile: boolean;
  onKeepRenderedTags: () => void;
  onRetry: (action: ErrorAction) => void;
  onDismiss: () => void;
}) {
  return (
    <div className="export-error" role="alert">
      <CircleAlertIcon size={18} aria-hidden="true" className="export-error__icon" />
      <div className="export-error__body">
        <strong>{errorInfo.title}</strong>
        <span>
          {errorInfo.detail} {errorInfo.hint}
        </span>
      </div>
      <div className="export-error__actions">
        {error?.action === 'download' && rescuableTags > 0 ? (
          <button
            tabIndex={0}
            type="button"
            className="button button--small"
            onClick={onKeepRenderedTags}
          >
            <DownloadIcon size={13} aria-hidden="true" /> Keep the {rescuableTags} that worked
          </button>
        ) : null}
        {error?.action === 'download' ||
        error?.action === 'print' ||
        (error?.action === 'copy' && copySupported) ||
        (error?.action === 'share' && hasShareFile) ? (
          <button
            tabIndex={0}
            type="button"
            className="button button--small"
            onClick={() => error && onRetry(error.action)}
          >
            <RotateCcwIcon size={13} aria-hidden="true" /> Try again
          </button>
        ) : null}
        <button
          type="button"
          className="export-icon-button"
          aria-label="Dismiss error"
          tabIndex={0}
          {...tooltipProps('Dismiss')}
          onClick={onDismiss}
        >
          <XIcon size={14} aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}

export function ExportDialogFooter({
  phase,
  actionNote,
  succeeded,
  busy,
  canExport,
  format,
  sheetBlocked,
  copySupported,
  copying,
  actionLabel,
  doneButtonRef,
  onExportAnother,
  onClose,
  onStopWork,
  onRunPrint,
  onRunCopy,
  onRunExport,
}: {
  phase: Phase;
  actionNote: ActionNote | null;
  succeeded: SucceededPhase | null;
  busy: boolean;
  canExport: boolean;
  format: ExportFormat;
  sheetBlocked: string | null;
  copySupported: boolean;
  copying: boolean;
  actionLabel: string;
  doneButtonRef: RefObject<HTMLButtonElement | null>;
  onExportAnother: () => void;
  onClose: () => void;
  onStopWork: () => void;
  onRunPrint: () => void;
  onRunCopy: () => void;
  onRunExport: () => void;
}) {
  return (
    <div className="dialog__footer export-dialog__footer">
      <div className="export-status">
        {phase.kind === 'working' ? (
          <>
            <div
              className={`export-progress${phase.total > 0 ? '' : ' is-indeterminate'}`}
              role="progressbar"
              aria-label={phase.label}
              aria-valuemin={0}
              aria-valuemax={phase.total > 0 ? phase.total : undefined}
              aria-valuenow={phase.total > 0 ? phase.done : undefined}
            >
              <span
                style={
                  phase.total > 0
                    ? { transform: `scaleX(${phase.done / Math.max(1, phase.total)})` }
                    : undefined
                }
              />
            </div>
            <span className="export-status__text" aria-live="polite">
              {phase.label}
            </span>
          </>
        ) : actionNote ? (
          <ActionNoteStatus note={actionNote} />
        ) : phase.kind === 'idle' ? (
          <span className="export-status__hint">
            <kbd>{MOD_KEY}</kbd>
            <kbd>↵</kbd> to export
          </span>
        ) : null}
      </div>

      {succeeded ? (
        <>
          <button tabIndex={0} type="button" className="button" onClick={onExportAnother}>
            Export another
          </button>
          <button
            tabIndex={0}
            ref={doneButtonRef}
            type="button"
            className="button button--primary"
            onClick={onClose}
          >
            Done
          </button>
        </>
      ) : (
        <>
          <button
            tabIndex={0}
            type="button"
            className="button"
            onClick={busy ? onStopWork : onClose}
          >
            {busy ? 'Stop' : 'Cancel'}
          </button>
          {PRINTABLE_FORMATS.has(format) ? (
            <button
              type="button"
              className="button"
              disabled={busy || !canExport}
              onClick={onRunPrint}
              tabIndex={busy || !canExport ? -1 : 0}
              {...(sheetBlocked ? tooltipProps(sheetBlocked) : {})}
            >
              {phase.kind === 'working' && phase.action === 'print' ? (
                <>
                  <Loader2Icon size={15} className="export-spin" aria-hidden="true" />
                  Preparing…
                </>
              ) : (
                <>
                  <PrinterIcon size={15} aria-hidden="true" /> Print
                </>
              )}
            </button>
          ) : null}
          {copySupported ? (
            <button
              tabIndex={busy || !canExport || copying ? -1 : 0}
              type="button"
              className="button"
              disabled={busy || !canExport || copying}
              aria-busy={copying || undefined}
              title="Copy a PNG at these settings, ready to paste"
              onClick={onRunCopy}
            >
              {copying ? (
                <Loader2Icon size={15} className="export-spin" aria-hidden="true" />
              ) : (
                <ClipboardCopyIcon size={15} aria-hidden="true" />
              )}
              Copy image
            </button>
          ) : null}
          <button
            type="button"
            className="button button--primary"
            disabled={busy || !canExport}
            onClick={onRunExport}
            tabIndex={busy || !canExport ? -1 : 0}
            {...(sheetBlocked
              ? tooltipProps(sheetBlocked)
              : tooltipProps(actionLabel, 'mod+enter'))}
          >
            {phase.kind === 'working' && phase.action === 'download' ? (
              <>
                <Loader2Icon size={15} className="export-spin" aria-hidden="true" />
                {phase.total > 0 ? `${phase.done} of ${phase.total}` : 'Exporting…'}
              </>
            ) : (
              <>
                <DownloadIcon size={15} aria-hidden="true" />
                {actionLabel}
              </>
            )}
          </button>
        </>
      )}
    </div>
  );
}
