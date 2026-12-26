import type { CSSProperties, ReactNode } from 'react';
import { FileJsonIcon } from 'lucide-react';
import type { ResolvedLabel, SheetConfig } from '../../lib/types';
import { pixelSizeFor } from '../../catalog/digitalSizes';
import { placeLabel } from '../../lib/labelPrinterLayout';
import type { LabelPrintSetup, resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import type { SheetItem } from '../../lib/sheetItems';
import type { planSheet } from '../../lib/sheetMath';
import { MM_TO_PX } from '../../lib/units';
import { SheetPage } from '../sheet/SheetPreview';
import { fitZoom, formatMm, plural } from '../sheet/sheetPreviewModel';
import { DimensionFrame, FittedLabel, StageEmpty } from './exportControls';
import { LabelPrinterStage } from './LabelPrinterPanel';
import { PROJECT_THUMB_BOX, ZIP_THUMB_BOX, type ExportFormat } from './exportDialogModel';
import { DIALOG_CELL_CAP, withoutBackground } from './ExportDialogHelpers';

type SheetPlanResult = ReturnType<typeof planSheet>;
type LabelPrinterResolved = ReturnType<typeof resolveLabelPrinter>;
type DigitalFitResult = ReturnType<typeof pixelSizeFor>;

export interface ExportStagePreviewProps {
  format: ExportFormat;
  plan: SheetPlanResult | null;
  items: readonly SheetItem[];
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
        <FileJsonIcon size={22} />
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
