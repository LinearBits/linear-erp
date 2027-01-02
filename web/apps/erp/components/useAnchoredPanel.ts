import { useEffectEvent, useLayoutEffect, useState, type RefObject } from 'react';

const PANEL_GAP = 4;
const PANEL_MAX_HEIGHT = 256;
/** Below this much room under the field, the results open upward if there is more room above. */
const PANEL_MIN_BELOW = 160;

interface PanelPlacement {
  readonly left: number;
  readonly width: number;
  readonly top: number | null;
  readonly bottom: number | null;
  readonly maxHeight: number;
}

/**
 * Where the results sit for a field at `anchor`: under it, or above it when
 * that has more room. `visibleBottom` is where the visible viewport ends (above
 * an on-screen keyboard); `layoutHeight` is the layout viewport `bottom` measures from.
 */
export function placeResults(
  anchor: DOMRect,
  visibleBottom: number,
  layoutHeight: number = visibleBottom,
): PanelPlacement {
  const below = visibleBottom - anchor.bottom - PANEL_GAP * 2;
  const above = anchor.top - PANEL_GAP * 2;
  const upward = below < PANEL_MIN_BELOW && above > below;
  return {
    left: anchor.left,
    width: anchor.width,
    top: upward ? null : anchor.bottom + PANEL_GAP,
    bottom: upward ? layoutHeight - anchor.top + PANEL_GAP : null,
    maxHeight: Math.max(96, Math.min(PANEL_MAX_HEIGHT, upward ? above : below)),
  };
}

/** Ancestors that clip their content: the field is out of sight once it leaves any of them. */
function clippingAncestors(el: HTMLElement): HTMLElement[] {
  const out: HTMLElement[] = [];
  for (let node = el.parentElement; node && node !== document.body; node = node.parentElement) {
    const style = getComputedStyle(node);
    if (/(auto|scroll|hidden|clip)/.test(`${style.overflowY}${style.overflowX}`)) out.push(node);
  }
  return out;
}

function visibleWithin(
  rect: DOMRect,
  clips: readonly HTMLElement[],
  viewportBottom: number,
): boolean {
  if (rect.bottom <= 0 || rect.top >= viewportBottom) return false;
  return clips.every((clip) => {
    const box = clip.getBoundingClientRect();
    return rect.bottom > box.top && rect.top < box.bottom;
  });
}

const supportsPopover = () =>
  typeof HTMLElement !== 'undefined' && typeof HTMLElement.prototype.showPopover === 'function';

/**
 * Shows `panel` in the top layer, pinned to `anchor`, so no scrolling,
 * sticky, or transformed ancestor clips it. It stays in place in the DOM, so
 * focus traps, `aria-modal` sheets, and click-outside checks still see it.
 * Calls `onAnchorGone` once the field has scrolled out of the viewport.
 */
export function useAnchoredPanel(
  open: boolean,
  anchorRef: RefObject<HTMLElement | null>,
  panelRef: RefObject<HTMLElement | null>,
  onAnchorGone: () => void,
): boolean {
  const [popover] = useState(supportsPopover);
  const anchorGone = useEffectEvent(onAnchorGone);

  useLayoutEffect(() => {
    const anchor = anchorRef.current;
    const panel = panelRef.current;
    if (!open || !popover || !anchor || !panel) return undefined;
    let frame = 0;
    const clips = clippingAncestors(anchor);
    const viewport = window.visualViewport;
    const place = () => {
      frame = 0;
      const rect = anchor.getBoundingClientRect();
      const visibleBottom = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
      if (!visibleWithin(rect, clips, visibleBottom)) {
        anchorGone();
        return;
      }
      const at = placeResults(rect, visibleBottom, window.innerHeight);
      Object.assign(panel.style, {
        position: 'fixed',
        margin: '0',
        left: `${at.left}px`,
        right: 'auto',
        width: `${at.width}px`,
        top: at.top === null ? 'auto' : `${at.top}px`,
        bottom: at.bottom === null ? 'auto' : `${at.bottom}px`,
        maxHeight: `${at.maxHeight}px`,
      });
    };
    const schedule = () => {
      if (!frame) frame = window.requestAnimationFrame(place);
    };
    place();
    try {
      panel.showPopover();
    } catch {
      // Already showing, or detached mid-render: the next open shows it.
    }
    window.addEventListener('scroll', schedule, true);
    window.addEventListener('resize', schedule);
    viewport?.addEventListener('resize', schedule);
    viewport?.addEventListener('scroll', schedule);
    const resizes = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(schedule);
    resizes?.observe(anchor);
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      window.removeEventListener('scroll', schedule, true);
      window.removeEventListener('resize', schedule);
      viewport?.removeEventListener('resize', schedule);
      viewport?.removeEventListener('scroll', schedule);
      resizes?.disconnect();
      try {
        panel.hidePopover();
      } catch {
        // Removed from the DOM first, which already hid it.
      }
    };
  }, [open, popover, anchorRef, panelRef]);

  return popover;
}
