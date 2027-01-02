import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { MoreHorizontalIcon, type LucideIcon } from 'lucide-react';
import { ButtonLink } from './ButtonLink';
import { ErpMenu } from './ErpMenu';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export type StudioStatTone = 'neutral' | 'accent' | 'good' | 'warn' | 'bad';

export interface StudioStatItem {
  readonly id: string;
  readonly label: string;
  readonly value: ReactNode;
  readonly hint?: ReactNode | undefined;
  readonly tone?: StudioStatTone | undefined;
  readonly icon?: LucideIcon | undefined;
  readonly to?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly active?: boolean | undefined;
  readonly title?: string | undefined;
}

const DOT_CLASS: Record<StudioStatTone, string> = {
  neutral: 'bg-ink3/50',
  accent: 'bg-accent',
  good: 'bg-good',
  warn: 'bg-warn',
  bad: 'bg-bad',
};

const VALUE_TONE: Record<StudioStatTone, string> = {
  neutral: 'text-ink',
  accent: 'text-accent-text',
  good: 'text-good',
  warn: 'text-warn',
  bad: 'text-bad',
};

/**
 * Supabase-Studio-style compact horizontal hairline metric strip.
 * Zero heavy card shadows: neutral `surface-100` fill, 1px hairline dividers,
 * monospace uppercase labels, and tabular-nums figures. Any item can act as
 * a filter toggle (`onClick` + `active`) or drill-down link (`to`).
 */
export function StudioStatBar({
  items,
  label = 'Summary metrics',
  className,
}: {
  readonly items: readonly StudioStatItem[];
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (items.length === 0) return null;

  return (
    <div
      role="region"
      aria-label={label}
      className={cn(
        'erp-studio-statbar grid grid-cols-2 overflow-hidden rounded-[var(--radius)] border border-border-default bg-surface-100 sm:grid-cols-3 lg:grid-cols-[repeat(auto-fit,minmax(8.5rem,1fr))]',
        className,
      )}
    >
      {items.map((item, idx) => {
        const tone = item.tone ?? 'neutral';
        const Icon = item.icon;
        const inner = (
          <>
            <span className="flex min-w-0 items-center justify-between gap-1.5">
              <span className="erp-studio-stat__label flex min-w-0 items-center gap-1.5 font-mono text-[12px] font-medium tracking-[0.06em] text-ink3 uppercase">
                {item.tone && item.tone !== 'neutral' && (
                  <span
                    aria-hidden="true"
                    className={cn('size-1.5 shrink-0 rounded-full', DOT_CLASS[tone])}
                  />
                )}
                <span className="truncate">{item.label}</span>
              </span>
              {Icon && (
                <Icon
                  aria-hidden="true"
                  className="size-3.5 shrink-0 text-ink3/80"
                  strokeWidth={1.5}
                />
              )}
            </span>
            <span className="erp-studio-stat__value mt-0.5 flex min-w-0 items-baseline justify-between gap-2">
              <span
                className={cn(
                  'truncate text-base leading-tight font-semibold tracking-tight tabular-nums',
                  VALUE_TONE[tone],
                )}
              >
                {item.value}
              </span>
              {item.hint != null && item.hint !== '' && (
                <span className={cn(chromeText.xs, 'shrink-0 truncate text-ink3 tabular-nums')}>
                  {item.hint}
                </span>
              )}
            </span>
          </>
        );

        const cellCls = cn(
          'flex min-w-0 flex-col justify-between border-border-muted px-3 py-2 text-start transition-colors',
          idx > 0 && 'sm:border-s',
          idx % 2 === 1 && 'border-s',
          idx >= 2 && 'border-t sm:border-t-0',
          item.active && 'erp-studio-stat--active bg-surface-200 ring-1 ring-inset ring-accent/40',
        );

        if (item.to) {
          return (
            <Link
              key={item.id}
              to={item.to}
              title={item.title}
              className={cn(focusRing, cellCls, 'hover:bg-surface-200')}
            >
              {inner}
            </Link>
          );
        }

        if (item.onClick) {
          return (
            <button
              tabIndex={0}
              key={item.id}
              type="button"
              title={item.title}
              aria-pressed={item.active}
              onClick={item.onClick}
              className={cn(focusRing, cellCls, 'cursor-pointer hover:bg-surface-200')}
            >
              {inner}
            </button>
          );
        }

        return (
          <div key={item.id} title={item.title} className={cellCls}>
            {inner}
          </div>
        );
      })}
    </div>
  );
}

export interface StudioFilterPill<T extends string> {
  readonly value: T;
  readonly label: string;
  readonly count?: number | undefined;
  readonly tone?: StudioStatTone | undefined;
}

/**
 * Compact pill filter bar with live counts and active monochrome highlight
 * (Supabase Studio status-filter convention).
 */
export function StudioFilterPills<T extends string>({
  label,
  options,
  value,
  onChange,
  className,
}: {
  readonly label: string;
  readonly options: readonly StudioFilterPill<T>[];
  readonly value: T;
  readonly onChange: (next: T) => void;
  readonly className?: string | undefined;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn('flex flex-wrap items-center gap-1', className)}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        const tone = opt.tone ?? 'neutral';
        return (
          <button
            tabIndex={0}
            key={opt.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className={cn(
              focusRing,
              chromeText.xs,
              'inline-flex h-7 items-center gap-1.5 rounded-[var(--radius)] border px-2 font-medium whitespace-nowrap transition-colors',
              active
                ? 'border-border-strong bg-surface-200 text-ink'
                : 'border-border-default bg-surface-75 text-ink2 hover:border-border-control-hover hover:bg-surface-100 hover:text-ink',
            )}
          >
            {opt.tone && opt.tone !== 'neutral' && (
              <span aria-hidden="true" className={cn('size-1.5 rounded-full', DOT_CLASS[tone])} />
            )}
            <span>{opt.label}</span>
            {opt.count !== undefined && (
              <span
                className={cn(
                  'rounded px-1 font-mono text-[12px] tabular-nums',
                  active ? 'bg-surface-300/80 text-ink' : 'bg-surface-200/80 text-ink3',
                )}
              >
                {opt.count}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

export interface StudioQuickAction {
  readonly id: string;
  readonly label: string;
  readonly icon: LucideIcon;
  readonly to?: string | undefined;
  readonly href?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly kbd?: string | undefined;
  readonly external?: boolean | undefined;
  readonly primary?: boolean | undefined;
  readonly disabled?: boolean | undefined;
}

export type DashboardAction = Pick<StudioQuickAction, 'id' | 'icon' | 'label' | 'primary'> & {
  readonly to: string;
};

export function DashboardActions({
  actions,
  label = 'Dashboard quick actions',
  menuLabel = 'Dashboard actions',
}: {
  readonly actions: readonly DashboardAction[];
  readonly label?: string;
  readonly menuLabel?: string;
}) {
  const primary = actions.find((action) => action.primary);
  const other = actions.filter((action) => action !== primary);
  if (actions.length === 0) return null;
  return (
    <nav aria-label={label} className="flex items-center gap-1.5">
      {primary && (
        <ButtonLink
          to={primary.to}
          variant="primary"
          icon={<primary.icon aria-hidden="true" className="size-4" />}
        >
          {primary.label}
        </ButtonLink>
      )}
      {other.length > 0 && (
        <ErpMenu
          label={menuLabel}
          text="Actions"
          icon={<MoreHorizontalIcon aria-hidden="true" className="size-4" />}
        >
          {(close) => (
            <ul className="flex flex-col gap-0.5">
              {other.map(({ id, label, to, icon: Icon }) => (
                <li key={id}>
                  <Link
                    to={to}
                    onClick={close}
                    className={cn(
                      chromeText.sm,
                      focusRing,
                      'flex min-h-9 items-center gap-2.5 rounded-[var(--radius)] px-2.5 font-medium text-ink hover:bg-panel2 pointer-coarse:min-h-11',
                    )}
                  >
                    <Icon aria-hidden="true" className="size-4 text-ink3" strokeWidth={1.6} />
                    {label}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </ErpMenu>
      )}
    </nav>
  );
}

/**
 * Compact horizontal row of quick-jump commands rendered as 1px hairline pills
 * with optional monospace shortcut badges (Supabase Studio quick-actions strip).
 */
export function StudioQuickActions({
  actions,
  label = 'Quick actions',
  className,
}: {
  readonly actions: readonly StudioQuickAction[];
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (actions.length === 0) return null;

  return (
    <nav
      aria-label={label}
      className={cn('erp-quick-actions flex flex-wrap items-center gap-1.5', className)}
    >
      {actions.map((action) => {
        const Icon = action.icon;
        const cls = cn(
          focusRing,
          chromeText.xs,
          'inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[var(--radius)] border px-2.5 font-medium whitespace-nowrap transition-colors',
          action.primary
            ? 'border-accent/50 bg-accent/10 text-accent-text hover:bg-accent/15'
            : 'border-border-default bg-surface-100 text-ink2 hover:border-border-control-hover hover:bg-surface-200 hover:text-ink',
          action.disabled && 'pointer-events-none opacity-50',
        );
        const content = (
          <>
            <Icon aria-hidden="true" className="size-3.5 shrink-0" strokeWidth={1.6} />
            <span>{action.label}</span>
            {action.kbd && (
              <kbd className="erp-kbd hidden font-mono text-[12px] sm:inline-flex">
                {action.kbd}
              </kbd>
            )}
          </>
        );
        if (action.href) {
          return (
            <a
              key={action.id}
              href={action.href}
              target={action.external ? '_blank' : undefined}
              rel={action.external ? 'noopener noreferrer' : undefined}
              className={cls}
            >
              {content}
            </a>
          );
        }
        if (action.to) {
          return (
            <Link key={action.id} to={action.to} className={cls}>
              {content}
            </Link>
          );
        }
        return (
          <button
            tabIndex={0}
            key={action.id}
            type="button"
            disabled={action.disabled}
            onClick={action.onClick}
            className={cls}
          >
            {content}
          </button>
        );
      })}
    </nav>
  );
}
