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
  const hue = hueForCategory(module.category);
  const iconTileCls = cn(
    'erp-chip shrink-0 transition-[border-color,color,background-color,box-shadow] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none',
    compact ? 'size-7' : 'size-8',
    href
      ? 'group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft-2)] group-hover:text-[var(--eh-ink)] group-focus-visible:border-[var(--eh-line)] group-focus-visible:text-[var(--eh-ink)]'
      : 'border-border-muted bg-surface-75 text-foreground-muted opacity-65',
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
            'ms-auto shrink-0 rounded-full border px-1.5 py-px font-mono leading-4 tabular-nums',
            href
              ? 'border-[var(--eh-line)]/65 bg-[var(--eh-soft)]/70 text-[var(--eh-ink)]'
              : 'border-border-muted bg-surface-75/80 text-foreground-lighter',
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
    <span className="flex w-full min-w-0 items-start gap-2.5">
      <span aria-hidden="true" className={iconTileCls}>
        <Icon className="size-4" strokeWidth={1.6} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="flex items-center justify-between gap-2">
          <span
            className={cn(
              chromeText.sm,
              'min-w-0 truncate font-medium tracking-[-0.01em] text-foreground',
            )}
          >
            {module.title}
          </span>
          <span className="flex shrink-0 items-center gap-1.5">
            <span
              className={cn(
                chromeText.xs,
                'inline-flex shrink-0 items-center rounded-full border px-2 py-px font-mono leading-4 tabular-nums transition-colors duration-150',
                href
                  ? 'border-[var(--eh-line)]/65 bg-[var(--eh-soft)]/70 text-[var(--eh-ink)] group-hover:border-[var(--eh-line)]'
                  : 'border-dashed border-border-default bg-transparent text-foreground-muted',
              )}
            >
              {href ? countLabel : 'Not enabled'}
            </span>
            {href && (
              <ArrowRightIcon
                aria-hidden="true"
                className="size-3.5 shrink-0 text-foreground-lighter opacity-55 transition-[opacity,transform,color] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 group-focus-visible:opacity-100 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
              />
            )}
          </span>
        </span>
        <span
          className={cn(chromeText.xs, 'mt-1 line-clamp-2 leading-[1.4] text-foreground-light')}
        >
          {module.description}
        </span>
      </span>
    </span>
  );
  const className = cn(
    'erp-card group flex h-full min-w-0 border',
    compact ? 'items-center gap-2.5 px-3 py-2' : 'items-start p-3',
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
    <ErpScreenLink
      href={href}
      data-erp-hue={hue}
      title={compact ? module.description : undefined}
      className={className}
    >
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
