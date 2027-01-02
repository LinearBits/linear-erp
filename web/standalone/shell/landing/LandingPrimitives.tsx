import type { ReactNode } from 'react';
import {
  handleLandingLinkClick,
  landingHref,
  type LandingNavigate,
} from '@linearbits/shell-kit/landing/landingNav';
import { cn } from '../../lib/utils/cn';

export interface LandingSectionHeaderProps {
  readonly titleId?: string | undefined;
  readonly eyebrow?: string | undefined;
  readonly title: ReactNode;
  readonly subtitle?: ReactNode | undefined;
  readonly action?: ReactNode | undefined;
  readonly className?: string | undefined;
}

export function LandingSectionHeader({
  titleId,
  eyebrow,
  title,
  subtitle,
  action,
  className,
}: LandingSectionHeaderProps) {
  return (
    <div className={cn('flex flex-wrap items-end justify-between gap-4', className)}>
      <div className="max-w-2xl space-y-1.5">
        {eyebrow ? (
          <p className="text-xs font-semibold uppercase tracking-wider text-accent">{eyebrow}</p>
        ) : null}
        <h2 id={titleId} className="text-xl font-bold tracking-tight text-foreground sm:text-2xl">
          {title}
        </h2>
        {subtitle ? <p className="text-sm text-foreground-light">{subtitle}</p> : null}
      </div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </div>
  );
}

export interface SegmentedTabItem<T extends string = string> {
  readonly id: T;
  readonly label: string;
  readonly icon?: ReactNode | undefined;
  readonly hint?: string | undefined;
}

export function LandingSegmentedTabs<T extends string>({
  ariaLabel,
  items,
  value,
  onChange,
  panelId,
  className,
}: {
  readonly ariaLabel: string;
  readonly items: readonly SegmentedTabItem<T>[];
  readonly value: T;
  readonly onChange: (next: T) => void;
  readonly panelId?: string | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <div
      role="tablist"
      aria-label={ariaLabel}
      className={cn(
        'inline-flex flex-wrap items-center gap-1 rounded-lg border border-border-default bg-surface-100 p-1',
        className,
      )}
    >
      {items.map((item) => {
        const selected = item.id === value;
        return (
          <button
            tabIndex={0}
            key={item.id}
            type="button"
            role="tab"
            aria-selected={selected}
            aria-controls={panelId}
            onClick={() => onChange(item.id)}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
              selected
                ? 'bg-accent text-accent-contrast'
                : 'text-foreground-light hover:bg-surface-200 hover:text-foreground',
            )}
          >
            {item.icon}
            <span>{item.label}</span>
          </button>
        );
      })}
    </div>
  );
}

export function LandingFeedbackBadge({
  tone = 'info',
  className,
  children,
}: {
  readonly tone?: 'info' | 'success' | 'warn' | 'error' | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  const toneClass =
    tone === 'success'
      ? 'border-good/30 bg-good-bg text-good'
      : tone === 'warn'
        ? 'border-warn/30 bg-warn-bg text-warn'
        : tone === 'error'
          ? 'border-bad/30 bg-bad-bg text-bad'
          : 'border-border-default bg-surface-100 text-foreground-light';
  return (
    <div className={cn('rounded-lg border px-3 py-2 text-xs font-medium', toneClass, className)}>
      {children}
    </div>
  );
}

export function LandingLink({
  href,
  onNavigate,
  className,
  children,
}: {
  readonly href: string;
  readonly onNavigate?: LandingNavigate | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  const resolved = landingHref(href);
  return (
    <a
      href={resolved}
      onClick={(event) => handleLandingLinkClick(resolved, event, onNavigate)}
      className={className}
    >
      {children}
    </a>
  );
}
