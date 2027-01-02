import { useId, useLayoutEffect, useRef, type ReactNode } from 'react';
import { ArrowDownRightIcon, ArrowUpRightIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import './console.css';

/** Titled section panel shared between ERP Platform Admin and the unified Admin Console. */
export function ErpPanel({
  title,
  actions,
  children,
  className,
}: {
  readonly title?: string | undefined;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
  readonly className?: string | undefined;
}) {
  const id = useId();
  return (
    <section
      aria-labelledby={title ? id : undefined}
      className={cn(
        'erp-platform-panel erp-panel min-w-0 rounded-[var(--radius)] border border-edge bg-panel',
        className,
      )}
    >
      {(title || actions) && (
        <header className="flex flex-wrap items-center gap-1.5 rounded-t-[var(--radius)] border-b border-edge px-3 py-1.5">
          {title && (
            <h2
              id={id}
              className={cn(chromeText.sm, 'min-w-0 flex-1 basis-36 font-semibold text-ink')}
            >
              {title}
            </h2>
          )}
          {actions}
        </header>
      )}
      {children}
    </section>
  );
}

/**
 * The name in a directory row, for screen readers and the mouse. The row itself
 * is the keyboard stop, so this is left out of the tab order.
 */
export function DirectoryTrigger({
  label,
  onOpen,
  children,
}: {
  readonly label?: string | undefined;
  readonly onOpen: () => void;
  readonly children: ReactNode;
}) {
  return (
    <button
      tabIndex={-1}
      type="button"
      aria-haspopup="dialog"
      aria-label={label}
      className={cn(focusRing, 'erp-directory-trigger')}
      onClick={onOpen}
    >
      {children}
    </button>
  );
}

type ErpTone = 'neutral' | 'accent' | 'good' | 'warn' | 'bad';

const SEGMENT_DOT_TONE: Record<ErpTone, string> = {
  neutral: 'bg-ink3',
  accent: 'bg-accent',
  good: 'bg-good',
  warn: 'bg-warn',
  bad: 'bg-bad',
};

export interface SegmentOption<T extends string> {
  readonly value: T;
  readonly label: string;
  readonly count?: number | undefined;
  readonly tone?: ErpTone | undefined;
}

const COUNT_FMT = new Intl.NumberFormat();

/** Segmented filter / tab bar styled with Tailwind tokens so it works identically in /erp and /admin. */
export function Segments<T extends string>({
  label,
  options,
  value,
  onChange,
}: {
  readonly label: string;
  readonly options: readonly SegmentOption<T>[];
  readonly value: T;
  readonly onChange: (value: T) => void;
}) {
  const strip = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const current = strip.current;
    if (!current) return;
    const reveal = () => {
      const item = current.querySelector('[aria-pressed="true"]')?.getBoundingClientRect();
      const edge = current.getBoundingClientRect();
      if (!item) return;
      if (item.left < edge.left) current.scrollLeft += item.left - edge.left;
      else if (item.right > edge.right) current.scrollLeft += item.right - edge.right;
    };
    reveal();
    if (typeof ResizeObserver === 'undefined') return;
    const resize = new ResizeObserver(reveal);
    resize.observe(current);
    return () => resize.disconnect();
  }, [value]);
  return (
    <div
      ref={strip}
      role="group"
      aria-label={label}
      className="erp-platform-tabs erp-segments inline-flex min-w-0 max-w-full gap-0.5 border-b border-edge"
    >
      {options.map((option) => {
        const active = option.value === value;
        return (
          <button
            tabIndex={0}
            key={option.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(option.value)}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex shrink-0 items-center gap-1.5 px-2.5 py-1 font-medium whitespace-nowrap',
              active ? 'text-ink' : 'text-ink2 hover:text-ink',
            )}
          >
            {option.tone && (
              <span
                aria-hidden="true"
                className={cn('size-2 rounded-full', SEGMENT_DOT_TONE[option.tone])}
              />
            )}
            <span>{option.label}</span>
            {option.count !== undefined && (
              <span className="erp-segments__count rounded-full bg-panel2 px-1.5 text-[12px] leading-4 tabular-nums">
                {COUNT_FMT.format(option.count)}
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}

export type TileTone = 'neutral' | 'good' | 'warn' | 'bad';

const TILE_VALUE_TONE: Record<TileTone, string> = {
  neutral: 'text-ink',
  good: 'text-good',
  warn: 'text-warn',
  bad: 'text-bad',
};

function formatChange(deltaPct: number): string {
  if (!Number.isFinite(deltaPct)) return '—';
  const rounded = Math.round(deltaPct * 10) / 10;
  return `${rounded > 0 ? '+' : ''}${rounded}%`;
}

/** Headline metric tile compatible with both `/erp` and `/admin`. */
export function StatTile({
  label,
  value,
  hint,
  change,
  changeNote,
  tone = 'neutral',
  icon: Icon,
  to,
  footer,
}: {
  readonly label: string;
  readonly value: string;
  readonly hint?: string | undefined;
  readonly change?: number | null | undefined;
  readonly changeNote?: string | undefined;
  readonly tone?: TileTone | undefined;
  readonly icon?: LucideIcon | undefined;
  readonly to?: string | undefined;
  readonly footer?: ReactNode;
}) {
  const up = (change ?? 0) > 0;
  return (
    <div
      data-tone={tone}
      className={cn(
        'erp-platform-metric erp-stat relative flex h-full min-w-0 flex-col gap-0.5 rounded-[var(--erp-card-radius)] border border-edge bg-panel px-3 py-1.5',
        to && 'hover:border-[var(--eh-line,var(--border-strong))]',
      )}
    >
      <dt className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1.5 font-medium text-ink3')}>
        {Icon && (
          <span aria-hidden="true" className="erp-chip size-5">
            <Icon className="size-3" />
          </span>
        )}
        <span className="min-w-0 break-words">{label}</span>
      </dt>
      <dd className="m-0 flex min-w-0 flex-col gap-1">
        <span
          dir={/^[\d.,+\-\s/%]+$/.test(value.trim()) ? 'ltr' : undefined}
          className={cn(
            'text-lg leading-tight font-semibold tabular-nums [overflow-wrap:anywhere] [unicode-bidi:isolate]',
            TILE_VALUE_TONE[tone],
          )}
        >
          {value}
        </span>
        {typeof change === 'number' && Number.isFinite(change) ? (
          <span className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1 text-ink3')}>
            <span
              className={cn(
                'inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-0.5 font-medium',
                change === 0
                  ? 'bg-panel2 text-ink2'
                  : up
                    ? 'bg-goodbg text-good'
                    : 'bg-badbg text-bad',
              )}
            >
              {change === 0 ? null : up ? (
                <ArrowUpRightIcon aria-hidden="true" className="size-3" />
              ) : (
                <ArrowDownRightIcon aria-hidden="true" className="size-3" />
              )}
              <span className="sr-only">{change === 0 ? 'Unchanged' : up ? 'Up' : 'Down'}</span>
              {formatChange(change)}
            </span>
            {changeNote && <span className="truncate">{changeNote}</span>}
          </span>
        ) : (
          hint && <span className={cn(chromeText.xs, 'truncate text-ink3')}>{hint}</span>
        )}
        {footer}
      </dd>
      {to && (
        <a
          href={to}
          aria-label={`${label}: ${value}`}
          onClick={(e) => {
            if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey) {
              e.preventDefault();
              navigateToAppUrl(to);
            }
          }}
          className={cn(focusRing, 'absolute inset-0 rounded-[var(--radius)]')}
        />
      )}
    </div>
  );
}
