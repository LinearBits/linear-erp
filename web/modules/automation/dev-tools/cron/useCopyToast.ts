import { useCallback, useEffect, useRef, useState } from 'react';

export type CopyKind = 'expression' | 'line' | 'snippet' | 'share' | 'runs';

const COPY_LABEL: Record<CopyKind, string> = {
  expression: 'Expression copied',
  line: 'Crontab line copied',
  snippet: 'Snippet copied',
  share: 'Link copied',
  runs: 'Next runs copied',
};

/**
 * Copying with a toast: the copied kind ticks for a moment, a failed copy says
 * how to copy by hand, and every toast clears itself.
 */
export function useCopyToast() {
  const [copied, setCopied] = useState<CopyKind | null>(null);
  const [copyFailed, setCopyFailed] = useState(false);
  const [toast, setToast] = useState('');
  const toastTimer = useRef<number | undefined>(undefined);

  const showToast = useCallback((message: string) => {
    window.clearTimeout(toastTimer.current);
    setToast('');
    window.setTimeout(() => setToast(message), 0);
    toastTimer.current = window.setTimeout(() => setToast(''), 1800);
  }, []);

  useEffect(() => () => window.clearTimeout(toastTimer.current), []);

  const copy = useCallback(
    (text: string, kind: CopyKind) => {
      const done = () => {
        setCopied(kind);
        setCopyFailed(false);
        showToast(COPY_LABEL[kind]);
        window.setTimeout(() => setCopied((c) => (c === kind ? null : c)), 1800);
      };
      const fail = () => {
        setCopyFailed(true);
        showToast('Copy failed — select the text and press ⌘C');
        window.setTimeout(() => setCopyFailed(false), 1800);
      };

      // Branch synchronously: a fallback reached in a rejected microtask is
      // outside the user gesture, which is exactly when WebKit refuses it.
      if (!navigator.clipboard?.writeText) {
        const area = document.createElement('textarea');
        area.value = text;
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.appendChild(area);
        area.select();
        let ok = false;
        try {
          ok = document.execCommand('copy');
        } catch {
          ok = false;
        }
        area.remove();
        if (ok) done();
        else fail();
        return;
      }
      navigator.clipboard.writeText(text).then(done, fail);
    },
    [showToast],
  );

  return { copied, copyFailed, toast, showToast, copy };
}
