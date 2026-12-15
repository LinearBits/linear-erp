import { useLayoutEffect, useState, type RefObject } from 'react';
import { scrollHostOf, scrollMetrics } from '../lib/scrollHost';

/**
 * Keeps the sticky toolbar flush under whatever header is mounted (its height
 * and the toolbar's go to --pt-tg-header-h / --pt-tg-toolbar-h) and reports
 * whether the toolbar is stuck, so it can cast its shadow.
 */
export function useStickyToolbar(
  rootRef: RefObject<HTMLDivElement | null>,
  mainRef: RefObject<HTMLElement | null>,
  toolbarRef: RefObject<HTMLDivElement | null>,
): boolean {
  const [stuck, setStuck] = useState(false);
  useLayoutEffect(() => {
    const root = rootRef.current;
    const toolbar = toolbarRef.current;
    if (!root || !toolbar) return;
    const header = root.firstElementChild;
    const scroller = scrollHostOf(root);
    const update = () => {
      let headerHeight = 0;
      if (header instanceof HTMLElement && header !== mainRef.current) {
        const position = getComputedStyle(header).position;
        if (position === 'sticky' || position === 'fixed') {
          headerHeight = header.offsetHeight;
        }
      }
      root.style.setProperty('--pt-tg-header-h', `${headerHeight}px`);
      root.style.setProperty('--pt-tg-toolbar-h', `${toolbar.offsetHeight}px`);
      const { scrollTop, top } = scrollMetrics(scroller);
      setStuck(scrollTop > 0 && toolbar.getBoundingClientRect().top - top <= headerHeight + 0.5);
    };
    const scrollTarget: HTMLElement | Window = scroller ?? window;
    update();
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(update);
    if (header instanceof HTMLElement) observer?.observe(header);
    observer?.observe(toolbar);
    scrollTarget.addEventListener('scroll', update, { passive: true });
    return () => {
      observer?.disconnect();
      scrollTarget.removeEventListener('scroll', update);
    };
  }, [rootRef, mainRef, toolbarRef]);
  return stuck;
}

/** Scrolls the results back under the stuck toolbar, so a new filter starts at its top. */
export function scrollResultsToTop(root: HTMLDivElement, toolbar: HTMLDivElement): void {
  const headerHeight = Number.parseFloat(root.style.getPropertyValue('--pt-tg-header-h')) || 0;
  const sentinel = toolbar.previousElementSibling;
  if (!(sentinel instanceof HTMLElement)) return;
  const scroller = scrollHostOf(root);
  const { scrollTop, top: scrollerTop } = scrollMetrics(scroller);
  const top = sentinel.getBoundingClientRect().bottom - scrollerTop + scrollTop - headerHeight;
  if (scrollTop > top) (scroller ?? window).scrollTo({ top });
}

/** The grid's first column width, rounded down to 8px, re-measured as the grid resizes. */
export function useGridCellWidth(grid: HTMLElement | null, density: string): number {
  const [cellWidth, setCellWidth] = useState(0);
  useLayoutEffect(() => {
    if (!grid) return;
    const measure = () => {
      const first = getComputedStyle(grid).gridTemplateColumns.trim().split(/\s+/)[0];
      const width = Number.parseFloat(first ?? '');
      if (Number.isFinite(width)) setCellWidth(Math.floor(width / 8) * 8);
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(grid);
    return () => observer.disconnect();
  }, [grid, density]);
  return cellWidth;
}

/** The preview box a card draws its template into, for the card density and measured cell. */
export function cardPreviewBox(
  density: 'compact' | 'comfortable',
  cellWidth: number,
): { width: number; height: number } {
  return density === 'compact'
    ? { width: Math.min(220, Math.max(96, (cellWidth || 176) - 36)), height: 92 }
    : { width: Math.min(300, Math.max(140, (cellWidth || 248) - 52)), height: 150 };
}
