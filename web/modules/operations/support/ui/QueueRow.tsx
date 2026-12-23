import { Link } from 'react-router-dom';
import { ArrowRightIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import type { useListCursor } from '@erp/components/pageKeys';
import { textOf } from '../lib/records';
import {
  PRIORITY_LABEL,
  priorityOf,
  SLA_TONE,
  type QueueItem,
  type SupportPriority,
} from '../lib/sla';
import { ageLabel, supportRecordPath, type SupportKind } from '../lib/supportBoard';

const PRIORITY_TONE = { urgent: 'bad', high: 'warn', normal: 'accent', low: 'neutral' } as const;

/** The priority's tone dot (urgent red, high amber…), beside a lane title or a row. */
export function PriorityDot({ priority }: { readonly priority: SupportPriority }) {
  return (
    <span
      aria-hidden="true"
      data-tone={PRIORITY_TONE[priority]}
      className="erp-dot size-2 shrink-0 rounded-full"
    />
  );
}

/** Who a ticket or case is assigned to, behind an arrow that turns for right-to-left. */
export function AssignedTo({ name }: { readonly name: string }) {
  return (
    <span className="inline-flex min-w-0 items-center gap-1">
      <ArrowRightIcon aria-hidden="true" className="size-3 shrink-0 rtl:-scale-x-100" />
      <span className="sr-only">Assigned to </span>
      <span className="truncate">{name}</span>
    </span>
  );
}

/** One open ticket or case in the queue, with its resolution clock. */
export function QueueRow({
  item,
  kind,
  refs,
  showPriority = false,
  cursor,
}: {
  readonly item: QueueItem;
  readonly kind: SupportKind;
  readonly refs: ReadonlyMap<string, string>;
  /** Names the priority on the row (the one-list layout, where no lane does). */
  readonly showPriority?: boolean | undefined;
  /** The page's j/k cursor on this row (`useListCursor`'s `rowProps`). */
  readonly cursor?: ReturnType<ReturnType<typeof useListCursor>['rowProps']> | undefined;
}) {
  const { record, clock } = item;
  const tone = SLA_TONE[clock.state];
  const customer = textOf(record, 'customer_id');
  const assignee = textOf(record, 'assigned_to_id');
  const number = textOf(record, kind.numberField);
  const age = ageLabel(record);
  const priority = priorityOf(record);
  return (
    <li>
      <Link
        {...cursor}
        to={supportRecordPath(kind, String(record.id))}
        className={cn(
          focusRing,
          'erp-cursor-row grid min-h-9 min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 hover:bg-[var(--eh-soft)] sm:grid-cols-[minmax(0,1fr)_9rem_8rem]',
        )}
      >
        <span className="min-w-0">
          <span className={cn(chromeText.sm, 'flex min-w-0 items-baseline gap-2')}>
            {number && <span className="shrink-0 font-mono text-xs text-ink3">{number}</span>}
            <span className="truncate font-medium text-ink">
              {textOf(record, 'subject') || `Untitled ${kind.noun.toLowerCase()}`}
            </span>
            {textOf(record, 'status') === 'pending' && (
              <Chip tone="accent" icon={null} className="shrink-0">
                Escalated
              </Chip>
            )}
          </span>
          <span className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 text-ink3')}>
            {showPriority && (
              <span className="inline-flex items-center gap-1 font-medium text-ink2">
                <PriorityDot priority={priority} />
                {PRIORITY_LABEL[priority]}
              </span>
            )}
            {customer && <span className="truncate">{refs.get(customer) ?? 'Customer'}</span>}
            {assignee ? (
              <AssignedTo name={refs.get(assignee) ?? 'Assigned'} />
            ) : (
              <span className="text-warn">Nobody on it</span>
            )}
            {age && <span className="tabular-nums">{`open ${age}`}</span>}
          </span>
        </span>
        <Meter
          value={Math.min(1, clock.used)}
          max={1}
          tone={tone === 'neutral' ? 'accent' : tone}
          height={4}
          label={`Resolution clock: ${clock.label}`}
          className="hidden sm:block"
        />
        <span
          className={cn(
            chromeText.xs,
            'erp-num font-semibold',
            tone === 'bad' ? 'text-bad' : tone === 'warn' ? 'text-warn' : 'text-ink2',
          )}
        >
          {clock.label}
        </span>
      </Link>
    </li>
  );
}

/** The queue's placeholder while its first page loads. */
export function QueueSkeleton() {
  return (
    <div
      aria-busy="true"
      className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]"
    >
      <Skeleton className="h-4 w-40" ariaLabel="Loading the queue" />
      {Array.from({ length: 4 }, (_, i) => (
        <Skeleton key={i} className="h-9 w-full" />
      ))}
    </div>
  );
}
