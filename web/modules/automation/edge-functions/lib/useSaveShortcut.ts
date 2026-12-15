import { useEffect, useRef } from 'react';
import { isBehindModal } from '@erp/components/pageKeys';

/**
 * Calls the latest `onSave` on ⌘S / Ctrl+S anywhere on the page, even while
 * typing. Behind an open dialog the browser's save is still held off, but
 * nothing is saved.
 */
export function useSaveShortcut(onSave: () => void): void {
  const latest = useRef(onSave);
  useEffect(() => {
    latest.current = onSave;
  });
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
        event.preventDefault();
        if (!isBehindModal()) latest.current();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
}
