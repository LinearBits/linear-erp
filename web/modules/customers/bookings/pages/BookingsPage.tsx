import { useEffect, useMemo, useRef, useState } from 'react';
import { CalendarCheckIcon, Columns3Icon, ListIcon } from 'lucide-react';
import {
  announce,
  chromeText,
  cn,
  EmptyState,
  Notice,
  SegmentedBarSvg,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayLongLabel, dayRangeLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { formatFieldValue, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { countOf, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { CustomerMessages } from '@erp/components/CustomerMessages';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { QuickActionSheet } from '@erp/components/QuickActionSheet';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { appointmentActions } from '../lib/actions';
import { appointmentLabel, startTime } from '../components/AppointmentChip';
import { BookingFigures } from '../components/BookingFigures';
import { CancellationPanel } from '../components/CancellationPanel';
import { CancellationsWaiting } from '../components/CancellationsWaiting';
import { DayColumn, WeekView, type WeekLayout } from '../components/CalendarViews';
import { RecordFilter } from '../components/RecordFilter';
import {
  anchorFrom,
  bookingStats,
  bucketByDay,
  calendarRange,
  inStatusView,
  shiftAnchor,
  type CalendarView,
  type StatusView,
} from '../lib/calendar';
import { cancellationStatus, feeHeading } from '../lib/cancellation';
import { useNoShowFeePercent } from '../lib/noShowFee';
import { APPOINTMENT_FIELDS, APPOINTMENT_REFS, APPOINTMENT_STATUS_FIELD } from '../lib/statuses';

const VIEWS = [
  { value: 'day', label: 'Day' },
  { value: 'week', label: 'Week' },
] as const;
const VIEW_VALUES: readonly CalendarView[] = ['day', 'week'];

const WEEK_LAYOUTS: readonly WeekLayout[] = ['columns', 'agenda'];
const WEEK_LAYOUT_OPTIONS = [
  { value: 'columns', label: 'Day columns', icon: Columns3Icon },
  { value: 'agenda', label: 'Agenda', icon: ListIcon },
] as const;

const STATUS_VIEWS: readonly StatusView[] = ['all', 'open', 'done', 'unconfirmed', 'no_show'];
const STATUS_LABELS: Readonly<Record<StatusView, string>> = {
  all: 'All',
  open: 'Open',
  done: 'Done',
  unconfirmed: 'To confirm',
  no_show: 'No-shows',
};

const MAX_PAGES = 5;
const FILTER_PAGES = { maxPages: 25, inFlight: 4 };
const NO_RECORDS: readonly ErpRecord[] = [];

const SHEET_FIELDS: readonly ErpEntityField[] = [
  APPOINTMENT_STATUS_FIELD,
  { key: 'appointment_start', label: 'Starts', type: 'datetime' },
  { key: 'appointment_end', label: 'Ends', type: 'datetime' },
  ...APPOINTMENT_REFS,
  { key: 'contact_phone', label: 'Phone', type: 'phone' },
  { key: 'invitee_email', label: 'Email', type: 'email' },
  { key: 'booked_online', label: 'Booked online', type: 'boolean' },
  { key: 'description', label: 'Notes', type: 'longtext' },
  { key: 'cancellation_reason', label: 'Cancellation reason', type: 'text' },
];

/**
 * `/erp/bookings`: the bookings hub (linear-erp `BookingsHub` calendar tab) —
 * a day or a week of appointments, with confirm, no-show and cancel on each.
 */
export default function BookingsPage() {
  const can = useErpCan();
  const noShowFee = useNoShowFeePercent();
  const actions = useMemo(() => appointmentActions(noShowFee), [noShowFee]);
  const [view, setView] = useQueryParam<CalendarView>('view', 'day', { allowed: VIEW_VALUES });
  const [date, setDate] = useQueryParam('date', '');
  const anchor = anchorFrom(date);
  const [statusView, setStatusView] = useQueryParam<StatusView>('show', 'all', {
    allowed: STATUS_VIEWS,
  });
  const [openId, setOpenId] = useState<string | null>(null);
  const range = calendarRange(anchor, view);
  const today = localIsoDay();

  const setPeriod = (nextView: CalendarView, nextAnchor: Date) => {
    setView(nextView);
    setDate(localIsoDay(nextAnchor));
  };

  const [staffId, setStaff] = useQueryParam('staff', '');
  const [serviceId, setService] = useQueryParam('service', '');
  const [query, setQuery] = useQueryText('q');
  const announceFilter = useRef(false);
  const staffFilter = useRef<HTMLSelectElement>(null);
  const setFilter = (set: typeof setStaff, value: string) => {
    announceFilter.current = true;
    set(value);
  };
  const clearFilters = () => {
    announceFilter.current = true;
    setStaff(null);
    setService(null);
    setStatusView(null);
    setQuery('');
  };

  const fromIso = range.from.toISOString();
  const toIso = range.to.toISOString();
  const list = useErpResource(
    `entity:Appointment:calendar:${fromIso}:${toIso}:${staffId}:${serviceId}`,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('Appointment', {
            page,
            size,
            sort: 'appointment_start',
            filter: {
              appointment_start: { $gte: fromIso, $lt: toIso },
              ...(staffId ? { staff_id: staffId } : {}),
              ...(serviceId ? { service_id: serviceId } : {}),
            },
            fields: APPOINTMENT_FIELDS,
            signal,
          }),
        { maxPages: MAX_PAGES },
      ),
  );
  const services = useErpResource(
    can('bookingservices:view') ? 'entity:BookingService:bookings-filter' : null,
    (signal) =>
      collectPages(
        (page, size, counted) =>
          listEntities('BookingService', {
            filter: { status: 'active' },
            sort: 'name',
            page,
            size,
            ...(counted ? {} : { countMode: 'pending' }),
            fields: ['id', 'name'],
            signal,
          }),
        FILTER_PAGES,
      ),
  );
  const enabled = useErpBootstrap().data?.enabledModules;
  const hrOn = !enabled || enabled.size === 0 || enabled.has('hr');
  const staff = useErpResource(
    hrOn && can('employees:view') ? 'entity:Employee:bookings-filter' : null,
    (signal) =>
      collectPages(
        (page, size, counted) =>
          listEntities('Employee', {
            sort: 'full_name',
            page,
            size,
            ...(counted ? {} : { countMode: 'pending' }),
            fields: ['id', 'first_name', 'last_name', 'full_name'],
            signal,
          }),
        FILTER_PAGES,
      ),
  );
  const staffRows = staff.data?.items ?? NO_RECORDS;
  const serviceRows = services.data?.items ?? NO_RECORDS;
  const all = useMemo(() => list.data?.items ?? [], [list.data]);
  const refs = useRefLabels(APPOINTMENT_REFS, all);
  const search = query.trim().toLocaleLowerCase();
  const matches = useMemo(() => {
    if (!search) return all;
    return all.filter((record) =>
      [
        record['name'],
        ...APPOINTMENT_REFS.map((field) => refs.get(String(record[field.key] ?? ''))),
      ].some((value) => typeof value === 'string' && value.toLocaleLowerCase().includes(search)),
    );
  }, [all, refs, search]);
  const shown = useMemo(
    () => matches.filter((r) => inStatusView(r, statusView)),
    [matches, statusView],
  );
  const byDay = useMemo(() => bucketByDay(shown, 'appointment_start'), [shown]);
  const stats = useMemo(() => bookingStats(matches), [matches]);
  const open = openId ? (all.find((r) => r.id === openId) ?? null) : null;
  const loadingFirst = list.loading && !list.data;
  const failed = Boolean(list.error) && !list.data;
  const filtered = Boolean(staffId || serviceId || search);

  useEffect(() => {
    if (!announceFilter.current || list.loading) return;
    announceFilter.current = false;
    const noMatches = filtered && matches.length === 0;
    if (list.data && !noMatches) announce(countOf(shown.length, 'appointment'));
  }, [staffId, serviceId, list.loading, list.data, filtered, matches.length, shown.length]);

  const statusOptions = useMemo(() => {
    const openCount = stats.confirmed + stats.unconfirmed;
    const count = (n: number) => (loadingFirst || failed ? undefined : n);
    return [
      { value: 'all', label: STATUS_LABELS.all, count: count(stats.total) },
      { value: 'open', label: STATUS_LABELS.open, count: count(openCount) },
      { value: 'done', label: STATUS_LABELS.done, count: count(stats.total - openCount) },
      { value: 'unconfirmed', label: STATUS_LABELS.unconfirmed, count: count(stats.unconfirmed) },
      { value: 'no_show', label: STATUS_LABELS.no_show, count: count(stats.noShow) },
    ] as const;
  }, [stats, loadingFirst, failed]);
  const [weekLayout, setWeekLayout] = useViewMode<WeekLayout>(
    WEEK_LAYOUTS,
    'columns',
    'weekLayout',
  );
  const [showFree, setShowFree] = useScreenPref<boolean>('freeSlots', true);
  const freeToggles = view === 'day' || weekLayout === 'agenda';
  const showEverything = () => {
    setShowFree(true);
    setStatusView('all');
    setQuery('');
  };
  const dayFlush = view === 'day' && !loadingFirst && !failed && all.length > 0;

  const periodLabel =
    view === 'day'
      ? dayLongLabel(range.days[0] ?? today)
      : dayRangeLabel(range.days[0] ?? today, range.days.at(-1) ?? today);
  const newHref = `${erpModulePath('bookings', 'appointments')}?new=1`;

  const openRecord = (record: ErpRecord) =>
    setOpenId(typeof record.id === 'string' ? record.id : null);

  return (
    <ErpPage
      size="default"
      icon={CalendarCheckIcon}
      eyebrow="Bookings"
      title="Bookings calendar"
      description="Appointments by day or week. Open one to confirm it, record the visit, mark a no-show, or cancel it."
      actions={
        <>
          {can('appointments:create') && <NewButton noun="appointment" to={newHref} />}
          <RecordAutomationBar entity="Appointment" />
          <RefreshButton loading={list.loading} onClick={list.reload} updatedAt={list.updatedAt} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Calendar options"
          sticky
          print="params"
          start={
            <>
              <Segments
                label="Calendar view"
                options={VIEWS}
                value={view}
                onChange={(next) => setPeriod(next, anchor)}
              />
              <PeriodStepper
                label={periodLabel}
                unit={view}
                onStep={(step) => setPeriod(view, shiftAnchor(anchor, view, step))}
                onToday={() => setPeriod(view, new Date())}
                shortcuts
              />
              <TextInput
                type="date"
                aria-label="Jump to date"
                value={localIsoDay(anchor)}
                onChange={(event) => {
                  if (isIsoDay(event.target.value)) setDate(event.target.value, { push: true });
                }}
                className="w-40 max-w-full"
              />
              <SearchField
                value={query}
                label="Search appointments"
                placeholder="Customer, staff or service"
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
                className="w-56 max-w-full"
              />
              <RecordFilter
                ref={staffFilter}
                label="Staff"
                allLabel="All staff"
                value={staffId}
                rows={staffRows}
                selectedLabel={refs.get(staffId)}
                onChange={(value) => setFilter(setStaff, value)}
              />
              <RecordFilter
                label="Service"
                allLabel="All services"
                value={serviceId}
                rows={serviceRows}
                selectedLabel={refs.get(serviceId)}
                onChange={(value) => setFilter(setService, value)}
              />
              <Segments<StatusView>
                label="Show appointments"
                options={statusOptions}
                value={statusView}
                onChange={(next) => setStatusView(next)}
              />
            </>
          }
          end={
            <>
              {freeToggles && (
                <ErpSwitch label="Free slots" checked={showFree} onChange={setShowFree} />
              )}
              {view === 'week' && (
                <ViewToggle<WeekLayout>
                  label="Week layout"
                  options={WEEK_LAYOUT_OPTIONS}
                  value={weekLayout}
                  onChange={setWeekLayout}
                />
              )}
            </>
          }
        />

        {list.data && list.lastError && (
          <RefreshFailed quiet what="appointments" error={list.lastError} onRetry={list.reload} />
        )}
        {(services.error || staff.error) && (
          <div className="flex flex-wrap items-center gap-2" role="status">
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Some filter options could not load.
            </span>
            <RefreshButton
              label="Retry filters"
              loading={services.loading || staff.loading}
              onClick={() => {
                if (services.error) services.reload();
                if (staff.error) staff.reload();
              }}
            />
          </div>
        )}

        {!failed && (
          <BookingFigures
            stats={stats}
            view={view}
            isToday={range.days[0] === today}
            loading={loadingFirst}
            busy={list.loading && !loadingFirst}
          />
        )}

        <CancellationsWaiting onChanged={list.reload} />

        {list.data?.truncated && (
          <Notice
            badge="Sample"
            badgeTone="warning"
            title={showingOf(all.length, list.data.total, 'appointment')}
            description="Counts and days may be incomplete. Narrow to a day, or use the appointments list for the full record."
          />
        )}

        <ErpSection
          title="Appointments"
          count={loadingFirst || failed ? undefined : shown.length}
          landmark
          collapsible={false}
          padded={!dayFlush}
          resetKeys={[view, range.days[0], staffId, serviceId, statusView, weekLayout, search]}
          actions={
            !loadingFirst && !failed && stats.total > 0 ? (
              <SegmentedBarSvg
                width={72}
                height={5}
                title="Confirmed vs unconfirmed vs completed appointments"
                segments={[
                  { label: 'Confirmed', value: stats.confirmed, tone: 'good' },
                  { label: 'Unconfirmed', value: stats.unconfirmed, tone: 'warn' },
                  {
                    label: 'Done',
                    value: Math.max(0, stats.total - stats.confirmed - stats.unconfirmed),
                    tone: 'muted',
                  },
                ]}
              />
            ) : undefined
          }
        >
          {loadingFirst ? (
            <div
              role="status"
              aria-busy="true"
              aria-label="Loading appointments"
              className={cn(
                'grid gap-[var(--erp-gap,0.5rem)]',
                view === 'week' && 'sm:grid-cols-2 lg:grid-cols-7',
              )}
            >
              {Array.from({ length: view === 'week' ? 7 : 1 }, (_, i) => (
                <Skeleton key={i} className="h-40 w-full" />
              ))}
            </div>
          ) : failed ? (
            <LoadFailed
              title="Could not load appointments."
              error={list.error}
              onRetry={list.reload}
            />
          ) : matches.length === 0 && filtered ? (
            <NoMatches
              bare
              hint={
                search
                  ? 'Try another appointment, customer, staff member or service.'
                  : `Try all staff and all services, or step to another ${view}.`
              }
              onClear={clearFilters}
              focusAfterClear={staffFilter}
            />
          ) : all.length === 0 ? (
            <EmptyState
              illustration="empty-calendar"
              title={view === 'day' ? 'No appointments this day' : 'No appointments this week'}
              hint="Book one, or step to another day."
              {...(can('appointments:create')
                ? {
                    action: (
                      <ButtonLink to={newHref} variant="primary">
                        New appointment
                      </ButtonLink>
                    ),
                  }
                : {})}
            />
          ) : view === 'day' ? (
            <DayColumn
              records={byDay.get(range.days[0] ?? '') ?? []}
              refs={refs}
              isToday={range.days[0] === today}
              showFree={showFree}
              onOpen={openRecord}
              onShowAll={showEverything}
            />
          ) : (
            <WeekView
              filtered={filtered || statusView !== 'all' || list.data?.truncated === true}
              days={range.days}
              byDay={byDay}
              refs={refs}
              today={today}
              layout={weekLayout}
              showFree={showFree}
              onOpen={openRecord}
              onOpenDay={(day) => setPeriod('day', anchorFrom(day))}
              onShowAll={showEverything}
            />
          )}
        </ErpSection>
      </ErpStack>

      <QuickActionSheet
        record={open}
        entity="Appointment"
        onClose={() => setOpenId(null)}
        title={open ? appointmentLabel(open, refs) : 'Appointment'}
        subtitle={
          open
            ? `${startTime(open)} · ${formatFieldValue(APPOINTMENT_STATUS_FIELD, open)}`
            : undefined
        }
        fields={SHEET_FIELDS}
        refLabels={refs}
        actions={actions}
        resource="appointments"
        onDone={() => invalidateErpResources('entity:Appointment:')}
        recordLink={
          open?.id
            ? {
                to: `${erpModulePath('bookings', 'appointments')}?record=${encodeURIComponent(open.id)}`,
                label: 'Open the appointment',
              }
            : undefined
        }
      >
        {open?.id && cancellationStatus(open) && (
          <ErpSection title={feeHeading(open)} level={3} flush>
            <CancellationPanel key={open.id} recordId={open.id} onChanged={list.reload} />
          </ErpSection>
        )}
        <CustomerMessages entity="Appointment" id={open?.id} />
      </QuickActionSheet>
    </ErpPage>
  );
}
