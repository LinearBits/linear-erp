import { useEffect, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, type LucideIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { hueForCategory, type PlatformCategory } from '@linearbits/sdk';
import { StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { UpdatedAt } from '@erp/components/RefreshButton';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useModuleOn } from '../hooks/useModuleOn';
import { pivotEntity } from '../lib/pivotCatalog';
import { formatPercent } from '@erp/kit/format';

/** The screen pref that shows each area's pivot shortcuts. */
export const PIVOTS_PREF = 'pivots';
/** Spoken once for any burst of failing areas; each area's own card stays quiet. */
const AREA_FAILED_MESSAGE = 'Some overview figures could not load.';
/** Two tiles a row in a narrow area, all four once the area is wide enough. */
const TILE_GRID = 'm-0 grid grid-cols-2 gap-[var(--erp-gap,0.5rem)] @2xl:grid-cols-4';

interface Shortcut {
  readonly label: string;
  readonly to: string;
}

/** One area's headline figures, in the area's own hue, folding like any section. */
export function Area({
  category,
  icon,
  title,
  meta,
  more,
  pivots,
  resetKeys,
  children,
}: {
  readonly category: PlatformCategory;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly meta?: string | undefined;
  readonly more?: Shortcut | undefined;
  readonly pivots: readonly Shortcut[];
  /** What the figures follow (the sales window), so a crashed body retries when it changes. */
  readonly resetKeys?: readonly unknown[] | undefined;
  readonly children: ReactNode;
}) {
  const [showPivots] = useScreenPref<boolean>(PIVOTS_PREF, true);
  const can = useErpCan();
  const on = useModuleOn();
  const allowed =
    showPivots && on(['reports']) && can('reports:view')
      ? pivots.filter((shortcut) => {
          const entity = pivotEntity(new URLSearchParams(shortcut.to.split('?')[1]).get('entity'));
          return entity && on(entity.backendModules) && can(entity.permission);
        })
      : [];
  return (
    <ErpSection
      title={title}
      icon={icon}
      description={meta}
      hue={hueForCategory(category)}
      landmark
      padded
      className="min-w-0"
      stack="tight"
      bodyClassName="@container"
      resetKeys={resetKeys}
      actions={
        more && (
          <Link
            to={more.to}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex shrink-0 items-center gap-1 rounded-[calc(var(--radius)-2px)] px-2 py-1 font-medium text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)]',
            )}
          >
            {more.label}
            <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          </Link>
        )
      }
    >
      {children}
      {allowed.length > 0 && (
        <nav
          aria-label={`${title} pivots`}
          data-print="hide"
          className="flex flex-wrap items-center gap-1.5"
        >
          <span className={cn(chromeText.xs, 'text-ink3')}>Pivot:</span>
          {allowed.map((p) => (
            <Link
              key={p.to}
              to={p.to}
              className={cn(
                chromeText.xs,
                focusRing,
                'rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)]',
              )}
            >
              {p.label}
            </Link>
          ))}
        </nav>
      )}
    </ErpSection>
  );
}

/**
 * The area's figures once read, with when they were read; a retry when they
 * failed; placeholders meanwhile.
 */
export function Figures<T>({
  view,
  resource,
  children,
}: {
  readonly view: T | null;
  readonly resource: {
    readonly error: string | null;
    readonly lastError?: string | null | undefined;
    readonly reload: () => void;
    readonly updatedAt?: number | null | undefined;
  };
  readonly children: (view: T) => ReactNode;
}) {
  const failed = view === null && Boolean(resource.error);
  useEffect(() => {
    if (failed) announce(AREA_FAILED_MESSAGE);
  }, [failed]);
  if (view !== null) {
    const error = resource.lastError ?? resource.error;
    return (
      <>
        {children(view)}
        {error && (
          <LoadFailed
            title="Could not refresh these figures"
            error={error}
            onRetry={resource.reload}
            bare
            quiet
          />
        )}
        <UpdatedAt at={resource.updatedAt} className="self-end" />
      </>
    );
  }
  if (resource.error) {
    return (
      <LoadFailed
        title="These figures could not load"
        error={resource.error}
        onRetry={resource.reload}
        bare
        quiet
      />
    );
  }
  return (
    <div role="status" aria-label="Loading" className={TILE_GRID}>
      {Array.from({ length: 4 }, (_, i) => (
        <StatTileSkeleton key={i} />
      ))}
    </div>
  );
}

export function Tiles({ children }: { readonly children: ReactNode }) {
  return <dl className={TILE_GRID}>{children}</dl>;
}

/** A share as a percentage with its meter, toned against `good` and `fair` thresholds. */
export function ShareMeter({
  caption,
  percent,
  good,
  fair,
  labelSuffix,
}: {
  readonly caption: string;
  readonly percent: number;
  readonly good: number;
  readonly fair: number;
  readonly labelSuffix: string;
}) {
  const shown = formatPercent(percent, 0);
  return (
    <div className="flex flex-col gap-1">
      <span className={cn(chromeText.xs, 'flex justify-between text-ink3')}>
        <span>{caption}</span>
        <span className="font-medium text-ink tabular-nums">{shown}</span>
      </span>
      <Meter
        value={percent}
        max={100}
        tone={percent >= good ? 'good' : percent >= fair ? 'warn' : 'bad'}
        height={6}
        label={`${shown} ${labelSuffix}`}
      />
    </div>
  );
}
