import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface SingleStatProps {
  readonly icon: ReactNode;
  readonly label: ReactNode;
  readonly value: ReactNode;
  readonly href?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly className?: string | undefined;
}

/**
 * SingleStat — compact icon-tile + eyebrow label + prominent tabular figure
 * block for overview strips, drill-downs, and interactive stat links.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/SingleStat.tsx`
 * (Apache-2.0).
 */
export function SingleStat({ icon, label, value, href, onClick, className }: SingleStatProps) {
  const inner = (
    <div className={cn('group flex min-w-0 items-center gap-3.5 text-start', className)}>
      <div className="flex size-12 shrink-0 items-center justify-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-ink2 transition-colors group-hover:bg-surface-200 group-hover:text-ink">
        {icon}
      </div>
      <div className="min-w-0 flex-1">
        <div className={cn(chromeText.tight, 'truncate uppercase tracking-wide text-ink3')}>
          {label}
        </div>
        <div className="min-h-7 py-0.5 text-lg font-medium text-ink tabular-nums">{value}</div>
      </div>
    </div>
  );

  if (href) {
    return (
      <a
        href={href}
        onClick={onClick}
        className={cn(focusRing, 'group block rounded-[var(--radius)]')}
      >
        {inner}
      </a>
    );
  }

  if (onClick) {
    return (
      <button
        tabIndex={0}
        type="button"
        onClick={onClick}
        className={cn(focusRing, 'group block w-full rounded-[var(--radius)] text-start')}
      >
        {inner}
      </button>
    );
  }

  return inner;
}
