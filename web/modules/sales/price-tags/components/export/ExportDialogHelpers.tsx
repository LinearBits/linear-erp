import type { JSX } from 'react';
import { CheckIcon, CircleAlertIcon, Loader2Icon } from 'lucide-react';
import type {
  LabelData,
  LabelNodeShape,
  Product,
  ProjectSettings,
  ResolvedLabel,
} from '../../lib/types';
import { isRuleHidden } from '../../lib/visibility';
import {
  MAX_RASTER_QUALITY,
  MIN_RASTER_QUALITY,
  RASTER_FORMAT_ORDER,
  formatRasterQuality,
  isLossyRaster,
  rasterLabel,
  type RasterFormat,
} from '../../lib/rasterFormat';
import { canShareFiles, fileFromBlob } from '../../lib/shareExport';
import type { SheetItem } from '../../lib/sheetItems';
import { SliderRow } from '../inspector/controls';
import { detectShortcutPlatform } from '../editor/editorChrome';
import { Segment } from './exportControls';
import type { BusyAction, ExportFormat } from './exportDialogModel';

const RASTER_HINTS: Record<RasterFormat, string> = {
  png: 'Lossless',
  jpeg: 'Smaller',
  webp: 'Smallest',
};
const WEBP_UNSUPPORTED = 'This browser can’t save WebP images';

export const EMPTY_ITEMS: SheetItem[] = [];
export const MOD_KEY = detectShortcutPlatform() === 'mac' ? '⌘' : 'Ctrl';
export const DIALOG_CELL_CAP = 120;
export const ZIP_PREVIEW_CAP = 11;
export const ACTION_NOTE_MS = 4000;

export type ActionNote = 'copying' | 'copied' | 'shared' | 'unsaved';

const ACTION_NOTE_TEXT: Record<ActionNote, string> = {
  copying: 'Copying image…',
  copied: 'Copied as a PNG. Paste it anywhere.',
  shared: 'Shared',
  unsaved: 'Settings couldn’t be saved — browser storage is full or blocked',
};

/** The footer's short-lived status line. */
export function ActionNoteStatus({ note }: { note: ActionNote }): JSX.Element {
  const text = ACTION_NOTE_TEXT[note];
  return (
    <span className="export-status__note" data-note={note} role="status" title={text}>
      {note === 'copying' ? (
        <Loader2Icon size={14} className="export-spin" aria-hidden="true" />
      ) : note === 'unsaved' ? (
        <CircleAlertIcon size={14} aria-hidden="true" />
      ) : (
        <CheckIcon size={14} aria-hidden="true" />
      )}
      <span>{text}</span>
    </span>
  );
}

export type Phase =
  | { kind: 'idle' }
  | {
      kind: 'working';
      action: BusyAction;
      done: number;
      total: number;
      label: string;
    }
  | {
      kind: 'done';
      action: BusyAction;
      format: ExportFormat;
      noun: string;
      fileName: string;
      blob: Blob | null;
      detail: string;
      /** Set only where the browser can hand this file to the share sheet. */
      shareFile: File | null;
      shareTitle: string;
    };

export type SucceededPhase = Extract<Phase, { kind: 'done' }>;

export function shareableFile(blob: Blob, fileName: string): File | null {
  const file = fileFromBlob(blob, fileName);
  return file && canShareFiles([file]) ? file : null;
}

/** The design the dialog starts from: the one being edited, else the selection. */
export function pickDefaultNode(
  nodes: readonly LabelNodeShape[],
  editingLabelId: string | null,
): LabelNodeShape | null {
  return (
    nodes.find((node) => node.id === editingLabelId) ??
    nodes.find((node) => node.selected) ??
    nodes[0] ??
    null
  );
}

export function blankImageSlotCount(
  data: LabelData,
  product: Product | null,
  settings: ProjectSettings,
): number {
  return data.elements.filter(
    (element) =>
      element.type === 'image' &&
      element.src === '' &&
      !product?.imageSrc &&
      !element.hidden &&
      !isRuleHidden(element, product, settings),
  ).length;
}

export function withoutBackground(resolved: ResolvedLabel): ResolvedLabel {
  return {
    ...resolved,
    background: {
      ...resolved.background,
      fill: 'transparent',
      gradient: undefined,
    },
  };
}

/** Lets the browser paint the progress readout between heavy renders. */
export function yieldToBrowser(): Promise<void> {
  return new Promise((resolve) => {
    window.setTimeout(resolve, 0);
  });
}

export type ImageFileType = RasterFormat | 'pdf';

/** The PNG / JPEG / WebP choice, with a quality slider for the lossy formats. */
export function ImageFileTypeFields({
  value,
  quality,
  webpSupported,
  includePdf = false,
  label = 'File type',
  showLabel = true,
  onChangeType,
  onChangeQuality,
}: {
  value: ImageFileType;
  quality: number;
  webpSupported: boolean;
  includePdf?: boolean | undefined;
  label?: string | undefined;
  showLabel?: boolean | undefined;
  onChangeType(next: ImageFileType): void;
  onChangeQuality(next: number): void;
}) {
  const options: Array<{
    value: ImageFileType;
    label: string;
    hint: string;
    unavailable?: boolean | undefined;
    title?: string | undefined;
  }> = RASTER_FORMAT_ORDER.map((id) => {
    const unavailable = id === 'webp' && !webpSupported;
    return {
      value: id,
      label: rasterLabel(id),
      hint: RASTER_HINTS[id],
      unavailable,
      title: unavailable ? WEBP_UNSUPPORTED : undefined,
    };
  });
  if (includePdf) options.push({ value: 'pdf', label: 'PDF', hint: 'Trim size' });
  return (
    <>
      <div className="field">
        {showLabel ? <span>{label}</span> : null}
        <Segment label={label} value={value} options={options} onChange={onChangeType} />
      </div>
      {value !== 'pdf' && isLossyRaster(value) ? (
        <div className="export-quality">
          <SliderRow
            label="Quality"
            value={quality}
            min={MIN_RASTER_QUALITY}
            max={MAX_RASTER_QUALITY}
            step={0.01}
            format={formatRasterQuality}
            onChange={onChangeQuality}
          />
          <p className="export-note">
            Lower quality makes a smaller file. Above 85% is hard to tell from the original.
          </p>
        </div>
      ) : null}
      {webpSupported ? null : (
        <p className="export-note">{WEBP_UNSUPPORTED}, so WebP is unavailable here.</p>
      )}
    </>
  );
}
