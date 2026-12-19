import type { ReactNode } from 'react';
import { ChevronRightIcon, Loader2Icon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface CardButtonProps {
  readonly title: ReactNode;
  readonly description?: ReactNode | undefined;
  readonly footer?: ReactNode | undefined;
  readonly icon?: ReactNode | undefined;
  readonly href?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly loading?: boolean | undefined;
  readonly fixedHeight?: boolean | undefined;
  readonly hideChevron?: boolean | undefined;
  readonly className?: string | undefined;
  readonly children?: ReactNode | undefined;
}

/**
 * CardButton — navigable or clickable bordered card button with leading icon,
 * footer slot, and animated trailing chevron/spinner.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/CardButton.tsx`
 * (Apache-2.0).
 */
export function CardButton({
  title,
  description,
  footer,
  icon,
  href,
  onClick,
  loading = false,
  fixedHeight = false,
  hideChevron = false,
  className,
  children,
}: CardButtonProps) {
  const interactive = Boolean(href || onClick);

  const cls = cn(
    'group relative flex w-full gap-3.5 rounded-[var(--radius)] border border-border-default bg-surface-100 p-4 text-start transition-colors',
    interactive &&
      cn(focusRing, 'cursor-pointer hover:border-border-control-hover hover:bg-surface-200/80'),
    fixedHeight && 'min-h-32 md:min-h-40',
    className,
  );

  const content = (
    <>
      {icon && <div className="shrink-0 text-ink2">{icon}</div>}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className={cn(chromeText.sm, 'pe-6 font-medium text-ink')}>{title}</div>
        {(description || children) && (
          <div className="flex flex-1 flex-col gap-1.5">
            {description && <p className={cn(chromeText.xs, 'text-ink3')}>{description}</p>}
            {children}
          </div>
        )}
        {footer && <div className="mt-auto pt-1">{footer}</div>}
      </div>
      {interactive && !hideChevron && (
        <span
          aria-hidden="true"
          className="absolute end-3.5 top-4 text-ink3 transition-all group-hover:end-3 group-hover:text-ink"
        >
          {loading ? (
            <Loader2Icon className="size-4 animate-spin" />
          ) : (
            <ChevronRightIcon className="size-4" />
          )}
        </span>
      )}
    </>
  );

  if (href) {
    return (
      <a href={href} onClick={onClick} className={cls}>
        {content}
      </a>
    );
  }

  if (onClick) {
    return (
      <button tabIndex={0} type="button" onClick={onClick} className={cls}>
        {content}
      </button>
    );
  }

  return <div className={cls}>{content}</div>;
}
