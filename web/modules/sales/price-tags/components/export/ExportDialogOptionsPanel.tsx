import type { RefObject } from 'react';
import { UploadIcon } from 'lucide-react';
import type { PageSizeId, SheetConfig, SheetPreset, LabelNodeShape } from '../../lib/types';
import { DIGITAL_SIZES } from '../../catalog/digitalSizes';
import type { LabelPrintSetup, resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import type { RasterFormat } from '../../lib/rasterFormat';
import { effectiveSheetScope, type SheetScope } from '../../lib/sheetItems';
import { MAX_PRINT_COPIES, type planSheet, type sheetPrintOffsetMm } from '../../lib/sheetMath';
import { DraftNumberInput } from '../sheet/DraftNumberInput';
import { sheetScopeOptions } from '../sheet/sheetPreviewModel';
import { Section, Segment, SwitchField } from './exportControls';
import type { ExportFormat } from './exportDialogModel';
import { EXPORT_DPI_OPTIONS, type ExportPrefs } from './exportPrefs';
import { ImageFileTypeFields } from './ExportDialogHelpers';
import { ExportSheetOptions } from './ExportDialogViews';
import { LabelPrinterOptions } from './LabelPrinterPanel';

interface ExportDialogOptionsPanelProps {
  format: ExportFormat;
  formatTitle: string;
  busy: boolean;
  nodes: readonly LabelNodeShape[];
  selectedCount: number;
  scope: SheetScope;
  effectiveRunId: string | null;
  activeNode: LabelNodeShape | null;
  sheet: SheetConfig;
  orientation: SheetConfig['orientation'];
  preset: SheetPreset | null;
  pagePresets: readonly SheetPreset[];
  plan: ReturnType<typeof planSheet> | null;
  pickingStart: boolean;
  canPickStart: boolean;
  pickBlockedReason: string | null;
  pickToggleRef: RefObject<HTMLButtonElement | null>;
  printOffset: ReturnType<typeof sheetPrintOffsetMm>;
  sheetItems: Parameters<typeof ExportSheetOptions>[0]['sheetItems'];
  labelSetup: LabelPrintSetup;
  labelPrinter: ReturnType<typeof resolveLabelPrinter>;
  dpi: ExportPrefs['dpi'];
  raster: RasterFormat;
  quality: number;
  imageTransparent: boolean;
  webpSupported: boolean;
  pixelSize: { width: number; height: number } | null;
  digitalSize: (typeof DIGITAL_SIZES)[number];
  zipItemFormat: ExportPrefs['zipItemFormat'];
  importInputRef: RefObject<HTMLInputElement | null>;
  setScope: (scope: SheetScope) => void;
  setPreviewPage: (page: number) => void;
  setRunBaseId: (id: string | null) => void;
  setSingleId: (id: string | null) => void;
  setSheet: (patch: Partial<SheetConfig>) => void;
  choosePageSize: (id: PageSizeId) => void;
  choosePreset: (id: string) => void;
  setChoosingStart: (value: boolean | ((current: boolean) => boolean)) => void;
  updateLabelSetup: (patch: Partial<LabelPrintSetup>) => void;
  updatePrefs: (patch: Partial<ExportPrefs>) => void;
  onImportProject: (file: File) => Promise<void>;
}

/** Right-hand configuration panel for the selected export format. */
export function ExportDialogOptionsPanel({
  format,
  formatTitle,
  busy,
  nodes,
  selectedCount,
  scope,
  effectiveRunId,
  activeNode,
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
  labelSetup,
  labelPrinter,
  dpi,
  raster,
  quality,
  imageTransparent,
  webpSupported,
  pixelSize,
  digitalSize,
  zipItemFormat,
  importInputRef,
  setScope,
  setPreviewPage,
  setRunBaseId,
  setSingleId,
  setSheet,
  choosePageSize,
  choosePreset,
  setChoosingStart,
  updateLabelSetup,
  updatePrefs,
  onImportProject,
}: ExportDialogOptionsPanelProps) {
  const scopeFields = (
    <>
      <label className="field">
        <span>Which designs</span>
        <select
          value={effectiveSheetScope(scope, nodes)}
          onChange={(event) => {
            setScope(event.target.value as SheetScope);
            setPreviewPage(0);
          }}
        >
          {sheetScopeOptions(selectedCount).map((option) => (
            <option
              key={option.value}
              value={option.value}
              disabled={option.disabled}
              title={option.title}
            >
              {option.label}
            </option>
          ))}
        </select>
      </label>
      {scope === 'run' && nodes.length > 0 ? (
        <label className="field">
          <span>Base design</span>
          <select
            value={effectiveRunId ?? ''}
            onChange={(event) => setRunBaseId(event.target.value || null)}
          >
            {nodes.map((node) => (
              <option key={node.id} value={node.id}>
                {node.data.name}
              </option>
            ))}
          </select>
        </label>
      ) : null}
    </>
  );

  const copiesField = (
    <label className="field">
      <span>Default copies per product</span>
      <DraftNumberInput
        min={1}
        max={MAX_PRINT_COPIES}
        integer
        step={1}
        value={sheet.copiesPerProduct}
        title="Products with their own print copies use those instead"
        onCommit={(next) => setSheet({ copiesPerProduct: next })}
      />
    </label>
  );

  const designPicker =
    nodes.length > 1 ? (
      <label className="field">
        <span>Design</span>
        <select
          value={activeNode?.id ?? ''}
          onChange={(event) => setSingleId(event.target.value || null)}
        >
          {nodes.map((node) => (
            <option key={node.id} value={node.id}>
              {node.data.name}
            </option>
          ))}
        </select>
      </label>
    ) : null;

  const flattened = raster === 'jpeg';
  const transparentSwitch = (
    <SwitchField
      label="Transparent background"
      hint={
        flattened
          ? 'JPEG has no transparency, so the background is filled white'
          : 'Drops the design’s background fill'
      }
      checked={imageTransparent}
      disabled={flattened}
      title={flattened ? 'Choose PNG or WebP for a transparent background' : undefined}
      onChange={(next) => updatePrefs({ transparent: next })}
    />
  );

  const rasterFields = (
    <ImageFileTypeFields
      value={raster}
      quality={quality}
      webpSupported={webpSupported}
      showLabel={false}
      onChangeType={(next) => {
        if (next !== 'pdf') updatePrefs({ raster: next });
      }}
      onChangeQuality={(next) => updatePrefs({ quality: next })}
    />
  );

  const resolutionField = (
    <div className="field">
      <span>Resolution</span>
      <Segment
        label="Resolution"
        value={dpi}
        options={EXPORT_DPI_OPTIONS}
        onChange={(value) => updatePrefs({ dpi: value })}
      />
    </div>
  );

  const renderOptions = () => {
    switch (format) {
      case 'sheet':
        return (
          <ExportSheetOptions
            scopeFields={scopeFields}
            copiesField={copiesField}
            sheet={sheet}
            orientation={orientation}
            preset={preset}
            pagePresets={pagePresets}
            plan={plan}
            pickingStart={pickingStart}
            canPickStart={canPickStart}
            pickBlockedReason={pickBlockedReason}
            pickToggleRef={pickToggleRef}
            printOffset={printOffset}
            sheetItems={sheetItems}
            setSheet={setSheet}
            choosePageSize={choosePageSize}
            choosePreset={choosePreset}
            setChoosingStart={setChoosingStart}
            setPreviewPage={setPreviewPage}
          />
        );
      case 'roll':
        return (
          <>
            <Section title="Designs">
              {scopeFields}
              {copiesField}
            </Section>
            <LabelPrinterOptions
              setup={labelSetup}
              resolved={labelPrinter}
              onChange={updateLabelSetup}
            />
          </>
        );
      case 'tags':
        return (
          <Section title="Designs">
            {scopeFields}
            {copiesField}
            <p className="export-note">
              Each design gets its own page at its exact trim size — ideal for a print shop. For a
              roll printer, use “Label printer”.
            </p>
          </Section>
        );
      case 'png':
        return (
          <>
            <Section title="Design">
              {designPicker}
              {resolutionField}
              {pixelSize ? (
                <p className="export-readout">
                  {pixelSize.width} × {pixelSize.height} px
                </p>
              ) : null}
            </Section>
            <Section title="File type">{rasterFields}</Section>
            <Section title="Background">{transparentSwitch}</Section>
          </>
        );
      case 'social':
        return (
          <>
            {designPicker ? <Section title="Design">{designPicker}</Section> : null}
            <Section title="Channel">
              <div className="export-channels" role="group" aria-label="Digital size">
                {DIGITAL_SIZES.map((entry) => {
                  const ratio = entry.widthPx / entry.heightPx;
                  const w = ratio >= 1 ? 22 : 22 * ratio;
                  const h = ratio >= 1 ? 22 / ratio : 22;
                  const active = entry.id === digitalSize.id;
                  return (
                    <button
                      tabIndex={0}
                      key={entry.id}
                      type="button"
                      className={`export-channel${active ? ' is-active' : ''}`}
                      aria-pressed={active}
                      title={entry.description}
                      onClick={() => updatePrefs({ digitalSizeId: entry.id })}
                    >
                      <span className="export-channel__shape" aria-hidden="true">
                        <span
                          style={{
                            width: Math.max(4, w),
                            height: Math.max(3, h),
                          }}
                        />
                      </span>
                      <span className="export-channel__text">
                        <span className="export-channel__name">{entry.name}</span>
                        <span className="export-channel__px">
                          {entry.widthPx} × {entry.heightPx}
                        </span>
                      </span>
                    </button>
                  );
                })}
              </div>
              <p className="export-note">
                {digitalSize.description} The design is scaled to fit and centred, never stretched.
              </p>
            </Section>
            <Section title="File type">{rasterFields}</Section>
            <Section title="Background">{transparentSwitch}</Section>
          </>
        );
      case 'svg':
        return (
          <Section title="Design">
            {designPicker}
            <p className="export-note">
              Fonts are embedded in the file, so the artwork opens correctly in Illustrator, Figma
              and Inkscape, and prints sharp at any size.
            </p>
          </Section>
        );
      case 'zip':
        return (
          <>
            <Section title="Designs">{scopeFields}</Section>
            <Section title="Files">
              <ImageFileTypeFields
                label="One file per design"
                includePdf
                value={zipItemFormat === 'pdf' ? 'pdf' : raster}
                quality={quality}
                webpSupported={webpSupported}
                onChangeType={(next) =>
                  updatePrefs(
                    next === 'pdf'
                      ? { zipItemFormat: 'pdf' }
                      : { zipItemFormat: 'image', raster: next },
                  )
                }
                onChangeQuality={(next) => updatePrefs({ quality: next })}
              />
              {zipItemFormat === 'image' ? (
                <>
                  {resolutionField}
                  {transparentSwitch}
                </>
              ) : (
                <p className="export-note">
                  Each design becomes its own single-page PDF at its exact trim size.
                </p>
              )}
              <p className="export-note">
                Files are named after the bound product, so they drop straight into a webshop or a
                WhatsApp broadcast.
              </p>
            </Section>
          </>
        );
      case 'json':
        return (
          <Section title="Project file">
            <p className="export-note">
              Saves the whole project — designs, products and sheet setup — as a file you can
              re-import on any device.
            </p>
            <button
              tabIndex={0}
              type="button"
              className="button button--small export-import"
              onClick={() => importInputRef.current?.click()}
            >
              <UploadIcon size={14} aria-hidden="true" /> Import project…
            </button>
            <input
              ref={importInputRef}
              type="file"
              accept="application/json,.json"
              hidden
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = '';
                if (file) void onImportProject(file);
              }}
            />
            <p className="export-note">Importing replaces everything currently open.</p>
          </Section>
        );
    }
  };

  return (
    <fieldset className="export-options" disabled={busy}>
      <legend className="export-visually-hidden">{formatTitle} options</legend>
      {renderOptions()}
    </fieldset>
  );
}
