import type { ReactNode } from 'react';
import { ArrowRight, type LucideIcon } from 'lucide-react';
import { hueForCategory } from '@linearbits/sdk';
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
      className="erp-band erp-home-pulse p-3"
    >
      <header className="erp-home-pulse__header">
        <h2 id={id} className="heading-meta flex items-center gap-1.5 text-[var(--eh-ink)]">
          <Icon aria-hidden="true" className="size-4 shrink-0" />
          {title}
        </h2>
        <ErpScreenLink
          href={href}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex items-center gap-1.5 rounded-sm font-medium text-ink2 hover:text-ink',
          )}
        >
          {action}
          <ArrowRight aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />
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
}: {
  readonly icon: LucideIcon;
  readonly href: string;
  readonly label: string;
  readonly value: string;
  readonly hint?: string | undefined;
}) {
  return (
    <ErpScreenLink
      href={href}
      className="erp-card flex min-w-0 items-start gap-3 border border-border-default bg-surface-100 p-3 transition-colors hover:border-border-control-hover"
    >
      <span aria-hidden="true" className="erp-chip size-8">
        <Icon className="size-4" />
      </span>
      <span className="min-w-0 flex-1 wrap-anywhere">
        <span className={cn(chromeText.xs, 'block text-ink3')}>{label}</span>
        <span className="block text-base leading-tight font-semibold text-ink tabular-nums">
          {value}
        </span>
        {hint && <span className={cn(chromeText.xs, 'mt-0.5 block text-ink3')}>{hint}</span>}
      </span>
    </ErpScreenLink>
  );
}
