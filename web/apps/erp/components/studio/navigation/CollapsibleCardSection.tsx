import { useId, useState, type ReactNode } from 'react';
import { ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface CollapsibleCardSectionProps {
  readonly title: string;
  readonly description?: ReactNode | undefined;
  readonly defaultOpen?: boolean | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

/**
 * CollapsibleCardSection — monospace uppercase eyebrow disclosure toggle for
 * advanced settings, metadata sections, and technical inspector groups.
 *
 * Adapted from Supabase
 * `packages/ui-patterns/src/CollapsibleCardSection.tsx` (Apache-2.0).
 */
export function CollapsibleCardSection({
  title,
  description,
  defaultOpen = false,
  className,
  children,
}: CollapsibleCardSectionProps) {
  const [open, setOpen] = useState(defaultOpen);
  const panelId = useId();

  return (
    <div className={cn('w-full', className)}>
      <button
        tabIndex={0}
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          focusRing,
          chromeText.xs,
          'group flex items-center gap-1 rounded-xs py-1 font-mono uppercase tracking-widest transition-colors',
          open ? 'text-ink2' : 'text-ink3 hover:text-ink2',
        )}
      >
        <span>{title}</span>
        <ChevronRightIcon
          aria-hidden="true"
          strokeWidth={1.5}
          className={cn(
            'size-3.5 transition-transform duration-150 motion-reduce:transition-none',
            open && 'rotate-90',
          )}
        />
      </button>
      {open && (
        <div id={panelId} className="pt-2">
          {description && <p className={cn(chromeText.xs, 'mb-4 text-ink3')}>{description}</p>}
          {children}
        </div>
      )}
    </div>
  );
}
