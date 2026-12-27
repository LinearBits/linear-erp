import { useEffect, useRef, type RefObject } from 'react';
import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { FOCUSABLE_SELECTOR } from '@linearbits/shared/ui/focusable';

export function focusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (element) => element.offsetParent !== null && element.getAttribute('aria-hidden') !== 'true',
  );
}

const RESTORING_FOCUS_TOKEN = createRuntimeToken<{ active: boolean }>(
  'erp:price-tags:restoring-focus',
);

const restoring = () => currentAppRuntime().get(RESTORING_FOCUS_TOKEN, () => ({ active: false }));

/**
 * Hands focus back to where it was before an overlay opened. Focus handlers can
 * ask isRestoringFocus() to tell this apart from the user tabbing there.
 */
export function restoreFocus(
  element: HTMLElement | null | undefined,
  options?: FocusOptions,
): void {
  if (!element) return;
  const state = restoring();
  state.active = true;
  try {
    element.focus(options);
  } finally {
    state.active = false;
  }
}

export function isRestoringFocus(): boolean {
  return restoring().active;
}

/** Whether the element is rendered, enabled and not hidden from assistive tech. */
export function canReceiveFocus(element: HTMLElement): boolean {
  return (
    element.offsetParent !== null &&
    !element.matches(':disabled') &&
    element.closest('[aria-hidden="true"]') === null
  );
}

/**
 * Focus resting on the page rather than on a control: the body, or the route
 * container the app focuses after navigating.
 */
const RESTING_FOCUS = 'body, .app-route';

/**
 * Hands focus back as an overlay closes. When no control had it, or the one
 * that had it can't take it back (it is gone), `fallback` names the control
 * that takes it instead.
 */
export function handBackFocus(
  previous: HTMLElement | null,
  fallback?: () => HTMLElement | null | undefined,
): void {
  if (previous && !previous.matches(RESTING_FOCUS)) {
    restoreFocus(previous);
    if (!fallback || previous.ownerDocument.activeElement === previous) return;
  }
  restoreFocus(fallback?.() ?? previous);
}

/**
 * Escape in a dialog whose fields save when left: leaves the field first, as a
 * click on Done does. The dialog unmounts with no blur of its own.
 */
export function leaveFieldThen(close: () => void): () => void {
  return () => {
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    close();
  };
}

export function useModalDialog<T extends HTMLElement>(
  open: boolean,
  onClose: () => void,
  initialFocusRef?: RefObject<HTMLElement | null>,
  /** Read on close; see handBackFocus. */
  returnFallback?: () => HTMLElement | null | undefined,
): RefObject<T | null> {
  const dialogRef = useRef<T>(null);
  const closeRef = useRef(onClose);
  const initialRef = useRef(initialFocusRef);
  const fallbackRef = useRef(returnFallback);
  closeRef.current = onClose;
  initialRef.current = initialFocusRef;
  fallbackRef.current = returnFallback;

  useEffect(() => {
    if (!open) return;
    const returnFocus =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    const frame = window.requestAnimationFrame(() => {
      const dialog = dialogRef.current;
      if (!dialog) return;
      const initial = initialRef.current?.current;
      (initial ?? focusableElements(dialog)[0] ?? dialog).focus();
    });

    const handleKeyDown = (event: KeyboardEvent) => {
      const own = dialogRef.current;
      const focused = document.activeElement?.closest('[aria-modal="true"]');
      // A question asked over this dialog answers its own keys.
      if (own && focused && !focused.contains(own) && !own.contains(focused)) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        closeRef.current();
        return;
      }
      if (event.key !== 'Tab') return;
      const dialog = dialogRef.current;
      if (!dialog) return;
      const focusable = focusableElements(dialog);
      if (focusable.length === 0) {
        event.preventDefault();
        dialog.focus();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      const active = document.activeElement;
      if (event.shiftKey && (active === first || !dialog.contains(active))) {
        event.preventDefault();
        last!.focus();
      } else if (!event.shiftKey && (active === last || !dialog.contains(active))) {
        event.preventDefault();
        first!.focus();
      }
    };

    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      window.cancelAnimationFrame(frame);
      window.removeEventListener('keydown', handleKeyDown, true);
      document.body.style.overflow = previousOverflow;
      handBackFocus(returnFocus, fallbackRef.current);
    };
  }, [open]);

  return dialogRef;
}
