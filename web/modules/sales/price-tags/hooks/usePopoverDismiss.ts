import { useEffect, useRef, type RefObject } from 'react';
import { focusableElements } from './useModalDialog';

/**
 * Keeps an inline popover dismissible and keyboard-contained. Escape is
 * listened for on the window the way useModalDialog does it, so it still
 * closes the popover once Tab has moved focus past the last control — and Tab
 * cycles within the popover rather than leaving an open one behind.
 */
export function usePopoverDismiss<T extends HTMLElement>(
  onDismiss: () => void,
): RefObject<T | null> {
  const popoverRef = useRef<T>(null);
  const dismissRef = useRef(onDismiss);
  dismissRef.current = onDismiss;

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        dismissRef.current();
        return;
      }
      if (event.key !== 'Tab') return;
      const popover = popoverRef.current;
      if (!popover) return;
      const focusable = focusableElements(popover);
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      const active = document.activeElement;
      if (event.shiftKey && (active === first || !popover.contains(active))) {
        event.preventDefault();
        last!.focus();
      } else if (!event.shiftKey && (active === last || !popover.contains(active))) {
        event.preventDefault();
        first!.focus();
      }
    };

    window.addEventListener('keydown', handleKeyDown, true);
    return () => window.removeEventListener('keydown', handleKeyDown, true);
  }, []);

  return popoverRef;
}
