import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { ExternalLinkIcon, InfoIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { CopyButton } from '../../CopyButton';

export interface ErrorCodeTooltipProps {
  readonly errorCode: string;
  readonly description?: string | undefined;
  readonly service?: string | undefined;
  readonly docsUrl?: string | undefined;
  readonly docsLabel?: string | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

export function buildErrorTroubleshootingPrompt(
  errorCode: string,
  service?: string,
  description?: string,
): string {
  const scope = service ? ` in ${service}` : '';
  const details = description ? `\n\nError description: ${description}` : '';
  return `I'm encountering error code \`${errorCode}\`${scope}.${details}\n\nWhat does this mean and how should I resolve it?`;
}

/**
 * ErrorCodeTooltip — interactive hover/focus/click popover explaining a domain,
 * webhook, tax, or SQL error code with Copy prompt and optional Docs link.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/ErrorCodeTooltip/ErrorCodeTooltip.tsx`
 * (Apache-2.0).
 */
export function ErrorCodeTooltip({
  errorCode,
  description,
  service,
  docsUrl,
  docsLabel = 'Docs',
  className,
  children,
}: ErrorCodeTooltipProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLSpanElement>(null);
  const ignoreNextFocusRef = useRef(false);
  const panelId = useId();

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.stopPropagation();
      setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
    };
  }, [open]);

  const prompt = buildErrorTroubleshootingPrompt(errorCode, service, description);

  return (
    <span
      ref={rootRef}
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
      onBlur={(event) => {
        if (rootRef.current && !rootRef.current.contains(event.relatedTarget as Node | null)) {
          setOpen(false);
        }
      }}
      className={cn('relative inline-flex items-center', className)}
    >
      <button
        tabIndex={0}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onPointerDown={() => {
          ignoreNextFocusRef.current = true;
        }}
        onClick={() => {
          ignoreNextFocusRef.current = false;
          setOpen((prev) => !prev);
        }}
        onFocus={() => {
          if (ignoreNextFocusRef.current) {
            ignoreNextFocusRef.current = false;
            return;
          }
          setOpen(true);
        }}
        className={cn(
          focusRing,
          'inline-flex items-center gap-1 rounded-xs text-start transition-colors hover:text-ink',
        )}
      >
        {children}
        <InfoIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
      </button>

      {open && (
        // The gap above the button is padding, so the pointer can cross it to the panel.
        <div className="absolute start-0 bottom-full z-[var(--z-popover)] w-80 max-w-[calc(100vw-2rem)] pb-1.5">
          <div
            id={panelId}
            role="dialog"
            aria-label={`Details for ${errorCode}`}
            className="overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay shadow-theme-lg"
          >
            <div className="flex items-center justify-between gap-2 border-b border-border-default px-3.5 py-2">
              <span className={cn(chromeText.xs, 'truncate font-mono uppercase text-ink2')}>
                {errorCode}
              </span>
              {service && (
                <span className={cn(chromeText.tight, 'shrink-0 text-ink3')}>{service}</span>
              )}
            </div>
            <div className="px-3.5 py-2.5">
              <p className={cn(chromeText.xs, 'leading-relaxed text-ink')}>
                {description ?? 'No description available for this error code.'}
              </p>
            </div>
            <div className="flex items-center justify-between gap-2 border-t border-border-default bg-surface-75 px-3.5 py-2">
              {docsUrl ? (
                <a
                  href={docsUrl}
                  target="_blank"
                  rel="noreferrer"
                  className={cn(
                    focusRing,
                    chromeText.tight,
                    'inline-flex items-center gap-1 rounded font-mono font-semibold text-accent hover:underline',
                  )}
                >
                  <span>{docsLabel}</span>
                  <ExternalLinkIcon aria-hidden="true" className="size-3" />
                </a>
              ) : (
                <span />
              )}
              <CopyButton
                value={prompt}
                text="Copy prompt"
                label={`Copy prompt for ${errorCode}`}
              />
            </div>
          </div>
        </div>
      )}
    </span>
  );
}
