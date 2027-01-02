import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { FileSpreadsheetIcon, LockIcon, TablePropertiesIcon, UsersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatDate, formatMoney, monthLabel } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { liabilityLabel } from '../lib/liabilities';
import { runDetailPath, RUN_PAYROLL_PATH } from '../lib/paths';
import {
  filterRegister,
  monthSpan,
  readMonth,
  readPayrollRegister,
  readRegisterView,
  REGISTER_VIEWS,
  registerCsvHeader,
  registerCsvRows,
  registerFields,
  sortRegister,
  stepMonth,
  sumField,
  type RegisterEmployee,
} from '../lib/payrollRegister';
import { MissingNumbers } from '../components/MissingNumbers';

const LINK = cn(
  focusRing,
  'rounded font-medium text-ink hover:text-[var(--eh-ink)] hover:underline',
);

/**
 * `/erp/payroll/register`: the payroll register of a month, or of the run in
 * `?run=`: what the monthly tax and social insurance returns are made from.
 */
export default function PayrollRegisterPage() {
  const can = useErpCan();
  if (!can('employeecompensation:view'))
    return (
      <ErpPage size="large" icon={TablePropertiesIcon} eyebrow="Payroll" title="Payroll register">
        <EmptyState
          icon={<LockIcon />}
          title="Pay details are hidden"
          hint="The register names what each person is paid and their tax and insurance numbers. It needs the right to view pay."
        />
      </ErpPage>
    );
  return <Register />;
}

function Register() {
  const companyCurrency = useErpCurrency();
  const canOpenEmployee = useErpCan()('employees:view');
  const thisMonth = localIsoDay().slice(0, 7);
  const [monthParam, setMonthParam] = useQueryParam('month', '');
  const [runParam] = useQueryParam('run', '');
  const [viewParam, setViewParam] = useQueryParam('view', '');
  const [initialQuery] = useQueryParam('q', '');
  const [query, setQuery] = useState(initialQuery);
  const [filter, setFilter] = useState('');
  const [sort, setSort] = useState('name');
  const month = readMonth(monthParam, thisMonth);
  const run = runParam.trim();
  const view = readRegisterView(viewParam);

  const resource = useReviewResource(
    `payroll:register:${run ? `run:${run}` : month}`,
    async (signal) => {
      const { from, to } = monthSpan(month);
      const request = run ? { payroll_run_id: run } : { period_from: from, period_to: to };
      return readPayrollRegister(
        await callErpFunction<unknown>('getPayrollRegister', request, signal),
      );
    },
  );
  const register = resource.data;
  const stale = resource.lastError ?? resource.error;
  const currency = register?.currency || companyCurrency;
  const money = (value: number) => formatMoney(value, currency);
  const fields = useMemo(() => (register ? registerFields(register, view) : []), [register, view]);
  const rows = useMemo(
    () =>
      register ? sortRegister(filterRegister(register.employees, query, filter), fields, sort) : [],
    [register, query, filter, fields, sort],
  );
  const filtering = query.trim() !== '' || filter !== '';
  const period = run ? `Run ${register?.runs[0]?.number ?? ''}`.trim() : monthLabel(month, 'long');
  const viewLabel = REGISTER_VIEWS.find((v) => v.value === view)?.label ?? '';
  const columns = useMemo(
    (): DataTableColumn<RegisterEmployee>[] => [
      {
        key: 'name',
        header: 'Employee',
        sortable: true,
        render: (row) =>
          canOpenEmployee ? (
            <Link
              to={`${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(row.id)}`}
              className={LINK}
            >
              {row.name}
            </Link>
          ) : (
            <span className="font-medium text-ink">{row.name}</span>
          ),
      },
      ...fields.map((f): DataTableColumn<RegisterEmployee> => ({
        key: f.key,
        header: f.label,
        sortable: true,
        ...(f.type === 'money' ? { align: 'right' as const } : {}),
        render: (row) => {
          const value = f.value(row);
          if (typeof value === 'number') return formatMoney(value, currency);
          return (f.type === 'day' ? formatDate(value) : value) || '—';
        },
      })),
    ],
    [fields, canOpenEmployee, currency],
  );

  return (
    <ErpPage
      size="large"
      icon={TablePropertiesIcon}
      eyebrow="Payroll"
      title="Payroll register"
      description="What every employee was paid, deducted and owes, with their tax and insurance numbers: the figures for the monthly returns."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          updatedAt={resource.updatedAt ?? null}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Register period"
          print="params"
          start={
            run ? (
              <span className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}>
                <span className="font-medium text-ink">{period}</span>
                {register?.from && <span>{dayRangeLabel(register.from, register.to)}</span>}
                <button
                  type="button"
                  tabIndex={0}
                  className={cn(LINK, 'cursor-pointer')}
                  data-print="hide"
                  onClick={() => {
                    setMonthParam(readMonth(register?.to.slice(0, 7) ?? '', month), {
                      resets: ['run'],
                    });
                  }}
                >
                  Show a whole month
                </button>
              </span>
            ) : (
              <PeriodStepper
                label={period}
                unit="month"
                todayLabel="This month"
                canStepForward={month < thisMonth}
                onStep={(step) => setMonthParam(stepMonth(month, step))}
                onToday={() => setMonthParam(null)}
                shortcuts
              />
            )
          }
          end={
            <Segments
              label="Register view"
              options={REGISTER_VIEWS}
              value={view}
              onChange={(next) => {
                setViewParam(next === 'full' ? null : next);
                setSort('name');
              }}
            />
          }
        />
        {resource.error && !register ? (
          <LoadFailed
            title="Could not load the payroll register."
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : (
          <>
            {stale && (
              <InlineLoadFailed
                quiet
                what="the latest figures; the last ones read are shown"
                error={stale}
                onRetry={resource.reload}
              />
            )}
            {register ? (
              <KpiRow label={`Payroll of ${period} at a glance`} busy={resource.loading}>
                <StatTile
                  label="Employees paid"
                  value={formatCount(register.employees.length)}
                  hint={countOf(register.runs.length, 'run')}
                />
                <StatTile
                  label="Gross pay"
                  value={money(register.totals.gross)}
                  hint={`Net ${money(register.totals.net)}`}
                />
                {Object.entries(register.owed).map(([liability, amount]) => (
                  <StatTile
                    key={liability}
                    label={liabilityLabel(liability)}
                    value={money(amount)}
                    hint="Owed from these payslips"
                  />
                ))}
              </KpiRow>
            ) : (
              <KpiStripSkeleton count={6} />
            )}
            {register && register.differences.length > 0 && (
              <div
                role="alert"
                className={cn(
                  chromeText.sm,
                  'rounded-[var(--radius)] border border-bad bg-badbg px-3 py-2 text-bad',
                )}
              >
                <p className="font-medium">Check these before you file anything:</p>
                <ul className="list-disc ps-5">
                  {register.differences.map((line) => (
                    <li key={line}>{line}</li>
                  ))}
                </ul>
              </div>
            )}
            {register && <MissingNumbers register={register} />}
            {register &&
              view === 'insurance' &&
              register.employees.length > 0 &&
              !register.schemes.length && (
                <p role="note" className={cn(chromeText.sm, 'text-ink2')}>
                  {'No salary component is marked with a statutory scheme yet. '}
                  <Link to={erpModulePath('payroll', 'salary-components')} className={LINK}>
                    Mark the components
                  </Link>
                  {' to see what the employee and the employer paid into each.'}
                </p>
              )}
            <ErpSection
              title={viewLabel}
              icon={UsersIcon}
              landmark
              padded
              count={register ? rows.length : undefined}
              description={
                register && register.runs.length > 0 ? (
                  <>
                    {'From the payslips of '}
                    {register.runs.map((r, i) => (
                      <span key={r.id}>
                        {i > 0 && ', '}
                        <Link to={runDetailPath(r.id)} className={LINK}>
                          {r.number}
                        </Link>
                      </span>
                    ))}
                    {register.runs.some((r) => r.status === 'calculated') && ', not approved yet'}
                  </>
                ) : (
                  'Approved runs whose pay period ends in the month.'
                )
              }
              stack="tight"
              resetKeys={[run, month]}
            >
              <ErpToolbar
                label="Find and export employees"
                sticky
                print="params"
                start={
                  <>
                    <SearchField
                      value={query}
                      onChange={setQuery}
                      onClear={() => setQuery('')}
                      label="Find an employee"
                      placeholder="Name, code or number"
                      autoComplete="off"
                      slashFocus
                      className="w-full max-w-xs"
                    />
                    <select
                      aria-label="Filter employees"
                      className={cn(INPUT_CLS, 'erp-select w-auto')}
                      value={filter}
                      onChange={(event) => setFilter(event.target.value)}
                    >
                      <option value="">All employees</option>
                      <option value="tax">Missing tax number</option>
                      <option value="insurance">Missing insurance number</option>
                      <option value="multiple">Multiple payslips</option>
                    </select>
                  </>
                }
                end={
                  <ReportCsvButton
                    title={`Payroll register ${run ? period : month} ${viewLabel}${filtering ? ' filtered' : ''}`}
                    header={registerCsvHeader(fields)}
                    rows={() => registerCsvRows(rows, fields)}
                    disabled={rows.length === 0 || Boolean(stale) || resource.loading}
                  />
                }
              />
              {filtering && register && register.employees.length > 0 && rows.length === 0 ? (
                <NoMatches
                  bare
                  query={query}
                  title="No employee matches"
                  hint={`Nobody paid in ${period} matches these filters.`}
                  onClear={() => {
                    setQuery('');
                    setFilter('');
                  }}
                  clearLabel="Clear filters"
                />
              ) : (
                <DataTable
                  label={`${viewLabel}, ${period}`}
                  columns={columns}
                  rows={rows}
                  rowKey={(row) => row.id}
                  loading={resource.loading && !register}
                  sort={sort}
                  onSort={(next) => setSort(next ?? 'name')}
                  empty={{
                    icon: <FileSpreadsheetIcon />,
                    title: run ? 'This run has no payslips' : `No payslips issued for ${period}`,
                    hint: 'Payslips count once their run is approved.',
                    action: (
                      <Link to={RUN_PAYROLL_PATH} className={cn(chromeText.sm, LINK)}>
                        Run payroll
                      </Link>
                    ),
                  }}
                  footer={
                    rows.length > 0 ? (
                      <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                        <th scope="row" className="text-start font-semibold">
                          {filtering ? `Total of ${formatCount(rows.length)} shown` : 'Total'}
                        </th>
                        {fields.map((f) => (
                          <td key={f.key} className={f.type === 'money' ? 'erp-num' : undefined}>
                            {f.type === 'money' ? money(sumField(rows, f)) : ''}
                          </td>
                        ))}
                      </tr>
                    ) : undefined
                  }
                />
              )}
            </ErpSection>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
