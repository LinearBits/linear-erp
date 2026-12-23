import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { StatTileSkeleton } from './charts/StatParts';
import { ErpFormError } from './ErpFormError';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import { CHIP_TONE } from './tones';

/**
 * Small pieces the commerce screens share (customers, sales, loyalty, gift
 * cards, memberships, point of sale): a load error with a retry, the KPI
 * strip, a monogram, a status dot, and a "see all" link.
 */

/**
 * The compact form of a read that failed: one alert line, "Could not load
 * <what>." and the error, with a small retry; it takes focus when it appears.
 * For spots inside a form or sheet, or in place of a KPI strip. `quiet` makes
 * it a status that leaves focus alone and is spoken once, politely (failures
 * that arrive together as one sentence): a background refresh that failed
 * while the last figures are still shown, or a read whose failure must not
 * pull focus from a field in use. A failure that fills a page or panel uses
 * the card `LoadFailed` from `@erp/components/HubParts`, whose silent `quiet`
 * also suits a spot whose page already raised the failure:
 * `<LoadFailed title="Could not load the pipeline." error={error} onRetry={reload} />`.
 */
export function LoadFailed({
  what,
  error,
  onRetry,
  retryLabel = 'Try again',
  quiet = false,
  className,
}: {
  /** "the pipeline", "this customer" */
  readonly what: string;
  readonly error?: string | null | undefined;
  readonly onRetry: () => void;
  readonly retryLabel?: string | undefined;
  readonly quiet?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <ErpFormError quiet={quiet} className={cn('flex flex-wrap items-center gap-2', className)}>
      <span className="min-w-0 flex-1">{`Could not load ${what}.${error ? ` ${error}` : ''}`}</span>
      <Btn size="xs" variant="ghost" icon={<RotateCcwIcon className="size-3" />} onClick={onRetry}>
        {retryLabel}
      </Btn>
    </ErpFormError>
  );
}

/** The KPI strip on top of a hub or report: the shared `KpiRow`. */
export { KpiRow as KpiStrip } from './HubParts';

/**
 * Placeholder tiles while a KPI strip loads. Hidden with the summary tiles,
 * unless `essential` (as on the `KpiRow` it stands in for).
 */
export function KpiStripSkeleton({
  count = 4,
  essential = false,
}: {
  readonly count?: number;
  readonly essential?: boolean | undefined;
}) {
  const showKpis = useErpPrefsSlice((p) => p.showKpis) || essential;
  if (!showKpis) return null;
  return (
    <div
      role="status"
      aria-label="Loading figures"
      className="grid grid-cols-2 gap-[var(--erp-gap,0.5rem)] sm:grid-cols-3 xl:grid-cols-[repeat(auto-fit,minmax(10rem,1fr))]"
    >
      {Array.from({ length: count }, (_, i) => (
        <StatTileSkeleton key={i} />
      ))}
    </div>
  );
}

/** Initials on a hue that stays the same for the same name. */
export function Monogram({
  name,
  size = 'md',
}: {
  readonly name: string;
  readonly size?: 'sm' | 'md' | 'lg';
}) {
  return (
    <span
      aria-hidden="true"
      data-erp-hue={hueForName(name || '?')}
      className={cn(
        'erp-chip erp-chip--solid font-semibold',
        size === 'sm' && 'size-6 text-[0.625rem]',
        size === 'md' && 'size-8 text-xs',
        size === 'lg' && 'size-11 text-sm',
      )}
    >
      {initialsOf(name || '?')}
    </span>
  );
}

/** A status as a toned chip, from its option (`{ label, tone }`). */
export function StatusChip({ option }: { readonly option: ErpFieldOption }) {
  return (
    <Chip tone={CHIP_TONE[option.tone ?? 'neutral']} icon={null}>
      {option.label}
    </Chip>
  );
}

export { ToneDot } from './ToneDot';

/**
 * "See all" from a panel to the full screen. `accessibleLabel` names the link
 * when several share the visible text ("See all urgent tickets"); it should
 * start with that text. `data-*` attributes (`data-print="hide"`) go on the link.
 */
export function SeeAll({
  to,
  children,
  accessibleLabel,
  ...data
}: {
  readonly to: string;
  readonly children: ReactNode;
  readonly accessibleLabel?: string | undefined;
  readonly [attribute: `data-${string}`]: string | number | boolean | undefined;
}) {
  return (
    <Link
      {...data}
      to={to}
      aria-label={accessibleLabel}
      className={cn(
        chromeText.xs,
        focusRing,
        'inline-flex items-center gap-1 rounded font-medium text-[var(--eh-ink)] hover:underline',
      )}
    >
      {children}
      <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
    </Link>
  );
}
