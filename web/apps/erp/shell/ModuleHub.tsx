import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  DatabaseIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  ListIcon,
  PlusIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import {
  fieldTone,
  formatFieldValue,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
  nounInSentence,
} from '@erp/kit/entity';
import type { PlatformModule } from '@linearbits/sdk';
import { formatCount } from '@erp/kit/format';
import { isSortable } from '@erp/kit/sortFields';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useSurfaceCounts } from '@erp/components/entityCounts';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { ErpScreenLink } from './ErpScreenLink';
import {
  groupScreenEntries,
  moduleScreens,
  screenCreateHref,
  type ErpScreenEntry,
} from './screens';

const TONE_CHIP = {
  neutral: 'default',
  accent: 'accent',
  good: 'good',
  warn: 'warn',
  bad: 'bad',
} as const;
/** Surfaces past this many get a door card but no live tile, to keep the hub's reads bounded. */
const LIVE_TILES = 8;

const HUB_TILE_DENSITY_KEY = 'lb:erp-hub-tile-density';

function readHubCompact(): boolean {
  try {
    return (
      typeof window === 'undefined' ||
      window.localStorage.getItem(HUB_TILE_DENSITY_KEY) !== 'detailed'
    );
  } catch {
    return true;
  }
}

function SurfaceTile({
  screen,
  surface,
  live,
  compact = true,
}: {
  readonly screen: ErpScreenEntry;
  readonly surface: ErpEntitySurface;
  readonly live: boolean;
  readonly compact?: boolean | undefined;
}) {
  const can = useErpCan();
  const { canViewPage } = useErpViewerAccess();
  const enabled = useErpBootstrap().data?.enabledModules;
  const counts = useSurfaceCounts(surface, { enabled: live });
  const createHref = screenCreateHref(screen, can, enabled, canViewPage);
  const statuses = counts.data?.statuses ?? [];
  return (
    <li
      className={cn(
        'erp-card group relative flex h-full min-w-0 flex-col border transition-[border-color,background-color,box-shadow,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] hover:border-[var(--eh-line,var(--border-control-hover))] hover:shadow-[var(--card-shadow-hover,none)] motion-reduce:transition-none',
        compact ? 'gap-1.5 p-2.5' : 'gap-2 p-3.5',
      )}
    >
      <div className="flex items-start gap-2.5">
        <span
          aria-hidden="true"
          className="erp-chip size-7 transition-[border-color,color,background-color] duration-150 group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft-2)] group-hover:text-[var(--eh-ink)]"
        >
          <DatabaseIcon className="size-3.5" strokeWidth={1.6} />
        </span>
        <div className="min-w-0 flex-1">
          <Link
            to={screen.to}
            className={cn(
              chromeText.sm,
              focusRing,
              'block wrap-break-word font-medium tracking-[-0.01em] text-ink after:absolute after:inset-0 after:rounded-[var(--erp-card-radius)]',
            )}
          >
            {surface.title}
          </Link>
          {!compact && surface.description && (
            <p className={cn(chromeText.xs, 'line-clamp-2 text-ink3')}>{surface.description}</p>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {live && (
            <span className="shrink-0 text-[length:var(--fs-lg,1.05rem)] leading-none font-semibold text-ink tabular-nums">
              {counts.data ? (
                formatCount(counts.data.total)
              ) : counts.error ? (
                <span aria-label="Count unavailable">—</span>
              ) : (
                <Skeleton className="h-5 w-8" ariaLabel={`Counting ${surface.title}`} />
              )}
            </span>
          )}
          {compact && createHref && (
            <Link
              to={createHref}
              aria-label={`New ${nounInSentence(surface.noun)}`}
              title={`New ${nounInSentence(surface.noun)}`}
              className={cn(
                focusRing,
                'relative z-[1] grid size-6 place-items-center rounded-[var(--radius)] border border-border-control bg-control text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-foreground pointer-coarse:size-11',
              )}
            >
              <PlusIcon aria-hidden="true" className="size-3.5" />
            </Link>
          )}
        </div>
      </div>
      {live && statuses.length > 0 && (
        <>
          <StatusMix
            label={`${surface.title} by status`}
            legend={!compact && !surface.statusTabs?.length}
            parts={statuses.map((status) => ({ ...status, key: status.value }))}
          />
          {!compact && surface.statusTabs?.length ? (
            <ul aria-label={`${surface.title} by status`} className="flex flex-wrap gap-1">
              {statuses.map((status) => (
                <li key={status.value}>
                  <Link
                    to={`${screen.to}?status=${encodeURIComponent(status.value)}`}
                    className={cn(
                      chromeText.xs,
                      focusRing,
                      'relative z-[1] inline-flex items-center gap-1 rounded-full border border-border-default bg-surface-75 px-2 py-0.5 text-ink2 transition-colors hover:border-border-control-hover hover:bg-surface-200 hover:text-ink',
                    )}
                  >
                    <span
                      aria-hidden="true"
                      className="erp-dot size-1.5 rounded-full"
                      data-tone={status.tone}
                    />
                    {status.label} <span className="tabular-nums">{formatCount(status.count)}</span>
                  </Link>
                </li>
              ))}
            </ul>
          ) : null}
        </>
      )}
      {live && counts.error && (
        <div
          className="relative z-[1] flex flex-wrap items-center justify-between gap-1"
          role="status"
        >
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {counts.data ? 'Showing last available counts' : 'Counts unavailable'}
          </span>
          <RefreshButton label="Retry counts" loading={counts.loading} onClick={counts.reload} />
        </div>
      )}
      {!compact && createHref && (
        <Link
          to={createHref}
          className={cn(
            chromeText.xs,
            focusRing,
            'relative z-[1] inline-flex items-center gap-1 self-start rounded-[var(--radius)] border border-border-control bg-control px-2 py-0.5 font-medium text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-foreground',
          )}
        >
          <PlusIcon aria-hidden="true" className="size-3" />
          New {nounInSentence(surface.noun)}
        </Link>
      )}
    </li>
  );
}

function RecentRecords({
  module,
  surface,
}: {
  readonly module: PlatformModule;
  readonly surface: ErpEntitySurface;
}) {
  const currency = useErpCurrency();
  const titleKey = titleFieldOf(surface);
  const statusKey = surface.statusField ?? 'status';
  const statusField = surface.fields.find((f) => f.key === statusKey);
  const titleField = surface.fields.find((f) => f.key === titleKey);
  const gridPath = erpModulePath(module.id, surface.id);
  const customRecordPath = surface.recordPage && erpModulePath(module.id, surface.recordPage);
  const sort = isSortable(surface.entity, 'created_at')
    ? '-created_at'
    : isSortable(surface.entity, 'updated_at')
      ? '-updated_at'
      : surface.defaultSort;
  const isRecent = sort === '-created_at' || sort === '-updated_at';
  const recent = useErpResource(
    `entity:${surface.entity}:${surface.id}:hub-recent:${JSON.stringify(surface.baseFilter ?? {})}`,
    (signal) =>
      listEntities(surface.entity, {
        page: 1,
        size: 6,
        sort,
        filter: surface.baseFilter ?? {},
        fields: ['id', titleKey, ...(statusField ? [statusKey] : [])],
        signal,
      }),
  );
  const items = recent.data?.items ?? [];
  const refLabels = useRefLabels(titleField ? [titleField] : [], items);
  const context = { refLabels, fallbackCurrency: currency };
  const label = (record: ErpRecord) =>
    (titleField ? formatFieldValue(titleField, record, context) : '') || `Unnamed ${surface.noun}`;
  return (
    <ErpPanel
      title={isRecent ? `Latest ${surface.title.toLowerCase()}` : surface.title}
      actions={
        <Link
          to={`${gridPath}?status=all`}
          className={cn(
            chromeText.xs,
            focusRing,
            'font-medium text-foreground-light transition-colors hover:text-foreground hover:underline',
          )}
        >
          View all
        </Link>
      }
    >
      {recent.error && (
        <div className="flex flex-wrap items-center justify-between gap-1 px-3 py-2" role="status">
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {items.length ? 'Showing last available records' : 'Could not load records.'}
          </span>
          <RefreshButton label="Retry records" loading={recent.loading} onClick={recent.reload} />
        </div>
      )}
      <ul className="divide-y divide-border-muted" aria-busy={recent.loading}>
        {recent.loading && items.length === 0
          ? [0, 1, 2].map((n) => (
              <li key={n} className="px-3 py-2" aria-hidden="true">
                <Skeleton className="h-3.5 w-2/3" />
              </li>
            ))
          : items.map((record) => {
              const tone = statusField ? fieldTone(statusField, record) : null;
              const status = statusField ? formatFieldValue(statusField, record, context) : '';
              const id = encodeURIComponent(String(record.id));
              return (
                <li key={String(record.id)}>
                  <Link
                    to={
                      customRecordPath
                        ? customRecordPath.includes(':id')
                          ? customRecordPath.replace(':id', id)
                          : `${customRecordPath}?id=${id}`
                        : `${gridPath}?status=all&record=${id}`
                    }
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      'flex items-center gap-2 px-3 py-1.5 text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
                    )}
                  >
                    <span className="min-w-0 flex-1 truncate">{label(record)}</span>
                    {status && (
                      <Chip tone={TONE_CHIP[tone ?? 'neutral']} icon={null}>
                        {status}
                      </Chip>
                    )}
                  </Link>
                </li>
              );
            })}
        {!recent.loading && !recent.error && items.length === 0 && (
          <li className={cn(chromeText.xs, 'px-3 py-4 text-center text-ink3')}>
            Nothing recorded yet.
          </li>
        )}
      </ul>
    </ErpPanel>
  );
}

/**
 * A module without its own landing page: a live overview of its screens —
 * how many records each holds, how they split across statuses, the latest
 * entries, and a quick "New" for each one the viewer may create.
 */
export function ModuleHub({ module }: { readonly module: PlatformModule }) {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const { canViewPage } = useErpViewerAccess();
  const [compactTiles, setCompactTiles] = useState<boolean>(readHubCompact);
  const setTileMode = (compact: boolean) => {
    setCompactTiles(compact);
    try {
      window.localStorage.setItem(HUB_TILE_DENSITY_KEY, compact ? 'compact' : 'detailed');
    } catch {
      // Ignore storage errors
    }
  };
  const screens = useMemo(
    () => moduleScreens(module, can, enabled, canViewPage),
    [module, can, enabled, canViewPage],
  );
  const sections = groupScreenEntries([
    ...screens.filter((s) => s.page),
    ...screens.filter((s) => s.surface),
  ]);
  const surfaces = screens.filter((s) => s.surface);
  const lead = surfaces[0]?.surface;
  return (
    <ErpPage
      size="default"
      icon={module.icon}
      title={module.title}
      description={module.description}
      actions={
        surfaces.length > 0 ? (
          <div
            role="group"
            aria-label="Tile detail level"
            className="inline-flex items-center gap-0.5 rounded-lg border border-border-default bg-surface-75 p-0.5"
          >
            <button
              tabIndex={0}
              type="button"
              aria-pressed={compactTiles}
              onClick={() => setTileMode(true)}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex h-7 items-center gap-1 rounded-md px-2 font-medium transition-colors pointer-coarse:h-11',
                compactTiles ? 'bg-surface-100 text-ink shadow-xs' : 'text-ink3 hover:text-ink',
              )}
            >
              <ListIcon aria-hidden="true" className="size-3.5" />
              <span>Compact</span>
            </button>
            <button
              tabIndex={0}
              type="button"
              aria-pressed={!compactTiles}
              onClick={() => setTileMode(false)}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex h-7 items-center gap-1 rounded-md px-2 font-medium transition-colors pointer-coarse:h-11',
                !compactTiles ? 'bg-surface-100 text-ink shadow-xs' : 'text-ink3 hover:text-ink',
              )}
            >
              <LayoutGridIcon aria-hidden="true" className="size-3.5" />
              <span>Detailed</span>
            </button>
          </div>
        ) : undefined
      }
    >
      <div className={cn('grid gap-3', lead && 'xl:grid-cols-[minmax(0,1fr)_19rem]')}>
        <div className="flex min-w-0 flex-col gap-2.5">
          {sections.map((section) => {
            const tools = section.items.filter((s) => s.page);
            const records = section.items.filter((s) => s.surface);
            return (
              <section
                key={section.group ?? '__ungrouped'}
                aria-label={section.group ?? 'Screens'}
                className="flex flex-col gap-1.5"
              >
                {section.group && (
                  <h2 className="heading-meta text-foreground-lighter">{section.group}</h2>
                )}
                {tools.length > 0 && (
                  <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,12.5rem),1fr))] gap-1.5">
                    {tools.map((screen) => {
                      const Icon = screen.page?.icon ?? LayoutTemplateIcon;
                      return (
                        <li key={screen.to}>
                          <ErpScreenLink
                            href={screen.href}
                            className={cn(
                              focusRing,
                              'erp-card group flex h-full items-center gap-2 rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 px-2.5 py-2 transition-colors',
                            )}
                          >
                            <span
                              aria-hidden="true"
                              className="erp-chip size-7 transition-colors group-hover:bg-[var(--eh-soft-2)]"
                            >
                              <Icon className="size-3.5" strokeWidth={1.6} />
                            </span>
                            <span
                              className={cn(
                                chromeText.sm,
                                'min-w-0 flex-1 truncate font-medium text-ink',
                              )}
                            >
                              {screen.label}
                            </span>
                            <ArrowRightIcon
                              aria-hidden="true"
                              className="size-3.5 shrink-0 text-ink3 transition-transform group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] rtl:-scale-x-100"
                            />
                          </ErpScreenLink>
                        </li>
                      );
                    })}
                  </ul>
                )}
                {records.length > 0 && (
                  <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,14rem),1fr))] gap-1.5">
                    {records.map((screen) => {
                      const index = surfaces.indexOf(screen);
                      return screen.surface ? (
                        <SurfaceTile
                          key={screen.to}
                          screen={screen}
                          surface={screen.surface}
                          live={index < LIVE_TILES}
                          compact={compactTiles}
                        />
                      ) : null;
                    })}
                  </ul>
                )}
              </section>
            );
          })}
        </div>
        {lead && <RecentRecords module={module} surface={lead} />}
      </div>
    </ErpPage>
  );
}
