import { useLayoutEffect, type RefObject } from 'react';

function clearPinnedCells(root: HTMLElement) {
  for (const cell of root.querySelectorAll<HTMLElement>('.erp-col-pinned')) {
    cell.classList.remove('erp-col-pinned');
    cell.removeAttribute('data-pinned-edge');
    cell.style.insetInlineStart = '';
  }
}

function applyPinnedCells(table: HTMLTableElement, totalPinCols: number) {
  const headerRow = table.querySelector<HTMLTableRowElement>('thead > tr');
  if (!headerRow) return;
  const headerCells = Array.from(headerRow.children).filter(
    (el): el is HTMLTableCellElement => el instanceof HTMLTableCellElement,
  );
  const count = Math.min(totalPinCols, headerCells.length);
  if (count <= 0) return;

  const offsets: number[] = [];
  let acc = 0;
  for (let i = 0; i < count; i += 1) {
    offsets.push(acc);
    const cell = headerCells[i];
    if (cell) {
      const width = cell.getBoundingClientRect().width || cell.offsetWidth || 0;
      acc += width;
    }
  }

  for (const row of table.querySelectorAll<HTMLTableRowElement>(
    'thead > tr, tbody > tr, tfoot > tr',
  )) {
    const cells = Array.from(row.children).filter(
      (el): el is HTMLTableCellElement => el instanceof HTMLTableCellElement,
    );
    if (cells.length === 0) continue;
    const first = cells[0];
    if (first && first.colSpan > 1) continue;
    const rowLimit = Math.min(count, cells.length);
    for (let i = 0; i < rowLimit; i += 1) {
      const cell = cells[i];
      if (!cell) continue;
      cell.classList.add('erp-col-pinned');
      cell.style.insetInlineStart = `${Math.round(offsets[i] ?? 0)}px`;
      if (i === rowLimit - 1) {
        cell.setAttribute('data-pinned-edge', 'true');
      }
    }
  }
}

/**
 * Applies `.erp-col-pinned` sticky positioning and pixel-exact `inset-inline-start`
 * offsets to the leftmost pinned columns (plus leading checkbox column when bulk
 * selection is active) inside a `DataTable` or `GroupedEntityTable` wrapper.
 */
export function usePinnedTableColumns(
  containerRef: RefObject<HTMLDivElement | null>,
  pinnedCount: number,
  hasLeadingCheckbox: boolean,
  layoutKey: string,
) {
  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;

    const sync = () => {
      clearPinnedCells(container);
      if (pinnedCount <= 0) return;
      const table = container.querySelector('table');
      if (!table) return;
      applyPinnedCells(table, pinnedCount + (hasLeadingCheckbox ? 1 : 0));
    };

    sync();

    const table = container.querySelector('table');
    if (pinnedCount <= 0 || !table || typeof ResizeObserver === 'undefined') {
      return () => clearPinnedCells(container);
    }

    const observer = new ResizeObserver(sync);
    observer.observe(table);
    return () => {
      observer.disconnect();
      clearPinnedCells(container);
    };
  }, [containerRef, pinnedCount, hasLeadingCheckbox, layoutKey]);
}
