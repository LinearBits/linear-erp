import { useEffect, useMemo, useRef, useState } from 'react';
import { CalendarDaysIcon, GaugeIcon, TicketIcon, UserCheckIcon, XCircleIcon } from 'lucide-react';
import {
  announce,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Notice,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatCount, formatDateTime, formatPercent } from '@erp/kit/format';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { attendance } from '../lib/attendance';
import {
  EVENT_FIELDS,
  eventsByStart,
  eventStatusLabel,
  OPEN_EVENT_STATUSES,
  TYPE_FIELDS,
} from '../lib/boxOffice';
import { CapacityPanel } from '../components/CapacityPanel';
import { CheckInPanel } from '../components/CheckInPanel';
import { SellPanel } from '../components/SellPanel';
import { SessionSchedule } from '../components/SessionSchedule';

const PAGE = 200;
const PAGES = 5;
const PICKER_CARDS = 6;
const EVENT_GONE = 'That event is no longer open';

/** An event's tickets, a page at a time (up to 1,000), for the capacity meters. */
async function loadTickets(eventId: string, signal: AbortSignal) {
  const result = await collectPages(
    (page, size) =>
      listEntities('IssuedTicket', {
        filter: { event_id: eventId },
        sort: '-created_at',
        page,
        size,
        fields: ['id', 'status', 'ticket_type_id', 'voided'],
        signal,
      }),
    { size: PAGE, maxPages: PAGES, maxRequests: 25 },
  );
  return { rows: result.items, capped: result.truncated };
}

function EventCard({ row, onPick }: { readonly row: ErpRecord; readonly onPick: () => void }) {
  return (
    <li>
      <button
        tabIndex={0}
        type="button"
        onClick={onPick}
        className={cn(
          focusRing,
          'flex h-full min-h-11 w-full flex-col gap-0.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2 text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
        )}
      >
        <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
          {pickRecordLabel(row)}
        </span>
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>
          {[eventStatusLabel(row['status']), formatDateTime(row['starts_at']), row['venue']]
            .filter((v) => typeof v === 'string' && v)
            .join(' · ')}
        </span>
      </button>
    </li>
  );
}

/**
 * Box office (linear-erp ticketing): pick the event at the door, watch how
 * full it is and who has come in, sell tickets, check them in by code, and
 * follow its sessions.
 */
export default function BoxOfficePage() {
  const can = useErpCan();
  const enabledModules = useErpBootstrap().data?.enabledModules;
  const eventsOn = areBackendCodesEnabled(['events'], enabledModules);
  const mayEdit = can('issuedtickets:edit');
  const pickerRef = useRef<HTMLSelectElement>(null);
  const [eventParam, setEventParam] = useQueryParam('event', '');
  const initialEvent = useRef(eventParam);
  const [dropped, setDropped] = useState(false);
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const eventsReadable = eventsOn && can('events:view');
  const events = useErpResource(eventsReadable ? 'entity:Event:box-office' : null, (signal) =>
    listEntities('Event', {
      filter: { status: { $in: OPEN_EVENT_STATUSES } },
      sort: 'name',
      size: 100,
      fields: EVENT_FIELDS,
      signal,
    }),
  );
  const eventRows = useMemo(() => eventsByStart(events.data?.items ?? []), [events.data]);
  const search = query.trim().toLocaleLowerCase();
  const matches = eventRows.filter((row) => {
    if (status && row['status'] !== status) return false;
    return (
      !search ||
      [row['name'], row['event_code'], row['venue']].some(
        (value) => typeof value === 'string' && value.toLocaleLowerCase().includes(search),
      )
    );
  });
  const event = eventRows.find((e) => e.id === eventParam) ?? null;
  // An event the open list does not hold (finished, cancelled, or not readable) is let go, so
  // the picker and the panels below never disagree about which event is picked.
  const listComplete =
    events.data !== undefined &&
    !events.loading &&
    !events.error &&
    events.data.total <= events.data.items.length;
  const openEventIds = useMemo(
    () => (listComplete ? new Set(eventRows.map((row) => String(row.id))) : undefined),
    [listComplete, eventRows],
  );
  const unknownEvent = eventParam !== '' && !event && (!eventsReadable || listComplete);
  const eventId = unknownEvent ? '' : eventParam;
  if (unknownEvent && !dropped) setDropped(true);
  // With no event picked the door admits any event's ticket, so after an event is let go
  // tickets are only looked up until staff pick an event or close the notice.
  const eventGone = unknownEvent || (dropped && !eventId);
  useEffect(() => {
    if (!unknownEvent) return;
    setEventParam(null);
    announce(EVENT_GONE);
  }, [unknownEvent, setEventParam]);
  const tickets = useErpResource(
    eventId && can('issuedtickets:view') ? `entity:IssuedTicket:box-office:${eventId}` : null,
    (signal) => loadTickets(eventId, signal),
  );
  const types = useErpResource(
    eventId && can('tickettypes:view') ? `entity:TicketType:box-office:${eventId}` : null,
    (signal) =>
      listEntities('TicketType', {
        filter: { event_id: eventId },
        sort: 'name',
        size: 100,
        fields: TYPE_FIELDS,
        signal,
      }),
  );
  const capacity = event?.['capacity'];
  const att = useMemo(
    () => attendance(tickets.data?.rows ?? [], types.data?.items ?? [], capacity),
    [tickets.data, types.data, capacity],
  );
  const placesLeft = att.byType.reduce((sum, t) => sum + t.left, 0);
  const pickEvent = (id: string) => {
    setDropped(false);
    setQuery('');
    setStatus('');
    setEventParam(id, { push: !eventId });
  };
  const reload = () => {
    events.reload();
    if (eventId) {
      tickets.reload();
      types.reload();
    }
    invalidateErpResources('entity:TicketType:box-office-sell:');
    invalidateErpResources('entity:EventSession:box-office');
  };
  const ticketsHref = `${erpModulePath('events', 'tickets')}?f.event_id=${encodeURIComponent(eventId)}`;
  const typesPath = erpModulePath('events', 'ticket-types');
  const eventsLoadingFirst = events.loading && !events.data;
  const figuresLoadingFirst = tickets.loading && !tickets.data;

  return (
    <ErpPage
      size="default"
      icon={TicketIcon}
      eyebrow="Events"
      title="Box office"
      description="Pick the event at the door: how full it is, who has come in, its sessions, and the till for tickets."
      actions={
        <RefreshButton
          loading={events.loading || tickets.loading || types.loading}
          onClick={reload}
          updatedAt={eventId ? [tickets.updatedAt, types.updatedAt] : events.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Box office options"
          start={
            <select
              ref={pickerRef}
              aria-label="Event"
              className={cn(INPUT_CLS, 'w-auto max-w-full min-w-0 sm:max-w-[18rem]')}
              value={eventId}
              onChange={(e) => pickEvent(e.target.value)}
            >
              <option value="">Every event</option>
              {eventParam && !event && !unknownEvent && (
                <option value={eventParam}>Selected event</option>
              )}
              {eventRows.map((row) => (
                <option key={String(row.id)} value={String(row.id)}>
                  {pickRecordLabel(row)}
                  {row['starts_at'] ? ` · ${formatDateTime(row['starts_at'])}` : ''}
                </option>
              ))}
            </select>
          }
          end={
            event && (
              <>
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {[
                    eventStatusLabel(event['status']),
                    formatDateTime(event['starts_at']),
                    event['venue'],
                  ]
                    .filter((v) => typeof v === 'string' && v)
                    .join(' · ')}
                </span>
                <ButtonLink
                  to={`${erpModulePath('events', 'events')}?record=${encodeURIComponent(eventId)}`}
                  variant="quiet"
                >
                  Open event
                </ButtonLink>
              </>
            )
          }
        />

        {eventGone && (
          <Notice
            badge="Closed"
            badgeTone="warning"
            title={EVENT_GONE}
            description="It has finished, was cancelled, or is not yours to open. Tickets are only looked up, not checked in, until you pick an event or close this notice."
            onDismiss={() => setDropped(false)}
          />
        )}
        {events.error && (
          <LoadFailed title="Could not load events" error={events.error} onRetry={events.reload} />
        )}
        {!eventId && !events.error && (
          <ErpSection
            id="open-events"
            title="Pick an event"
            count={events.data ? matches.length : undefined}
            description={
              matches.length > PICKER_CARDS
                ? `The ${formatCount(PICKER_CARDS)} soonest matches. Refine the search to see others.`
                : 'On sale or under way, soonest first.'
            }
            padded
          >
            {eventRows.length > 0 && (
              <ErpToolbar
                label="Find an event"
                start={
                  <>
                    <SearchField
                      label="Search events"
                      value={query}
                      onChange={setQuery}
                      onClear={() => setQuery('')}
                      placeholder="Name, venue or code"
                      className="w-56 max-w-full"
                    />
                    <select
                      aria-label="Event status"
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      value={status}
                      onChange={(event) => setStatus(event.target.value)}
                    >
                      <option value="">All open events</option>
                      {OPEN_EVENT_STATUSES.map((value) => (
                        <option key={value} value={value}>
                          {eventStatusLabel(value)}
                        </option>
                      ))}
                    </select>
                  </>
                }
              />
            )}
            {events.data && events.data.total > eventRows.length && (
              <Notice
                compact
                title={`Showing ${formatCount(eventRows.length)} of ${formatCount(events.data.total)} open events`}
                description="Open the event list to search the full set."
                actions={
                  <ButtonLink to={erpModulePath('events', 'events')} variant="quiet">
                    See all events
                  </ButtonLink>
                }
              />
            )}
            {eventsLoadingFirst ? (
              <ErpGrid min="16rem" fit aria-busy="true">
                {Array.from({ length: 3 }, (_, i) => (
                  <Skeleton
                    key={i}
                    className="h-14 w-full"
                    {...(i === 0 ? { ariaLabel: 'Loading events' } : {})}
                  />
                ))}
              </ErpGrid>
            ) : eventRows.length === 0 ? (
              <EmptyState
                className="py-4"
                icon={<CalendarDaysIcon />}
                title="No event on sale or under way"
                hint="Schedule or publish an event to sell tickets for it here."
                {...(can('events:view')
                  ? {
                      action: (
                        <ButtonLink to={erpModulePath('events', 'events')} variant="ghost">
                          See every event
                        </ButtonLink>
                      ),
                    }
                  : {})}
              />
            ) : matches.length === 0 ? (
              <NoMatches
                bare
                title="No matching events"
                onClear={() => {
                  setQuery('');
                  setStatus('');
                }}
              />
            ) : (
              <ErpGrid as="ul" min="16rem" fit label="Events">
                {matches.slice(0, PICKER_CARDS).map((row) => (
                  <EventCard
                    key={String(row.id)}
                    row={row}
                    onPick={() => {
                      if (typeof row.id !== 'string') return;
                      pickEvent(row.id);
                      pickerRef.current?.focus();
                    }}
                  />
                ))}
              </ErpGrid>
            )}
          </ErpSection>
        )}
        {event && tickets.error && (
          <InlineLoadFailed
            quiet
            what={tickets.data ? 'the latest ticket counts' : 'the ticket counts'}
            error={tickets.error}
            onRetry={tickets.reload}
          />
        )}
        {event &&
          (figuresLoadingFirst ? (
            <KpiStripSkeleton count={4} />
          ) : (
            tickets.data && (
              <>
                <KpiRow label="Event figures" busy={tickets.loading || types.loading}>
                  <StatTile
                    icon={TicketIcon}
                    label="Sold"
                    value={
                      att.capacity > 0
                        ? `${formatCount(att.sold)} / ${formatCount(att.capacity)}`
                        : formatCount(att.sold)
                    }
                    hint={
                      att.remaining === null
                        ? 'No capacity set on the event'
                        : att.remaining < 0
                          ? `${formatCount(-att.remaining)} over capacity`
                          : `${formatCount(att.remaining)} under capacity`
                    }
                    tone={att.remaining !== null && att.remaining <= 0 ? 'warn' : 'neutral'}
                    to={ticketsHref}
                  />
                  <StatTile
                    icon={UserCheckIcon}
                    label="Checked in"
                    value={formatCount(att.checkedIn)}
                    hint={
                      att.checkInRate === null
                        ? 'No ticket sold yet'
                        : `${formatPercent(att.checkInRate * 100, 0)} of tickets sold`
                    }
                    tone={att.checkInRate !== null && att.checkInRate >= 1 ? 'good' : 'neutral'}
                    to={`${ticketsHref}&status=checked_in`}
                  />
                  <StatTile
                    icon={GaugeIcon}
                    label="Places left"
                    value={formatCount(placesLeft)}
                    hint="On sale across its ticket types"
                    tone={placesLeft === 0 ? 'warn' : 'neutral'}
                    to={`${typesPath}?f.event_id=${encodeURIComponent(eventId)}`}
                  />
                  <StatTile
                    icon={XCircleIcon}
                    label="Voided"
                    value={formatCount(att.voided)}
                    hint="Places put back on sale"
                    to={`${ticketsHref}&status=voided`}
                  />
                </KpiRow>
                {tickets.data.capped && (
                  <Notice
                    badge="Partial"
                    badgeTone="warning"
                    title="Ticket counts are incomplete"
                    description={`The meters count the latest ${formatCount(tickets.data.rows.length)} tickets of this event.`}
                  />
                )}
              </>
            )
          ))}
        <SplitView
          inspectorTitle="Sessions"
          inspector={
            eventId ? (
              <SessionSchedule eventId={eventId} canAddSession={can('eventsessions:create')} />
            ) : (
              <EmptyState
                className="py-6"
                icon={<CalendarDaysIcon />}
                title="No event picked"
                hint="Pick an event to follow its sessions."
              />
            )
          }
          prefKey="sessions"
          width="20rem"
          inspectorResetKeys={[eventId]}
        >
          <ErpStack>
            {event && (
              <CapacityPanel
                eventId={eventId}
                attendance={att}
                loading={types.loading}
                error={types.error}
                onRetry={types.reload}
                counts={{
                  pending: figuresLoadingFirst,
                  error: tickets.data ? null : tickets.error,
                }}
                addTypeHref={can('tickettypes:create') ? `${typesPath}?new=1` : undefined}
              />
            )}
            <ErpGrid min="20rem" align="start" data-print="hide">
              <CheckInPanel
                key={eventId}
                autoFocus={eventId === initialEvent.current}
                canCheckIn={mayEdit && !eventGone}
                eventId={eventId}
              />
              <SellPanel
                key={`sell-${eventId}`}
                canSell={mayEdit}
                eventId={eventId}
                openEventIds={openEventIds}
              />
            </ErpGrid>
          </ErpStack>
        </SplitView>
      </ErpStack>
    </ErpPage>
  );
}
