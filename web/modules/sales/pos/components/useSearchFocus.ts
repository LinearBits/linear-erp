import type { RefObject } from 'react';
import { isBehindModal, isTypingTarget } from '@erp/components/pageKeys';

/** Focusing the search on a touch screen would raise its on-screen keyboard over the till. */
export const touchScreen = () => window.matchMedia?.('(pointer: coarse)').matches === true;

/** Sends the next scan or search to the product search, not to the box used last. */
export function useSearchFocus(searchRef: RefObject<HTMLInputElement | null>) {
  return () => {
    window.requestAnimationFrame(() => {
      if (isBehindModal()) return;
      const active = document.activeElement;
      if (!touchScreen()) searchRef.current?.focus();
      else if (active instanceof HTMLElement && isTypingTarget(active)) active.blur();
    });
  };
}
