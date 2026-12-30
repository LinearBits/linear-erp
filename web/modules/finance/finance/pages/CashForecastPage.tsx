import { useMemo, useState } from 'react';
import {
  BanknoteIcon,
  CalendarClockIcon,
  HourglassIcon,
  TrendingDownIcon,
  WalletIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  FORECAST_HEADER,
  forecastExport,
  forecastPayload,
  forecastTone,
  forecastTotals,
  HORIZONS,
  OVERDUE_CHOICES,
  shortfallNote,
  SLIP_CHOICES,
  SLIP_LABELS,
  weekLabel,
  type CashForecast,
  type CashWeek,
  type ExpectedCash,
  type Horizon,
  type OverdueChoice,
  type SlipChoice,
} from '../lib/cashForecast';
import { financePath } from '../lib/links';

const PARTY_FIELDS: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
  { key: 'supplier_id', label: 'Supplier', type: 'ref', refEntity: 'Vendor' },
];

const dash = <span className="text-ink3">—</span>;
const weekKey = (week: CashWeek) => week.start;
const expectedKey = (item: ExpectedCash) => `${item.side}:${item.id}`;

/**
 * Cash over the coming weeks (`getCashForecast`): the cash and bank balance
 * today, plus what customers owe when it falls due, less what is owed to
 * suppliers when it falls due. The planner can push receipts late and count
 * on less of what is already overdue to see how thin cash gets.
 */
export default function CashForecastPage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const [horizon, setHorizon] = useScreenPref<Horizon>('forecastWeeks', '13', {
    allowed: HORIZONS,
  });
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [slip, setSlip] = useScreenPref<SlipChoice>('collectionSlip', '0', {
    allowed: SLIP_CHOICES,
  });
  const [overdue, setOverdue] = useScreenPref<OverdueChoice>('overdueShare', '100', {
    allowed: OVERDUE_CHOICES,
  });
  const key = `entity:Invoice:cash-forecast:${slip}:${overdue}`;
  const resource = useReviewResource(horizon === '13' ? key : `${key}:${horizon}`, (signal) =>
    callErpFunction<CashForecast>(
      'getCashForecast',
      forecastPayload(slip, overdue, horizon),
      signal,
    ),
  );
  const forecast = resource.data;
  const totals = useMemo(
    () => (forecast ? forecastTotals(forecast, decimals) : null),
    [forecast, decimals],
  );
  const parties = useMemo(
    () =>
      (forecast?.largest ?? []).map((item): ErpRecord =>
        item.side === 'receipt' ? { customer_id: item.party_id } : { supplier_id: item.party_id },
      ),
    [forecast],
  );
  const labels = useRefLabels(PARTY_FIELDS, parties);
  const matches = matchTerms(query);
  const visible = (forecast?.largest ?? []).filter(
    (item) =>
      (!filter || (filter === 'overdue' ? item.overdue : item.side === filter)) &&
      matches(item.number || item.id, labels.get(item.party_id) ?? '', item.due, item.expected),
  );

  const weekColumns: readonly DataTableColumn<CashWeek>[] = [
    {
      key: 'week',
      header: 'Week of',
      render: (week) => <span className="text-ink">{weekLabel(week.start)}</span>,
    },
    {
      key: 'opening',
      header: 'Opens with',
      align: 'right',
      render: (week) => <span className="erp-num">{money(week.opening)}</span>,
    },
    {
      key: 'receipts',
      header: 'Coming in',
      align: 'right',
      render: (week) =>
        week.receipts ? <span className="erp-num">{money(week.receipts)}</span> : dash,
    },
    {
      key: 'payments',
      header: 'Going out',
      align: 'right',
      render: (week) =>
        week.payments ? <span className="erp-num">{money(week.payments)}</span> : dash,
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      render: (week) =>
        week.net ? (
          <span className={cn('erp-num', week.net < 0 ? 'text-bad' : 'text-ink')}>
            {money(week.net)}
          </span>
        ) : (
          dash
        ),
    },
    {
      key: 'closing',
      header: 'Closes with',
      align: 'right',
      render: (week) =>
        week.closing < 0 ? (
          <Chip tone="bad" icon={null} mono>
            {money(week.closing)}
          </Chip>
        ) : (
          <span className="erp-num font-semibold text-ink">{money(week.closing)}</span>
        ),
    },
  ];

  const expectedColumns: readonly DataTableColumn<ExpectedCash>[] = [
    {
      key: 'side',
      header: 'Kind',
      render: (item) => (
        <Chip tone={item.side === 'receipt' ? 'good' : 'accent'} icon={null}>
          {item.side === 'receipt' ? 'Coming in' : 'Going out'}
        </Chip>
      ),
    },
    {
      key: 'number',
      header: 'Document',
      render: (item) => <span className="text-ink">{item.number || item.id}</span>,
    },
    {
      key: 'party',
      header: 'With',
      render: (item) => labels.get(item.party_id) ?? dash,
    },
    {
      key: 'due',
      header: 'Due',
      render: (item) => (
        <span className="inline-flex items-center gap-2">
          {dayLongLabel(item.due)}
          {item.overdue && (
            <Chip tone="warn" icon={null}>
              Overdue
            </Chip>
          )}
        </span>
      ),
    },
    { key: 'expected', header: 'Counted on', render: (item) => dayLongLabel(item.expected) },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (item) => <span className="erp-num">{money(item.amount)}</span>,
    },
  ];

  const later =
    forecast && (forecast.later_receipts || forecast.later_payments)
      ? `After these weeks: ${money(forecast.later_receipts)} still to come in and ${money(forecast.later_payments)} still to pay.`
      : null;
  const credits = forecast
    ? [
        forecast.customer_credits
          ? `customers hold ${money(forecast.customer_credits)} of credit beyond what they owe`
          : '',
        forecast.supplier_credits
          ? `${money(forecast.supplier_credits)} of credit is held with suppliers beyond what is owed to them`
          : '',
      ].filter(Boolean)
    : [];
  const unplaced = credits.length
    ? `Not in any week: ${credits.join(', and ')}. A credit is taken off its own customer’s or supplier’s documents first.`
    : null;

  return (
    <ErpPage
      icon={CalendarClockIcon}
      eyebrow="Finance"
      title="Cash forecast"
      description="Cash over the coming weeks, from what is owed to you and what you owe."
      actions={
        <>
          {forecast && (
            <ReportCsvButton
              title={`Weekly cash forecast ${forecast.as_of}`}
              accessibleLabel="Download weekly cash forecast as CSV"
              header={FORECAST_HEADER}
              rows={() => forecastExport(forecast, currency ?? '', decimals)}
              disabled={forecast.weeks.length === 0}
            />
          )}
          <ButtonLink size="sm" variant="quiet" to={financePath('ar-aging')}>
            Receivables aging
          </ButtonLink>
          <ButtonLink size="sm" variant="quiet" to={financePath('ap-aging')}>
            Payables aging
          </ButtonLink>
          <RefreshButton
            loading={resource.loading}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Forecast assumptions"
          start={
            <>
              <Segments
                label="Forecast horizon"
                value={horizon}
                onChange={setHorizon}
                options={HORIZONS.map((value) => ({ value, label: `${value} weeks` }))}
              />
              <Segments
                label="Customers pay"
                value={slip}
                onChange={setSlip}
                options={SLIP_CHOICES.map((value) => ({ value, label: SLIP_LABELS[value] }))}
              />
              <Segments
                label="Overdue invoices counted on"
                value={overdue}
                onChange={setOverdue}
                options={OVERDUE_CHOICES.map((value) => ({
                  value,
                  label: `${value}% of overdue`,
                }))}
              />
            </>
          }
        />
        {resource.data && resource.lastError && (
          <RefreshFailed
            quiet
            what="the cash forecast"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {resource.error !== null && !forecast && (
          <LoadFailed
            title="Could not load the cash forecast"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {(forecast || resource.loading) && (
          <KpiRow label="Cash forecast summary">
            {forecast && totals ? (
              <>
                <StatTile
                  label="Cash today"
                  value={money(forecast.opening_cash)}
                  hint="Cash and bank accounts"
                  icon={WalletIcon}
                  to={financePath('cash-flow')}
                />
                <StatTile
                  label="Lowest point"
                  value={money(forecast.lowest_cash)}
                  hint={shortfallNote(forecast)}
                  tone={forecastTone(forecast)}
                  icon={TrendingDownIcon}
                  spark={forecast.weeks.map((week) => week.closing)}
                />
                <StatTile
                  label={`In ${forecast.weeks.length} weeks`}
                  value={money(forecast.closing_cash)}
                  hint={`${money(totals.receipts)} in, ${money(totals.payments)} out`}
                  icon={BanknoteIcon}
                />
                <StatTile
                  label="Overdue from customers"
                  value={money(forecast.overdue_receivables)}
                  hint={
                    forecast.overdue_receivables
                      ? `${money(forecast.overdue_counted)} of it counted on`
                      : 'Nothing is past due'
                  }
                  tone={forecast.overdue_receivables ? 'warn' : 'neutral'}
                  icon={HourglassIcon}
                  to={financePath('ar-aging')}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {forecast && (
          <>
            <ErpPanel title="Week by week" collapsible={false}>
              <DataTable
                label="Cash week by week"
                columns={weekColumns}
                rows={forecast.weeks}
                rowKey={weekKey}
                empty={{ icon: <CalendarClockIcon />, title: 'No weeks to show' }}
              />
              <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
                {later ? `${later} ` : ''}
                {unplaced ? `${unplaced} ` : ''}
                Built from open invoices and bills. Orders not yet billed, payroll and other costs
                without a document are not in it.
              </p>
            </ErpPanel>
            <ErpPanel title="Largest amounts expected">
              {forecast.largest.length > 0 && (
                <ErpToolbar
                  label="Filter expected cash"
                  start={
                    <>
                      <SearchField
                        label="Search expected cash"
                        placeholder="Document, customer or supplier"
                        value={query}
                        onChange={setQuery}
                        onClear={() => setQuery('')}
                        className="w-full max-w-xs"
                        slashFocus
                      />
                      <select
                        className={cn(INPUT_CLS, 'erp-select w-auto')}
                        aria-label="Expected cash"
                        value={filter}
                        onChange={(event) => setFilter(event.target.value)}
                      >
                        <option value="">All documents</option>
                        <option value="receipt">Receipts</option>
                        <option value="payment">Payments</option>
                        <option value="overdue">Overdue</option>
                      </select>
                    </>
                  }
                  end={
                    <span className={cn(chromeText.xs, 'text-ink3')} aria-live="polite">
                      {visible.length} of {forecast.largest.length} listed
                    </span>
                  }
                />
              )}
              {forecast.largest.length > 0 && !visible.length ? (
                <NoMatches
                  bare
                  title="No matching documents"
                  hint="Try another document, customer or supplier."
                  clearLabel="Clear filters"
                  onClear={() => {
                    setQuery('');
                    setFilter('');
                  }}
                />
              ) : (
                <DataTable
                  label="Largest expected receipts and payments"
                  columns={expectedColumns}
                  rows={visible}
                  rowKey={expectedKey}
                  empty={{
                    icon: <BanknoteIcon />,
                    title:
                      forecast.overdue_receivables || forecast.overdue_payables || later
                        ? 'No amounts expected in these weeks'
                        : 'Nothing is owed either way',
                    hint: 'No receipts or payments are included in this period under the selected assumptions.',
                  }}
                />
              )}
            </ErpPanel>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
