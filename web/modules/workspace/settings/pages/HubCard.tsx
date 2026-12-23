import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRightIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export type HubLayout = 'cards' | 'list';

/**
 * One settings area on the hub: a card in the grid, or a row in the list with
 * its current values pushed to the end (under the title on phones). `summary`
 * is left out when the viewer hides current values.
 */
export function HubCard({
  layout,
  to,
  icon: Icon,
  title,
  description,
  summary,
}: {
  readonly layout: HubLayout;
  readonly to: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly description: string;
  readonly summary?: ReactNode;
}) {
  const chevron = (
    <ChevronRightIcon
      aria-hidden="true"
      className="size-4 shrink-0 text-ink3 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
    />
  );

  if (layout === 'list') {
    return (
      <li>
        <Link
          to={to}
          className={cn(
            focusRing,
            'group flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 px-[var(--erp-panel-pad,0.75rem)] py-2 transition-colors hover:bg-[var(--eh-soft)] motion-reduce:transition-none md:flex-nowrap',
          )}
        >
          <span
            aria-hidden="true"
            className="grid size-7 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]"
          >
            <Icon className="size-3.5" />
          </span>
          <span className="min-w-0 flex-1">
            <span
              className={cn(chromeText.sm, 'block [overflow-wrap:anywhere] font-semibold text-ink')}
            >
              {title}
            </span>
            <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{description}</span>
          </span>
          {summary !== undefined && (
            <span
              className={cn(
                chromeText.xs,
                'order-last block min-w-0 basis-full ps-10 font-medium text-[var(--eh-ink)] md:order-none md:w-[clamp(10rem,36%,24rem)] md:shrink-0 md:basis-auto md:ps-0 md:text-end',
              )}
            >
              {summary}
            </span>
          )}
          {chevron}
        </Link>
      </li>
    );
  }

  return (
    <li>
      <Link
        to={to}
        className={cn(
          focusRing,
          'group flex h-full min-w-0 items-start gap-3 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
        )}
      >
        <span
          aria-hidden="true"
          className="grid size-9 shrink-0 place-items-center rounded-[var(--radius)] border border-edge bg-panel2 text-ink2"
        >
          <Icon className="size-4" />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className={cn(chromeText.sm, '[overflow-wrap:anywhere] font-semibold text-ink')}>
            {title}
          </span>
          <span className={cn(chromeText.xs, '[overflow-wrap:anywhere] text-ink3')}>
            {description}
          </span>
          {summary !== undefined && (
            <span className={cn(chromeText.xs, 'mt-1 font-medium text-[var(--eh-ink)]')}>
              {summary}
            </span>
          )}
        </span>
        <span className="mt-0.5">{chevron}</span>
      </Link>
    </li>
  );
}
