import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowRightIcon,
  CalculatorIcon,
  CalendarDaysIcon,
  ClipboardCheckIcon,
  FileTextIcon,
  PlayCircleIcon,
  UsersIcon,
} from 'lucide-react';
import {
  Btn,
  Button,
  chromeText,
  cn,
  Field,
  focusRing,
  Notice,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  addDays,
  dayMediumLabel,
  dayRangeLabel,
  localIsoDay,
  monthEnd,
  monthStart,
} from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId, useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { FieldValue, type FieldValueContext } from '@erp/components/FieldValue';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { loadFailureKind } from '../lib/failure';
import { runDetailPath, RUNS_PATH } from '../lib/paths';
import { PAYROLL_RUN_STATUS } from '../runLifecycle';
import { SectionLoadFailed } from '../ui/SectionLoadFailed';

const RECENT = 5;
const COLUMNS: readonly ErpEntityField[] = [
  { key: 'run_number', label: 'Run', type: 'text' },
  { key: 'period_start', label: 'From', type: 'date' },
  { key: 'period_end', label: 'To', type: 'date' },
  { key: 'employee_count', label: 'Employees', type: 'integer' },
  { key: 'total_net', label: 'Net pay', type: 'money' },
  { key: 'status', label: 'Status', type: 'enum', options: PAYROLL_RUN_STATUS },
];
const NUMERIC = new Set(['integer', 'money']);
const DATE_FIELD = 'w-full sm:w-40';

function runPath(record: ErpRecord): string {
  return runDetailPath(String(record.id ?? ''));
}

function thisMonth(): { readonly start: string; readonly end: string } {
  const today = localIsoDay();
  return { start: monthStart(today), end: monthEnd(today) };
}

/**
 * Run payroll: `processPayroll` calculates a period into draft payslips. The
 * run then waits on Payroll runs, where its actions request approval, pay it,
 * or cancel it.
 */
export default function RunPayrollPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const can = useErpCan();
  const canCalculate = can('payroll_runs:create');
  const companyId = useErpCompanyId();
  const month = useMemo(thisMonth, []);
  const [periodStart, setPeriodStart] = useState(month.start);
  const [periodEnd, setPeriodEnd] = useState(month.end);
  const [payDate, setPayDate] = useState(month.end);
  const [calculating, setCalculating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rangeError, setRangeError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const formRef = useRef<HTMLElement>(null);

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const recent = useReviewResource('entity:PayrollRun:recent', (signal) =>
    listEntities('PayrollRun', {
      size: RECENT,
      sort: '-period_start',
      fields: ['id', 'currency', ...COLUMNS.map((c) => c.key)],
      signal,
    }),
  );
  const recentFailure = loadFailureKind([recent]);
  const previous = addDays(month.start, -1);
  const next = addDays(month.end, 1);
  const periods = [
    { name: 'Last month', start: monthStart(previous), end: previous },
    { name: 'This month', ...month },
    { name: 'Next month', start: next, end: monthEnd(next) },
  ];
  const matchingRun =
    !recentFailure &&
    periodStart &&
    periodEnd &&
    recent.data?.items.find(
      (record) =>
        record.id &&
        String(record['period_start'] ?? '').slice(0, 10) === periodStart &&
        String(record['period_end'] ?? '').slice(0, 10) === periodEnd &&
        !['cancelled', 'canceled', 'reversed'].includes(
          String(record['status'] ?? '').toLowerCase(),
        ),
    );
  const context = useMemo<FieldValueContext>(
    () => ({ refLabels: new Map(), fallbackCurrency: currency }),
    [currency],
  );
  const columns = useMemo<DataTableColumn<ErpRecord>[]>(
    () =>
      COLUMNS.map((field) => ({
        key: field.key,
        header: field.label,
        align: NUMERIC.has(field.type) ? 'right' : 'left',
        render: (record: ErpRecord) =>
          field.key === 'run_number' ? (
            <Link
              to={runPath(record)}
              className={cn(
                'font-medium text-ink underline-offset-2 hover:text-accent hover:underline',
                focusRing,
              )}
            >
              <FieldValue field={field} record={record} context={context} />
            </Link>
          ) : (
            <FieldValue field={field} record={record} context={context} />
          ),
      })),
    [context],
  );

  const calculate = async (event: FormEvent) => {
    event.preventDefault();
    if (!companyId || !canCalculate || calculating) return;
    if (periodEnd < periodStart) {
      setError(null);
      setRangeError('The period cannot end before it starts.');
      setFailedTries((n) => n + 1);
      return;
    }
    setCalculating(true);
    setError(null);
    setRangeError(null);
    try {
      const result = await callErpFunction<{
        readonly run_number?: string;
        readonly status?: string;
      } | null>('processPayroll', {
        company_id: companyId,
        period_start: periodStart,
        period_end: periodEnd,
        pay_date: payDate,
      });
      invalidateErpResources('entity:PayrollRun:');
      invalidateErpResources('entity:Payslip:');
      const name = result?.run_number ?? 'The run';
      if (result?.status === 'error')
        toast.push(`${name} failed. Its notes on Payroll runs say why.`, 'error');
      else toast.push(`${name} is calculated. Request its approval on Payroll runs.`, 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not calculate the run.');
    } finally {
      setCalculating(false);
    }
  };

  return (
    <ErpPage
      icon={PlayCircleIcon}
      eyebrow="Payroll"
      title="Run payroll"
      description="Calculate a pay period, then request its approval and pay it from Payroll runs. Approval posts the payroll journal."
      actions={
        <RefreshButton
          loading={recent.loading}
          onClick={recent.reload}
          updatedAt={recent.updatedAt ?? null}
        />
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Payroll quick actions"
          actions={
            [
              { id: 'runs', label: 'All runs', icon: FileTextIcon, to: RUNS_PATH },
              {
                id: 'liab',
                label: 'Liabilities due',
                icon: CalendarDaysIcon,
                to: '/erp/payroll/liability-calendar',
              },
              {
                id: 'year',
                label: 'Year summary',
                icon: CalculatorIcon,
                to: '/erp/payroll/year-summary',
              },
              {
                id: 'ts',
                label: 'Timesheet approvals',
                icon: ClipboardCheckIcon,
                to: '/erp/timesheets/approvals',
              },
              { id: 'staff', label: 'Employees', icon: UsersIcon, to: '/erp/hr/employees' },
            ] satisfies StudioQuickAction[]
          }
        />
        {!companyId && (
          <Notice
            badge="Company"
            badgeTone="warning"
            title="Open a company to run payroll"
            description="Payroll runs belong to one company. Pick it in the workspace switcher."
          />
        )}

        {!canCalculate && (
          <Notice
            badge="Access"
            badgeTone="default"
            title="You can view payroll runs"
            description="Calculating a pay period needs permission to create payroll runs."
          />
        )}

        {canCalculate && (
          <ErpSection
            title="Calculate a pay period"
            icon={CalculatorIcon}
            landmark
            padded
            description="Draft payslips are made for active, probation, and on-leave staff. Hourly staff are paid their approved timesheet hours."
          >
            <ErpStack as="form" tight ref={formRef} onSubmit={(e) => void calculate(e)}>
              {error && <ErpFormError>{error}</ErpFormError>}
              <div
                role="group"
                aria-label="Fill pay period and pay date"
                className="flex flex-wrap items-center gap-1"
              >
                {periods.map(({ name, start, end }) => {
                  const active = periodStart === start && periodEnd === end && payDate === end;
                  return (
                    <Btn
                      key={name}
                      type="button"
                      size="sm"
                      variant={active ? 'quiet' : 'ghost'}
                      aria-pressed={active}
                      title={`${dayRangeLabel(start, end)} · Pay on ${dayMediumLabel(end)}`}
                      disabled={calculating}
                      onClick={() => {
                        setPeriodStart(start);
                        setPeriodEnd(end);
                        setPayDate(end);
                        setRangeError(null);
                        setError(null);
                      }}
                    >
                      {name}
                    </Btn>
                  );
                })}
              </div>
              <ErpToolbar
                label="Pay period"
                align="end"
                start={
                  <>
                    <Field label="Period start" required className={DATE_FIELD}>
                      <TextInput
                        type="date"
                        value={periodStart}
                        disabled={calculating}
                        onChange={(e) => {
                          setPeriodStart(e.target.value);
                          setRangeError(null);
                        }}
                        required
                      />
                    </Field>
                    <Field label="Period end" required className={DATE_FIELD} error={rangeError}>
                      <TextInput
                        type="date"
                        value={periodEnd}
                        disabled={calculating}
                        onChange={(e) => {
                          setPeriodEnd(e.target.value);
                          setRangeError(null);
                        }}
                        required
                      />
                    </Field>
                    <Field label="Pay date" required className={DATE_FIELD}>
                      <TextInput
                        type="date"
                        value={payDate}
                        disabled={calculating}
                        onChange={(e) => setPayDate(e.target.value)}
                        required
                      />
                    </Field>
                  </>
                }
                end={
                  <Btn
                    type="submit"
                    variant="primary"
                    icon={<CalculatorIcon className="size-3.5" />}
                    disabled={!companyId}
                    loading={calculating}
                  >
                    {calculating ? 'Calculating…' : 'Calculate run'}
                  </Btn>
                }
              />
              <div
                role="status"
                className={cn(
                  chromeText.xs,
                  'flex flex-wrap items-center justify-between gap-2 border-t border-edge pt-3 text-ink2',
                )}
              >
                {periodStart && periodEnd && payDate && periodEnd >= periodStart && (
                  <span>
                    {dayRangeLabel(periodStart, periodEnd)} · Pay on {dayMediumLabel(payDate)}
                  </span>
                )}
                {matchingRun && (
                  <Link
                    className={cn(focusRing, 'font-medium text-accent hover:underline')}
                    to={runDetailPath(String(matchingRun.id))}
                  >
                    Review existing run for this period
                  </Link>
                )}
              </div>
            </ErpStack>
          </ErpSection>
        )}

        <ErpSection
          title="Recent runs"
          landmark
          description="The latest pay periods, newest first. Open one to request its approval or pay it."
          count={recent.data?.items.length}
          actions={
            <Button asChild variant="quiet" size="xs">
              <Link to={RUNS_PATH}>
                <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                Open payroll runs
              </Link>
            </Button>
          }
        >
          <SectionLoadFailed
            kind={recentFailure}
            what="the recent runs"
            error={recent.error}
            onRetry={recent.reload}
            lineClassName="m-[var(--erp-panel-pad,0.75rem)]"
          />
          {recentFailure !== 'card' && (
            <DataTable
              label="Recent payroll runs"
              columns={columns}
              rows={recent.data?.items ?? []}
              rowKey={(r, i) => String(r.id ?? i)}
              loading={recent.loading}
              failed={recent.error !== null}
              onRowActivate={(record) => void navigate(runPath(record))}
              empty={{
                icon: <CalculatorIcon />,
                title: 'No payroll runs yet',
                hint: canCalculate
                  ? 'Calculate the first pay period above.'
                  : 'Runs appear here once someone calculates a pay period.',
              }}
            />
          )}
          {recent.data && recent.data.total > recent.data.items.length && (
            <p className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3')}>
              {showingOf(recent.data.items.length, recent.data.total, 'run')}
            </p>
          )}
        </ErpSection>
      </ErpStack>
    </ErpPage>
  );
}
