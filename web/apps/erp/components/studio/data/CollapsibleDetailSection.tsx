import { useId, useState, type ComponentType, type ReactNode } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export type DetailSectionIcon = ComponentType<{
  size?: number;
  strokeWidth?: number;
  className?: string;
}>;

export interface DetailSectionHeaderProps {
  readonly title: string;
  readonly icon?: DetailSectionIcon | undefined;
  readonly summary?: ReactNode | undefined;
  readonly className?: string | undefined;
}

/**
 * DetailSectionHeader — dense inspector drawer header row with optional icon
 * and monospace right-aligned summary value.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/DataTable/DetailSectionHeader.tsx` (Apache-2.0).
 */
export function DetailSectionHeader({
  title,
  icon: Icon,
  summary,
  className,
}: DetailSectionHeaderProps) {
  return (
    <div
      className={cn(
        'relative flex h-10 min-w-0 flex-1 items-center justify-between gap-3 px-4',
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-2">
        {Icon ? (
          <Icon size={14} strokeWidth={1.5} className="shrink-0 text-ink3" aria-hidden="true" />
        ) : (
          <span className="w-3.5 shrink-0" aria-hidden="true" />
        )}
        <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>{title}</span>
      </div>
      {summary !== undefined && summary !== null && summary !== '' && (
        <span className={cn(chromeText.xs, 'truncate text-end font-mono text-ink2')}>
          {summary}
        </span>
      )}
    </div>
  );
}

export interface CollapsibleDetailSectionProps {
  readonly title: string;
  readonly icon?: DetailSectionIcon | undefined;
  readonly summary?: ReactNode | undefined;
  readonly defaultOpen?: boolean | undefined;
  readonly open?: boolean | undefined;
  readonly onOpenChange?: ((open: boolean) => void) | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

/**
 * CollapsibleDetailSection — accessible collapsible drawer section pairing
 * `DetailSectionHeader` with a rotating chevron trigger.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/DataTable/CollapsibleDetailSection.tsx` (Apache-2.0).
 */
export function CollapsibleDetailSection({
  title,
  icon,
  summary,
  defaultOpen = true,
  open: controlledOpen,
  onOpenChange,
  className,
  children,
}: CollapsibleDetailSectionProps) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen);
  const isOpen = controlledOpen ?? uncontrolledOpen;
  const contentId = useId();

  const toggle = () => {
    const next = !isOpen;
    if (controlledOpen === undefined) setUncontrolledOpen(next);
    onOpenChange?.(next);
  };

  return (
    <div className={cn('border-b border-border-default last:border-b-0', className)}>
      <button
        tabIndex={0}
        type="button"
        aria-expanded={isOpen}
        aria-controls={contentId}
        onClick={toggle}
        className={cn(
          focusRing,
          'flex w-full items-center justify-between pe-4 text-start transition-colors hover:bg-surface-100',
        )}
      >
        <DetailSectionHeader title={title} icon={icon} summary={summary} />
        <ChevronDownIcon
          aria-hidden="true"
          strokeWidth={1.5}
          className={cn(
            'size-3.5 shrink-0 text-ink3 transition-transform duration-200 motion-reduce:transition-none',
            isOpen && '-rotate-180',
          )}
        />
      </button>
      {isOpen && (
        <div id={contentId} className="pb-2">
          {children}
        </div>
      )}
    </div>
  );
}
