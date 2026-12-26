import type { ReactNode } from 'react';
import { ArchiveIcon, type LucideIcon } from 'lucide-react';
import { Btn, EmptyStatePresentational, Skeleton } from '@linearbits/sdk/ui';
import { ButtonLink } from './ButtonLink';
import { useArchivedOnly } from './useArchivedOnly';

/** The `?archived=1` a generic list reads to show archived records too. */
export const ARCHIVED_PARAM = 'archived';

/** A generic list's address with its archived records shown. */
export function withArchivedShown(listPath: string): string {
  return `${listPath}${listPath.includes('?') ? '&' : '?'}${ARCHIVED_PARAM}=1`;
}

export function archivedOnlyTitle(plural: string): string {
  return `All ${plural} are archived`;
}

const showIcon = <ArchiveIcon aria-hidden="true" className="size-3.5" />;

/**
 * An empty list whose records are all archived. It says so and leads to them,
 * where "Add your first…" would be wrong. `to` opens the list that shows
 * archived records, `onShow` shows them in place; with neither, it only says
 * where they went. `children` are further actions, such as the page's New.
 */
export function ArchivedOnlyEmpty({
  icon,
  plural,
  to,
  onShow,
  compact,
  children,
}: {
  readonly icon?: LucideIcon | undefined;
  /** The records as they read in a sentence: "products". */
  readonly plural: string;
  readonly to?: string | undefined;
  readonly onShow?: (() => void) | undefined;
  readonly compact?: boolean | undefined;
  readonly children?: ReactNode;
}) {
  const leads = to !== undefined || onShow !== undefined;
  return (
    <EmptyStatePresentational
      icon={icon ?? ArchiveIcon}
      title={archivedOnlyTitle(plural)}
      description={
        leads
          ? `Archived ${plural} stay out of lists. Show them to open or restore one.`
          : `Archived ${plural} stay out of this page.`
      }
      compact={compact}
    >
      {to !== undefined ? (
        <ButtonLink to={to} icon={showIcon}>
          Show archived
        </ButtonLink>
      ) : onShow ? (
        <Btn variant="ghost" icon={showIcon} onClick={onShow}>
          Show archived
        </Btn>
      ) : null}
      {children}
    </EmptyStatePresentational>
  );
}

/**
 * What a page with nothing to list shows. A page's own list leaves archived
 * records out, so before it offers a first record this asks whether archived
 * ones exist: it waits for the answer, shows "All … are archived" when they
 * do, and otherwise the page's own first-visit card (`children`). Render it
 * only while the page's list is empty and unfiltered.
 */
export function FirstVisitOrArchived({
  entity,
  scope,
  filter,
  plural,
  icon,
  listPath,
  onShow,
  action,
  compact,
  children,
}: {
  readonly entity: string;
  /** Names the page asking, in the read's cache key. */
  readonly scope: string;
  /** The part of the page's own filter that is not the viewer's choice. */
  readonly filter?: Readonly<Record<string, unknown>> | undefined;
  readonly plural: string;
  readonly icon?: LucideIcon | undefined;
  /** The generic list of the same records, which can show archived ones. */
  readonly listPath?: string | undefined;
  /** Shows them on this page instead. */
  readonly onShow?: (() => void) | undefined;
  /** The page's New button, kept beside "Show archived". */
  readonly action?: ReactNode;
  readonly compact?: boolean | undefined;
  readonly children: ReactNode;
}) {
  const { allArchived, checking } = useArchivedOnly(entity, true, { scope, filter });
  if (checking) return <Skeleton className={compact ? 'h-24' : 'h-40'} />;
  if (!allArchived) return <>{children}</>;
  return (
    <ArchivedOnlyEmpty
      icon={icon}
      plural={plural}
      to={listPath === undefined ? undefined : withArchivedShown(listPath)}
      onShow={onShow}
      compact={compact}
    >
      {action}
    </ArchivedOnlyEmpty>
  );
}
