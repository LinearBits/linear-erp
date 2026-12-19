import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface ActionCardProps {
  readonly icon: ReactNode;
  readonly title: string;
  readonly description?: ReactNode | undefined;
  readonly iconBgClassName?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly className?: string | undefined;
}

/**
 * ActionCard — compact icon-circle + title + description quick-action card.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/ActionCard.tsx`
 * (Apache-2.0).
 */
export function ActionCard({
  icon,
  title,
  description,
  iconBgClassName = 'bg-surface-200 text-ink2',
  onClick,
  className,
}: ActionCardProps) {
  const inner = (
    <div className="flex items-start gap-3">
      <div
        aria-hidden="true"
        className={cn(
          'flex size-8 shrink-0 items-center justify-center rounded-full',
          iconBgClassName,
        )}
      >
        {icon}
      </div>
      <div className="min-w-0 flex-1 space-y-0.5 text-start">
        <h3 title={title} className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
          {title}
        </h3>
        {description && <div className={cn(chromeText.xs, 'text-ink3')}>{description}</div>}
      </div>
    </div>
  );

  const frameCls = cn(
    'w-full rounded-[var(--radius)] border border-border-default bg-surface-100 p-3 transition-colors',
    onClick && 'cursor-pointer hover:border-border-control-hover hover:bg-surface-200',
    className,
  );

  if (onClick) {
    return (
      <button tabIndex={0} type="button" onClick={onClick} className={cn(focusRing, frameCls)}>
        {inner}
      </button>
    );
  }

  return <div className={frameCls}>{inner}</div>;
}
