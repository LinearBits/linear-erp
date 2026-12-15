import { useCallback, useEffect, useRef, useState } from 'react';
import { parkCart, parkedStorageKey, parseParked, removeParked, type ParkedCart } from './parked';
import { createWedgeDetector } from './scanner';

/**
 * Browser-side till helpers: the parked carts this browser holds for a
 * register, and the keyboard-wedge scanner listener.
 */

function readStore(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStore(key: string, list: readonly ParkedCart[]): boolean {
  try {
    if (list.length === 0) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, JSON.stringify(list));
    return true;
  } catch {
    return false;
  }
}

/** Parked carts for one register, kept in step with other tabs of this browser. */
export function useParkedCarts(registerId: string) {
  const key = parkedStorageKey(registerId);
  const [list, setList] = useState<readonly ParkedCart[]>(() =>
    registerId ? parseParked(readStore(key), registerId) : [],
  );
  // Calls in one handler (take, then park the cart being swapped out) build on each other.
  const latest = useRef(list);

  useEffect(() => {
    const load = (raw: string | null) => {
      const next = registerId ? parseParked(raw, registerId) : [];
      latest.current = next;
      setList(next);
    };
    load(readStore(key));
    const onStorage = (event: StorageEvent) => {
      if (event.key === key) load(event.newValue);
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [key, registerId]);

  const commit = useCallback(
    (next: readonly ParkedCart[]): boolean => {
      if (!writeStore(key, next)) return false;
      latest.current = next;
      setList(next);
      return true;
    },
    [key],
  );

  return {
    carts: list,
    /** Parks a cart; false when this browser would not store it. */
    park: (cart: ParkedCart): boolean => {
      const next = parkCart(latest.current, cart);
      return next !== latest.current && commit(next);
    },
    take: (id: string, replacement: ParkedCart | null = null): ParkedCart | null => {
      const found = latest.current.find((c) => c.id === id) ?? null;
      if (found) {
        const remaining = removeParked(latest.current, id);
        const next = replacement ? parkCart(remaining, replacement) : remaining;
        if ((replacement && next === remaining) || !commit(next)) return null;
      }
      return found;
    },
    drop: (id: string): boolean => commit(removeParked(latest.current, id)),
  };
}

function typingTarget(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof HTMLElement)) return null;
  if (target.isContentEditable) return target;
  return target.closest('input, textarea, select');
}

/**
 * Listens for scanner bursts anywhere on the page. A burst typed into a text
 * field is a scan only in a field marked `data-pos-scan` (the product
 * search), so a code never lands in a note or an amount box by accident.
 */
export function useWedgeScanner(onScan: (code: string) => void, enabled: boolean): void {
  const handler = useRef(onScan);
  handler.current = onScan;
  useEffect(() => {
    if (!enabled) return undefined;
    const detector = createWedgeDetector();
    const onKey = (event: KeyboardEvent) => {
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      const field = typingTarget(event.target);
      if (field && !field.hasAttribute('data-pos-scan')) {
        detector.reset();
        return;
      }
      const code = detector.feed(event.key, event.timeStamp || performance.now());
      if (code) {
        // The field's own Enter handler sees `defaultPrevented` and leaves the scan alone.
        event.preventDefault();
        handler.current(code);
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [enabled]);
}
