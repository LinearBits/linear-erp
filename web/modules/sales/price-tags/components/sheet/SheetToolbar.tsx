import { Fragment, type JSX, type RefObject } from 'react';
import {
  CropIcon,
  MousePointerClickIcon,
  RectangleHorizontalIcon,
  RectangleVerticalIcon,
  ScissorsIcon,
} from 'lucide-react';
import type { LabelNodeShape, PageSizeId, SheetConfig, SheetPreset } from '../../lib/types';
import { effectiveSheetScope, type SheetScope } from '../../lib/sheetItems';
import {
  MAX_PRINT_COPIES,
  PRINT_OFFSET_LIMIT_MM,
  type SheetGrid,
  type SheetPlan,
} from '../../lib/sheetMath';
import { PAGE_SIZES, PAGE_SIZE_OPTIONS } from '../../lib/units';
import { tooltipProps } from '../app/useTooltip';
import { AlignmentTestButton } from './AlignmentTestButton';
import { DraftNumberInput } from './DraftNumberInput';
import { SHEET_SPACING_FIELD, sheetPresetPatch, sheetScopeOptions } from './sheetPreviewModel';

const MARGIN_SIDES = [
  { side: 'top', short: 'T', name: 'Top' },
  { side: 'right', short: 'R', name: 'Right' },
  { side: 'bottom', short: 'B', name: 'Bottom' },
  { side: 'left', short: 'L', name: 'Left' },
] as const;

export interface SheetToolbarProps {
  scope: SheetScope;
  setScope(scope: SheetScope): void;
  setPage(page: number): void;
  nodes: readonly LabelNodeShape[];
  selectedCount: number;
  runBaseValue: string;
  setRunBaseId(id: string): void;
  sheet: SheetConfig;
  setSheet(patch: Partial<SheetConfig>): void;
  handlePageSize(id: PageSizeId): void;
  orientation: 'portrait' | 'landscape';
  autoGrid: boolean;
  presetsForPage: readonly SheetPreset[];
  grid: SheetGrid;
  plan: SheetPlan;
  pickToggleRef: RefObject<HTMLButtonElement | null>;
  pickingStart: boolean;
  canPickStart: boolean;
  pickBlockedReason: string | null;
  toggleChoosingStart(): void;
  offset: { x: number; y: number };
  labelWidthMm: number;
  labelHeightMm: number;
  activePreset: SheetPreset | null;
  testPageRequested: boolean;
  onTestPageRequestHandled?: (() => void) | undefined;
}

export function SheetToolbar({
  scope,
  setScope,
  setPage,
  nodes,
  selectedCount,
  runBaseValue,
  setRunBaseId,
  sheet,
  setSheet,
  handlePageSize,
  orientation,
  autoGrid,
  presetsForPage,
  grid,
  plan,
  pickToggleRef,
  pickingStart,
  canPickStart,
  pickBlockedReason,
  toggleChoosingStart,
  offset,
  labelWidthMm,
  labelHeightMm,
  activePreset,
  testPageRequested,
  onTestPageRequestHandled,
}: SheetToolbarProps): JSX.Element {
  return (
    <div className="sheet-toolbar" role="group" aria-label="Sheet settings">
      <div className="sheet-toolbar__group">
        <label className="sheet-toolbar__field">
          <span>Show</span>
          <select
            value={effectiveSheetScope(scope, nodes)}
            onChange={(event) => {
              setScope(event.target.value as SheetScope);
              setPage(0);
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
        {scope === 'run' ? (
          <label className="sheet-toolbar__field">
            <span>Base design</span>
            <select value={runBaseValue} onChange={(event) => setRunBaseId(event.target.value)}>
              {nodes.map((node) => (
                <option key={node.id} value={node.id}>
                  {node.data.name}
                </option>
              ))}
            </select>
          </label>
        ) : null}
      </div>

      <span className="sheet-toolbar__divider" aria-hidden="true" />

      <div className="sheet-toolbar__group">
        <label className="sheet-toolbar__field">
          <span>Page</span>
          <select
            value={sheet.pageSizeId}
            onChange={(event) => handlePageSize(event.target.value as PageSizeId)}
          >
            {PAGE_SIZE_OPTIONS.map((id) => (
              <option key={id} value={id}>
                {PAGE_SIZES[id].name}
              </option>
            ))}
          </select>
        </label>
        <div className="sheet-toolbar__segment" role="group" aria-label="Page orientation">
          {(['portrait', 'landscape'] as const).map((value) => {
            const Icon = value === 'portrait' ? RectangleVerticalIcon : RectangleHorizontalIcon;
            const label = value === 'portrait' ? 'Portrait' : 'Landscape';
            return (
              <button
                key={value}
                type="button"
                aria-pressed={orientation === value}
                aria-label={label}
                tabIndex={!autoGrid ? -1 : 0}
                {...tooltipProps(autoGrid ? label : `${label} — fixed by the label sheet`)}
                className={orientation === value ? 'is-active' : undefined}
                disabled={!autoGrid}
                onClick={() => setSheet({ orientation: value })}
              >
                <Icon size={14} aria-hidden="true" />
              </button>
            );
          })}
        </div>
        {sheet.pageSizeId === 'CUSTOM' ? (
          <div className="sheet-toolbar__field">
            <span>Size</span>
            <DraftNumberInput
              min={10}
              max={2000}
              step={1}
              value={sheet.customPageWidthMm ?? PAGE_SIZES.CUSTOM.widthMm}
              onCommit={(next) => setSheet({ customPageWidthMm: next })}
              aria-label="Custom page width in millimetres"
            />
            <span aria-hidden="true" className="sheet-toolbar__times">
              ×
            </span>
            <DraftNumberInput
              min={10}
              max={2000}
              step={1}
              value={sheet.customPageHeightMm ?? PAGE_SIZES.CUSTOM.heightMm}
              onCommit={(next) => setSheet({ customPageHeightMm: next })}
              aria-label="Custom page height in millimetres"
            />
            <span className="sheet-toolbar__unit">mm</span>
          </div>
        ) : null}
        <label className="sheet-toolbar__field">
          <span>Sheet</span>
          <select
            value={sheet.presetId ?? ''}
            onChange={(event) => {
              const patch = sheetPresetPatch(event.target.value);
              if (patch) setSheet(patch);
              setPage(0);
            }}
          >
            <option value="">Auto grid</option>
            {presetsForPage.map((preset) => (
              <option key={preset.id} value={preset.id}>
                {preset.name}
              </option>
            ))}
          </select>
        </label>
      </div>

      <span className="sheet-toolbar__divider" aria-hidden="true" />

      <div className="sheet-toolbar__group">
        <label
          className="sheet-toolbar__field"
          title="Default copies per product. Products with their own print copies use those instead."
        >
          <span>Default copies</span>
          <DraftNumberInput
            min={1}
            max={MAX_PRINT_COPIES}
            integer
            aria-label="Default copies per product"
            value={sheet.copiesPerProduct}
            onCommit={(next) => setSheet({ copiesPerProduct: next })}
          />
        </label>
        {autoGrid ? (
          <div
            className="sheet-toolbar__field"
            role="group"
            aria-label="Gap between designs in millimetres"
          >
            <span>Gap</span>
            <DraftNumberInput
              {...SHEET_SPACING_FIELD}
              value={sheet.gutterMm.x}
              onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, x: next } })}
              aria-label="Horizontal gutter"
              title="Horizontal gap"
            />
            <span aria-hidden="true" className="sheet-toolbar__times">
              ×
            </span>
            <DraftNumberInput
              {...SHEET_SPACING_FIELD}
              value={sheet.gutterMm.y}
              onCommit={(next) => setSheet({ gutterMm: { ...sheet.gutterMm, y: next } })}
              aria-label="Vertical gutter"
              title="Vertical gap"
            />
            <span className="sheet-toolbar__unit">mm</span>
          </div>
        ) : null}
        {autoGrid ? (
          <div
            className="sheet-toolbar__field"
            role="group"
            aria-label="Page margins in millimetres"
            title="Space kept clear at each page edge, drawn as the dashed margin guide."
          >
            <span>Margins</span>
            {MARGIN_SIDES.map(({ side, short, name }) => (
              <Fragment key={side}>
                <span aria-hidden="true" className="sheet-toolbar__unit">
                  {short}
                </span>
                <DraftNumberInput
                  {...SHEET_SPACING_FIELD}
                  value={sheet.marginMm[side]}
                  onCommit={(next) =>
                    setSheet({
                      marginMm: { ...sheet.marginMm, [side]: next },
                    })
                  }
                  aria-label={`${name} margin in millimetres`}
                  title={`${name} margin`}
                />
              </Fragment>
            ))}
            <span className="sheet-toolbar__unit">mm</span>
          </div>
        ) : null}
      </div>

      <span className="sheet-toolbar__divider" aria-hidden="true" />

      <div className="sheet-toolbar__group" role="group" aria-label="Label sheet alignment">
        <label
          className="sheet-toolbar__field"
          title="Skip labels already peeled off a partly used sheet."
        >
          <span>Start at</span>
          <DraftNumberInput
            min={1}
            max={Math.max(1, grid.perPage)}
            integer
            value={plan.startSlot + 1}
            onCommit={(next) => setSheet({ startSlot: next - 1 })}
            aria-label="Start at label number"
          />
        </label>
        <button
          tabIndex={!canPickStart ? -1 : 0}
          ref={pickToggleRef}
          type="button"
          className={`sheet-toggle sheet-toggle--pick${pickingStart ? ' is-active' : ''}`}
          aria-pressed={pickingStart}
          disabled={!canPickStart}
          title={pickBlockedReason ?? 'Click a label on page 1 to start printing there'}
          onClick={toggleChoosingStart}
        >
          <MousePointerClickIcon size={13} aria-hidden="true" />
          Choose label
        </button>
        <div
          className="sheet-toolbar__field"
          role="group"
          aria-label="Printer nudge in millimetres"
          title="Shifts everything on the page to correct a printer that prints off-centre. Positive moves right and down."
        >
          <span>Nudge</span>
          <span aria-hidden="true" className="sheet-toolbar__unit">
            →
          </span>
          <DraftNumberInput
            min={-PRINT_OFFSET_LIMIT_MM}
            max={PRINT_OFFSET_LIMIT_MM}
            step={0.5}
            value={offset.x}
            onCommit={(next) => setSheet({ printOffsetMm: { ...offset, x: next } })}
            aria-label="Nudge right in millimetres"
          />
          <span aria-hidden="true" className="sheet-toolbar__unit">
            ↓
          </span>
          <DraftNumberInput
            min={-PRINT_OFFSET_LIMIT_MM}
            max={PRINT_OFFSET_LIMIT_MM}
            step={0.5}
            value={offset.y}
            onCommit={(next) => setSheet({ printOffsetMm: { ...offset, y: next } })}
            aria-label="Nudge down in millimetres"
          />
          <span className="sheet-toolbar__unit">mm</span>
        </div>
        <AlignmentTestButton
          sheet={sheet}
          labelWidthMm={labelWidthMm}
          labelHeightMm={labelHeightMm}
          preset={activePreset}
          label="Test page"
          className="sheet-toggle"
          statusClassName="sheet-toolbar__status"
          doneText="Downloaded"
          requested={testPageRequested}
          onRequestHandled={onTestPageRequestHandled}
        />
      </div>

      <span className="sheet-toolbar__divider" aria-hidden="true" />

      <div className="sheet-toolbar__toggles" role="group" aria-label="Print marks">
        <button
          tabIndex={0}
          type="button"
          className={sheet.cropMarks ? 'sheet-toggle is-active' : 'sheet-toggle'}
          aria-pressed={sheet.cropMarks}
          title="Corner marks that show where to trim each design"
          onClick={() => setSheet({ cropMarks: !sheet.cropMarks })}
        >
          <CropIcon size={13} aria-hidden="true" />
          Crop marks
        </button>
        {sheet.cropMarks ? (
          // Bleed only applies with crop marks, so it sits beside them.
          <label
            className="sheet-toolbar__field sheet-toolbar__bleed"
            title="How far the background and edge bands print past each trim line"
          >
            <span>Bleed</span>
            <DraftNumberInput
              min={0}
              max={20}
              step={0.5}
              value={sheet.bleedMm}
              onCommit={(next) => setSheet({ bleedMm: next })}
              aria-label="Bleed in millimetres"
            />
            <span className="sheet-toolbar__unit">mm</span>
          </label>
        ) : null}
        <button
          tabIndex={0}
          type="button"
          className={sheet.cutLines ? 'sheet-toggle is-active' : 'sheet-toggle'}
          aria-pressed={sheet.cutLines}
          title="Full-length guides for a guillotine or paper trimmer"
          onClick={() => setSheet({ cutLines: !sheet.cutLines })}
        >
          <ScissorsIcon size={13} aria-hidden="true" />
          Cut lines
        </button>
        {autoGrid ? (
          <button
            tabIndex={0}
            type="button"
            className={sheet.centerOnPage ? 'sheet-toggle is-active' : 'sheet-toggle'}
            aria-pressed={sheet.centerOnPage}
            title="Centre the grid on the page"
            onClick={() => setSheet({ centerOnPage: !sheet.centerOnPage })}
          >
            Centre
          </button>
        ) : null}
      </div>
    </div>
  );
}
