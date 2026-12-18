import { Link } from 'react-router-dom';
import { ArrowRight, type Clock } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForCategory, type PlatformModule } from '@linearbits/sdk';
import type { ErpScreenRef } from '@erp/hooks/useErpPrefs';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { ERP_MODULES } from './moduleRegistry';
import { ErpScreenLink } from './ErpScreenLink';
import { savedScreenContext } from './screens';

export function ErpHomeModuleCard({
  module,
  href,
  screens,
  compact = false,
}: {
  readonly module: PlatformModule;
  readonly href: string | undefined;
  readonly screens: number;
  readonly compact?: boolean | undefined;
}) {
  const Icon = module.icon;
  const body = compact ? (
    <>
      <span
        aria-hidden="true"
        className={cn('erp-chip size-7', href ? 'erp-chip--solid' : 'opacity-60')}
      >
        <Icon className="size-3.5" />
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'flex items-center gap-1.5 font-semibold text-ink')}>
          <span className="truncate">{module.title}</span>
          <span
            className={cn(
              chromeText.xs,
              'ms-auto shrink-0 font-medium text-[var(--eh-ink)] tabular-nums',
            )}
          >
            {href ? `${screens} ${screens === 1 ? 'view' : 'views'}` : 'Off'}
          </span>
          {href && (
            <ArrowRight
              aria-hidden="true"
              className="size-3 shrink-0 text-[var(--eh-ink)] opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 rtl:-scale-x-100"
            />
          )}
        </span>
      </span>
    </>
  ) : (
    <>
      <span
        aria-hidden="true"
        className={cn('erp-chip size-9', href ? 'erp-chip--solid' : 'opacity-60')}
      >
        <Icon className="size-[18px]" />
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'flex items-center gap-1 font-semibold text-ink')}>
          <span className="truncate">{module.title}</span>
          {href && (
            <ArrowRight
              aria-hidden="true"
              className="size-3.5 shrink-0 text-[var(--eh-ink)] opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 rtl:-scale-x-100"
            />
          )}
        </span>
        <span className={cn(chromeText.xs, 'mt-0.5 line-clamp-2 block text-ink3')}>
          {module.description}
        </span>
        <span
          className={cn(chromeText.xs, 'mt-1 block font-medium text-[var(--eh-ink)] tabular-nums')}
        >
          {href
            ? `${screens} ${screens === 1 ? 'screen' : 'screens'}`
            : 'Not enabled for this workspace'}
        </span>
      </span>
    </>
  );
  const className = cn(
    'erp-card group flex h-full border border-border-default bg-surface-100 transition-colors',
    compact ? 'items-center gap-2 px-2.5 py-1.5' : 'items-start gap-3 p-3',
    href ? 'hover:border-border-control-hover' : 'border-dashed',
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
        const module = ERP_MODULES.find((m) => m.id === screen.moduleId);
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
            <span aria-hidden="true" className="erp-chip size-5 shrink-0 rounded-full">
              <ModuleIcon className="size-3" />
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
