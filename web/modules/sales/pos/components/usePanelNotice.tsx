import { useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { CircleAlertIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';

const SHOWN_MS = 10_000;

/**
 * Says something over the open `panel`: a toast would sit behind its backdrop.
 * It goes with the panel, or after a while.
 */
export function usePanelNotice(panel: object | null): {
  readonly notice: ReactNode;
  readonly say: (text: string) => void;
} {
  const [said, setSaid] = useState<{ readonly text: string; readonly over: object | null } | null>(
    null,
  );
  const open = useRef(panel);
  open.current = panel;
  useEffect(() => {
    if (!said) return undefined;
    const timer = window.setTimeout(() => setSaid(null), SHOWN_MS);
    return () => window.clearTimeout(timer);
  }, [said]);

  return {
    say: (text) => setSaid({ text, over: open.current }),
    notice:
      said && panel && said.over === panel
        ? createPortal(
            <div className="pointer-events-none fixed inset-x-0 top-3 z-[90] flex justify-center px-3">
              <p
                role="alert"
                className={cn(
                  chromeText.title,
                  'flex max-w-md items-center gap-3 rounded-[var(--radius)] border border-warn bg-panel px-4 py-3 text-ink shadow-xl',
                )}
              >
                <CircleAlertIcon aria-hidden="true" className="size-5 shrink-0 text-warn" />
                {said.text}
              </p>
            </div>,
            document.body,
          )
        : null,
  };
}
