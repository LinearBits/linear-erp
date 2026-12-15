import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { ReactPortal } from 'react';
import { createPortal } from 'react-dom';
import { studioPortalRoot } from '../../lib/portalRoot';
import { isRestoringFocus } from '../../hooks/useModalDialog';
import {
  ariaKeyShortcut,
  clampTooltipLeft,
  detectShortcutPlatform,
  formatShortcut,
  type ShortcutPlatform,
} from '../editor/editorChrome';
import type { JSX } from 'react';

const PLATFORM = detectShortcutPlatform();

/** How long the pointer rests on a control before its tooltip appears. */
export const TOOLTIP_DELAY_MS = 450;
/**
 * After a tooltip hides, the next one still shows at once for this long, so
 * sweeping across neighbouring buttons doesn't wait again for each.
 */
export const TOOLTIP_GRACE_MS = 300;
const GAP_PX = 8;
const MARGIN_PX = 8;

/**
 * Marks a strip of controls, such as the studio toolbar, where tooltips keep
 * showing at once for as long as the pointer stays inside it.
 */
export const tooltipGroupProps = { 'data-tip-group': '' } as const;

export interface TooltipAttributes {
  'data-tip': string;
  'data-tip-shortcut'?: string | undefined;
  'aria-keyshortcuts'?: string | undefined;
}

/**
 * Props that give a control the shared tooltip, plus its shortcut in a <kbd>
 * ("mod+z" reads ⌘Z on macOS and Ctrl+Z elsewhere). Keep the control's
 * aria-label: the tooltip is hidden from assistive technology.
 */
export function tooltipProps(
  label: string,
  combo?: string,
  platform: ShortcutPlatform = PLATFORM,
): TooltipAttributes {
  return {
    'data-tip': label,
    'data-tip-shortcut': combo ? formatShortcut(combo, platform) : undefined,
    'aria-keyshortcuts': combo ? ariaKeyShortcut(combo, platform) : undefined,
  };
}

export interface TooltipRect {
  left: number;
  top: number;
  width: number;
  height: number;
  bottom: number;
}

export interface TooltipPlacement {
  left: number;
  top: number;
  side: 'top' | 'bottom';
}

/**
 * Centres the tooltip under its control, or above it when the viewport has no
 * room below, and keeps it inside the viewport either way.
 */
export function placeTooltip(
  anchor: TooltipRect,
  size: { width: number; height: number },
  viewport: { width: number; height: number },
): TooltipPlacement {
  const left = clampTooltipLeft(
    anchor.left + anchor.width / 2,
    size.width,
    viewport.width,
    MARGIN_PX,
  );
  const below = anchor.bottom + GAP_PX;
  const above = anchor.top - GAP_PX - size.height;
  const lowest = viewport.height - MARGIN_PX - size.height;
  if (below <= lowest) return { left, top: below, side: 'bottom' };
  if (above >= MARGIN_PX) return { left, top: above, side: 'top' };
  // Too tall for either side: stay on screen on the roomier one.
  return viewport.height - anchor.bottom >= anchor.top
    ? { left, top: Math.max(MARGIN_PX, lowest), side: 'bottom' }
    : { left, top: MARGIN_PX, side: 'top' };
}

export interface TooltipOwner {
  hide(): void;
}

/** Tracks the one tooltip on screen; claiming the slot hides the previous. */
export function createTooltipSlot() {
  let owner: TooltipOwner | null = null;
  return {
    claim(next: TooltipOwner): void {
      const previous = owner;
      owner = next;
      if (previous && previous !== next) previous.hide();
    },
    release(done: TooltipOwner): void {
      if (owner === done) owner = null;
    },
    get owner(): TooltipOwner | null {
      return owner;
    },
  };
}

const appSlot = createTooltipSlot();

export interface TooltipState {
  label: string;
  shortcut: string | null;
  anchor: TooltipRect;
}

export interface TooltipView {
  show(state: TooltipState): void;
  hide(): void;
  /** Watches the control for label changes and removal, or stops (null). */
  watch?: ((anchor: Element | null) => void) | undefined;
}

export interface TooltipController {
  /**
   * `moved` is false when content moved under a resting pointer (layout or
   * scroll) rather than the pointer itself.
   */
  pointerOver(
    target: EventTarget | null,
    pointerType: string,
    buttons: number,
    moved?: boolean,
  ): void;
  pointerLeftWindow(): void;
  pointerDown(): void;
  /** `restoring`: an overlay handing focus back, not the user moving it. */
  focusIn(target: EventTarget | null, restoring?: boolean): void;
  focusOut(target: EventTarget | null): void;
  keyDown(key: string): void;
  /** Wheel, resize or the window losing focus. */
  dismiss(cool: boolean): void;
  /** Something scrolled: a tooltip whose control moved goes away. */
  scrolled(): void;
  /** The DOM changed: follow the control's label, or hide if it is gone. */
  refresh(): void;
  dispose(): void;
}

type Source = 'pointer' | 'focus';

function isElement(target: EventTarget | null | undefined): target is Element {
  return (
    target !== null && target !== undefined && typeof (target as Element).closest === 'function'
  );
}

function tipTarget(target: EventTarget | null): Element | null {
  return isElement(target) ? target.closest('[data-tip]') : null;
}

function focusVisible(element: Element): boolean {
  try {
    return element.matches(':focus-visible');
  } catch {
    return false;
  }
}

/** What the control reads on screen, leaving out screen-reader-only copy. */
function visibleText(element: Element): string {
  const doc = element.ownerDocument as Document | null | undefined;
  let text = '';
  if (typeof doc?.createTreeWalker !== 'function') {
    text = (element as HTMLElement).innerText ?? '';
  } else {
    const walker = doc.createTreeWalker(element, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const box = node.parentElement?.getBoundingClientRect();
      if (box && box.width > 1 && box.height > 1) text += node.nodeValue ?? '';
    }
  }
  return text.replace(/\s+/g, ' ').trim();
}

function rectOf(element: Element): TooltipRect {
  const { left, top, width, height, bottom } = element.getBoundingClientRect();
  return { left, top, width, height, bottom };
}

function moved(a: TooltipRect, b: TooltipRect): boolean {
  return (
    Math.abs(a.left - b.left) > 0.5 ||
    Math.abs(a.top - b.top) > 0.5 ||
    Math.abs(a.width - b.width) > 0.5 ||
    Math.abs(a.height - b.height) > 0.5
  );
}

/**
 * The tooltip's behaviour, kept apart from the DOM wiring: a delay before the
 * first tooltip, then instant ones while the pointer stays among controls;
 * keyboard focus shows one at once; pressing, scrolling, Escape and blur hide.
 */
export function createTooltipController(
  view: TooltipView,
  {
    slot = appSlot,
    delayMs = TOOLTIP_DELAY_MS,
    graceMs = TOOLTIP_GRACE_MS,
  }: {
    slot?: ReturnType<typeof createTooltipSlot> | undefined;
    delayMs?: number | undefined;
    graceMs?: number | undefined;
  } = {},
): TooltipController {
  let current: Element | null = null;
  let source: Source | null = null;
  let shown: TooltipState | null = null;
  let revealTimer: ReturnType<typeof setTimeout> | undefined;
  let coolTimer: ReturnType<typeof setTimeout> | undefined;
  let warm = false;
  let warmGroup: Element | null = null;
  let pointerAt: Element | null = null;

  const owner: TooltipOwner = {
    // Another tooltip took over the screen.
    hide() {
      clearTimeout(revealTimer);
      current = null;
      source = null;
      if (shown) {
        shown = null;
        view.watch?.(null);
        view.hide();
      }
    },
  };

  const pointerInWarmGroup = () =>
    warmGroup !== null && pointerAt !== null && warmGroup.contains(pointerAt);

  const cool = () => {
    clearTimeout(coolTimer);
    coolTimer = undefined;
    warm = false;
    warmGroup = null;
  };

  const scheduleCool = () => {
    if (!warm || coolTimer !== undefined) return;
    coolTimer = setTimeout(cool, graceMs);
  };

  const keepWarm = () => {
    clearTimeout(coolTimer);
    coolTimer = undefined;
  };

  const reveal = (element: Element) => {
    const label = element.getAttribute('data-tip');
    const shortcut = element.getAttribute('data-tip-shortcut');
    if (!label || !element.isConnected) return;
    // A control whose visible label already says it all, like a header tab
    // that only drops its label on narrow screens, needs no tooltip.
    if (!shortcut && visibleText(element) === label) return;
    warm = true;
    warmGroup = element.closest('[data-tip-group]');
    keepWarm();
    shown = { label, shortcut, anchor: rectOf(element) };
    slot.claim(owner);
    view.watch?.(element);
    view.show(shown);
  };

  const show = (element: Element, from: Source, immediate: boolean) => {
    clearTimeout(revealTimer);
    current = element;
    source = from;
    if (immediate || warm) reveal(element);
    else revealTimer = setTimeout(() => reveal(element), delayMs);
  };

  const hide = (thenCool: boolean) => {
    clearTimeout(revealTimer);
    current = null;
    source = null;
    if (shown) {
      shown = null;
      slot.release(owner);
      view.watch?.(null);
      view.hide();
    }
    if (thenCool) cool();
    else if (!pointerInWarmGroup()) scheduleCool();
  };

  return {
    pointerOver(target, pointerType, buttons, pointerMoved = true) {
      // Touch has no hover, and a drag in progress shouldn't collect tooltips.
      if (pointerType === 'touch' || buttons !== 0) return;
      pointerAt = isElement(target) ? target : null;
      const tip = tipTarget(target);
      if (!pointerMoved) {
        // Let go of a control that slid away, but don't pop up whichever one
        // slid in under the pointer, like a native tooltip.
        if (current && source === 'pointer' && tip !== current) hide(false);
        return;
      }
      if (tip) {
        keepWarm();
        if (tip !== current) show(tip, 'pointer', false);
        return;
      }
      if (current && source === 'pointer') {
        hide(false);
        return;
      }
      if (pointerInWarmGroup()) keepWarm();
      else scheduleCool();
    },
    pointerLeftWindow() {
      pointerAt = null;
      hide(true);
    },
    pointerDown() {
      hide(false);
    },
    focusIn(target, restoring = false) {
      const tip = tipTarget(target);
      if (tip && !restoring && isElement(target) && focusVisible(target)) {
        show(tip, 'focus', true);
      }
    },
    focusOut(target) {
      if (current && isElement(target) && current.contains(target)) {
        hide(false);
      }
    },
    keyDown(key) {
      if (key === 'Escape' && current) hide(true);
    },
    dismiss(thenCool) {
      if (current || thenCool) hide(thenCool);
    },
    scrolled() {
      // A pending tooltip measures its control when it appears, and focus
      // scrolling a control into view has already moved it by then.
      if (current && shown && moved(rectOf(current), shown.anchor)) {
        hide(false);
      }
    },
    refresh() {
      if (!current) return;
      if (!current.isConnected) {
        hide(false);
        return;
      }
      if (!shown) return;
      const label = current.getAttribute('data-tip');
      const anchor = rectOf(current);
      if (!label || (anchor.width === 0 && anchor.height === 0)) {
        hide(false);
        return;
      }
      const shortcut = current.getAttribute('data-tip-shortcut');
      if (label !== shown.label || shortcut !== shown.shortcut || moved(anchor, shown.anchor)) {
        shown = { label, shortcut, anchor };
        view.show(shown);
      }
    },
    dispose() {
      hide(true);
      pointerAt = null;
    },
  };
}

/**
 * The app's one tooltip: any element with `tooltipProps()` gets it, however
 * it is reached. Render the returned portal once, near the app root.
 */
function useTooltip(): ReactPortal | null {
  const [tooltip, setTooltip] = useState<TooltipState | null>(null);
  const nodeRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let observer: MutationObserver | null = null;
    const controller = createTooltipController({
      show: setTooltip,
      hide: () => setTooltip(null),
      watch(anchor) {
        observer?.disconnect();
        if (!anchor) return;
        observer ??= new MutationObserver(() => controller.refresh());
        observer.observe(document.body, { childList: true, subtree: true });
        observer.observe(anchor, {
          attributes: true,
          attributeFilter: ['data-tip', 'data-tip-shortcut'],
        });
      },
    });
    const stops: Array<() => void> = [];
    const on = <K extends keyof WindowEventMap>(
      type: K,
      listener: (event: WindowEventMap[K]) => void,
      capture = true,
    ) => {
      // Capture on the window: dialogs and menus stop some of these events.
      const options = { capture, passive: true };
      window.addEventListener(type, listener, options);
      stops.push(() => window.removeEventListener(type, listener, options));
    };
    // Boundary events fire before the move they belong to, so an unchanged
    // position means the page moved under a resting pointer.
    let lastX = Number.NaN;
    let lastY = Number.NaN;
    const track = (event: PointerEvent) => {
      const moved = Number.isNaN(lastX) || event.clientX !== lastX || event.clientY !== lastY;
      lastX = event.clientX;
      lastY = event.clientY;
      return moved;
    };
    on('pointermove', track);
    on('pointerover', (event) => {
      const moved = track(event);
      controller.pointerOver(event.target, event.pointerType, event.buttons, moved);
    });
    on('pointerout', (event) => {
      if (event.relatedTarget === null) controller.pointerLeftWindow();
    });
    on('pointerdown', () => controller.pointerDown());
    on('focusin', (event) => controller.focusIn(event.target, isRestoringFocus()));
    on('focusout', (event) => controller.focusOut(event.target));
    on('keydown', (event) => controller.keyDown(event.key));
    on('wheel', () => controller.dismiss(false));
    on('resize', () => controller.dismiss(false));
    on('scroll', () => controller.scrolled());
    // Bubbling only, so this is the window itself losing focus.
    on('blur', () => controller.dismiss(true), false);
    return () => {
      for (const stop of stops) stop();
      observer?.disconnect();
      controller.dispose();
    };
  }, []);

  useLayoutEffect(() => {
    const node = nodeRef.current;
    if (!node || !tooltip) return;
    const root = document.documentElement;
    const place = placeTooltip(
      tooltip.anchor,
      { width: node.offsetWidth, height: node.offsetHeight },
      { width: root.clientWidth, height: root.clientHeight },
    );
    node.style.left = `${place.left}px`;
    node.style.top = `${place.top}px`;
    node.dataset.side = place.side;
  }, [tooltip]);

  return tooltip
    ? createPortal(
        <div ref={nodeRef} className="tooltip" aria-hidden="true">
          <span>{tooltip.label}</span>
          {tooltip.shortcut ? <kbd>{tooltip.shortcut}</kbd> : null}
        </div>,
        studioPortalRoot(),
      )
    : null;
}

/** Mount once: shows the tooltip for every `tooltipProps()` control. */
export function TooltipHost(): JSX.Element | null {
  return useTooltip();
}
