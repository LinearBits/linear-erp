import { useCallback, useEffect, useRef, useState } from 'react';
import { announce } from '@linearbits/sdk/ui';

const TICK_MS = 1400;

/**
 * Copies text and ticks the control that asked (`copied` holds its id) for a
 * moment. The tick is silent, so the outcome is announced too; a copy the
 * browser refuses drops the tick and says how to copy by hand.
 */
export function useCopied() {
  const [copied, setCopied] = useState<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const copy = useCallback((value: string, id: string) => {
    setCopied(id);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(null), TICK_MS);
    const failed = () => {
      setCopied((current) => (current === id ? null : current));
      announce('Could not copy. Select the text and copy it by hand.');
    };
    const clipboard = typeof navigator === 'undefined' ? undefined : navigator.clipboard;
    if (!clipboard?.writeText) {
      failed();
      return;
    }
    clipboard.writeText(value).then(() => announce('Copied to the clipboard.'), failed);
  }, []);

  return { copied, copy } as const;
}
