import { useId, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  BoxesIcon,
  ChartPieIcon,
  ContactRoundIcon,
  LandmarkIcon,
  LayoutGridIcon,
  PanelsTopLeftIcon,
  StoreIcon,
  UsersRoundIcon,
  WorkflowIcon,
  type Clock,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForCategory, type PlatformCategory } from '@linearbits/sdk';
import { AppCardArt } from '@erp/components/AppCardArt';
import type { ErpScreenRef } from '@erp/hooks/useErpPrefs';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { ERP_MENU } from './moduleMenu';
import { ErpScreenLink } from './ErpScreenLink';
import { savedScreenContext } from './screens';

const CATEGORY_ICONS: Partial<Record<PlatformCategory, LucideIcon>> = {
  Overview: ChartPieIcon,
  Sales: StoreIcon,
  Customers: ContactRoundIcon,
  Finance: LandmarkIcon,
  People: UsersRoundIcon,
  Operations: BoxesIcon,
  Automation: WorkflowIcon,
  Workspace: PanelsTopLeftIcon,
};

export function ErpHomeCategory({
  category,
  count,
  compact,
  single,
  children,
}: {
  readonly category: PlatformCategory;
  readonly count: number;
  readonly compact: boolean;
  readonly single: boolean;
  readonly children: ReactNode;
}) {
  const Icon = CATEGORY_ICONS[category] ?? LayoutGridIcon;
  const id = `erp-cat-${category}-${useId()}`;
  return (
    <section
      aria-labelledby={id}
      data-erp-hue={hueForCategory(category)}
      data-count={count}
      className={
        compact
          ? cn(
              'min-w-0 break-inside-avoid rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 shadow-[var(--card-shadow,none)]',
              !single && 'mb-3',
            )
          : 'erp-app-group'
      }
    >
      <h2
        id={id}
        className={
          compact
            ? 'flex items-center gap-2.5 border-b border-border-muted px-3 py-2.5 text-sm font-semibold text-foreground'
            : 'erp-app-group__title'
        }
      >
        {compact && (
          <span aria-hidden="true" className="erp-chip size-7">
            <Icon className="size-4" strokeWidth={1.75} />
          </span>
        )}
        {category}
        <span
          className={cn(
            chromeText.xs,
            'ms-auto rounded-md bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] tabular-nums',
          )}
        >
          {count}
          <span className="sr-only">{count === 1 ? ' module' : ' modules'}</span>
        </span>
      </h2>
      <div
        className={
          compact
            ? cn(
                'grid grid-cols-1 gap-0.5 p-1.5',
                single && 'grid-cols-[repeat(auto-fit,minmax(min(100%,14rem),1fr))]',
              )
            : 'erp-app-deck'
        }
      >
        {children}
      </div>
    </section>
  );
}

export function ErpHomeModuleCard({
  module,
  href,
  screens,
  compact = false,
}: {
  readonly module: ErpModuleMenu;
  readonly href: string | undefined;
  readonly screens: number;
  readonly compact?: boolean | undefined;
}) {
  const Icon = module.icon;
  const hue = hueForCategory(module.category);
  const count = href ? (
    <>
      {screens}
      <span className={compact ? 'sr-only' : undefined}>
        {screens === 1 ? ' screen' : ' screens'}
      </span>
    </>
  ) : (
    'Not enabled'
  );
  const body = compact ? (
    <>
      <span
        aria-hidden="true"
        className="grid size-6 shrink-0 place-items-center text-foreground-lighter group-hover:text-[var(--eh-ink)] group-focus-visible:text-[var(--eh-ink)]"
      >
        <Icon className="size-4" strokeWidth={1.65} />
      </span>
      <span className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-2 gap-y-0.5">
        <span className={cn(chromeText.sm, 'font-medium wrap-anywhere text-foreground')}>
          {module.title}
        </span>
        <span className={cn(chromeText.xs, 'text-foreground-lighter tabular-nums')}>{count}</span>
      </span>
      {href && (
        <ArrowRightIcon
          aria-hidden="true"
          className="size-3.5 shrink-0 text-[var(--eh-ink)] opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 motion-reduce:transition-none rtl:-scale-x-100"
        />
      )}
    </>
  ) : (
    <>
      <AppCardArt appId={module.id} icon={Icon} />
      <span className="erp-app-card__body">
        <span className="erp-app-card__title">{module.title}</span>
        <span className="erp-app-card__description line-clamp-3">{module.description}</span>
        <span className="erp-app-card__footer">
          <span>{count}</span>
          {href && <ArrowRightIcon aria-hidden="true" className="size-4 rtl:-scale-x-100" />}
        </span>
      </span>
    </>
  );
  const className = cn(
    focusRing,
    compact
      ? 'group flex min-h-9 min-w-0 items-center gap-2 rounded-md px-2 py-1.5 transition-colors hover:bg-[var(--eh-soft)] focus-visible:bg-[var(--eh-soft)] motion-reduce:transition-none pointer-coarse:min-h-11'
      : 'erp-app-card',
    !href && 'border-dashed opacity-75',
  );
  if (!href) {
    return (
      <div data-erp-hue={hue} title={module.description} className={className}>
        {body}
      </div>
    );
  }
  return (
    <ErpScreenLink href={href} data-erp-hue={hue} title={module.description} className={className}>
      {body}
    </ErpScreenLink>
  );
}

const recordId = /\b([a-f0-9]{8})(?:[ -][a-f0-9]{4}){3}[ -]([a-f0-9]{12})\b/gi;

export function ErpHomeScreenChips({
  title,
  icon: Icon,
  screens,
}: {
  readonly title: string;
  readonly icon: typeof Clock;
  readonly screens: readonly ErpScreenRef[];
}) {
  if (screens.length === 0) return null;
  return (
    <section aria-label={title} className="flex min-w-0 flex-wrap items-center gap-2">
      <span className="heading-meta me-1 inline-flex items-center gap-1 text-foreground-lighter">
        <Icon aria-hidden="true" className="size-3" />
        {title}
      </span>
      {screens.map((screen) => {
        const module = ERP_MENU.find((m) => m.id === screen.moduleId);
        if (!module || !isModuleInProductMode(module, 'erp')) return null;
        const ModuleIcon = module.icon;
        const context = savedScreenContext(screen, screens, module.title);
        const label = context ? `${screen.label} · ${context}` : screen.label;
        const shortLabel = label.replace(
          recordId,
          (_, start: string, end: string) => `${start}…${end.slice(-4)}`,
        );
        return (
          <Link
            key={screen.path}
            to={screen.path}
            title={shortLabel !== label ? label : undefined}
            data-erp-hue={hueForCategory(module.category)}
            className={cn(
              chromeText.xs,
              focusRing,
              'inline-flex max-w-full items-center gap-1.5 rounded-full border border-border-default bg-surface-100 py-0.5 ps-1 pe-2.5 font-medium text-ink2 transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] hover:text-ink pointer-coarse:min-h-11',
            )}
          >
            <span
              aria-hidden="true"
              className="grid size-5 shrink-0 place-items-center rounded-full bg-[var(--eh-soft)] text-[var(--eh-ink)]"
            >
              <ModuleIcon className="size-3" strokeWidth={1.5} />
            </span>
            <span className="min-w-0 wrap-anywhere">{shortLabel}</span>
          </Link>
        );
      })}
    </section>
  );
}
