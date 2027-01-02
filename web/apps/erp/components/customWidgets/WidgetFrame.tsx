import { useId, type HTMLAttributes, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import type { ModuleHue } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { SeeAll } from '@erp/components/CommerceBlocks';
import type { WidgetSpan } from '@erp/kit/customWidgets';

/** How many columns of the three-column board (`WidgetBoardGrid`) a widget takes. */
export const SPAN_CLASS: Readonly<Record<WidgetSpan, string>> = {
  full: '@min-[40rem]/dashboard:col-span-2 @min-[64rem]/dashboard:col-span-3',
  wide: '@min-[40rem]/dashboard:col-span-2',
  narrow: '',
};

export function WidgetBoardGrid({
  children,
  className,
  ...rest
}: Omit<HTMLAttributes<HTMLDivElement>, 'children'> & { readonly children: ReactNode }) {
  return (
    <div className="@container/dashboard min-w-0">
      <div
        {...rest}
        className={cn(
          'grid min-w-0 grid-cols-1 gap-3 @min-[40rem]/dashboard:grid-cols-2 @min-[64rem]/dashboard:grid-cols-3',
          className,
        )}
      >
        {children}
      </div>
    </div>
  );
}

/**
 * Keeps one widget's render error to its own cell: a failure card at the
 * widget's width, with a retry, while the rest of the board keeps working.
 */
export function WidgetBoundary({
  title,
  span,
  resetKeys,
  children,
}: {
  readonly title: string;
  readonly span: WidgetSpan;
  /** The data the widget draws: a new read retries it. */
  readonly resetKeys: readonly unknown[];
  readonly children: ReactNode;
}) {
  return (
    <PanelBoundary
      what={title}
      resetKeys={resetKeys}
      title={`Could not show “${title}”.`}
      hint="The rest of the dashboard still works."
      fallbackClassName={cn('min-w-0', SPAN_CLASS[span])}
    >
      {children}
    </PanelBoundary>
  );
}

/** A dashboard widget: a hued icon chip, a title, an optional drill-down, and the body. */
export function WidgetFrame({
  icon: Icon,
  hue,
  title,
  span,
  meta,
  more,
  children,
  bodyClassName,
  level = 2,
}: {
  readonly icon: LucideIcon;
  readonly hue?: ModuleHue | undefined;
  readonly title: string;
  readonly span: WidgetSpan;
  /** Small text beside the title (the window, a basis). */
  readonly meta?: ReactNode;
  /** The drill-down for the whole widget. */
  readonly more?: { readonly label: string; readonly to: string } | undefined;
  readonly children: ReactNode;
  readonly bodyClassName?: string | undefined;
  /** Heading level of the title: 3 when the widget sits inside a titled section. */
  readonly level?: 2 | 3 | undefined;
}) {
  const titleId = useId();
  const Heading = level === 3 ? 'h3' : 'h2';
  return (
    <section
      aria-labelledby={titleId}
      data-erp-hue={hue}
      className={cn(
        '@container/widget flex h-full min-w-0 flex-col overflow-hidden rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 shadow-[var(--card-shadow,none)] transition-colors focus-within:border-[var(--eh-line)] motion-reduce:transition-none',
        SPAN_CLASS[span],
      )}
    >
      <header className="flex min-w-0 items-center justify-between gap-2 px-3 pt-2.5 @max-[18rem]/widget:[&>a]:size-8 @max-[18rem]/widget:[&>a]:justify-center @max-[18rem]/widget:[&>a]:bg-[var(--eh-soft)]">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <span aria-hidden="true" className="erp-chip size-6 shrink-0">
            <Icon className="size-3.5" strokeWidth={1.75} />
          </span>
          <div className="min-w-0">
            <Heading
              id={titleId}
              className={cn(chromeText.sm, 'font-medium text-foreground [overflow-wrap:anywhere]')}
            >
              {title}
            </Heading>
            {meta && (
              <span className={cn(chromeText.xs, 'block break-words text-foreground-lighter')}>
                {meta}
              </span>
            )}
          </div>
        </div>
        {more && (
          <SeeAll to={more.to} accessibleLabel={more.label}>
            <span className="@max-[18rem]/widget:sr-only">{more.label}</span>
          </SeeAll>
        )}
      </header>
      <div className={cn('min-w-0 flex-1 px-3 pt-2 pb-2.5', bodyClassName)}>{children}</div>
    </section>
  );
}

/** A ranked row that opens its record: name, amount, a hued bar against the largest. */
export function RankedLinkList({
  label,
  rows,
}: {
  readonly label: string;
  readonly rows: readonly {
    readonly key: string;
    readonly name: string;
    readonly detail?: string | undefined;
    readonly value: string;
    /** 0–1 */
    readonly share: number;
    readonly to?: string | undefined;
  }[];
}) {
  return (
    <ol aria-label={label} className="flex flex-col gap-1">
      {rows.map((row, i) => {
        const inner = (
          <>
            <span className="flex min-w-0 items-baseline gap-2">
              <span
                aria-hidden="true"
                className="w-4 shrink-0 font-mono text-[12px] font-medium text-foreground-lighter tabular-nums"
              >
                {i + 1}
              </span>
              <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-foreground')}>
                {row.name}
              </span>
              <span className={cn(chromeText.sm, 'erp-num shrink-0 font-medium text-foreground')}>
                {row.value}
              </span>
            </span>
            <span
              aria-hidden="true"
              className="ms-6 block h-1 overflow-hidden rounded-full bg-surface-200"
            >
              <span
                className="block h-full rounded-full bg-accent"
                style={{ width: `${Math.round(Math.max(0, Math.min(1, row.share)) * 100)}%` }}
              />
            </span>
            {row.detail && (
              <span className={cn(chromeText.xs, 'ms-6 block truncate text-foreground-lighter')}>
                {row.detail}
              </span>
            )}
          </>
        );
        return (
          <li key={row.key}>
            {row.to ? (
              <Link
                to={row.to}
                className={cn(
                  focusRing,
                  'flex min-w-0 flex-col gap-1 rounded-[var(--radius)] px-1.5 py-1.5 transition-colors hover:bg-surface-200',
                )}
              >
                {inner}
              </Link>
            ) : (
              <div className="flex min-w-0 flex-col gap-1 px-1.5 py-1">{inner}</div>
            )}
          </li>
        );
      })}
    </ol>
  );
}
