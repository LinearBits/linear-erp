import type { CSSProperties } from 'react';
import {
  LABEL_PRINTERS,
  describeStock,
  type LabelPrinter,
  type LabelStock,
} from '../../catalog/labelPrinters';
import type { LabelPlacement, LabelRotation, LabelScaling } from '../../lib/labelPrinterLayout';
import {
  CUSTOM_STOCK_ID,
  CUSTOM_STOCK_LIMITS,
  customMarginLimitMm,
  type CustomStockSetup,
  type LabelPrintSetup,
  type ResolvedLabelPrinter,
} from '../../lib/labelPrinterSetup';
import { MM_TO_PX, formatMm } from '../../lib/units';
import type { ResolvedLabel } from '../../lib/types';
import { LabelCanvas } from '../label/LabelCanvas';
import { DraftNumberInput } from '../sheet/DraftNumberInput';
import { fitZoom } from '../sheet/sheetPreviewModel';
import { DimensionFrame, Section, Segment } from './exportControls';
import { previewDesignTransform, printDialogHint } from './labelPrinterModel';
import type { JSX } from 'react';

const SCALING_OPTIONS: Array<{
  value: LabelScaling;
  label: string;
  hint: string;
}> = [
  { value: 'actual', label: 'Actual size', hint: '100%' },
  { value: 'label', label: 'Fit label', hint: 'Edge to edge' },
  { value: 'printable', label: 'Fit print area', hint: 'Nothing cut' },
];

const ROTATION_OPTIONS: Array<{ value: LabelRotation; label: string }> = [
  { value: 'auto', label: 'Auto — match the roll' },
  { value: 0, label: 'Upright' },
  { value: 90, label: '90° clockwise' },
  { value: 180, label: 'Upside down' },
  { value: 270, label: '90° anticlockwise' },
];

const KIND_OPTIONS: Array<{ value: CustomStockSetup['kind']; label: string }> = [
  { value: 'die-cut', label: 'Cut labels' },
  { value: 'continuous', label: 'Continuous tape' },
];

function parseRotation(value: string): LabelRotation {
  return ROTATION_OPTIONS.find((option) => String(option.value) === value)?.value ?? 'auto';
}

function StockGroup({ label, stock }: { label: string; stock: readonly LabelStock[] }) {
  if (stock.length === 0) return null;
  return (
    <optgroup label={label}>
      {stock.map((entry) => (
        <option key={entry.id} value={entry.id}>
          {describeStock(entry)}
        </option>
      ))}
    </optgroup>
  );
}

/**
 * The fields show the roll as it is built, clamped to the printer, so they
 * always match the stage and the facts; what was typed stays stored for a
 * printer that takes it.
 */
function CustomStockFields({
  custom,
  printer,
  stock,
  onChange,
}: {
  custom: CustomStockSetup;
  printer: LabelPrinter;
  stock: LabelStock;
  onChange(custom: CustomStockSetup): void;
}) {
  const { minMm, maxLengthMm } = CUSTOM_STOCK_LIMITS;
  const maxWidthMm = printer.maxWidthMm;
  const maxMarginMm = customMarginLimitMm(custom, printer);
  const set = (patch: Partial<CustomStockSetup>) => onChange({ ...custom, ...patch });
  return (
    <>
      <div className="field">
        <span>Roll type</span>
        <Segment
          label="Roll type"
          value={custom.kind}
          options={KIND_OPTIONS}
          onChange={(kind) => set({ kind })}
        />
      </div>
      <div className="field-row">
        <label className="field">
          <span>Width across (mm)</span>
          <DraftNumberInput
            min={minMm}
            max={maxWidthMm}
            step={0.5}
            value={stock.widthMm}
            onCommit={(widthMm) => set({ widthMm })}
          />
        </label>
        {custom.kind === 'die-cut' ? (
          <label className="field">
            <span>Length (mm)</span>
            <DraftNumberInput
              min={minMm}
              max={maxLengthMm}
              step={0.5}
              value={stock.lengthMm ?? custom.lengthMm}
              onCommit={(lengthMm) => set({ lengthMm })}
            />
          </label>
        ) : null}
      </div>
      <label className="field">
        <span>Unprinted edge (mm)</span>
        <DraftNumberInput
          min={0}
          max={maxMarginMm}
          step={0.5}
          value={stock.marginsMm.left}
          onCommit={(marginMm) => set({ marginMm })}
        />
      </label>
      <p className="export-note">
        Width runs across the roll and length along it, the way the roll’s box lists them. This
        printer takes rolls up to {formatMm(maxWidthMm)} mm wide.
      </p>
    </>
  );
}

export function LabelPrinterOptions({
  setup,
  resolved,
  onChange,
}: {
  setup: LabelPrintSetup;
  resolved: ResolvedLabelPrinter;
  onChange(patch: Partial<LabelPrintSetup>): void;
}): JSX.Element {
  const { printer, stock, stockOptions } = resolved;
  return (
    <>
      <Section title="Printer">
        <label className="field">
          <span>Label printer</span>
          <select
            value={printer.id}
            title={printer.name}
            onChange={(event) => onChange({ printerId: event.target.value })}
          >
            {LABEL_PRINTERS.map((entry) => (
              <option key={entry.id} value={entry.id}>
                {entry.name}
              </option>
            ))}
          </select>
        </label>
        <p className="export-note">{printer.description}</p>
        {stockOptions.length > 0 ? (
          <label className="field">
            <span>Label roll</span>
            <select
              value={stock.id}
              title={describeStock(stock)}
              onChange={(event) => onChange({ stockId: event.target.value })}
            >
              <StockGroup
                label="Labels"
                stock={stockOptions.filter((entry) => entry.kind !== 'continuous')}
              />
              <StockGroup
                label="Continuous tape"
                stock={stockOptions.filter((entry) => entry.kind === 'continuous')}
              />
              <option value={CUSTOM_STOCK_ID}>Custom size…</option>
            </select>
          </label>
        ) : null}
        {stock.id === CUSTOM_STOCK_ID ? (
          <CustomStockFields
            custom={setup.custom}
            printer={printer}
            stock={stock}
            onChange={(custom) => onChange({ custom })}
          />
        ) : null}
      </Section>
      <Section title="Placement">
        <div className="field">
          <span>Size on the label</span>
          <Segment
            label="Size on the label"
            value={setup.scaling}
            options={SCALING_OPTIONS}
            onChange={(scaling) => onChange({ scaling })}
          />
        </div>
        <label className="field">
          <span>Rotation</span>
          <select
            value={String(setup.rotation)}
            onChange={(event) => onChange({ rotation: parseRotation(event.target.value) })}
          >
            {ROTATION_OPTIONS.map((option) => (
              <option key={option.value} value={String(option.value)}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
      </Section>
      <Section title="Print dialog">
        <p className="export-note">{printDialogHint(printer, stock)}</p>
      </Section>
    </>
  );
}

/** One label as it leaves the printer: the roll's shape, the design and the printable area. */
export function LabelPrinterStage({
  label,
  placement,
  stock,
  width,
  height,
}: {
  label: ResolvedLabel;
  placement: LabelPlacement;
  stock: LabelStock;
  width: number;
  height: number;
}): JSX.Element {
  // No floor: a 450 mm roll needs less than the zoom control's, and with one
  // the label overflows the stage, which crops what it cannot show.
  const zoom = fitZoom(
    placement.pageWidthMm * MM_TO_PX,
    placement.pageHeightMm * MM_TO_PX,
    width,
    height,
    4,
    0,
  );
  const px = (mm: number) => mm * MM_TO_PX * zoom;
  const area = placement.printableRect;
  const labelStyle: CSSProperties = {
    width: px(placement.pageWidthMm),
    height: px(placement.pageHeightMm),
    borderRadius: stock.kind === 'die-cut' ? px(1.5) : undefined,
  };
  return (
    <DimensionFrame
      widthLabel={`${formatMm(placement.pageWidthMm)} mm`}
      heightLabel={`${formatMm(placement.pageHeightMm)} mm`}
    >
      <div className={`export-roll export-roll--${stock.kind}`}>
        <div className="export-roll__label" style={labelStyle}>
          <div
            className="export-roll__design"
            style={{ transform: previewDesignTransform(placement, zoom) }}
          >
            <LabelCanvas
              resolved={label}
              scale={zoom}
              showImagePlaceholders={false}
              showCodeErrors={false}
            />
          </div>
          <div
            className="export-roll__printable"
            aria-hidden="true"
            style={{
              left: px(area.xMm),
              top: px(area.yMm),
              width: px(area.wMm),
              height: px(area.hMm),
            }}
          />
        </div>
      </div>
    </DimensionFrame>
  );
}
