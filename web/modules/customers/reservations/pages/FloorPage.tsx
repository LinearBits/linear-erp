import { useEffect, useMemo, useState } from 'react';
import { LayoutGridIcon, ListIcon, RadioIcon } from 'lucide-react';
import { Btn, chromeText, cn, Notice, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayLongLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatCount, formatTime, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  SplitView,
  ViewToggle,
} from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { CustomerMessages } from '@erp/components/CustomerMessages';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { QuickActionSheet } from '@erp/components/QuickActionSheet';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import {
  arrivalOf,
  atDayTime,
  daySummary,
  DEFAULT_TURN_MS,
  fittingLayouts,
  floorSummary,
  layoutOccupancy,
  MAX_TURN_MS,
  timeInputValue,
  waitlist,
} from '../lib/floor';
import { guestName, partySize, timeLabel } from '../lib/labels';
import { depositStatus } from '../lib/deposit';
import { DayBookings } from '../components/DayBookings';
import { DepositPanel } from '../components/DepositPanel';
import { DepositsWaiting } from '../components/DepositsWaiting';
import { FloorArea, type FloorView } from '../components/FloorArea';
import { FloorFigures } from '../components/FloorFigures';
import { WaitlistPanel } from '../components/WaitlistPanel';
import {
  LAYOUT_FIELDS,
  RESERVATION_ACTIONS,
  RESERVATION_FIELDS,
  RESERVATION_REFS,
  RESERVATION_STATUS_FIELD,
} from '../lib/statuses';

/** The live floor re-reads its bookings this often. */
const LIVE_REFRESH_MS = 60_000;
const TIME_PARAM = /^(?:[01]\d|2[0-3]):[0-5]\d$/;

const FLOOR_VIEWS: readonly FloorView[] = ['tables', 'list'];
const FLOOR_VIEW_OPTIONS = [
  { value: 'tables', label: 'Tables', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;

const SHEET_FIELDS: readonly ErpEntityField[] = [
  RESERVATION_STATUS_FIELD,
  { key: 'reservation_time', label: 'Time', type: 'datetime' },
  { key: 'party_size', label: 'Party', type: 'integer' },
  ...RESERVATION_REFS,
  { key: 'contact_phone', label: 'Phone', type: 'phone' },
  { key: 'contact_email', label: 'Email', type: 'email' },
  { key: 'description', label: 'Notes', type: 'longtext' },
  { key: 'cancellation_reason', label: 'Cancellation reason', type: 'text' },
];

function dayFrom(param: string): string {
  return isIsoDay(param) ? param : localIsoDay();
}

/**
 * `/erp/reservations`: the floor for a day (linear-erp `ReservationsHub`):
 * which tables each layout has free at a chosen time, and the day's bookings
 * with confirm, seat, no-show and cancel.
 */
export default function FloorPage() {
  const can = useErpCan();
  const [date, setDate] = useQueryParam('date', '');
  const day = dayFrom(date);
  const today = localIsoDay();
  const [timeText, setTimeText, atParam] = useQueryText('at');
  const [bookingQuery] = useQueryParam('q', '');
  const chosenTime = TIME_PARAM.test(atParam) ? atParam : null;
  // Today with no chosen time is the live floor: it follows the clock and re-reads bookings.
  const live = day === today && !chosenTime;
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    if (!live) return undefined;
    const timer = window.setInterval(() => setNow(new Date()), 30_000);
    return () => window.clearInterval(timer);
  }, [live]);
  const time = chosenTime ?? (day === today ? timeInputValue(now) : '19:00');
  const timeShown = TIME_PARAM.test(timeText) ? timeText : time;
  const at = live ? now : (atDayTime(day, time) ?? new Date());
  const atMs = at.getTime();
  const [openId, setOpenId] = useState<string | null>(null);
  const [partySizeText, setPartySizeText] = useState('');
  const party = /^[1-9]\d*$/.test(partySizeText) ? Number(partySizeText) : 0;
  const [floorView, setFloorView] = useViewMode<FloorView>(FLOOR_VIEWS, 'tables', 'floorView');
  const [showInactive, setShowInactive] = useScreenPref<boolean>('inactiveLayouts', true);

  const showDay = (next: string) => {
    setOpenId(null);
    setNow(new Date());
    setDate(next);
    setTimeText('');
  };
  const backToLive = () => {
    setNow(new Date());
    setTimeText('');
  };

  const dayStartMs = atDayTime(day, '00:00')?.getTime() ?? Date.now();
  const dayEndMs = atDayTime(addDays(day, 1), '00:00')?.getTime() ?? Date.now();
  // A party that sat down before midnight, or comes just after it, holds a table too.
  const fromIso = new Date(dayStartMs - MAX_TURN_MS).toISOString();
  const toIso = new Date(dayEndMs + DEFAULT_TURN_MS).toISOString();

  const layouts = useErpResource(
    can('tablelayouts:view') ? 'entity:TableLayout:floor' : null,
    (signal) =>
      listEntities('TableLayout', { size: 200, sort: 'name', fields: LAYOUT_FIELDS, signal }),
  );
  const bookings = useErpResource(`entity:Reservation:floor:${fromIso}:${toIso}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Reservation', {
          page,
          size,
          sort: 'created_at',
          filter: { reservation_time: { $gte: fromIso, $lt: toIso } },
          fields: RESERVATION_FIELDS,
          signal,
        }),
      { maxPages: 3 },
    ),
  );

  const nearby = useMemo(() => bookings.data?.items ?? [], [bookings.data]);
  const refs = useRefLabels(RESERVATION_REFS, nearby);
  const dayList = useMemo(() => {
    const timeOf = (r: ErpRecord) => Date.parse(String(r['reservation_time'] ?? ''));
    return nearby
      .filter((r) => {
        const t = timeOf(r);
        return t >= dayStartMs && t < dayEndMs;
      })
      .sort((a, b) => timeOf(a) - timeOf(b));
  }, [nearby, dayStartMs, dayEndMs]);
  const occupancy = useMemo(
    () => layoutOccupancy(layouts.data?.items ?? [], nearby, new Date(atMs), dayList),
    [layouts.data, nearby, dayList, atMs],
  );
  const floor = useMemo(() => floorSummary(occupancy), [occupancy]);
  const summary = useMemo(() => daySummary(dayList), [dayList]);
  const waiting = useMemo(() => (live ? waitlist(dayList, now) : []), [live, dayList, now]);
  const late = useMemo(
    () => (live ? dayList.filter((r) => arrivalOf(r, now) === 'late').length : 0),
    [live, dayList, now],
  );
  const hasInactive = occupancy.some((layout) => !layout.active);
  const shownLayouts = party
    ? fittingLayouts(occupancy, party)
    : showInactive || !hasInactive
      ? occupancy
      : occupancy.filter((layout) => layout.active);
  const reloadBookings = bookings.reload;
  useEffect(() => {
    if (!live) return undefined;
    const timer = window.setInterval(reloadBookings, LIVE_REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [live, reloadBookings]);
  const open = openId ? (nearby.find((r) => r.id === openId) ?? null) : null;
  const loading = (layouts.loading && !layouts.data) || (bookings.loading && !bookings.data);
  const staleError =
    (layouts.data ? layouts.lastError : null) ?? (bookings.data ? bookings.lastError : null);
  const layoutsFailed = Boolean(layouts.error) && !layouts.data;
  const failed = layoutsFailed || (Boolean(bookings.error) && !bookings.data);
  const failure = layoutsFailed ? layouts.error : bookings.error;
  const partialLayouts =
    layouts.data && (layouts.data.hasMore || layouts.data.total > layouts.data.items.length);
  const seatBlocked = !can('tablelayouts:view')
    ? 'You need access to table layouts to seat a party.'
    : layouts.loading || bookings.loading
      ? 'Checking table availability…'
      : staleError || layouts.error || bookings.error
        ? 'Refresh the floor before seating a party.'
        : bookings.data?.truncated || partialLayouts || !layouts.data || !bookings.data
          ? 'Table availability is incomplete. Check the full reservations list before seating.'
          : undefined;
  const reload = () => {
    layouts.reload();
    bookings.reload();
  };
  const newHref = `${erpModulePath('reservations', 'bookings')}?new=1`;
  const mayBook = can('reservations:create');

  return (
    <ErpPage
      size="default"
      icon={LayoutGridIcon}
      eyebrow="Reservations"
      title="Floor plan"
      description="Which tables are free at a time, and the day's bookings. A booking holds one table of its layout for as long as your seating rule gives the party, or two hours."
      actions={
        <>
          {mayBook && <NewButton noun="reservation" to={newHref} />}
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'reservations.seating_policy',
              title: 'Seating rule',
            }}
          >
            Seating rule flow
          </LogicFlowButton>
          <RecordAutomationBar entity="Reservation" />
          <RefreshButton
            loading={layouts.loading || bookings.loading}
            onClick={reload}
            updatedAt={bookings.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Floor options"
          sticky
          stickyFrom="lg"
          print="params"
          start={
            <>
              <PeriodStepper
                label={dayLongLabel(day)}
                unit="day"
                onStep={(step) => showDay(addDays(day, step))}
                onToday={() => showDay(today)}
                shortcuts
              />
              {live ? (
                <span
                  className={cn(
                    chromeText.xs,
                    'inline-flex items-center gap-1 rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)] tabular-nums',
                  )}
                  title="Follows the clock and re-reads bookings every minute."
                >
                  <RadioIcon aria-hidden="true" className="size-3" />
                  Live · {formatTime(now)}
                </span>
              ) : (
                day === today && (
                  <Btn size="xs" variant="quiet" onClick={backToLive}>
                    Back to live
                  </Btn>
                )
              )}
              <label className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink3')}>
                At
                <TextInput
                  type="time"
                  step={900}
                  className="w-32"
                  value={timeShown}
                  onChange={(e) => e.target.value && setTimeText(e.target.value)}
                />
              </label>
            </>
          }
          end={
            <>
              <label className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink3')}>
                Seats needed
                <TextInput
                  className="w-20"
                  type="number"
                  min={1}
                  step={1}
                  placeholder="Any"
                  value={partySizeText}
                  onChange={(event) => setPartySizeText(event.target.value)}
                  aria-invalid={Boolean(partySizeText && !party)}
                />
              </label>
              {party > 0 && (
                <Btn variant="quiet" size="xs" onClick={() => setPartySizeText('')}>
                  Show all layouts
                </Btn>
              )}
              {hasInactive && !party && (
                <ErpSwitch
                  label="Inactive layouts"
                  checked={showInactive}
                  onChange={setShowInactive}
                />
              )}
              <ViewToggle<FloorView>
                label="Floor view"
                options={FLOOR_VIEW_OPTIONS}
                value={floorView}
                onChange={setFloorView}
              />
            </>
          }
        />

        {staleError && !failed && (
          <RefreshFailed quiet what="the floor" error={staleError} onRetry={reload} />
        )}

        {!failed && (
          <FloorFigures
            summary={summary}
            floor={floor}
            at={at}
            live={live ? { late, waiting: waiting.length } : null}
            loading={loading}
            busy={!loading && (layouts.loading || bookings.loading)}
          />
        )}

        {bookings.data?.truncated && (
          <Notice
            badge="Sample"
            badgeTone="warning"
            title={`${showingOf(nearby.length, bookings.data.total, 'booking')} around this day`}
            description="Some tables may show free that are booked. Use the reservations list for the full record."
          />
        )}
        {summary.unassigned > 0 && (
          <Notice
            badge="No table"
            badgeTone="warning"
            title={`${formatCount(summary.unassigned)} open ${summary.unassigned === 1 ? 'booking has' : 'bookings have'} no table layout`}
            description="They hold no table on the floor below. Open one and give it a layout."
          />
        )}

        <SplitView
          inspectorTitle={live ? 'Waitlist and bookings' : 'Bookings'}
          width="24rem"
          inspectorResetKeys={[day, live, bookingQuery]}
          inspector={
            <>
              {live && !failed && (
                <WaitlistPanel
                  waiting={waiting}
                  occupancy={occupancy}
                  seatBlocked={seatBlocked}
                  onOpen={setOpenId}
                />
              )}
              {!failed && <DepositsWaiting onChanged={bookings.reload} />}
              <DayBookings
                bookings={dayList}
                refs={refs}
                now={live ? now : null}
                loading={bookings.loading && !bookings.data}
                error={bookings.data ? null : bookings.error}
                onRetry={bookings.reload}
                newHref={mayBook ? newHref : undefined}
                onOpen={setOpenId}
              />
            </>
          }
        >
          <FloorArea
            view={floorView}
            loading={loading && !failed}
            error={failed ? failure : null}
            onRetry={reload}
            layouts={occupancy}
            shown={shownLayouts}
            party={party}
            onClearParty={() => setPartySizeText('')}
            at={at}
            isToday={day === today}
            refs={refs}
            now={live ? now : null}
            onOpen={setOpenId}
            onShowInactive={() => setShowInactive(true)}
            newLayoutHref={
              can('table_layouts:create')
                ? `${erpModulePath('reservations', 'tables')}?new=1`
                : undefined
            }
            canReadLayouts={can('tablelayouts:view')}
            canOpenLayouts={can('table_layouts:view')}
            resetKeys={[day, chosenTime, floorView, party]}
          />
        </SplitView>
      </ErpStack>

      <QuickActionSheet
        record={open}
        entity="Reservation"
        onClose={() => setOpenId(null)}
        title={open ? guestName(open, refs) : 'Reservation'}
        subtitle={open ? `${timeLabel(open)} · party of ${partySize(open)}` : undefined}
        fields={SHEET_FIELDS}
        refLabels={refs}
        actions={RESERVATION_ACTIONS}
        resource="reservations"
        onDone={() => invalidateErpResources('entity:Reservation:')}
        recordLink={
          open?.id
            ? {
                to: `${erpModulePath('reservations', 'bookings')}?record=${encodeURIComponent(open.id)}`,
                label: 'Open the reservation',
              }
            : undefined
        }
      >
        {open?.id && depositStatus(open) && (
          <ErpSection title="Deposit" level={3} flush>
            <DepositPanel key={open.id} recordId={open.id} onChanged={bookings.reload} />
          </ErpSection>
        )}
        <CustomerMessages entity="Reservation" id={open?.id} />
      </QuickActionSheet>
    </ErpPage>
  );
}
