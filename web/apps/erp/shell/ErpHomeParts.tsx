import { Link } from 'react-router-dom';
import { ArrowRightIcon, type Clock } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import type { ErpScreenRef } from '@erp/hooks/useErpPrefs';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { ERP_MENU } from './moduleMenu';
import { ErpScreenLink } from './ErpScreenLink';
import { savedScreenContext } from './screens';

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
  const iconTileCls = cn(
    'erp-chip shrink-0 transition-[border-color,color,background-color,box-shadow] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none',
    compact ? 'size-7' : 'size-9',
    href
      ? 'group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft)] group-hover:text-[var(--eh-ink)] group-focus-visible:border-[var(--eh-line)] group-focus-visible:text-[var(--eh-ink)]'
      : 'opacity-50',
  );
  const countLabel = href ? `${screens} ${screens === 1 ? 'screen' : 'screens'}` : 'Off';
  const body = compact ? (
    <>
      <span aria-hidden="true" className={iconTileCls}>
        <Icon className="size-3.5" strokeWidth={1.6} />
      </span>
      <span className="flex min-w-0 flex-1 items-center gap-1.5">
        <span
          className={cn(
            chromeText.sm,
            'min-w-0 truncate font-medium tracking-[-0.01em] text-foreground',
          )}
        >
          {module.title}
        </span>
        <span
          className={cn(
            chromeText.xs,
            'ms-auto shrink-0 rounded-full border border-border-muted bg-surface-75/80 px-1.5 py-px font-mono leading-4 text-foreground-lighter tabular-nums',
          )}
        >
          {href ? screens : 'Off'}
        </span>
        {href && (
          <ArrowRightIcon
            aria-hidden="true"
            className="size-3 shrink-0 text-foreground-lighter opacity-0 transition-[opacity,transform,color] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 group-focus-visible:opacity-100 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
          />
        )}
      </span>
    </>
  ) : (
    <>
      <span className="flex w-full items-start justify-between gap-3">
        <span aria-hidden="true" className={iconTileCls}>
          <Icon className="size-[18px]" strokeWidth={1.6} />
        </span>
        <span
          className={cn(
            chromeText.xs,
            'inline-flex shrink-0 items-center rounded-full border px-2 py-0.5 font-mono leading-4 tabular-nums transition-colors duration-150',
            href
              ? 'border-border-muted bg-surface-75/80 text-foreground-lighter group-hover:border-[var(--eh-line)] group-hover:text-foreground-light'
              : 'border-dashed border-border-default bg-transparent text-foreground-muted',
          )}
        >
          {href ? countLabel : 'Not enabled'}
        </span>
      </span>
      <span className="mt-3 flex w-full min-w-0 flex-1 flex-col gap-1">
        <span
          className={cn(
            chromeText.sm,
            'flex items-center justify-between gap-2 font-medium tracking-[-0.01em] text-foreground',
          )}
        >
          <span className="min-w-0 truncate">{module.title}</span>
          {href && (
            <ArrowRightIcon
              aria-hidden="true"
              className="size-3.5 shrink-0 text-foreground-lighter opacity-50 transition-[opacity,transform,color] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 group-focus-visible:opacity-100 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
            />
          )}
        </span>
        <span className={cn(chromeText.xs, 'line-clamp-2 leading-[1.45] text-foreground-light')}>
          {module.description}
        </span>
      </span>
    </>
  );
  const className = cn(
    'erp-card group flex h-full min-w-0 border',
    compact ? 'items-center gap-2.5 px-3 py-2.5' : 'flex-col items-start p-4',
    !href && 'border-dashed opacity-70',
  );
  if (!href) {
    return (
      <div title={module.description} className={className}>
        {body}
      </div>
    );
  }
  return (
    <ErpScreenLink
      href={href}
      title={compact ? module.description : undefined}
      className={className}
    >
      {body}
    </ErpScreenLink>
  );
}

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
        return (
          <Link
            key={screen.path}
            to={screen.path}
            data-erp-hue={hueForCategory(module.category)}
            className={cn(
              chromeText.xs,
              focusRing,
              'inline-flex max-w-full items-center gap-1.5 rounded-full border border-border-default bg-surface-100 py-0.5 ps-1 pe-2.5 font-medium text-ink2 transition-colors hover:border-border-control-hover hover:bg-surface-200 hover:text-ink',
            )}
          >
            <span
              aria-hidden="true"
              className="grid size-5 shrink-0 place-items-center rounded-full bg-surface-75 text-foreground-light"
            >
              <ModuleIcon className="size-3" strokeWidth={1.5} />
            </span>
            <span className="min-w-0 wrap-anywhere">
              {screen.label}
              {context && <span className="text-ink3"> · {context}</span>}
            </span>
          </Link>
        );
      })}
    </section>
  );
}
