import { useLayoutEffect, type RefObject } from 'react';

/** Never squeeze a pinned panel below this, however short the window. */
const MIN_HEIGHT = 240;

/**
 * Keeps `--pos-fit-height` on `ref` equal to the visible height of the page body
 * that scrolls it (less that body's top and bottom padding), so a sticky panel
 * can cap itself to the screen and scroll inside instead of running off it.
 */
export function useFitToScroller(ref: RefObject<HTMLElement | null>, enabled: boolean): void {
  useLayoutEffect(() => {
    const el = ref.current;
    if (!enabled || !el) return undefined;
    const scroller = el.closest<HTMLElement>('.erp-page__body');
    if (!scroller) return undefined;
    const fit = () => {
      const style = getComputedStyle(scroller);
      const padding = (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0);
      el.style.setProperty(
        '--pos-fit-height',
        `${Math.max(MIN_HEIGHT, scroller.clientHeight - padding)}px`,
      );
    };
    fit();
    if (typeof ResizeObserver === 'undefined') return undefined;
    const observer = new ResizeObserver(fit);
    observer.observe(scroller);
    return () => observer.disconnect();
  }, [ref, enabled]);
}
