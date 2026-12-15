import type { CSSProperties, ReactNode, RefObject } from 'react';
import {
  Check,
  CircleAlert,
  ClipboardCopy,
  Download,
  FileJson,
  FileText,
  Loader2,
  MousePointerClick,
  Printer,
  RotateCcw,
  Share2,
  X,
} from 'lucide-react';
import type { PageSizeId, ResolvedLabel, SheetConfig } from '../../types';
import { pixelSizeFor } from '../../catalog/digitalSizes';
import { getSheetPreset, SHEET_PRESETS } from '../../catalog/sheetPresets';
import { downloadBlob } from '../../lib/download';
import { placeLabel } from '../../lib/labelPrinterLayout';
import type { LabelPrintSetup } from '../../lib/labelPrinterSetup';
import type { resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import type { collectSheetItems, SheetItem } from '../../lib/sheetItems';
import type { planSheet } from '../../lib/sheetMath';
import { PRINT_OFFSET_LIMIT_MM } from '../../lib/sheetMath';
import { MM_TO_PX, PAGE_SIZES, PAGE_SIZE_OPTIONS } from '../../lib/units';
import { AlignmentTestButton } from '../sheet/AlignmentTestButton';
import { DraftNumberInput } from '../sheet/DraftNumberInput';
import { SheetPage } from '../sheet/SheetPreview';
import { fitZoom, formatMm, plural, SHEET_SPACING_FIELD } from '../sheet/sheetPreviewModel';
import { tooltipProps } from '../app/useTooltip';
import {
  DimensionFrame,
  FittedLabel,
  Section,
  Segment,
  StageEmpty,
  SwitchField,
} from './exportControls';
import { LabelPrinterStage } from './LabelPrinterPanel';
import {
  describeExportError,
  formatBytes,
  PRINTABLE_FORMATS,
  PROJECT_THUMB_BOX,
  ZIP_THUMB_BOX,
  type ErrorAction,
  type ExportFormat,
} from './exportDialogModel';
import { printDialogHint } from './labelPrinterModel';
import {
  ActionNoteStatus,
  DIALOG_CELL_CAP,
  MOD_KEY,
  withoutBackground,
  type ActionNote,
  type Phase,
  type SucceededPhase,
} from './ExportDialogHelpers';

const MARGIN_ROWS = [
  ['top', 'bottom'],
  ['left', 'right'],
] as const;

type SheetItemsResult = NonNullable<ReturnType<typeof collectSheetItems>>;
type SheetPlanResult = ReturnType<typeof planSheet>;
type SheetPresetValue = ReturnType<typeof getSheetPreset>;
type LabelPrinterResolved = ReturnType<typeof resolveLabelPrinter>;
type DigitalFitResult = ReturnType<typeof pixelSizeFor>;
type ExportErrorInfo = ReturnType<typeof describeExportError>;

export interface ExportStagePreviewProps {
  format: ExportFormat;
  plan: SheetPlanResult | null;
  items: SheetItem[];
  sheet: SheetConfig;
  safePreviewPage: number;
  stageBox: { width: number; height: number };
  artBox: { width: number; height: number };
  resolveItem: (item: SheetItem) => ResolvedLabel;
  pickingStart: boolean;
  pickStartSlot: (slot: number) => void;
  stopChoosingStart: () => void;
  labelPrinter: LabelPrinterResolved;
  labelSetup: LabelPrintSetup;
  usesActiveDesign: boolean;
  activeResolved: ResolvedLabel | null;
  imageTransparent: boolean;
  digitalFit: DigitalFitResult | null;
  pixelSize: { width: number; height: number } | null;
  zipNames: readonly string[];
  projectName: string;
  designCount: number;
  productCount: number;
  projectThumbs: readonly { id: string; resolved: ResolvedLabel }[];
}

export function ExportStagePreview({
  format,
  plan,
  items,
  sheet,
  safePreviewPage,
  stageBox,
  artBox,
  resolveItem,
  pickingStart,
  pickStartSlot,
  stopChoosingStart,
  labelPrinter,
  labelSetup,
  usesActiveDesign,
  activeResolved,
  imageTransparent,
  digitalFit,
  pixelSize,
  zipNames,
  projectName,
  designCount,
  productCount,
  projectThumbs,
}: ExportStagePreviewProps): ReactNode {
  if (format === 'sheet') {
    if (!plan || items.length === 0)
      return (
        <StageEmpty
          title="No designs to print"
          body="Add a design to the canvas, or pick different designs under “Which designs”."
        />
      );
    const zoom = fitZoom(
      plan.grid.pageWidthMm * MM_TO_PX,
      plan.grid.pageHeightMm * MM_TO_PX,
      stageBox.width,
      stageBox.height,
      1.25,
      0,
    );
    return (
      <SheetPage
        plan={plan}
        sheet={sheet}
        items={items}
        page={safePreviewPage}
        zoom={zoom}
        resolveItem={resolveItem}
        cellCap={DIALOG_CELL_CAP}
        showCodeErrors={false}
        onPickSlot={pickingStart ? pickStartSlot : undefined}
        onCancelPick={stopChoosingStart}
      />
    );
  }

  if (format === 'roll') {
    const item = items[safePreviewPage];
    if (!item)
      return (
        <StageEmpty
          title="No labels to print"
          body="Add a design to the canvas, or pick different designs under “Which designs”."
        />
      );
    const resolved = resolveItem(item);
    return (
      <LabelPrinterStage
        label={resolved}
        placement={placeLabel(labelPrinter.stock, resolved, labelSetup)}
        stock={labelPrinter.stock}
        width={artBox.width}
        height={artBox.height}
      />
    );
  }

  if (format === 'tags') {
    const item = items[safePreviewPage];
    if (!item)
      return (
        <StageEmpty
          title="No designs to export"
          body="Add a design to the canvas, or pick different designs under “Which designs”."
        />
      );
    const resolved = resolveItem(item);
    return (
      <DimensionFrame
        widthLabel={`${formatMm(resolved.widthMm)} mm`}
        heightLabel={`${formatMm(resolved.heightMm)} mm`}
      >
        <div className="export-art export-art--paper">
          <FittedLabel resolved={resolved} width={artBox.width} height={artBox.height} />
        </div>
      </DimensionFrame>
    );
  }

  if (usesActiveDesign) {
    if (!activeResolved)
      return <StageEmpty title="No design to export" body="Add a design to the canvas first." />;
    const shown = imageTransparent ? withoutBackground(activeResolved) : activeResolved;
    if (format === 'social' && digitalFit) {
      const frame = fitZoom(
        digitalFit.widthPx,
        digitalFit.heightPx,
        artBox.width,
        artBox.height,
        1,
        0,
      );
      const frameStyle: CSSProperties = {
        width: Math.max(1, digitalFit.widthPx * frame),
        height: Math.max(1, digitalFit.heightPx * frame),
      };
      return (
        <DimensionFrame
          widthLabel={`${digitalFit.widthPx} px`}
          heightLabel={`${digitalFit.heightPx} px`}
        >
          <div
            className={`export-social${imageTransparent ? ' is-transparent' : ''}`}
            style={frameStyle}
          >
            <FittedLabel
              key={imageTransparent ? 'clear' : 'filled'}
              resolved={shown}
              width={digitalFit.drawWidthPx * frame}
              height={digitalFit.drawHeightPx * frame}
              max={8}
            />
          </div>
        </DimensionFrame>
      );
    }
    return (
      <DimensionFrame
        widthLabel={
          format === 'png' && pixelSize
            ? `${pixelSize.width} px`
            : `${formatMm(activeResolved.widthMm)} mm`
        }
        heightLabel={
          format === 'png' && pixelSize
            ? `${pixelSize.height} px`
            : `${formatMm(activeResolved.heightMm)} mm`
        }
      >
        <div
          className={`export-art${imageTransparent && format === 'png' ? ' is-transparent' : ''}`}
        >
          <FittedLabel
            key={imageTransparent && format === 'png' ? 'clear' : 'filled'}
            resolved={format === 'png' ? shown : activeResolved}
            width={artBox.width}
            height={artBox.height}
          />
        </div>
      </DimensionFrame>
    );
  }

  if (format === 'zip') {
    if (items.length === 0)
      return (
        <StageEmpty
          title="No designs to export"
          body="Add a design to the canvas, or pick different designs under “Which designs”."
        />
      );
    const more = items.length - zipNames.length;
    return (
      <ul className="export-files" aria-label="Files in the archive">
        {zipNames.map((name, index) => (
          <li key={name} className="export-file">
            <div className="export-file__thumb">
              <FittedLabel resolved={resolveItem(items[index]!)} {...ZIP_THUMB_BOX} />
            </div>
            <span className="export-file__name" dir="auto" title={name}>
              {name}
            </span>
          </li>
        ))}
        {more > 0 ? (
          <li className="export-file export-file--more">
            <div className="export-file__thumb">
              <strong>+{more}</strong>
            </div>
            <span className="export-file__name">more {more === 1 ? 'file' : 'files'}</span>
          </li>
        ) : null}
      </ul>
    );
  }

  return (
    <div className="export-project">
      <span className="export-project__icon" aria-hidden="true">
        <FileJson size={22} />
      </span>
      <strong className="export-project__name" dir="auto">
        {projectName}
      </strong>
      <span className="export-project__meta">
        {plural(designCount, 'design', 'designs')} · {plural(productCount, 'product', 'products')} ·
        sheet setup
      </span>
      {projectThumbs.length > 0 ? (
        <ul className="export-project__thumbs" aria-hidden="true">
          {projectThumbs.map((thumb) => (
            <li key={thumb.id}>
              <FittedLabel resolved={thumb.resolved} {...PROJECT_THUMB_BOX} />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

export interface ExportSheetOptionsProps {
  scopeFields: ReactNode;
  copiesField: ReactNode;
  sheet: SheetConfig;
  orientation: SheetConfig['orientation'];
  preset: SheetPresetValue;
  pagePresets: readonly (typeof SHEET_PRESETS)[number][];
  plan: SheetPlanResult | null;
  pickingStart: boolean;
  canPickStart: boolean;
  pickBlockedReason: string | null;
  pickToggleRef: RefObject<HTMLButtonElement | null>;
  printOffset: { x: number; y: number };
  sheetItems: SheetItemsResult | null;
  setSheet: (patch: Partial<SheetConfig>) => void;
  choosePageSize: (id: PageSizeId) => void;
  choosePreset: (id: string) => void;
  setChoosingStart: (choosing: boolean) => void;
  setPreviewPage: (page: number) => void;
}

export function ExportSheetOptions({
  scopeFields,
  copiesField,
  sheet,
  orientation,
  preset,
  pagePresets,
  plan,
  pickingStart,
  canPickStart,
  pickBlockedReason,
  pickToggleRef,
  printOffset,
  sheetItems,
  setSheet,
  choosePageSize,
  choosePreset,
  setChoosingStart,
  setPreviewPage,
}: ExportSheetOptionsProps) {
  return (
    <>
      <Section title="Designs">
        {scopeFields}
        {copiesField}
      </Section>
      <Section title="Paper">
        <div className="field-row">
          <label className="field">
            <span>Page size</span>
            <select
              value={sheet.pageSizeId}
              onChange={(event) => choosePageSize(event.target.value as PageSizeId)}
            >
              {PAGE_SIZE_OPTIONS.map((id) => (
                <option key={id} value={id}>
                  {PAGE_SIZES[id].name}
                </option>
              ))}
            </select>
          </label>
          <div className="field">
            <span>Orientation</span>
            <Segment
              label="Orientation"
              value={orientation}
              options={[
                { value: 'portrait', label: 'Portrait' },
                { value: 'landscape', label: 'Landscape' },
              ]}
              onChange={(next) => setSheet({ orientation: next })}
              disabled={preset !== null}
              title={preset ? 'Presets fix the page orientation' : undefined}
            />
          </div>
        </div>
        {sheet.pageSizeId === 'CUSTOM' ? (
          <div className="field-row">
            <label className="field">
              <span>Page width (mm)</span>
              <DraftNumberInput
                min={10}
                max={2000}
                step={1}
                value={sheet.customPageWidthMm ?? 210}
                onCommit={(next) => setSheet({ customPageWidthMm: next })}
              />
            </label>
            <label className="field">
              <span>Page height (mm)</span>
              <DraftNumberInput
                min={10}
                max={2000}
                step={1}
                value={sheet.customPageHeightMm ?? 297}
                onCommit={(next) => setSheet({ customPageHeightMm: next })}
              />
            </label>
          </div>
        ) : null}
        <label className="field">
          <span>Label sheet</span>
          <select
            value={sheet.presetId ?? ''}
            onChange={(event) => choosePreset(event.target.value)}
          >
            <option value="">Auto grid (fit to page)</option>
            {pagePresets.map((entry) => (
              <option key={entry.id} value={entry.id}>
                {entry.name}
              </option>
            ))}
          </select>
        </label>
        {preset ? <p className="export-note">{preset.description}</p> : null}
      </Section>
      <Section title="Layout">
        {sheet.presetId === null
          ? MARGIN_ROWS.map((row) => (
              <div className="field-row" key={row.join('-')}>
                {row.map((side) => (
                  <label className="field" key={side}>
                    <span>Margin {side} (mm)</span>
                    <DraftNumberInput
                      {...SHEET_SPACING_FIELD}
                      value={sheet.marginMm[side]}
                      onCommit={(next) =>
                        setSheet({
                          marginMm: { ...sheet.marginMm, [side]: next },
                        })
                      }
                    />
                  </label>
                ))}
              </div>
            ))
          : null}
        <div className="field-row">
          <label className="field" title={preset ? 'Presets fix the grid spacing' : undefined}>
            <span>Gutter X (mm)</span>
            <DraftNumberInput
              {...SHEET_SPACING_FIELD}
              value={preset ? preset.gutterXMm : sheet.gutterMm.x}
              disabled={preset !== null}
              onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, x: next } })}
            />
          </label>
          <label className="field" title={preset ? 'Presets fix the grid spacing' : undefined}>
            <span>Gutter Y (mm)</span>
            <DraftNumberInput
              {...SHEET_SPACING_FIELD}
              value={preset ? preset.gutterYMm : sheet.gutterMm.y}
              disabled={preset !== null}
              onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, y: next } })}
            />
          </label>
        </div>
        <SwitchField
          label="Centre the grid on the page"
          hint="Equal white space on every side"
          checked={preset ? false : sheet.centerOnPage}
          disabled={preset !== null}
          title={preset ? 'Presets fix where the grid sits on the page' : undefined}
          onChange={(next) => setSheet({ centerOnPage: next })}
        />
      </Section>
      <Section title="Label sheet alignment">
        <label className="field">
          <span>Start at label</span>
          <DraftNumberInput
            min={1}
            max={Math.max(1, plan?.grid.perPage ?? 1)}
            integer
            step={1}
            value={(plan?.startSlot ?? 0) + 1}
            onCommit={(next) => setSheet({ startSlot: next - 1 })}
          />
        </label>
        <div className="export-alignment">
          <button
            ref={pickToggleRef}
            type="button"
            className="button button--small"
            aria-pressed={pickingStart}
            disabled={!canPickStart}
            title={pickBlockedReason ?? undefined}
            onClick={() => {
              if (pickingStart) {
                setChoosingStart(false);
                return;
              }
              setPreviewPage(0);
              setChoosingStart(true);
            }}
          >
            <MousePointerClick size={14} aria-hidden="true" />
            Choose on the preview
          </button>
        </div>
        <p className="export-note">For a partly used sheet: the labels before it stay blank.</p>
        <div className="field-row">
          <label className="field">
            <span>Nudge right (mm)</span>
            <DraftNumberInput
              min={-PRINT_OFFSET_LIMIT_MM}
              max={PRINT_OFFSET_LIMIT_MM}
              step={0.5}
              value={printOffset.x}
              onCommit={(next) => setSheet({ printOffsetMm: { ...printOffset, x: next } })}
            />
          </label>
          <label className="field">
            <span>Nudge down (mm)</span>
            <DraftNumberInput
              min={-PRINT_OFFSET_LIMIT_MM}
              max={PRINT_OFFSET_LIMIT_MM}
              step={0.5}
              value={printOffset.y}
              onCommit={(next) => setSheet({ printOffsetMm: { ...printOffset, y: next } })}
            />
          </label>
        </div>
        <p className="export-note">
          Moves everything on the page to correct a printer that prints off-centre. Negative values
          move left or up.
        </p>
        {sheetItems ? (
          <div className="export-alignment">
            <AlignmentTestButton
              sheet={sheet}
              labelWidthMm={sheetItems.labelWidthMm}
              labelHeightMm={sheetItems.labelHeightMm}
              preset={preset}
              label="Download alignment test page"
              statusClassName="export-alignment__status"
              doneText="Downloaded. Print it at 100% and hold it against a label sheet."
            />
          </div>
        ) : null}
      </Section>
      <Section title="Print marks">
        <SwitchField
          label="Crop marks"
          hint="Corner ticks to trim each design by hand"
          checked={sheet.cropMarks}
          onChange={(next) => setSheet({ cropMarks: next })}
        />
        {sheet.cropMarks ? (
          <label className="field export-field--indent">
            <span>Bleed (mm)</span>
            <DraftNumberInput
              min={0}
              max={20}
              step={0.5}
              value={sheet.bleedMm}
              onCommit={(next) => setSheet({ bleedMm: next })}
            />
          </label>
        ) : null}
        <SwitchField
          label="Cut lines between designs"
          hint="Full-length guides for a paper trimmer"
          checked={sheet.cutLines}
          onChange={(next) => setSheet({ cutLines: next })}
        />
      </Section>
    </>
  );
}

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
  const SuccessIcon = succeeded.action === 'print' ? Printer : Check;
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
          <FileText size={15} aria-hidden="true" />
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
              type="button"
              className="button button--small"
              onClick={() => succeeded.blob && downloadBlob(succeeded.blob, succeeded.fileName)}
            >
              <Download size={14} aria-hidden="true" />
              {succeeded.action === 'print' ? 'Download the PDF instead' : 'Download again'}
            </button>
          ) : null}
          {copySupported && succeeded.action === 'download' ? (
            <button
              type="button"
              className="button button--small"
              disabled={copying}
              aria-busy={copying || undefined}
              title="Put this image on the clipboard as a PNG"
              onClick={onCopy}
            >
              {copying ? (
                <Loader2 size={14} className="export-spin" aria-hidden="true" />
              ) : (
                <ClipboardCopy size={14} aria-hidden="true" />
              )}
              Copy image
            </button>
          ) : null}
          {succeeded.shareFile ? (
            <button
              type="button"
              className="button button--small"
              title="Send the file to another app"
              onClick={onShare}
            >
              <Share2 size={14} aria-hidden="true" />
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
      <CircleAlert size={18} aria-hidden="true" className="export-error__icon" />
      <div className="export-error__body">
        <strong>{errorInfo.title}</strong>
        <span>
          {errorInfo.detail} {errorInfo.hint}
        </span>
      </div>
      <div className="export-error__actions">
        {error?.action === 'download' && rescuableTags > 0 ? (
          <button type="button" className="button button--small" onClick={onKeepRenderedTags}>
            <Download size={13} aria-hidden="true" /> Keep the {rescuableTags} that worked
          </button>
        ) : null}
        {error?.action === 'download' ||
        error?.action === 'print' ||
        (error?.action === 'copy' && copySupported) ||
        (error?.action === 'share' && hasShareFile) ? (
          <button
            type="button"
            className="button button--small"
            onClick={() => error && onRetry(error.action)}
          >
            <RotateCcw size={13} aria-hidden="true" /> Try again
          </button>
        ) : null}
        <button
          type="button"
          className="export-icon-button"
          aria-label="Dismiss error"
          {...tooltipProps('Dismiss')}
          onClick={onDismiss}
        >
          <X size={14} aria-hidden="true" />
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
          <button type="button" className="button" onClick={onExportAnother}>
            Export another
          </button>
          <button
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
          <button type="button" className="button" onClick={busy ? onStopWork : onClose}>
            {busy ? 'Stop' : 'Cancel'}
          </button>
          {PRINTABLE_FORMATS.has(format) ? (
            <button
              type="button"
              className="button"
              disabled={busy || !canExport}
              onClick={onRunPrint}
              {...(sheetBlocked ? tooltipProps(sheetBlocked) : {})}
            >
              {phase.kind === 'working' && phase.action === 'print' ? (
                <>
                  <Loader2 size={15} className="export-spin" aria-hidden="true" />
                  Preparing…
                </>
              ) : (
                <>
                  <Printer size={15} aria-hidden="true" /> Print
                </>
              )}
            </button>
          ) : null}
          {copySupported ? (
            <button
              type="button"
              className="button"
              disabled={busy || !canExport || copying}
              aria-busy={copying || undefined}
              title="Copy a PNG at these settings, ready to paste"
              onClick={onRunCopy}
            >
              {copying ? (
                <Loader2 size={15} className="export-spin" aria-hidden="true" />
              ) : (
                <ClipboardCopy size={15} aria-hidden="true" />
              )}
              Copy image
            </button>
          ) : null}
          <button
            type="button"
            className="button button--primary"
            disabled={busy || !canExport}
            onClick={onRunExport}
            {...(sheetBlocked
              ? tooltipProps(sheetBlocked)
              : tooltipProps(actionLabel, 'mod+enter'))}
          >
            {phase.kind === 'working' && phase.action === 'download' ? (
              <>
                <Loader2 size={15} className="export-spin" aria-hidden="true" />
                {phase.total > 0 ? `${phase.done} of ${phase.total}` : 'Exporting…'}
              </>
            ) : (
              <>
                <Download size={15} aria-hidden="true" />
                {actionLabel}
              </>
            )}
          </button>
        </>
      )}
    </div>
  );
}
