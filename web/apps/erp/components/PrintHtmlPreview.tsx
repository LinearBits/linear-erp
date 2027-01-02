import { useRef, useState, type ReactNode } from 'react';
import { PrinterIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';

/**
 * Shared right-hand print preview container used across ERP print dialogs and
 * sheets. Keeps its chrome off paper (`data-print="hide"`) while framing the
 * printable output on a crisp light-paper surface.
 */
export function PrintPreviewPanel({
  label = 'Print preview',
  badge,
  hint,
  className,
  children,
}: {
  readonly label?: string | undefined;
  readonly badge?: string | undefined;
  readonly hint?: string | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <section
      aria-label={label}
      className={cn(
        'flex min-w-0 flex-col gap-2.5 rounded-[var(--radius)] border border-edge bg-panel2/60 p-3 shadow-sm print:border-0 print:bg-transparent print:p-0 print:shadow-none',
        className,
      )}
    >
      <div data-print="hide" className="flex items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <PrinterIcon className="size-3.5 text-ink3" aria-hidden="true" />
          {label}
        </span>
        {badge ? (
          <span
            className={cn(
              chromeText.xs,
              'rounded-[var(--radius)] border border-edge bg-panel px-2 py-0.5 text-ink3',
            )}
          >
            {badge}
          </span>
        ) : null}
      </div>
      {children}
      {hint ? (
        <p data-print="hide" className={cn(chromeText.xs, 'm-0 text-ink3')}>
          {hint}
        </p>
      ) : null}
    </section>
  );
}

/**
 * Renders a standalone printable HTML document inside a scriptless sandboxed
 * iframe so the right-hand preview column matches browser printing 1:1.
 */
export function PrintHtmlPreview({
  title,
  html,
  label = 'Print preview',
  badge,
  hint,
  minHeight = 320,
  maxHeight = 580,
  maxWidth,
  className,
}: {
  readonly title: string;
  readonly html: string;
  readonly label?: string | undefined;
  readonly badge?: string | undefined;
  readonly hint?: string | undefined;
  readonly minHeight?: number | undefined;
  readonly maxHeight?: number | undefined;
  readonly maxWidth?: string | undefined;
  readonly className?: string | undefined;
}) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(minHeight);

  return (
    <PrintPreviewPanel label={label} badge={badge} hint={hint} className={className}>
      <iframe
        ref={frameRef}
        title={title}
        sandbox="allow-same-origin"
        srcDoc={html}
        onLoad={() => {
          const doc = frameRef.current?.contentDocument;
          if (!doc?.body) return;
          const measured = Math.max(doc.documentElement?.scrollHeight ?? 0, doc.body.scrollHeight);
          if (measured > 0) {
            setHeight(Math.min(maxHeight, Math.max(minHeight, measured + 16)));
          }
        }}
        style={{ height, ...(maxWidth ? { maxWidth } : {}) }}
        className="mx-auto block w-full rounded-[var(--radius)] border border-edge bg-white shadow-md"
      />
    </PrintPreviewPanel>
  );
}
