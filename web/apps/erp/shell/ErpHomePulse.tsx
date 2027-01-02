import type { ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import { hueForCategory, type ModuleHue } from '@linearbits/sdk';
import { chromeText, cn } from '@linearbits/sdk/ui';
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
      className="erp-home-pulse flex flex-col gap-1.5"
    >
      <h2 id={id} className="heading-meta flex items-center gap-1.5 text-foreground-light">
        <Icon aria-hidden="true" className="size-3.5 shrink-0 text-[var(--eh-ink)]" />
        {title}
      </h2>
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
      className="erp-card group flex h-full min-w-0 items-start gap-2.5 border px-3 py-2 active:scale-[0.99]"
    >
      <span
        aria-hidden="true"
        className="erp-chip mt-0.5 size-8 transition-colors group-hover:bg-[var(--eh-soft-2)]"
      >
        <Icon className="size-4" strokeWidth={1.6} />
      </span>
      <div className="min-w-0 flex-1">
        <span dir="auto" className={cn(chromeText.sm, 'block font-medium text-ink2')}>
          {label}
        </span>
        <span
          dir="auto"
          className="block text-xl leading-tight font-semibold tracking-[-0.025em] wrap-anywhere text-foreground tabular-nums [unicode-bidi:isolate]"
        >
          {value}
        </span>
        {hint && (
          <span
            dir="auto"
            className={cn(chromeText.xs, 'mt-0.5 block wrap-anywhere text-foreground-light')}
          >
            {hint}
          </span>
        )}
      </div>
    </ErpScreenLink>
  );
}
