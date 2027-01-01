import type { ReactNode } from 'react';
import { ArrowRightIcon, type LucideIcon } from 'lucide-react';
import { hueForCategory, type ModuleHue } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKitLayout';
import { ErpScreenLink } from './ErpScreenLink';

export function ErpHomePulse({
  id,
  title,
  category,
  icon: Icon,
  href,
  action,
  children,
}: {
  readonly id: string;
  readonly title: string;
  readonly category: 'Overview' | 'Finance' | 'Sales' | 'Operations' | 'Career' | 'Learning';
  readonly icon: LucideIcon;
  readonly href: string;
  readonly action: string;
  readonly children: ReactNode;
}) {
  return (
    <section
      data-erp-hue={hueForCategory(category)}
      aria-labelledby={id}
      className="erp-home-pulse flex flex-col gap-3"
    >
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={id} className="heading-meta flex items-center gap-1.5 text-foreground-light">
          <Icon
            aria-hidden="true"
            className="size-3.5 shrink-0 text-foreground-lighter"
            strokeWidth={1.5}
          />
          {title}
        </h2>
        <ErpScreenLink
          href={href}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex items-center gap-1.5 rounded-sm font-medium text-foreground-light transition-colors hover:text-foreground',
          )}
        >
          {action}
          <ArrowRightIcon aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />
        </ErpScreenLink>
      </header>
      <ErpGrid fit min="13rem" className="erp-home-pulse__grid">
        {children}
      </ErpGrid>
    </section>
  );
}

export function ErpHomePulseCard({
  icon: Icon,
  href,
  label,
  value,
  hint,
  hue,
}: {
  readonly icon: LucideIcon;
  readonly href: string;
  readonly label: string;
  readonly value: string;
  readonly hint?: string | undefined;
  readonly hue?: ModuleHue | undefined;
}) {
  return (
    <ErpScreenLink
      href={href}
      data-erp-hue={hue}
      className="erp-card group flex h-full min-w-0 flex-col justify-between gap-2 border p-3 active:scale-[0.99]"
    >
      <div className="flex items-center justify-between gap-2">
        <span dir="auto" className="heading-meta truncate text-foreground-lighter">
          {label}
        </span>
        <span
          aria-hidden="true"
          className="erp-chip size-7 transition-[border-color,color,background-color] duration-150 group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft-2)] group-hover:text-[var(--eh-ink)]"
        >
          <Icon className="size-3.5" strokeWidth={1.6} />
        </span>
      </div>
      <div className="min-w-0">
        <span
          dir="auto"
          className="block text-xl leading-tight font-semibold tracking-[-0.025em] text-foreground tabular-nums [unicode-bidi:isolate]"
        >
          {value}
        </span>
        {hint && (
          <span
            dir="auto"
            className={cn(chromeText.xs, 'mt-0.5 block truncate text-foreground-light')}
          >
            {hint}
          </span>
        )}
      </div>
    </ErpScreenLink>
  );
}
