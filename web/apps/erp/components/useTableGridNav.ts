import { useEffect, type RefObject } from 'react';

const IGNORE_TAGS = new Set(['INPUT', 'SELECT', 'TEXTAREA']);

/**
 * Arrow/Home/End keyboard cell navigation inside a rendered table body.
 * Skips typing contexts and dialogs so standard form editing is untouched.
 */
export function useTableGridNav(containerRef: RefObject<HTMLElement | null>, enabled: boolean) {
  useEffect(() => {
    if (!enabled) return;
    const container = containerRef.current;
    if (!container) return;

    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target || IGNORE_TAGS.has(target.tagName) || target.isContentEditable) return;
      if (target.closest('[role="dialog"]')) return;
      if (!['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
        return;
      }
      const cell = target.closest<HTMLTableCellElement>('tbody td, tbody th');
      const row = cell?.parentElement as HTMLTableRowElement | null;
      const body = row?.parentElement;
      if (!cell || !row || !body || body.tagName !== 'TBODY') return;

      const rows = [...body.querySelectorAll<HTMLTableRowElement>('tr[data-row-key], tr')].filter(
        (tr) => tr.cells.length > 0,
      );
      const rIdx = rows.indexOf(row);
      const cIdx = [...row.cells].indexOf(cell);
      if (rIdx < 0 || cIdx < 0) return;

      let nextR = rIdx;
      let nextC = cIdx;
      if (event.key === 'ArrowDown') nextR = Math.min(rows.length - 1, rIdx + 1);
      else if (event.key === 'ArrowUp') nextR = Math.max(0, rIdx - 1);
      else if (event.key === 'ArrowRight') nextC = Math.min(row.cells.length - 1, cIdx + 1);
      else if (event.key === 'ArrowLeft') nextC = Math.max(0, cIdx - 1);
      else if (event.key === 'Home') nextC = 0;
      else if (event.key === 'End') nextC = row.cells.length - 1;

      if (nextR === rIdx && nextC === cIdx) return;
      const nextCell = rows[nextR]?.cells[nextC];
      if (!nextCell) return;
      event.preventDefault();
      const focusable = nextCell.querySelector<HTMLElement>(
        '[data-inline-editable], button:not(:disabled), a[href], [tabindex="0"]',
      );
      if (focusable) {
        if (!focusable.hasAttribute('tabindex')) focusable.setAttribute('tabindex', '-1');
        focusable.focus();
      } else {
        if (!nextCell.hasAttribute('tabindex')) nextCell.setAttribute('tabindex', '-1');
        nextCell.focus();
      }
    };

    container.addEventListener('keydown', onKeyDown);
    return () => container.removeEventListener('keydown', onKeyDown);
  }, [containerRef, enabled]);
}
