import { forwardRef, useId, useState, type ReactNode } from 'react';
import { ExternalLinkIcon, Maximize2Icon, Minimize2Icon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface InformationBoxProps {
  readonly icon?: ReactNode | undefined;
  readonly title: ReactNode;
  readonly description?: ReactNode | undefined;
  readonly url?: string | undefined;
  readonly urlLabel?: string | undefined;
  readonly defaultOpen?: boolean | undefined;
  readonly hideCollapse?: boolean | undefined;
  readonly action?: ReactNode | undefined;
  readonly className?: string | undefined;
}

/**
 * InformationBox — collapsible inline contextual guidance box with optional
 * external doc link and trailing action slot.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/InformationBox.tsx`
 * (Apache-2.0).
 */
export const InformationBox = forwardRef<HTMLDivElement, InformationBoxProps>(
  (
    {
      icon,
      title,
      description,
      url,
      urlLabel = 'Read more',
      defaultOpen = false,
      hideCollapse = false,
      action,
      className,
    },
    ref,
  ) => {
    const [open, setOpen] = useState(hideCollapse ? true : defaultOpen);
    const panelId = useId();
    const hasDetails = Boolean(description || url || action);

    return (
      <div
        ref={ref}
        role="note"
        className={cn(
          'w-full rounded-[var(--radius)] border border-border-default bg-surface-75 px-4 py-3',
          className,
        )}
      >
        <div className="flex items-center justify-between gap-3">
          <div className="flex min-w-0 flex-1 items-center gap-2.5">
            {icon && <span className="shrink-0 text-ink3">{icon}</span>}
            <h5 className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{title}</h5>
          </div>
          {hasDetails && !hideCollapse && (
            <button
              tabIndex={0}
              type="button"
              aria-expanded={open}
              aria-controls={panelId}
              aria-label={open ? 'Collapse details' : 'Expand details'}
              onClick={() => setOpen((prev) => !prev)}
              className={cn(
                focusRing,
                'inline-flex size-6 shrink-0 items-center justify-center rounded text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
              )}
            >
              {open ? (
                <Minimize2Icon aria-hidden="true" className="size-3.5" />
              ) : (
                <Maximize2Icon aria-hidden="true" className="size-3.5" />
              )}
            </button>
          )}
        </div>
        {hasDetails && open && (
          <div id={panelId} className="mt-2.5 space-y-2.5">
            {description && <div className={cn(chromeText.xs, 'text-ink2')}>{description}</div>}
            {url && (
              <a
                href={url}
                target="_blank"
                rel="noreferrer"
                className={cn(
                  focusRing,
                  chromeText.xs,
                  'inline-flex items-center gap-1.5 rounded-[calc(var(--radius)-2px)] border border-border-default bg-surface-100 px-2.5 py-1 font-medium text-ink hover:bg-surface-200',
                )}
              >
                <ExternalLinkIcon aria-hidden="true" className="size-3.5" />
                <span>{urlLabel}</span>
              </a>
            )}
            {action && <div>{action}</div>}
          </div>
        )}
      </div>
    );
  },
);

InformationBox.displayName = 'InformationBox';
