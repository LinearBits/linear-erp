import { GaugeIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import type { Attendance } from '../lib/attendance';

function CapacityMeter({
  label,
  value,
  max,
  inner,
  detail,
}: {
  readonly label: string;
  readonly value: number;
  readonly max: number;
  /** A second figure drawn inside the first (checked in out of sold). */
  readonly inner: number;
  readonly detail: string;
}) {
  const share = max > 0 ? Math.min(1, value / max) : 0;
  const innerShare = max > 0 ? Math.min(1, inner / max) : 0;
  const full = max > 0 && value >= max;
  return (
    <li className="flex flex-col gap-1">
      <div className="flex items-baseline gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>{label}</span>
        <span className={cn(chromeText.xs, 'erp-num shrink-0', full ? 'text-warn' : 'text-ink2')}>
          {detail}
        </span>
      </div>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={max || 1}
        aria-valuenow={max > 0 ? Math.min(value, max) : 0}
        aria-valuetext={detail}
        className="relative h-2 overflow-hidden rounded-full bg-panel2"
      >
        <div
          className="absolute inset-y-0 start-0 rounded-full bg-[var(--eh-soft-2,var(--eh-soft))]"
          style={{ width: `${Math.round(share * 100)}%` }}
        />
        <div
          className="absolute inset-y-0 start-0 rounded-full bg-[linear-gradient(90deg,var(--eh),var(--eh-2,var(--eh)))]"
          style={{ width: `${Math.round(innerShare * 100)}%` }}
        />
      </div>
    </li>
  );
}

function MetersSkeleton({ label }: { readonly label: string }) {
  return (
    <div className="flex flex-col gap-3" aria-busy="true">
      <Skeleton className="h-6 w-full" ariaLabel={label} />
      <Skeleton className="h-6 w-4/5" />
    </div>
  );
}

/** The read of the event's tickets, without which every meter would show nothing sold. */
interface CountsRead {
  /** The first read is still running. */
  readonly pending: boolean;
  readonly error: string | null;
  /** Left out when the page already offers the retry for this read. */
  readonly onRetry?: (() => void) | undefined;
}

/**
 * How full the event and each of its ticket types is, with who has come in.
 * `loading`, `error` and `onRetry` follow the ticket types.
 */
export function CapacityPanel({
  eventId,
  attendance: att,
  loading,
  error,
  onRetry,
  counts,
  addTypeHref,
}: {
  readonly eventId: string;
  readonly attendance: Attendance;
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly counts: CountsRead;
  /** Where to add a ticket type, when the viewer may. */
  readonly addTypeHref?: string | undefined;
}) {
  const empty = att.byType.length === 0 && att.capacity === 0;
  return (
    <ErpSection
      id="capacity"
      title="Capacity"
      count={att.byType.length}
      description="Solid: checked in. Tint: sold."
      padded
      resetKeys={[eventId]}
    >
      {error ? (
        <LoadFailed title="The ticket types could not load" error={error} onRetry={onRetry} bare />
      ) : loading && empty ? (
        <MetersSkeleton label="Loading the ticket types" />
      ) : empty ? (
        <EmptyState
          className="py-4"
          icon={<GaugeIcon />}
          title="This event has no ticket type yet"
          hint="A ticket type sets the price and the places on sale."
          {...(addTypeHref
            ? {
                action: (
                  <ButtonLink to={addTypeHref} variant="ghost">
                    Add a ticket type
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : counts.error ? (
        <LoadFailed
          title="The ticket counts could not load"
          error={counts.error}
          onRetry={counts.onRetry}
          bare
        />
      ) : counts.pending ? (
        <MetersSkeleton label="Loading the ticket counts" />
      ) : (
        <ul className="m-0 flex list-none flex-col gap-[var(--erp-gap,0.5rem)] p-0">
          {att.capacity > 0 && (
            <CapacityMeter
              label="The event"
              value={att.sold}
              max={att.capacity}
              inner={att.checkedIn}
              detail={`${formatCount(att.checkedIn)} in · ${formatCount(att.sold)} sold of ${formatCount(att.capacity)}`}
            />
          )}
          {att.byType.map((t) => (
            <CapacityMeter
              key={t.id}
              label={t.name}
              value={t.sold}
              max={t.places}
              inner={t.checkedIn}
              detail={`${formatCount(t.checkedIn)} in · ${formatCount(t.sold)} sold · ${formatCount(t.left)} left`}
            />
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
