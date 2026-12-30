import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  CalendarRangeIcon,
  FileSpreadsheetIcon,
  PanelRightOpenIcon,
  UsersIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import {
  countOf,
  currencyMinorUnits,
  formatCount,
  formatMoney,
  formatPercent,
} from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { RUN_PAYROLL_PATH } from '../lib/paths';
import { YearComparison } from '../components/YearComparison';
import { YearBreakdown } from '../components/YearBreakdown';
import {
  clampPayrollYear,
  effectiveTaxRate,
  employerCost,
  filterYearEmployees,
  FIRST_PAYROLL_YEAR,
  PAY_COLUMNS,
  readYearSort,
  readYearSummary,
  sortYearEmployees,
  sumYearEmployees,
  YEAR_SUMMARY_CSV_HEADER,
  yearSummaryCsvRows,
  type YearEmployee,
} from '../lib/yearSummary';

function useYearSummary(year: number | null) {
  return useReviewResource(year ? `payroll:year-summary:${year}` : null, async (signal) => {
    const result = readYearSummary(
      await callErpFunction<unknown>('getPayrollYearSummary', { year }, signal),
      year ?? 0,
    );
    if (result.year !== year)
      throw new Error('The payroll summary returned a different year. Refresh to try again.');
    return result;
  });
}

/** `/erp/payroll/year-summary`: each employee's issued payslips of a year, summed for year-end statements. */
export default function YearSummaryPage() {
  const currency = useErpCurrency();
  const canOpenEmployee = useErpCan()('employees:view');
  const thisYear = Number(localIsoDay().slice(0, 4));
  const [yearParam, setYearParam] = useQueryParam('year', '');
  const year = clampPayrollYear(yearParam, thisYear);
  const [sort, setSort] = useScreenPref<string>('sort', '-gross');
  const [query, setQuery] = useQueryText('q');
  const [payFilter, setPayFilter] = useQueryParam<string>('pay', '', {
    allowed: ['', 'tax', 'deductions', 'contributions'],
  });
  const [minimum, setMinimum] = useQueryParam<string>('minimum', '', { allowed: ['', '6', '12'] });
  const [compare, setCompare] = useQueryParam<string>('compare', '', { allowed: ['', 'previous'] });
  const comparing = compare === 'previous' && year > FIRST_PAYROLL_YEAR;
  const [showShare, setShowShare] = useScreenPref<boolean>('share-column', true);

  const resource = useYearSummary(year);
  const previous = useYearSummary(comparing ? year - 1 : null);
  const summary = resource.data;
  const stale = resource.error || resource.lastError;
  const priorError = previous.error || previous.lastError;

  const { key: sortKey, desc } = readYearSort(sort);
  const sorted = useMemo(
    () => (summary ? sortYearEmployees(summary.employees, sortKey, desc) : []),
    [summary, sortKey, desc],
  );
  const rows = useMemo(
    () =>
      filterYearEmployees(sorted, query).filter(
        (row) =>
          row.payslips >= Number(minimum) &&
          (!payFilter ||
            (payFilter === 'tax' && row.totals.tax !== 0) ||
            (payFilter === 'deductions' && row.totals.deductions !== 0) ||
            (payFilter === 'contributions' && row.totals.employer_contributions !== 0)),
      ),
    [sorted, query, minimum, payFilter],
  );
  const [inspected, setInspected] = useState<YearEmployee | null>(null);
  const selected =
    inspected && rows.includes(inspected) && summary?.year === year && !stale && !resource.loading
      ? inspected
      : null;
  useEffect(() => {
    if (inspected && !selected) setInspected(null);
  }, [inspected, selected]);
  const filtering = Boolean(query.trim() || minimum || payFilter);
  const decimals = currencyMinorUnits(currency);
  const shownTotals = useMemo(
    () => (filtering ? sumYearEmployees(rows, decimals) : summary),
    [filtering, rows, summary, decimals],
  );

  const setYear = (next: number) => setYearParam(next === thisYear ? null : String(next));

  const grossTotal = summary?.totals.gross ?? 0;
  const money = (value: number) => formatMoney(value, currency);
  const columns = useMemo(() => {
    const format = (value: number) => formatMoney(value, currency);
    const list: DataTableColumn<YearEmployee>[] = [
      {
        key: 'name',
        header: 'Employee',
        sortable: true,
        render: (row) => (
          <div className="flex items-center gap-2">
            <button
              tabIndex={0}
              type="button"
              aria-label={`Inspect pay for ${row.name}`}
              aria-haspopup="dialog"
              title="Pay breakdown"
              data-print="hide"
              className={cn(
                focusRing,
                'inline-flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-[var(--radius)] border border-edge text-ink3 hover:bg-panel2 hover:text-ink print:hidden',
              )}
              onClick={() => setInspected(row)}
            >
              <PanelRightOpenIcon aria-hidden="true" className="size-4" />
            </button>
            {row.employeeId && canOpenEmployee ? (
              <Link
                to={`${erpModulePath('hr', 'employees')}?record=${encodeURIComponent(row.employeeId)}`}
                className={cn(
                  focusRing,
                  'font-medium text-ink hover:text-[var(--eh-ink)] hover:underline',
                )}
              >
                {row.name}
              </Link>
            ) : (
              <span className="font-medium text-ink">{row.name}</span>
            )}
          </div>
        ),
      },
      {
        key: 'payslips',
        header: 'Payslips',
        align: 'right',
        sortable: true,
        render: (row) => formatCount(row.payslips),
      },
      ...PAY_COLUMNS.map((column): DataTableColumn<YearEmployee> => ({
        key: column.key,
        header: column.label,
        align: 'right',
        sortable: true,
        render: (row) =>
          column.key === 'net' ? (
            <span className="font-semibold text-ink">{format(row.totals.net)}</span>
          ) : (
            format(row.totals[column.key])
          ),
      })),
    ];
    if (showShare)
      list.push({
        key: 'share',
        header: 'Share of gross',
        render: (row) => {
          const share = grossTotal > 0 ? row.totals.gross / grossTotal : 0;
          const percent = formatPercent(share * 100, 0);
          return (
            <span className="flex min-w-[7rem] items-center gap-2">
              <Meter
                value={share}
                max={1}
                height={4}
                tone="accent"
                label={`${row.name}: ${percent} of gross`}
              />
              <span className={cn(chromeText.xs, 'erp-num w-9 shrink-0 text-ink3')}>{percent}</span>
            </span>
          );
        },
      });
    return list;
  }, [canOpenEmployee, currency, grossTotal, showShare]);
  const noMatches = filtering && sorted.length > 0 && rows.length === 0;

  return (
    <ErpPage
      size="large"
      icon={CalendarRangeIcon}
      eyebrow="Payroll"
      title="Payroll year summary"
      description="Finalized and paid payslips whose period ends in the year, per employee: the figures for year-end tax statements."
      actions={
        <RefreshButton
          loading={resource.loading || (comparing && previous.loading)}
          onClick={() => {
            resource.reload();
            if (comparing) previous.reload();
          }}
          updatedAt={resource.updatedAt ?? null}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Summary year"
          print="params"
          start={
            <PeriodStepper
              label={String(year)}
              unit="year"
              todayLabel="This year"
              canStepBack={year > FIRST_PAYROLL_YEAR}
              canStepForward={year < thisYear}
              onStep={(step) => setYear(year + step)}
              onToday={() => setYear(thisYear)}
              shortcuts
            />
          }
          end={
            year > FIRST_PAYROLL_YEAR && (
              <ErpSwitch
                label="Compare previous year"
                checked={comparing}
                onChange={(checked) => setCompare(checked ? 'previous' : null)}
              />
            )
          }
        />
        {resource.error && !summary ? (
          <LoadFailed
            title={`Could not load the ${year} summary.`}
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : (
          <>
            {stale && (
              <InlineLoadFailed
                quiet
                what={`the latest ${year} figures; the last ones read are shown`}
                error={stale}
                onRetry={resource.reload}
              />
            )}
            {summary ? (
              <KpiRow label={`Payroll ${year} at a glance`} busy={resource.loading}>
                <StatTile
                  label="Employees paid"
                  value={formatCount(summary.employees.length)}
                  hint={countOf(summary.payslips, 'payslip')}
                />
                <StatTile
                  label="Gross pay"
                  value={money(summary.totals.gross)}
                  hint={`Taxable ${money(summary.totals.taxable)}`}
                />
                <StatTile
                  label="Tax withheld"
                  value={money(summary.totals.tax)}
                  hint={`${formatPercent(effectiveTaxRate(summary.totals) * 100)} of gross`}
                />
                <StatTile
                  label="Deductions"
                  value={money(summary.totals.deductions)}
                  hint="Withheld besides tax"
                />
                <StatTile
                  label="Net pay"
                  value={money(summary.totals.net)}
                  hint="Paid to staff"
                  tone="good"
                />
                <StatTile
                  label="Employer cost"
                  value={money(employerCost(summary.totals))}
                  hint={`Incl. ${money(summary.totals.employer_contributions)} contributions`}
                />
              </KpiRow>
            ) : (
              <KpiStripSkeleton count={6} />
            )}
            {comparing &&
              summary &&
              !stale &&
              (priorError ? (
                <InlineLoadFailed
                  quiet
                  what={`the ${year - 1} payroll summary`}
                  error={priorError}
                  onRetry={previous.reload}
                />
              ) : previous.data?.year === year - 1 && !previous.loading ? (
                <YearComparison current={summary} previous={previous.data} currency={currency} />
              ) : (
                <KpiStripSkeleton count={4} />
              ))}
            <ErpSection
              title="Employee totals"
              icon={UsersIcon}
              landmark
              padded
              count={summary ? rows.length : undefined}
              description="Each employee’s issued payslips added up. Pick a column heading to sort."
              stack="tight"
              resetKeys={[year]}
            >
              <ErpToolbar
                label="Find and export employees"
                sticky
                print="params"
                start={
                  <>
                    <SearchField
                      value={query}
                      placeholder="Name or employee ID"
                      onChange={setQuery}
                      label="Find an employee"
                      printLabel="Search"
                      slashFocus
                      className="w-full max-w-xs"
                    />
                    <select
                      aria-label="Minimum payslips"
                      value={minimum}
                      className={cn(INPUT_CLS, 'w-auto')}
                      onChange={(e) => setMinimum(e.target.value || null)}
                    >
                      <option value="">All payslip counts</option>
                      <option value="6">6 or more payslips</option>
                      <option value="12">12 or more payslips</option>
                    </select>
                    <select
                      aria-label="Pay components"
                      value={payFilter}
                      className={cn(INPUT_CLS, 'w-auto')}
                      onChange={(e) => setPayFilter(e.target.value || null)}
                    >
                      <option value="">All pay</option>
                      <option value="tax">Tax withheld</option>
                      <option value="deductions">Other deductions</option>
                      <option value="contributions">Employer contributions</option>
                    </select>
                  </>
                }
                end={
                  <>
                    <ErpSwitch
                      label="Share of gross"
                      checked={showShare}
                      onChange={setShowShare}
                      data-print="hide"
                    />
                    <ReportCsvButton
                      title={`Payroll year summary ${year}`}
                      header={YEAR_SUMMARY_CSV_HEADER}
                      rows={() => yearSummaryCsvRows(rows)}
                      disabled={
                        !rows.length || Boolean(stale) || resource.loading || summary?.year !== year
                      }
                    />
                  </>
                }
              />
              {noMatches ? (
                <NoMatches
                  bare
                  query={query}
                  title="No employee matches"
                  hint={
                    minimum || payFilter
                      ? 'Try another payslip count or pay component.'
                      : `Nobody paid in ${year} is named like “${query.trim()}”.`
                  }
                  onClear={() => {
                    setQuery('');
                    setMinimum(null);
                    setPayFilter(null);
                  }}
                  clearLabel={minimum || payFilter ? 'Clear filters' : 'Clear the search'}
                />
              ) : (
                <DataTable
                  label={`Payroll totals per employee, ${year}`}
                  columns={columns}
                  rows={rows}
                  rowKey={(row) => row.employeeId || row.name}
                  loading={resource.loading && !summary}
                  sort={sort}
                  onSort={(next) => setSort(next ?? '-gross')}
                  empty={{
                    icon: <FileSpreadsheetIcon />,
                    title: `No payslips issued in ${year}`,
                    hint: 'Payslips count once their run is approved. Run payroll for a period to see it here.',
                    action: (
                      <Link
                        to={RUN_PAYROLL_PATH}
                        className={cn(
                          chromeText.sm,
                          focusRing,
                          'font-medium text-[var(--eh-ink)] hover:underline',
                        )}
                      >
                        Run payroll
                      </Link>
                    ),
                  }}
                  footer={
                    shownTotals && rows.length > 0 ? (
                      <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                        <th scope="row" className="text-start font-semibold">
                          {filtering ? `Total of ${formatCount(rows.length)} shown` : 'Total'}
                        </th>
                        <td className="erp-num">{formatCount(shownTotals.payslips)}</td>
                        {PAY_COLUMNS.map((column) => (
                          <td key={column.key} className="erp-num">
                            {money(shownTotals.totals[column.key])}
                          </td>
                        ))}
                        {showShare && <td />}
                      </tr>
                    ) : undefined
                  }
                />
              )}
            </ErpSection>
          </>
        )}
      </ErpStack>
      <YearBreakdown
        employee={selected}
        year={year}
        currency={currency}
        onClose={() => setInspected(null)}
      />
    </ErpPage>
  );
}
