import { useCallback, useEffect, useRef, useState } from 'react';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { isBehindModal, isPopupOpen, isTypingTarget } from '@erp/components/pageKeys';
import { resolveNavChord, type NavChord } from '@erp/kit/navChords';

const CHORD_TIMEOUT_MS = 1800;
const MODIFIER_KEYS: ReadonlySet<string> = new Set(['Shift', 'Control', 'Alt', 'Meta']);

export interface NavChordState {
  readonly pending: boolean;
  readonly cancel: () => void;
}

/**
 * Two-key `g` + letter navigation for the sidebar on screen. Pressing `g` opens
 * a 1.8s window that closes on timeout, outside pointer clicks, or window blur;
 * a destination letter navigates via `navigateToAppUrl`. The second key is read
 * in the capture phase, so a page's own single-key shortcut on the same letter
 * cannot take it.
 */
export function useNavChords(chords: readonly NavChord[], enabled: boolean = true): NavChordState {
  const [pending, setPending] = useState(false);
  const pendingRef = useRef(false);
  const chordsRef = useRef(chords);
  chordsRef.current = chords;

  const setPendingState = useCallback((next: boolean) => {
    pendingRef.current = next;
    setPending(next);
  }, []);

  const cancel = useCallback(() => setPendingState(false), [setPendingState]);

  useEffect(() => {
    if (!enabled) {
      setPendingState(false);
      return undefined;
    }

    const onSecondKey = (event: KeyboardEvent) => {
      if (!pendingRef.current || event.repeat || MODIFIER_KEYS.has(event.key)) return;
      setPendingState(false);
      if (event.metaKey || event.ctrlKey || event.altKey || isTypingTarget(event.target)) return;
      if (isBehindModal() || isPopupOpen()) return;
      const match = resolveNavChord(event.key, chordsRef.current);
      if (!match && event.key !== 'Escape') return;
      event.preventDefault();
      event.stopImmediatePropagation();
      if (match) navigateToAppUrl(match.href);
    };

    const onFirstKey = (event: KeyboardEvent) => {
      if (event.key !== 'g' || event.shiftKey || event.defaultPrevented || event.repeat) return;
      // The register covers the sidebar, and a scanner types letters too.
      if (document.documentElement.dataset['posRegister']) return;
      if (event.metaKey || event.ctrlKey || event.altKey || isTypingTarget(event.target)) return;
      if (chordsRef.current.length === 0 || isBehindModal() || isPopupOpen()) return;
      event.preventDefault();
      setPendingState(true);
    };

    window.addEventListener('keydown', onSecondKey, true);
    window.addEventListener('keydown', onFirstKey);
    return () => {
      window.removeEventListener('keydown', onSecondKey, true);
      window.removeEventListener('keydown', onFirstKey);
    };
  }, [enabled, setPendingState]);

  useEffect(() => {
    if (!pending) return undefined;
    const timer = setTimeout(() => setPendingState(false), CHORD_TIMEOUT_MS);
    const dismiss = () => setPendingState(false);
    window.addEventListener('pointerdown', dismiss, true);
    window.addEventListener('blur', dismiss);
    return () => {
      clearTimeout(timer);
      window.removeEventListener('pointerdown', dismiss, true);
      window.removeEventListener('blur', dismiss);
    };
  }, [pending, setPendingState]);

  return { pending, cancel };
}
