import type { ReactNode, RefObject } from 'react';
import { MousePointerClickIcon } from 'lucide-react';
import type { PageSizeId, SheetConfig, SheetPreset } from '../../lib/types';
import type { getSheetPreset } from '../../catalog/sheetPresets';
import type { collectSheetItems } from '../../lib/sheetItems';
import type { planSheet } from '../../lib/sheetMath';
import { PRINT_OFFSET_LIMIT_MM } from '../../lib/sheetMath';
import { PAGE_SIZES, PAGE_SIZE_OPTIONS } from '../../lib/units';
import { AlignmentTestButton } from '../sheet/AlignmentTestButton';
import { DraftNumberInput } from '../sheet/DraftNumberInput';
import { SHEET_SPACING_FIELD } from '../sheet/sheetPreviewModel';
import { Section, Segment, SwitchField } from './exportControls';
import { ExportStagePreview, type ExportStagePreviewProps } from './ExportStagePreview';
import { ExportDialogFooter, ExportErrorBanner, ExportSuccessView } from './ExportStatusViews';

export { ExportDialogFooter, ExportErrorBanner, ExportStagePreview, ExportSuccessView };
export type { ExportStagePreviewProps };

const MARGIN_ROWS = [
  ['top', 'bottom'],
  ['left', 'right'],
] as const;

type SheetItemsResult = NonNullable<ReturnType<typeof collectSheetItems>>;
type SheetPlanResult = ReturnType<typeof planSheet>;
type SheetPresetValue = ReturnType<typeof getSheetPreset>;

export interface ExportSheetOptionsProps {
  scopeFields: ReactNode;
  copiesField: ReactNode;
  sheet: SheetConfig;
  orientation: SheetConfig['orientation'];
  preset: SheetPresetValue;
  pagePresets: readonly SheetPreset[];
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
          label="Center the grid on the page"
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
            tabIndex={!canPickStart ? -1 : 0}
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
            <MousePointerClickIcon size={14} aria-hidden="true" />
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
