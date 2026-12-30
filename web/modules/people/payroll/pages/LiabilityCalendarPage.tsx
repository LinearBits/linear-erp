import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { CalendarClockIcon, CalendarDaysIcon, LandmarkIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { countOf, formatMoney, monthLabel } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpSection, ErpStack, ViewToggle } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RefreshButton } from '@erp/components/RefreshButton';
import { LoadFailed } from '@erp/components/HubParts';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { loadFailureKind } from '../lib/failure';
import {
  accrualMonth,
  calendarMonth,
  calendarYear,
  currencyDecimals,
  inMonthScope,
  liabilityMonths,
  openByMonth,
  outstandingByLiability,
  remittanceMonth,
  runAccrual,
  stepCalendarYear,
  sumByMonth,
  sumMonths,
  totalOutstanding,
  yearMonths,
} from '../lib/liabilities';
import { LIABILITIES_PATH, REMITTANCES_PATH } from '../lib/paths';
import { num } from '../lib/values';
import { LiabilityActivity } from '../components/LiabilityActivity';
import { LiabilityMonths, MONTHS_VIEW_OPTIONS, MONTHS_VIEWS } from '../components/LiabilityMonths';
import { OwedTiles } from '../components/OwedTiles';
import { RemitSheet, type Remitting } from '../components/RemitSheet';
import { SectionLoadFailed } from '../components/SectionLoadFailed';

const RUN_FIELDS = [
  'id',
  'run_number',
  'status',
  'approved_at',
  'pay_date',
  'period_start',
  'period_end',
  'total_tax',
  'total_deductions',
  'total_employer_benefits',
  'total_employer_contributions',
];
const REMIT_FIELDS = ['id', 'reference', 'liability', 'amount', 'payment_date'];

/**
 * `/erp/payroll/liability-calendar` (linear-erp `PayrollLiabilities`): what
 * payroll owes the tax office and providers, remitted from here, and a year
 * of months showing what each month's approved runs added, what was paid
 * over, and which months are still open.
 */
export default function LiabilityCalendarPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const thisYear = Number(localIsoDay().slice(0, 4));
  const [yearParam, setYearParam] = useQueryParam('year', '');
  const [monthParam, setMonth] = useQueryParam('month', '');
  const month = calendarMonth(monthParam);
  const monthYear = month.slice(0, 4);
  const selected = calendarYear(monthYear, thisYear) === Number(monthYear) ? month : '';
  const year = calendarYear(selected ? monthYear : yearParam, thisYear);
  const [monthFilter, setMonthFilter] = useState('');
  const [remitting, setRemitting] = useState<Remitting | null>(null);
  const [busy, setBusy] = useState(false);
  const [monthsView, setMonthsView] = useViewMode(MONTHS_VIEWS, 'cards', 'months-view');
  const canRemit = can('payroll_runs:edit');
  const decimals = currencyDecimals(currency);
  const money = (value: number) => formatMoney(value, currency);

  const liabilities = useReviewResource(
    'entity:PayrollLiability:payroll-owed',
    async (signal) =>
      (
        await listEntities('PayrollLiability', {
          size: 20,
          fields: ['id', 'liability', 'outstanding', 'updated_at'],
          signal,
        })
      ).items,
  );
  // Runs filter only by status on the server, so approvals are bucketed here.
  const runs = useReviewResource('entity:PayrollRun:payroll-accruals', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('PayrollRun', {
          filter: { status: { $in: ['approved', 'partially_paid', 'paid'] } },
          sort: '-period_start',
          fields: RUN_FIELDS,
          page,
          size,
          signal,
        }),
      { maxPages: 5 },
    ),
  );
  const remittances = useReviewResource('entity:PayrollRemittance:payroll-calendar', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('PayrollRemittance', {
          sort: '-payment_date',
          fields: REMIT_FIELDS,
          page,
          size,
          signal,
        }),
      { maxPages: 5 },
    ),
  );

  const owed = useMemo(() => outstandingByLiability(liabilities.data ?? []), [liabilities.data]);
  const totalOwed = totalOutstanding(owed);
  const mayOpenSheet = canRemit && Boolean(liabilities.data);
  useEffect(() => {
    if (remitting && (!canRemit || (!liabilities.data && liabilities.error))) setRemitting(null);
  }, [canRemit, remitting, liabilities.data, liabilities.error]);
  const runRows = useMemo(() => runs.data?.items ?? [], [runs.data]);
  const remitRows = useMemo(() => remittances.data?.items ?? [], [remittances.data]);
  const accrued = useMemo(() => sumByMonth(runRows, accrualMonth, runAccrual), [runRows]);
  const remitted = useMemo(
    () => sumByMonth(remitRows, remittanceMonth, (r) => num(r['amount'])),
    [remitRows],
  );
  const open = useMemo(
    () => (liabilities.data && runs.data ? openByMonth(accrued, totalOwed, decimals) : null),
    [accrued, totalOwed, decimals, liabilities.data, runs.data],
  );
  const monthRows = useMemo(
    () => liabilityMonths(yearMonths(year), accrued, remitted, open?.open),
    [year, accrued, remitted, open],
  );
  const yearTotals = useMemo(() => sumMonths(monthRows), [monthRows]);
  const shownMonths = monthRows.filter((row) => {
    if (monthFilter === 'open' && open) return row.state === 'open';
    if (monthFilter === 'activity') return row.added !== 0 || row.remitted !== 0;
    return true;
  });
  const pickMonth = (value: string | null) => {
    if (value && !shownMonths.some((row) => row.month === value)) setMonthFilter('');
    setYearParam(year === thisYear ? null : String(year));
    setMonth(value);
  };
  const scopedRuns = useMemo(
    () => runRows.filter((r) => inMonthScope(accrualMonth(r), year, selected)),
    [runRows, year, selected],
  );
  const scopedRemits = useMemo(
    () => remitRows.filter((r) => inMonthScope(remittanceMonth(r), year, selected)),
    [remitRows, year, selected],
  );
  const scopeLabel = selected ? monthLabel(selected, 'long') : String(year);

  const showYear = (next: number) => {
    setYearParam(next === thisYear ? null : String(next));
    setMonth(null);
  };
  const reload = () => {
    liabilities.reload();
    runs.reload();
    remittances.reload();
  };

  const reloadYear = () => {
    if (runs.error) runs.reload();
    if (remittances.error) remittances.reload();
  };

  const loadingCalendar =
    (runs.loading && !runs.data) || (remittances.loading && !remittances.data);
  const yearFailure = loadFailureKind([runs, remittances]);
  const owedRef = useRef<HTMLDListElement>(null);
  const landOnOwed = useFocusRescue(owedRef);

  return (
    <ErpPage
      size="full"
      icon={CalendarClockIcon}
      eyebrow="Payroll"
      title="Liabilities due"
      description="What payroll owes the tax office and benefit providers. Approving a run adds to it; remitting pays it over and posts the payment."
      actions={
        <>
          <SeeAll to={REMITTANCES_PATH}>All remittances</SeeAll>
          <RefreshButton
            loading={liabilities.loading || runs.loading || remittances.loading}
            onClick={reload}
            updatedAt={[liabilities.updatedAt, runs.updatedAt, remittances.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {liabilities.error && !liabilities.data ? (
          <LoadFailed
            title="Could not load what payroll owes."
            error={liabilities.error}
            onRetry={liabilities.reload}
          />
        ) : (
          <>
            <SectionLoadFailed
              kind={loadFailureKind([liabilities])}
              what="the latest amounts owed; the last ones read are shown"
              error={liabilities.error}
              onRetry={liabilities.reload}
            />
            <OwedTiles
              ref={owedRef}
              owed={liabilities.data ? owed : null}
              open={open}
              money={money}
              busy={busy}
              onRemit={
                canRemit
                  ? (liability) => setRemitting({ id: crypto.randomUUID(), liability })
                  : undefined
              }
            />
          </>
        )}

        <ErpSection
          id="months"
          title={`Months of ${year}`}
          icon={CalendarDaysIcon}
          landmark
          padded
          description="Pick a month to narrow the runs and remittances below to it."
          stack="tight"
          resetKeys={[year]}
          actions={
            <>
              <PeriodStepper
                label={String(year)}
                unit="year"
                todayLabel="This year"
                canStepBack={stepCalendarYear(year, -1, thisYear) !== year}
                canStepForward={stepCalendarYear(year, 1, thisYear) !== year}
                onStep={(step) => showYear(stepCalendarYear(year, step, thisYear))}
                onToday={() => showYear(thisYear)}
                shortcuts
              />
              <ViewToggle
                label="Show the months as"
                options={MONTHS_VIEW_OPTIONS}
                value={monthsView}
                onChange={setMonthsView}
              />
              <select
                aria-label="Jump to month"
                className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                value={selected}
                onChange={(event) => pickMonth(event.target.value || null)}
              >
                <option value="">Whole year</option>
                {monthRows.map((row) => (
                  <option key={row.month} value={row.month}>
                    {monthLabel(row.month, 'long')}
                  </option>
                ))}
              </select>
              <select
                aria-label="Show months"
                className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                value={monthFilter === 'open' && !open ? '' : monthFilter}
                onChange={(event) => {
                  setMonthFilter(event.target.value);
                  if (selected) pickMonth(null);
                }}
              >
                <option value="">All months</option>
                <option value="activity">With activity</option>
                {open && <option value="open">Still owed</option>}
              </select>
            </>
          }
        >
          <SectionLoadFailed
            kind={yearFailure}
            what="the year"
            error={runs.error ?? remittances.error}
            onRetry={reloadYear}
          />
          {yearFailure === 'card' ? null : loadingCalendar ? (
            <Skeleton ariaLabel="Loading the months" className="h-40 w-full" />
          ) : shownMonths.length === 0 ? (
            <EmptyState
              icon={<CalendarDaysIcon />}
              title="No months match this filter"
              action={
                <Btn variant="quiet" onClick={() => setMonthFilter('')}>
                  Show all months
                </Btn>
              }
            />
          ) : (
            <LiabilityMonths
              view={monthsView}
              year={year}
              rows={shownMonths}
              selected={selected}
              onSelect={pickMonth}
              money={money}
            />
          )}
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {yearFailure !== 'card' &&
              `${year}: ${money(yearTotals.added)} added by approved runs, ${money(yearTotals.remitted)} remitted. `}
            Months are dated by each run’s approval. The server keeps no due dates, so “still owed”
            assumes remittances paid the oldest amounts first.
          </p>
          {(runs.data?.truncated || remittances.data?.truncated) && (
            <p className={cn(chromeText.xs, 'text-warn')}>
              Only the most recent runs and remittances were read; older months may show less.
            </p>
          )}
        </ErpSection>

        <LiabilityActivity
          scopeLabel={scopeLabel}
          monthPicked={selected !== ''}
          onWholeYear={() => pickMonth(null)}
          runs={runs}
          scopedRuns={scopedRuns}
          remittances={remittances}
          scopedRemits={scopedRemits}
          remitFromTiles={totalOwed > 0 && canRemit}
          money={money}
        />
        {!canRemit && totalOwed > 0 && (
          <EmptyState
            className="py-3"
            icon={<LandmarkIcon />}
            title="Remitting needs payroll payment access"
            hint="Someone who can pay payroll runs records remittances."
          />
        )}
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {runs.data &&
            remittances.data &&
            `${countOf(runRows.length, 'approved run')} and ${countOf(remitRows.length, 'remittance')} read. `}
          <Link
            to={LIABILITIES_PATH}
            className={cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline')}
          >
            Liability balances
          </Link>
        </p>
      </ErpStack>

      {remitting && mayOpenSheet && (
        <RemitSheet
          key={remitting.id}
          remitting={remitting}
          outstanding={owed[remitting.liability]}
          currency={currency}
          busy={busy}
          onBusy={setBusy}
          onClose={() => setRemitting(null)}
          onRemitted={() => landOnOwed(owedRef)}
        />
      )}
    </ErpPage>
  );
}
