import { useEffect, useRef } from 'react';
import { isBehindModal, isTypingTarget } from '@erp/components/pageKeys';

/**
 * A tool's single-key shortcuts that the ERP shell also binds (`?` opens the
 * ERP shortcut list). Claimed in the capture phase so the shell, which skips
 * prevented events, leaves them to the tool while it is open.
 */
function useClaimToolKeys(keys: readonly string[]): void {
  const joined = keys.join('\u0000');
  useEffect(() => {
    const claimed = new Set(joined.split('\u0000'));
    const onKey = (event: KeyboardEvent) => {
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      if (!claimed.has(event.key) || isTypingTarget(event.target)) return;
      event.preventDefault();
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [joined]);
}

/** True while focus sits in a confirm dialog, which board shortcuts must not act behind. */
export function inConfirmDialog(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest('[role="alertdialog"]') !== null;
}

/** True for a bare letter shortcut (no modifiers) pressed outside a text field. */
export function isBareKey(event: KeyboardEvent, key: string): boolean {
  if (event.metaKey || event.ctrlKey || event.altKey) return false;
  return (
    event.key.toLowerCase() === key &&
    !isTypingTarget(event.target) &&
    !inConfirmDialog(event.target)
  );
}

const TOOL_KEYS = ['?'];

export interface BoardKeyHandlers {
  /** The command palette is open; it owns the keyboard. */
  readonly paletteOpen: boolean;
  /** The shortcuts list is open; `?` and Escape still reach the board to close it. */
  readonly shortcutsOpen: boolean;
  readonly onEscape: () => void;
  readonly onToggleShortcuts: () => void;
  readonly onTogglePalette: () => void;
  /** `←`/`→` with the direction, and whether Shift was held. */
  readonly onArrow: (direction: -1 | 1, shift: boolean) => void;
  /** Bare letter shortcuts, keyed by the lower-case letter. */
  readonly letters: Readonly<Record<string, () => void>>;
}

/**
 * A puzzle board's single-key shortcuts. They never fire while typing, inside a
 * confirm dialog, or behind any modal (the shortcuts list itself only answers
 * to `?` and Escape, so it can be closed again).
 */
export function useBoardKeys(handlers: BoardKeyHandlers): void {
  const ref = useRef(handlers);
  ref.current = handlers;

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'SELECT' ||
          target.tagName === 'TEXTAREA' ||
          target.isContentEditable)
      ) {
        return;
      }
      const current = ref.current;
      if (current.paletteOpen || inConfirmDialog(target)) return;
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      const key = event.key;
      const closesOwnList = current.shortcutsOpen && (key === '?' || key === 'Escape');
      if (isBehindModal() && !closesOwnList) return;
      if (key === 'Escape') {
        current.onEscape();
        return;
      }
      const shortcut = key.length === 1 ? key.toLowerCase() : key;
      if (shortcut === '?') current.onToggleShortcuts();
      else if (shortcut === 'ArrowLeft' || shortcut === 'ArrowRight') {
        event.preventDefault();
        current.onArrow(shortcut === 'ArrowLeft' ? -1 : 1, event.shiftKey);
      } else current.letters[shortcut]?.();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  useClaimToolKeys(TOOL_KEYS);

  useEffect(() => {
    const onPaletteKey = (event: KeyboardEvent) => {
      if (!isBareKey(event, 'k')) return;
      if (!ref.current.paletteOpen && isBehindModal()) return;
      event.preventDefault();
      ref.current.onTogglePalette();
    };
    window.addEventListener('keydown', onPaletteKey);
    return () => window.removeEventListener('keydown', onPaletteKey);
  }, []);
}
