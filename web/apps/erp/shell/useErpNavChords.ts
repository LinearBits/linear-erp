import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { isBehindModal, isPopupOpen, isTypingTarget } from '@erp/components/pageKeys';
import {
  availableNavChords,
  resolveNavChord,
  type ErpNavChord,
} from '@erp/kit/navChords';

const CHORD_TIMEOUT_MS = 1800;

export interface ErpNavChordState {
  readonly pending: boolean;
  readonly chords: readonly ErpNavChord[];
  readonly cancel: () => void;
}

/**
 * Listens for two-key `g` + letter navigation chords (ported from archived
 * linear-erp `useGlobalNavigationShortcuts`). Pressing `g` opens a 1.8s window
 * that auto-dismisses on timeout, outside pointer clicks, or window blur;
 * pressing a destination letter navigates immediately via `navigateToAppUrl`.
 */
export function useErpNavChords(
  visibleModuleIds: ReadonlySet<string> | null,
  enabled: boolean = true,
): ErpNavChordState {
  const [pending, setPending] = useState(false);
  const pendingRef = useRef(false);
  const chords = useMemo(() => availableNavChords(visibleModuleIds), [visibleModuleIds]);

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

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || isBehindModal() || isPopupOpen()) {
        if (pendingRef.current) setPendingState(false);
        return;
      }
      if (event.metaKey || event.ctrlKey || event.altKey || isTypingTarget(event.target)) return;

      if (pendingRef.current) {
        if (event.key === 'Escape') {
          event.preventDefault();
          setPendingState(false);
          return;
        }
        const match = resolveNavChord(event.key, chords);
        setPendingState(false);
        if (match) {
          event.preventDefault();
          navigateToAppUrl(match.href);
        }
        return;
      }

      if (event.key === 'g' && !event.shiftKey) {
        event.preventDefault();
        setPendingState(true);
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [enabled, chords, setPendingState]);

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

  return { pending, chords, cancel };
}
