import type { ReactNode } from 'react';
import { Chip, chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from './CommerceBlocks';
import { LoadErrorNotice } from './EntityTableBoardAndGrid';

/** What the sections of an automations sheet are made of. */

export function AutomationSection({
  title,
  count,
  action,
  children,
}: {
  readonly title: string;
  readonly count?: number | undefined;
  readonly action?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
          {count === undefined ? (
            title
          ) : (
            <>
              {title}{' '}
              <span className="font-mono text-[12px] font-normal text-ink3 tabular-nums">
                ({count})
              </span>
            </>
          )}
        </h3>
        {action}
      </div>
      {children}
    </section>
  );
}

/** One read of a section: its failure, its first load, or what it answered. */
export function AutomationRead<T>({
  what,
  read,
  children,
}: {
  /** What is read, as a title: "Linked workflows". */
  readonly what: string;
  readonly read: ErpResource<T>;
  readonly children: (data: T) => ReactNode;
}) {
  const failure = read.error ?? read.lastError;
  if (read.data === undefined) {
    return read.error ? (
      <LoadErrorNotice
        title={what}
        error={read.error}
        status={read.errorStatus}
        onRetry={read.reload}
      />
    ) : (
      <Skeleton className="h-10 w-full" ariaLabel={`Loading ${what.toLowerCase()}`} />
    );
  }
  return (
    <>
      {failure && (
        <LoadFailed
          quiet
          what={`the latest ${what.toLowerCase()}`}
          error={failure}
          onRetry={read.reload}
        />
      )}
      {children(read.data)}
    </>
  );
}

export function AutomationList({
  label,
  children,
}: {
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <ul
      aria-label={label}
      className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0"
    >
      {children}
    </ul>
  );
}

/** One thing that acts on the record: its name, what it does, and what can be done with it. */
export function AutomationRow({
  over,
  title,
  chip,
  note,
  actions,
}: {
  /** Where it stands, above its name: "When a sales order is created". */
  readonly over?: ReactNode;
  readonly title: ReactNode;
  readonly chip?: ReactNode;
  readonly note?: ReactNode;
  readonly actions?: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-3 py-2">
      <div className="min-w-0 flex-1 basis-40">
        {over && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{over}</p>}
        <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
          <span className={cn(chromeText.sm, 'min-w-0 font-medium wrap-anywhere text-ink')}>
            {title}
          </span>
          {chip}
        </div>
        {note && <p className={cn(chromeText.xs, 'm-0 wrap-anywhere text-ink3')}>{note}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-1">{actions}</div>}
    </li>
  );
}

export function OnOffChip({ on }: { readonly on: boolean }) {
  return (
    <Chip tone={on ? 'good' : 'muted'} icon={null}>
      {on ? 'On' : 'Off'}
    </Chip>
  );
}

export function AutomationNote({ children }: { readonly children: ReactNode }) {
  return <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{children}</p>;
}
