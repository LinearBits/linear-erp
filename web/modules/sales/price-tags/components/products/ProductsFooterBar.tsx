import type { JSX, RefObject } from 'react';
import { BadgePercent, Trash2, Wand2, X } from 'lucide-react';
import { countOf, formatCount } from '@erp/kit/format';
import { tooltipProps } from '../app/useTooltip';
import { AdjustPricesPopover } from './AdjustPricesPopover';
import { ExportProductsPopover } from './ExportProductsPopover';
import { GeneratePopover } from './GeneratePopover';

export interface UndoNotice {
  text: string;
  snapshot: unknown;
}

export function ProductsFooterBar({
  orderedCount,
  notice,
  historyTop,
  undoNotice,
  dismissNotice,
  generateOpen,
  setGenerateOpen,
  generateHint,
  selectedIds,
  selectedCount,
  setSelected,
  rememberUndo,
  exportOpen,
  setExportOpen,
  exportButtonRef,
  setNotice,
  adjustOpen,
  setAdjustOpen,
  adjustButtonRef,
  deleteFromBar,
  clearSelectionFromBar,
}: {
  orderedCount: number;
  notice: UndoNotice | null;
  historyTop: unknown;
  undoNotice(): void;
  dismissNotice(): void;
  generateOpen: boolean;
  setGenerateOpen(next: boolean | ((open: boolean) => boolean)): void;
  generateHint: string | undefined;
  selectedIds: string[];
  selectedCount: number;
  setSelected(next: Set<string>): void;
  rememberUndo(text: string): void;
  exportOpen: boolean;
  setExportOpen(open: boolean): void;
  exportButtonRef: RefObject<HTMLButtonElement | null>;
  setNotice(notice: UndoNotice | null): void;
  adjustOpen: boolean;
  setAdjustOpen(next: boolean | ((open: boolean) => boolean)): void;
  adjustButtonRef: RefObject<HTMLButtonElement | null>;
  deleteFromBar(): void;
  clearSelectionFromBar(): void;
}): JSX.Element | null {
  if (orderedCount === 0 && !notice) return null;
  return (
    <div className="products-panel__footer" data-print="hide">
      {notice ? (
        <div className="lp-note lp-note--neutral" role="status">
          <span className="lp-note__body">
            <span>{notice.text}</span>
            {historyTop === notice.snapshot ? (
              <button type="button" className="lp-note__action" onClick={undoNotice}>
                Undo
              </button>
            ) : null}
          </span>
          <button
            type="button"
            className="lp-note__dismiss"
            aria-label="Dismiss message"
            {...tooltipProps('Dismiss')}
            onClick={dismissNotice}
          >
            <X size={12} aria-hidden="true" />
          </button>
        </div>
      ) : null}
      {generateOpen && !generateHint && (
        <GeneratePopover
          selectedIds={selectedIds}
          onDone={(generated) => {
            setGenerateOpen(false);
            if (generated > 0) {
              setSelected(new Set());
              rememberUndo(`Generated ${countOf(generated, 'tag')} on the canvas.`);
            }
          }}
        />
      )}
      {exportOpen && orderedCount > 0 ? (
        <ExportProductsPopover
          onDone={(text) => {
            setExportOpen(false);
            exportButtonRef.current?.focus();
            // Nothing changed in the project, so the notice has no undo.
            if (text) setNotice({ text, snapshot: null });
          }}
        />
      ) : null}
      {adjustOpen && selectedCount > 0 ? (
        <AdjustPricesPopover
          selectedIds={selectedIds}
          onDone={(text) => {
            setAdjustOpen(false);
            adjustButtonRef.current?.focus();
            if (text) rememberUndo(text);
          }}
        />
      ) : null}
      {selectedCount > 0 ? (
        <div className="products-panel__selection">
          <span>
            <strong>{formatCount(selectedCount)}</strong> selected
          </span>
          <button
            ref={adjustButtonRef}
            type="button"
            className="products-panel__selection-action"
            aria-expanded={adjustOpen}
            title="Raise, lower or set prices, or start and end a sale"
            onClick={() => {
              setGenerateOpen(false);
              setAdjustOpen((open) => !open);
            }}
          >
            <BadgePercent size={14} aria-hidden="true" />
            Adjust prices
          </button>
          <button
            type="button"
            className="products-panel__icon-button products-panel__icon-button--danger"
            aria-label={`Delete ${countOf(selectedCount, 'selected product')}`}
            {...tooltipProps('Delete selected', 'del')}
            onClick={deleteFromBar}
          >
            <Trash2 size={14} aria-hidden="true" />
          </button>
          <button
            type="button"
            className="products-panel__icon-button"
            aria-label="Clear selection"
            {...tooltipProps('Clear selection', 'esc')}
            onClick={clearSelectionFromBar}
          >
            <X size={14} aria-hidden="true" />
          </button>
        </div>
      ) : null}
      {orderedCount > 0 ? (
        <button
          type="button"
          className="button button--primary"
          disabled={Boolean(generateHint)}
          title={generateHint}
          aria-expanded={generateOpen}
          onClick={() => {
            setAdjustOpen(false);
            setGenerateOpen((open) => !open);
          }}
        >
          <Wand2 size={14} aria-hidden="true" />
          {selectedCount > 0
            ? `Generate tags for ${formatCount(selectedCount)}`
            : 'Generate tags'}
        </button>
      ) : null}
    </div>
  );
}
