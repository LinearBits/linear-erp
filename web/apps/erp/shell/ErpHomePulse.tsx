import type { ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import { hueForCategory, type ModuleHue } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKitLayout';
import { ErpScreenLink } from './ErpScreenLink';

export function ErpHomePulse({
  id,
  title,
  category,
  icon: Icon,
  children,
}: {
  readonly id: string;
  readonly title: string;
  readonly category: 'Overview' | 'Finance' | 'Sales' | 'Operations' | 'Career' | 'Learning';
  readonly icon: LucideIcon;
  readonly children: ReactNode;
}) {
  return (
    <section
      data-erp-hue={hueForCategory(category)}
      aria-labelledby={id}
      className="erp-home-pulse flex flex-col gap-2"
    >
      <h2 id={id} className="flex items-center gap-2 text-sm font-semibold text-foreground">
        <Icon aria-hidden="true" className="size-4 shrink-0 text-[var(--eh-ink)]" />
        {title}
      </h2>
      <ErpGrid fit min="13rem" className="erp-home-pulse__grid gap-3">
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
      className={cn(focusRing, 'erp-card group flex h-full min-w-0 items-start gap-3 border p-3.5')}
    >
      <span
        aria-hidden="true"
        className="erp-chip size-9 transition-colors group-hover:bg-[var(--eh-soft-2)] motion-reduce:transition-none"
      >
        <Icon className="size-4.5" strokeWidth={1.75} />
      </span>
      <div className="min-w-0 flex-1">
        <span dir="auto" className={cn(chromeText.sm, 'block font-medium text-ink2')}>
          {label}
        </span>
        <span
          dir="auto"
          className="mt-1 block text-2xl leading-tight font-semibold tracking-tight wrap-anywhere text-foreground tabular-nums [unicode-bidi:isolate]"
        >
          {value}
        </span>
        {hint && (
          <span
            dir="auto"
            className={cn(chromeText.xs, 'mt-1 block wrap-anywhere text-foreground-light')}
          >
            {hint}
          </span>
        )}
      </div>
    </ErpScreenLink>
  );
}
