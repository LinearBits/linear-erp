import { useEffect, useMemo, type RefObject } from 'react';
import { useScreenPref } from '@erp/hooks/useScreenPref';

const MIN_WIDTH = 72;
const MAX_WIDTH = 640;

function parseWidths(raw: string): Record<string, number> {
  if (!raw) return {};
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
    const out: Record<string, number> = {};
    for (const [key, val] of Object.entries(parsed)) {
      if (typeof val === 'number' && Number.isFinite(val)) {
        out[key] = Math.max(MIN_WIDTH, Math.min(MAX_WIDTH, Math.round(val)));
      }
    }
    return out;
  } catch {
    return {};
  }
}

/**
 * Adds drag- and keyboard-resizable column handles to the rendered `DataTable`
 * inside `containerRef`, persisted per screen in `useErpPrefs`.
 */
export function useColumnWidths(
  containerRef: RefObject<HTMLElement | null>,
  columnKeys: readonly string[],
  sig: string,
  hasSelection: boolean,
) {
  const [raw, setRaw] = useScreenPref<string>('colWidths', '');
  const widths = useMemo(() => parseWidths(raw), [raw]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const table = container.querySelector('table');
    if (!table) return;
    const headers = [...table.querySelectorAll<HTMLTableCellElement>('thead th')];
    const offset = hasSelection ? 1 : 0;

    const cleanups: Array<() => void> = [];
    const save = (key: string, width: number | null) => {
      const next = { ...widths };
      if (width === null) delete next[key];
      else next[key] = Math.max(MIN_WIDTH, Math.min(MAX_WIDTH, Math.round(width)));
      setRaw(Object.keys(next).length > 0 ? JSON.stringify(next) : '');
    };

    columnKeys.forEach((key, idx) => {
      const th = headers[idx + offset];
      if (!th) return;
      const stored = widths[key];
      if (stored) {
        th.style.width = `${stored}px`;
        th.style.minWidth = `${stored}px`;
      } else {
        th.style.width = '';
        th.style.minWidth = '';
      }
      if (!th.matches('.sticky, .erp-col-pinned')) th.classList.add('relative');

      const rtl =
        typeof getComputedStyle === 'function' && getComputedStyle(th).direction === 'rtl';
      const dir = rtl ? -1 : 1;

      const handle = document.createElement('span');
      handle.setAttribute('role', 'separator');
      handle.setAttribute('aria-orientation', 'vertical');
      handle.setAttribute('aria-label', `Resize ${key} column`);
      handle.setAttribute('tabindex', '0');
      handle.dataset.colResize = key;
      handle.className =
        'absolute top-0 end-0 h-full w-2 cursor-col-resize select-none opacity-0 hover:opacity-100 focus:opacity-100 focus:outline-none';
      handle.style.background = `linear-gradient(${rtl ? 'to right' : 'to left'}, var(--eh-line, var(--edge2)) 2px, transparent 2px)`;

      let cancelActiveDrag: (() => void) | null = null;
      const onPointerDown = (event: PointerEvent) => {
        event.preventDefault();
        event.stopPropagation();
        cancelActiveDrag?.();
        const startX = event.clientX;
        const startW = th.getBoundingClientRect().width;
        let currentW = startW;
        const onMove = (moveEv: PointerEvent) => {
          currentW = Math.max(
            MIN_WIDTH,
            Math.min(MAX_WIDTH, Math.round(startW + (moveEv.clientX - startX) * dir)),
          );
          th.style.width = `${currentW}px`;
          th.style.minWidth = `${currentW}px`;
        };
        const stopDrag = () => {
          window.removeEventListener('pointermove', onMove);
          window.removeEventListener('pointerup', onUp);
          window.removeEventListener('pointercancel', onCancel);
          cancelActiveDrag = null;
        };
        const onUp = () => {
          stopDrag();
          save(key, currentW);
        };
        const onCancel = () => {
          stopDrag();
        };
        cancelActiveDrag = stopDrag;
        window.addEventListener('pointermove', onMove);
        window.addEventListener('pointerup', onUp);
        window.addEventListener('pointercancel', onCancel);
      };

      const onDoubleClick = (event: MouseEvent) => {
        event.stopPropagation();
        save(key, null);
      };

      const onKeyDown = (event: KeyboardEvent) => {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
        event.preventDefault();
        event.stopPropagation();
        const base = stored ?? Math.round(th.getBoundingClientRect().width);
        const delta = (event.key === 'ArrowRight' ? 16 : -16) * dir;
        save(key, base + delta);
      };

      handle.addEventListener('pointerdown', onPointerDown);
      handle.addEventListener('dblclick', onDoubleClick);
      handle.addEventListener('keydown', onKeyDown);
      th.appendChild(handle);

      cleanups.push(() => {
        cancelActiveDrag?.();
        handle.removeEventListener('pointerdown', onPointerDown);
        handle.removeEventListener('dblclick', onDoubleClick);
        handle.removeEventListener('keydown', onKeyDown);
        th.classList.remove('relative');
        handle.remove();
      });
    });

    return () => {
      for (const fn of cleanups) fn();
    };
  }, [containerRef, columnKeys, setRaw, sig, widths, hasSelection]);
}
