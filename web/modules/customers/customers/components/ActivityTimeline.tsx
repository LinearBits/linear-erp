import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  AwardIcon,
  BanknoteIcon,
  FileMinusIcon,
  FileTextIcon,
  HistoryIcon,
  LifeBuoyIcon,
  RotateCcwIcon,
  ScrollTextIcon,
  ShoppingBagIcon,
  StoreIcon,
  type LucideIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { formatCount, formatList, formatMoney, monthLabel } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpSection, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { activitySources, fetchActivity } from '../lib/customerApi';
import { formatDate } from '../lib/format';
import {
  activityFilterCounts,
  filterActivity,
  groupActivityByMonth,
  type ActivityEvent,
  type ActivityFilter,
  type ActivityKind,
} from '../lib/timeline';
import { DateText, ROW_LINK, RowsSkeleton } from './ListParts';

const FILTER_LABELS: readonly { readonly value: ActivityFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'documents', label: 'Documents' },
  { value: 'money', label: 'Money' },
  { value: 'service', label: 'Tickets' },
  { value: 'loyalty', label: 'Points' },
];
const FILTER_VALUES = FILTER_LABELS.map((option) => option.value);
const PAGE_SIZE = 60;
const EMPTY_HINT =
  'Quotes, orders, invoices, payments, tickets, and points for this customer appear here as they happen.';

const monthHeading = (key: string): string => (key && monthLabel(key, 'long')) || 'Undated';

const KIND_ICON: Readonly<Record<ActivityKind, LucideIcon>> = {
  quotation: ScrollTextIcon,
  order: ShoppingBagIcon,
  invoice: FileTextIcon,
  credit_note: FileMinusIcon,
  payment: BanknoteIcon,
  sale: StoreIcon,
  return: RotateCcwIcon,
  ticket: LifeBuoyIcon,
  loyalty: AwardIcon,
};

const KIND_LABEL: Readonly<Record<ActivityKind, string>> = {
  quotation: 'quotations',
  order: 'orders',
  invoice: 'invoices',
  credit_note: 'credit notes',
  payment: 'payments',
  sale: 'till sales',
  return: 'returns',
  ticket: 'tickets',
  loyalty: 'points',
};

function Row({
  event,
  currency,
}: {
  readonly event: ActivityEvent;
  readonly currency: string | undefined;
}) {
  const Icon = KIND_ICON[event.kind];
  return (
    <li>
      <Link to={event.to} className={ROW_LINK}>
        <span aria-hidden="true" className="erp-chip size-7 shrink-0">
          <Icon className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate text-ink')}>{event.title}</span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            <DateText value={event.at} empty="" />
            {formatDate(event.at, '') && event.detail ? ' · ' : ''}
            {event.detail}
          </span>
        </span>
        {event.status && <StatusChip option={event.status} />}
        {event.amount !== null && (
          <span
            className={cn(
              chromeText.sm,
              'erp-num w-24 shrink-0 font-medium',
              event.amount < 0 ? 'text-good' : 'text-ink',
            )}
          >
            {formatMoney(event.amount, event.currency || currency)}
          </span>
        )}
        {event.points !== null && (
          <span
            className={cn(
              chromeText.sm,
              'erp-num w-24 shrink-0 font-medium',
              event.points >= 0 ? 'text-good' : 'text-ink2',
            )}
          >
            {`${event.points > 0 ? '+' : ''}${formatCount(event.points)} ${plural(Math.abs(event.points), 'pt', 'pts')}`}
          </span>
        )}
      </Link>
    </li>
  );
}

/**
 * Everything that happened with the customer, newest first, across sales,
 * finance, the till, the help desk, and loyalty. `limit` shows the latest
 * few (the overview); without it the full feed has kind filters.
 */
export function ActivityTimeline({
  customerId,
  limit,
  onSeeAll,
}: {
  readonly customerId: string;
  readonly limit?: number | undefined;
  readonly onSeeAll?: (() => void) | undefined;
}) {
  const can = useErpCan();
  const on = useBackendModuleOn();
  const currency = useErpCurrency();
  const [shownKind, setFilter] = useQueryParam<ActivityFilter>('show', 'all', {
    allowed: FILTER_VALUES,
  });
  const filter: ActivityFilter = limit ? 'all' : shownKind;
  const [query, setQuery] = useState('');
  const [visibleCount, setVisibleCount] = useState(PAGE_SIZE);
  const [byMonth, setByMonth] = useScreenPref<boolean>('activity:by-month', false);
  const sources = useMemo(() => activitySources(customerId, can, on), [customerId, can, on]);
  const signature = sources.map((s) => s.kind).join(',');
  const activity = useErpResource(`customers:activity:${customerId}:${signature}`, (signal) =>
    fetchActivity(customerId, sources, signal),
  );
  const events = useMemo(() => activity.data?.events ?? [], [activity.data]);
  const counts = useMemo(() => activityFilterCounts(events), [events]);
  const matching = useMemo(() => {
    const matches = matchTerms(query);
    return filterActivity(events, filter).filter((event) =>
      matches(event.title, event.detail, event.status?.label ?? '', event.at),
    );
  }, [events, filter, query]);
  const shown = useMemo(
    () => matching.slice(0, limit ?? visibleCount),
    [matching, limit, visibleCount],
  );
  const months = useMemo(
    () => (byMonth && !limit ? groupActivityByMonth(shown) : null),
    [byMonth, limit, shown],
  );
  const failed = activity.data?.failed ?? [];
  const row = (event: ActivityEvent) => <Row key={event.key} event={event} currency={currency} />;

  return (
    <ErpSection
      id={limit ? 'latest-activity' : 'activity'}
      title={limit ? 'Latest activity' : 'Activity'}
      icon={HistoryIcon}
      actions={
        limit && onSeeAll ? (
          <button
            tabIndex={0}
            type="button"
            onClick={onSeeAll}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            All activity
          </button>
        ) : undefined
      }
      bodyClassName="p-1.5"
      landmark={!limit}
      resetKeys={[filter, byMonth]}
    >
      {!limit && (
        <ErpToolbar
          label="Activity filters"
          sticky="below"
          print="params"
          className="mb-1.5"
          start={
            <>
              <SearchField
                label="Search activity"
                value={query}
                onChange={(value) => {
                  setQuery(value);
                  setVisibleCount(PAGE_SIZE);
                }}
              />
              <Segments<ActivityFilter>
                label="Show"
                value={filter}
                onChange={(value) => {
                  setFilter(value);
                  setVisibleCount(PAGE_SIZE);
                }}
                options={FILTER_LABELS.map((option) => ({
                  ...option,
                  count: activity.data ? counts[option.value] : undefined,
                }))}
              />
            </>
          }
          end={<ErpSwitch label="Group by month" checked={byMonth} onChange={setByMonth} />}
        />
      )}
      {activity.error ? (
        <LoadFailed
          bare
          title="Could not load the activity."
          error={activity.error}
          onRetry={activity.reload}
        />
      ) : activity.loading && !activity.data ? (
        <RowsSkeleton count={4} className="p-1.5" label="Loading the activity" />
      ) : shown.length === 0 && (filter !== 'all' || query.trim()) ? (
        <NoMatches
          bare
          title={query.trim() ? 'No matching activity' : 'Nothing of this kind'}
          hint={EMPTY_HINT}
          onClear={() => {
            setQuery('');
            setFilter('all');
          }}
          clearLabel="Show all activity"
        />
      ) : shown.length === 0 ? (
        <EmptyState className="py-6" title="Nothing yet" hint={EMPTY_HINT} />
      ) : months ? (
        <ol aria-label="Customer activity" className="flex flex-col gap-2">
          {months.map((month) => (
            <li key={month.key || 'undated'}>
              <h3
                className={cn(
                  chromeText.xs,
                  'm-0 px-1.5 pt-1 pb-0.5 font-semibold tracking-wide text-ink3 uppercase',
                )}
              >
                {monthHeading(month.key)}
              </h3>
              <ol aria-label={monthHeading(month.key)} className="flex flex-col">
                {month.events.map(row)}
              </ol>
            </li>
          ))}
        </ol>
      ) : (
        <ol aria-label="Customer activity" className="flex flex-col">
          {shown.map(row)}
        </ol>
      )}
      {!limit && matching.length > shown.length && (
        <Btn variant="quiet" onClick={() => setVisibleCount((value) => value + PAGE_SIZE)}>
          Show more activity
        </Btn>
      )}
      {failed.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1 text-ink3')}>
          {`Could not read ${formatList(failed.map((k) => KIND_LABEL[k]))}.`}
        </p>
      )}
      {!limit && events.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1 text-ink3')}>
          The latest 15 of each kind, merged. Open a row for the full record.
        </p>
      )}
    </ErpSection>
  );
}
