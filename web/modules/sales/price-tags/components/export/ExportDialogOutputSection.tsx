import type { KeyboardEvent as ReactKeyboardEvent, MutableRefObject } from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import type { ResolvedLabel, SheetConfig } from '../../lib/types';
import type { LabelPrintSetup, resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import type { RasterFormat } from '../../lib/rasterFormat';
import type { SheetItem } from '../../lib/sheetItems';
import { SheetNoticeList } from '../sheet/SheetPreview';
import { tooltipProps } from '../app/useTooltip';
import { FORMAT_GROUPS, FORMATS, formatExt, type ExportFormat } from './exportDialogModel';
import type { ExportPrefs } from './exportPrefs';
import type { computeExportDialogMetrics } from './exportDialogMetrics';
import { ExportStagePreview } from './ExportDialogViews';

type Metrics = ReturnType<typeof computeExportDialogMetrics>;

interface ExportDialogFormatRailProps {
  format: ExportFormat;
  raster: RasterFormat;
  busy: boolean;
  formatRefs: MutableRefObject<Map<ExportFormat, HTMLButtonElement>>;
  activeRadioRef: MutableRefObject<HTMLButtonElement | null>;
  onRailKey: (event: ReactKeyboardEvent<HTMLDivElement>) => void;
  onChooseFormat: (format: ExportFormat) => void;
}

/** Left-hand format selector rail for the Export dialog. */
export function ExportDialogFormatRail({
  format,
  raster,
  busy,
  formatRefs,
  activeRadioRef,
  onRailKey,
  onChooseFormat,
}: ExportDialogFormatRailProps) {
  return (
    <div className="export-rail" role="radiogroup" aria-label="Export format" onKeyDown={onRailKey}>
      {FORMAT_GROUPS.map((group) => (
        <div key={group.id} className="export-rail__group">
          <h3 className="export-rail__title">{group.title}</h3>
          {group.formats.map((id) => {
            const entry = FORMATS[id];
            const Icon = entry.icon;
            const active = format === id;
            return (
              <button
                key={id}
                ref={(node) => {
                  if (!node) return;
                  formatRefs.current.set(id, node);
                  if (active) activeRadioRef.current = node;
                }}
                type="button"
                role="radio"
                aria-checked={active}
                tabIndex={active ? 0 : -1}
                disabled={busy}
                className={`export-format${active ? ' is-active' : ''}`}
                onClick={() => onChooseFormat(id)}
              >
                <span className="export-format__icon" aria-hidden="true">
                  <Icon size={16} />
                </span>
                <span className="export-format__text">
                  <span className="export-format__title">
                    {entry.title}
                    <span className="export-format__ext">{formatExt(id, raster)}</span>
                  </span>
                  <span className="export-format__desc">{entry.description}</span>
                </span>
              </button>
            );
          })}
        </div>
      ))}
    </div>
  );
}

interface ExportDialogOutputSectionProps {
  format: ExportFormat;
  metrics: Metrics;
  items: readonly SheetItem[];
  sheet: SheetConfig;
  stageRef: (node: HTMLDivElement | null) => void;
  stageBox: { width: number; height: number };
  artBox: { width: number; height: number };
  resolveItem: (item: SheetItem) => ResolvedLabel;
  pickStartSlot: (slot: number) => void;
  stopChoosingStart: () => void;
  labelPrinter: ReturnType<typeof resolveLabelPrinter>;
  labelSetup: LabelPrintSetup;
  usesActiveDesign: boolean;
  activeResolved: ResolvedLabel | null;
  imageTransparent: boolean;
  zipNames: readonly string[];
  projectName: string;
  designCount: number;
  productCount: number;
  projectThumbs: readonly { id: string; resolved: ResolvedLabel }[];
  setPreviewPage: (page: number) => void;
  setChoosingStart: (value: boolean) => void;
  updatePrefs: (patch: Partial<ExportPrefs>) => void;
  updateLabelSetup: (patch: Partial<LabelPrintSetup>) => void;
  applyPatch: (patch: Partial<SheetConfig>) => void;
}

/** Center preview stage, pager, output specification list, and preflight notices. */
export function ExportDialogOutputSection({
  format,
  metrics,
  items,
  sheet,
  stageRef,
  stageBox,
  artBox,
  resolveItem,
  pickStartSlot,
  stopChoosingStart,
  labelPrinter,
  labelSetup,
  usesActiveDesign,
  activeResolved,
  imageTransparent,
  zipNames,
  projectName,
  designCount,
  productCount,
  projectThumbs,
  setPreviewPage,
  setChoosingStart,
  updatePrefs,
  updateLabelSetup,
  applyPatch,
}: ExportDialogOutputSectionProps) {
  return (
    <section className="export-output" aria-label="Preview">
      <div className="export-stage">
        <div ref={stageRef} className="export-stage__canvas">
          <ExportStagePreview
            format={format}
            plan={metrics.plan}
            items={items}
            sheet={sheet}
            safePreviewPage={metrics.safePreviewPage}
            stageBox={stageBox}
            artBox={artBox}
            resolveItem={resolveItem}
            pickingStart={metrics.pickingStart}
            pickStartSlot={pickStartSlot}
            stopChoosingStart={stopChoosingStart}
            labelPrinter={labelPrinter}
            labelSetup={labelSetup}
            usesActiveDesign={usesActiveDesign}
            activeResolved={activeResolved}
            imageTransparent={imageTransparent}
            digitalFit={metrics.digitalFit}
            pixelSize={metrics.pixelSize}
            zipNames={zipNames}
            projectName={projectName}
            designCount={designCount}
            productCount={productCount}
            projectThumbs={projectThumbs}
          />
        </div>
        <div className="export-stage__bar">
          <span
            className="export-stage__caption"
            dir="auto"
            title={metrics.stageCaption || undefined}
          >
            {metrics.stageCaption}
          </span>
          {metrics.pageCount > 1 ? (
            <div
              className="export-stage__pager"
              role="group"
              aria-label={`Preview ${metrics.pagerNoun}s`}
            >
              <button
                type="button"
                className="export-icon-button"
                aria-label={`Previous ${metrics.pagerNoun}`}
                tabIndex={0}
                {...tooltipProps(`Previous ${metrics.pagerNoun}`)}
                disabled={metrics.safePreviewPage === 0}
                onClick={() => setPreviewPage(metrics.safePreviewPage - 1)}
              >
                <ChevronLeftIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
              </button>
              <span aria-live="polite">
                {`${metrics.pagerNoun === 'label' ? 'Label' : 'Page'} ${metrics.safePreviewPage + 1} of ${metrics.pageCount}`}
              </span>
              <button
                type="button"
                className="export-icon-button"
                aria-label={`Next ${metrics.pagerNoun}`}
                tabIndex={0}
                {...tooltipProps(`Next ${metrics.pagerNoun}`)}
                disabled={metrics.safePreviewPage >= metrics.pageCount - 1}
                onClick={() => {
                  setChoosingStart(false);
                  setPreviewPage(metrics.safePreviewPage + 1);
                }}
              >
                <ChevronRightIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
              </button>
            </div>
          ) : null}
        </div>
      </div>

      <dl className="export-spec">
        {metrics.specRows.map((row) => (
          <div key={row.label} className="export-spec__row">
            <dt>{row.label}</dt>
            <dd>{row.value}</dd>
          </div>
        ))}
        <div className="export-spec__row export-spec__row--file">
          <dt>File name</dt>
          <dd dir="auto" title={metrics.previewFileName}>
            {metrics.previewFileName}
          </dd>
        </div>
      </dl>

      {metrics.sizeNotices.length > 0 ? (
        <SheetNoticeList
          notices={metrics.sizeNotices}
          onApply={updatePrefs}
          className="export-notices"
        />
      ) : null}
      {format === 'roll' ? (
        <SheetNoticeList
          notices={metrics.labelNotices}
          onApply={updateLabelSetup}
          className="export-notices"
        />
      ) : (
        <SheetNoticeList
          notices={metrics.notices}
          onApply={applyPatch}
          className="export-notices"
        />
      )}
    </section>
  );
}
