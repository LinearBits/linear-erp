import { useCallback, useEffect, useRef, type MouseEvent } from 'react';

export function cleanCellText(raw: string): string {
  return raw
    .replace(/[\u200B-\u200D\uFEFF]/g, '')
    .replace(/\u00A0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

async function copyCellValue(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall back to synchronous textarea copy below.
  }
  if (typeof document === 'undefined') return false;
  const previousFocus =
    document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const field = document.createElement('textarea');
  field.value = text;
  field.setAttribute('readonly', '');
  field.style.cssText = 'position:fixed;inset-block-start:0;opacity:0;pointer-events:none';
  document.body.append(field);
  field.select();
  try {
    return typeof document.execCommand === 'function' && document.execCommand('copy');
  } catch {
    return false;
  } finally {
    field.remove();
    previousFocus?.focus({ preventScroll: true });
  }
}

/**
 * Ctrl/Cmd+C copies the hovered table cell's cleaned text without re-rendering
 * on pointer movement (ported from archived linear-erp Supabase `useCellCopyShortcut`).
 */
export function useCellCopyShortcut(onCopied?: (text: string) => void) {
  const hoveredRef = useRef<HTMLElement | null>(null);
  const onCopiedRef = useRef(onCopied);

  useEffect(() => {
    onCopiedRef.current = onCopied;
  }, [onCopied]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || event.shiftKey || event.altKey) return;
      if (event.key.toLowerCase() !== 'c') return;
      const cell = hoveredRef.current;
      if (!cell || !cell.isConnected) return;

      const target = event.target instanceof HTMLElement ? event.target : null;
      const isEditable =
        target?.tagName === 'INPUT' ||
        target?.tagName === 'TEXTAREA' ||
        target?.isContentEditable === true;
      if (isEditable) return;

      const sel = typeof window !== 'undefined' ? window.getSelection() : null;
      if (sel && !sel.isCollapsed && sel.toString().trim().length > 0) return;

      const text = cleanCellText(cell.innerText || cell.textContent || '');
      if (!text || text === '—') return;

      event.preventDefault();
      void copyCellValue(text).then((ok) => {
        if (!ok) return;
        if (cell.isConnected) {
          cell.classList.add('erp-cell-copied');
          window.setTimeout(() => cell.classList.remove('erp-cell-copied'), 450);
        }
        onCopiedRef.current?.(text);
      });
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const onMouseOver = useCallback((event: MouseEvent<HTMLElement>) => {
    const target = event.target instanceof HTMLElement ? event.target : null;
    hoveredRef.current = target?.closest<HTMLElement>('td, th, [data-cell]') ?? null;
  }, []);

  const onMouseLeave = useCallback(() => {
    hoveredRef.current = null;
  }, []);

  return { onMouseOver, onMouseLeave };
}
