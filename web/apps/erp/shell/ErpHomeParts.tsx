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
  const body = compact ? (
    <>
      <span
        aria-hidden="true"
        className={cn(
          'grid size-7 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light',
          !href && 'opacity-50',
        )}
      >
        <Icon className="size-3.5" strokeWidth={1.5} />
      </span>
      <span className="min-w-0 flex-1">
        <span
          className={cn(chromeText.sm, 'flex items-center gap-1.5 font-medium text-foreground')}
        >
          <span className="truncate">{module.title}</span>
          <span
            className={cn(
              chromeText.xs,
              'ms-auto shrink-0 font-mono text-foreground-lighter tabular-nums',
            )}
          >
            {href ? `${screens}` : 'Off'}
          </span>
          {href && (
            <ArrowRightIcon
              aria-hidden="true"
              className="size-3 shrink-0 text-foreground-lighter opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 rtl:-scale-x-100"
            />
          )}
        </span>
      </span>
    </>
  ) : (
    <>
      <span
        aria-hidden="true"
        className={cn(
          'grid size-9 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light',
          !href && 'opacity-50',
        )}
      >
        <Icon className="size-[18px]" strokeWidth={1.5} />
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'flex items-center gap-1 font-medium text-foreground')}>
          <span className="truncate">{module.title}</span>
          {href && (
            <ArrowRightIcon
              aria-hidden="true"
              className="size-3.5 shrink-0 text-foreground-lighter opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 rtl:-scale-x-100"
            />
          )}
        </span>
        <span className={cn(chromeText.xs, 'mt-0.5 line-clamp-2 block text-foreground-light')}>
          {module.description}
        </span>
        <span
          className={cn(
            chromeText.xs,
            'mt-1.5 block font-mono text-foreground-lighter tabular-nums',
          )}
        >
          {href
            ? `${screens} ${screens === 1 ? 'screen' : 'screens'}`
            : 'Not enabled for this workspace'}
        </span>
      </span>
    </>
  );
  const className = cn(
    'erp-card group flex h-full rounded-[var(--radius)] border border-border-default bg-surface-100 transition-colors active:scale-[0.99]',
    compact ? 'items-center gap-2.5 px-3 py-2' : 'items-start gap-3 p-4',
    href ? 'hover:border-border-control-hover hover:bg-surface-200' : 'border-dashed opacity-75',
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
