import type { JSX } from 'react';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronsLeftIcon,
  ChevronsRightIcon,
  Maximize2Icon,
  MinusIcon,
  PlusIcon,
} from 'lucide-react';
import type { SheetPlan } from '../../lib/sheetMath';
import { tooltipProps } from '../app/useTooltip';
import { DraftNumberInput } from './DraftNumberInput';
import { MAX_ZOOM, MIN_ZOOM, formatMm, plural } from './sheetPreviewModel';

export function SheetStatusBar({
  designCount,
  itemCount,
  productsWithCopies,
  plan,
  labelWidthMm,
  labelHeightMm,
  safePage,
  pageCount,
  lastPage,
  zoom,
  zoomPercent,
  zoomMode,
  goToPage,
  zoomBy,
  setZoomMode,
  fitWidth,
}: {
  designCount: number;
  itemCount: number;
  productsWithCopies: number;
  plan: SheetPlan;
  labelWidthMm: number;
  labelHeightMm: number;
  safePage: number;
  pageCount: number;
  lastPage: number;
  zoom: number;
  zoomPercent: number;
  zoomMode: 'fit' | 'width' | number;
  goToPage(page: number): void;
  zoomBy(step: -1 | 1): void;
  setZoomMode(mode: 'fit' | 'width' | number): void;
  fitWidth: () => void;
}): JSX.Element {
  const { grid } = plan;
  return (
    <div className="sheet-statusbar">
      <p className="sheet-statusbar__summary" aria-live="polite">
        <strong>{plural(designCount, 'design', 'designs')}</strong>
        {itemCount !== designCount ? <span>{plural(itemCount, 'label', 'labels')}</span> : null}
        {productsWithCopies > 0 ? (
          <span>
            {plural(
              productsWithCopies,
              'product sets its own copies',
              'products set their own copies',
            )}
          </span>
        ) : null}
        {grid.fits ? (
          <>
            <span>
              {grid.columns} × {grid.rows}, {grid.perPage} per page
            </span>
            <span>{plural(plan.pageCount, 'page', 'pages')}</span>
          </>
        ) : (
          <span className="sheet-statusbar__nofit">Doesn’t fit the page</span>
        )}
        <span>
          {formatMm(labelWidthMm)} × {formatMm(labelHeightMm)} mm
        </span>
      </p>

      <div className="sheet-statusbar__pages" role="group" aria-label="Pages">
        {pageCount > 2 && (
          <button
            tabIndex={safePage === 0 ? -1 : 0}
            type="button"
            className="sheet-icon-button"
            disabled={safePage === 0}
            onClick={() => goToPage(0)}
            aria-label="First page"
            {...tooltipProps('First page', 'home')}
          >
            <ChevronsLeftIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
          </button>
        )}
        <button
          type="button"
          className="sheet-icon-button"
          disabled={safePage === 0}
          onClick={() => goToPage(safePage - 1)}
          aria-label="Previous page"
          tabIndex={0}
          {...tooltipProps('Previous page', 'pageup')}
        >
          <ChevronLeftIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
        </button>
        {pageCount > 100 ? (
          <>
            <DraftNumberInput
              key={safePage}
              live={false}
              className="sheet-statusbar__page-select"
              aria-label="Go to page"
              value={safePage + 1}
              min={1}
              max={pageCount}
              integer
              onCommit={(next) => goToPage(next - 1)}
            />
            <span>of {pageCount}</span>
          </>
        ) : pageCount > 1 ? (
          <select
            className="sheet-statusbar__page-select"
            value={safePage}
            onChange={(event) => goToPage(Number(event.target.value))}
            aria-label="Go to page"
          >
            {Array.from({ length: pageCount }, (_, index) => (
              <option key={index} value={index}>
                Page {index + 1} of {pageCount}
              </option>
            ))}
          </select>
        ) : (
          <span className="sheet-statusbar__page-label">Page 1 of 1</span>
        )}
        <button
          type="button"
          className="sheet-icon-button"
          disabled={safePage >= lastPage}
          onClick={() => goToPage(safePage + 1)}
          aria-label="Next page"
          tabIndex={0}
          {...tooltipProps('Next page', 'pagedown')}
        >
          <ChevronRightIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
        </button>
        {pageCount > 2 && (
          <button
            tabIndex={safePage >= lastPage ? -1 : 0}
            type="button"
            className="sheet-icon-button"
            disabled={safePage >= lastPage}
            onClick={() => goToPage(lastPage)}
            aria-label="Last page"
            {...tooltipProps('Last page', 'end')}
          >
            <ChevronsRightIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
          </button>
        )}
      </div>

      <div className="sheet-statusbar__zoom" role="group" aria-label="Zoom">
        <button
          type="button"
          className="sheet-icon-button"
          onClick={() => zoomBy(-1)}
          disabled={zoom <= MIN_ZOOM + 1e-3}
          aria-label="Zoom out"
          tabIndex={0}
          {...tooltipProps('Zoom out', 'minus')}
        >
          <MinusIcon size={14} aria-hidden="true" />
        </button>
        <span className="sheet-statusbar__zoom-value" aria-live="polite">
          {zoomPercent}%
        </span>
        <button
          type="button"
          className="sheet-icon-button"
          onClick={() => zoomBy(1)}
          disabled={zoom >= MAX_ZOOM! - 1e-3}
          aria-label="Zoom in"
          tabIndex={0}
          {...tooltipProps('Zoom in', 'plus')}
        >
          <PlusIcon size={14} aria-hidden="true" />
        </button>
        <button
          type="button"
          className={`sheet-icon-button sheet-icon-button--text${zoomMode === 'fit' ? ' is-active' : ''}`}
          aria-pressed={zoomMode === 'fit'}
          onClick={() => setZoomMode('fit')}
          tabIndex={0}
          {...tooltipProps('Fit page', '0')}
        >
          <Maximize2Icon size={13} aria-hidden="true" />
          Fit
        </button>
        <button
          tabIndex={0}
          type="button"
          className={`sheet-icon-button sheet-icon-button--text${zoomMode === 'width' ? ' is-active' : ''}`}
          aria-pressed={zoomMode === 'width'}
          onClick={fitWidth}
          {...tooltipProps('Fit width')}
        >
          Width
        </button>
        <button
          type="button"
          className={`sheet-icon-button sheet-icon-button--text${zoomMode === 1 ? ' is-active' : ''}`}
          aria-pressed={zoomMode === 1}
          onClick={() => setZoomMode(1)}
          tabIndex={0}
          {...tooltipProps('Actual size', '1')}
        >
          1:1
        </button>
      </div>
    </div>
  );
}
