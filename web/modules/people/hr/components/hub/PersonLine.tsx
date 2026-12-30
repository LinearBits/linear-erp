import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';

/** Three placeholder lines while a hub list loads. */
export function ListSkeleton() {
  return (
    <div className="flex flex-col gap-2" aria-hidden="true">
      {[0, 1, 2].map((n) => (
        <Skeleton key={n} className="h-9 w-full" />
      ))}
    </div>
  );
}

/** One person in a hub list: an initial, their name, a line of detail, and an optional chip. */
export function PersonLine({
  to,
  name,
  detail,
  aside,
}: {
  readonly to?: string | undefined;
  readonly name: string;
  readonly detail: string;
  readonly aside?: ReactNode;
}) {
  const layout = '-mx-1.5 flex min-w-0 items-center gap-2.5 px-1.5 py-1.5';
  const content = (
    <>
      <span
        aria-hidden="true"
        className="grid size-7 shrink-0 place-items-center rounded-full bg-[var(--eh-soft)] text-[length:var(--fs-xs)] font-semibold text-[var(--eh-ink)]"
      >
        {name.slice(0, 1).toUpperCase()}
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>{name}</span>
        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>
      </span>
      {aside}
    </>
  );
  return (
    <li>
      {to ? (
        <Link to={to} className={cn(focusRing, RADIUS_CTRL, layout, 'hover:bg-panel2')}>
          {content}
        </Link>
      ) : (
        <div className={layout}>{content}</div>
      )}
    </li>
  );
}
