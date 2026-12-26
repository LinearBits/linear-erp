import { useState } from 'react';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { prettyJson } from '../lib/runTimeline';

/** Indented JSON in a bounded, scrollable panel with a copy button. */
export function JsonBlock({ label, value }: { readonly label: string; readonly value: unknown }) {
  const [copied, setCopied] = useState(false);
  const json = prettyJson(value);
  const copy = () => {
    void navigator.clipboard?.writeText(json).then(
      () => {
        setCopied(true);
        announce(`${label} copied.`);
        window.setTimeout(() => setCopied(false), 1500);
      },
      () => undefined,
    );
  };
  return (
    <div className={cn(RADIUS_CTRL, 'relative border border-edge bg-panel2')}>
      <button
        tabIndex={0}
        type="button"
        onClick={copy}
        aria-label={copied ? `${label} copied` : `Copy ${label.toLowerCase()}`}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          'absolute end-1.5 top-1.5 grid size-7 place-items-center bg-panel2 text-ink3 hover:bg-panel hover:text-ink',
        )}
      >
        {copied ? (
          <CheckIcon aria-hidden="true" className="size-3.5 text-good" />
        ) : (
          <CopyIcon aria-hidden="true" className="size-3.5" />
        )}
      </button>
      <pre
        tabIndex={0}
        aria-label={label}
        className={cn(
          chromeText.xs,
          focusRing,
          'max-h-72 overflow-auto p-2.5 pe-10 font-mono whitespace-pre text-ink2',
        )}
      >
        {json}
      </pre>
    </div>
  );
}
