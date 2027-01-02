import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { CalculatorIcon } from 'lucide-react';
import {
  Btn,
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
  isoDayOf,
  isIsoDay,
  localIsoDay,
  monthEnd,
  monthStart,
} from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { collectPages } from '@erp/kit/collectPages';
import { countOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { PAY_ITEMS_PATH, runDetailPath, TAX_BRACKETS_PATH } from '../lib/paths';

import { RunEmployeeSelection } from './RunEmployeeSelection';

const DATE_FIELD = 'w-full sm:w-40';

type RunType = 'regular' | 'off_cycle' | 'final';

const RUN_TYPES: readonly { readonly value: RunType; readonly label: string }[] = [
  { value: 'regular', label: 'Everyone’s pay' },
  { value: 'off_cycle', label: 'Bonuses and corrections' },
  { value: 'final', label: 'Final pay' },
];

const ABOUT: Readonly<Record<RunType, string>> = {
  regular:
    'Draft payslips are made for active, probation, and on-leave staff. Hourly staff are paid their approved timesheet hours and paid leave.',
  off_cycle:
    'Pays the approved pay items that are due, and approved commission when payroll pays it. The month’s salaries are paid by the regular run.',
  final:
    'Pays people who left in this period on their own: salary to their last day, approved hours, and what is still due.',
};

function thisMonth(): { readonly start: string; readonly end: string } {
  const today = localIsoDay();
  return { start: monthStart(today), end: monthEnd(today) };
}

/** Regular pay periods cannot overlap another live regular run. */
function sameRun(
  runs: readonly ErpRecord[],
  start: string,
  end: string,
  type: RunType,
): ErpRecord | undefined {
  return runs.find((record) => {
    if (!record.id || String(record['run_type'] ?? 'regular') !== type) return false;
    if (
      ['cancelled', 'canceled', 'reversed', 'error'].includes(
        String(record['status'] ?? '').toLowerCase(),
      )
    )
      return false;
    const from = isoDayOf(record['period_start']);
    const to = isoDayOf(record['period_end']);
    if (!from || !to) return false;
    return type === 'regular' ? from <= end && to >= start : from === start && to === end;
  });
}

/** Which period to calculate, what kind of run it is, and who it pays. */
export function CalculateRunForm({
  companyId,
  runs,
  canPickEmployees = true,
}: {
  readonly companyId: string | undefined;
  readonly runs: readonly ErpRecord[];
  readonly canPickEmployees?: boolean;
}) {
  const toast = useToast();
  const month = useMemo(thisMonth, []);
  const [linkedLeaver] = useQueryParam('final', '');
  const [linkedDay] = useQueryParam('day', '');
  const leaver = isoDayOf(linkedDay) ? linkedLeaver.trim() : '';
  const [runType, setRunType] = useState<RunType>(leaver ? 'final' : 'regular');
  const [periodStart, setPeriodStart] = useState(leaver ? monthStart(linkedDay) : month.start);
  const [periodEnd, setPeriodEnd] = useState(leaver ? monthEnd(linkedDay) : month.end);
  const [payDate, setPayDate] = useState(leaver ? localIsoDay() : '');
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set(leaver ? [leaver] : []));
  const [limited, setLimited] = useState(false);
  const [submitted, setSubmitted] = useState<ErpRecord | null>(null);
  const inFlight = useRef(false);
  const [calculating, setCalculating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rangeError, setRangeError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const formRef = useRef<HTMLElement>(null);

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const validRange = isIsoDay(periodStart) && isIsoDay(periodEnd) && periodEnd >= periodStart;
  const final = runType === 'final';
  const picking = final || (runType === 'off_cycle' && limited);
  const employees = useReviewResource(
    picking && canPickEmployees && validRange
      ? `entity:Employee:payroll:${runType}:${periodStart}:${periodEnd}`
      : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('Employee', {
          page,
          size,
          filter: final
            ? { termination_date: { $gte: periodStart, $lte: periodEnd }, include_archived: true }
            : {},
          sort: final ? 'termination_date' : 'full_name',
          fields: ['id', 'full_name', 'termination_date'],
          signal,
        }),
      ),
  );
  const items = useReviewResource(
    runType === 'off_cycle' && validRange ? `entity:PayrollPayItem:due:${periodEnd}` : null,
    (signal) =>
      listEntities('PayrollPayItem', {
        filter: { status: 'approved', effective_date: { $lte: periodEnd } },
        size: 1,
        fields: ['id'],
        signal,
      }),
  );
  const bands = useReviewResource('entity:PayrollTaxBracket:any-active', (signal) =>
    listEntities('PayrollTaxBracket', {
      filter: { is_active: true },
      size: 1,
      fields: ['id'],
      signal,
    }),
  );
  const employeeError = employees.lastError ?? employees.error;
  const people = (employees.data?.items ?? []).filter((p) => typeof p.id === 'string' && p.id);
  const chosen = people.map((p) => String(p.id)).filter((id) => left.has(id));
  const staleSelection =
    picking &&
    (chosen.length !== left.size ||
      !canPickEmployees ||
      Boolean(employeeError) ||
      employees.loading);

  const previous = addDays(month.start, -1);
  const next = addDays(month.end, 1);
  const periods = [
    { name: 'Last month', start: monthStart(previous), end: previous },
    { name: 'This month', ...month },
    { name: 'Next month', start: next, end: monthEnd(next) },
  ];
  const knownRuns =
    submitted && !runs.some((run) => run.id === submitted.id) ? [submitted, ...runs] : runs;
  const matchingRun = validRange ? sameRun(knownRuns, periodStart, periodEnd, runType) : undefined;
  const overlap = runType === 'regular' && matchingRun;
  const settle = () => {
    setRangeError(null);
    setError(null);
  };

  const changePeriod = (start: string, end: string) => {
    if (periodStart !== start || periodEnd !== end) setLeft(new Set());
    setPeriodStart(start);
    setPeriodEnd(end);
    settle();
  };

  const calculate = async (event: FormEvent) => {
    event.preventDefault();
    if (!companyId || calculating || inFlight.current || overlap) return;
    if (!validRange) {
      setError(null);
      setRangeError('The period cannot end before it starts.');
      setFailedTries((n) => n + 1);
      return;
    }
    if ((payDate && !isIsoDay(payDate)) || (!payDate && runType !== 'regular')) {
      setError('Choose a valid pay date.');
      return;
    }
    if (staleSelection) {
      setError('Review the employee selection before calculating.');
      return;
    }
    if (picking && chosen.length === 0) {
      setError(
        final
          ? 'Choose who left and is paid now.'
          : 'Choose employees or turn off the selection limit.',
      );
      return;
    }
    inFlight.current = true;
    setCalculating(true);
    setSubmitted(null);
    settle();
    try {
      const result = await callErpFunction<{
        readonly run_number?: string;
        readonly payroll_run_id?: string;
        readonly status?: string;
      } | null>('processPayroll', {
        company_id: companyId,
        period_start: periodStart,
        period_end: periodEnd,
        ...(payDate ? { pay_date: payDate } : {}),
        ...(runType === 'regular' ? {} : { run_type: runType }),
        ...(picking ? { employee_ids: chosen } : {}),
      });
      invalidateErpResources('entity:PayrollRun:');
      invalidateErpResources('entity:Payslip:');
      invalidateErpResources('entity:PayrollPayItem:');
      const name = result?.run_number ?? 'The run';
      if (result?.payroll_run_id)
        setSubmitted({
          id: result.payroll_run_id,
          run_number: name,
          status: result.status,
          period_start: periodStart,
          period_end: periodEnd,
          run_type: runType,
        });
      if (result?.status === 'error')
        toast.push(`${name} failed. Its notes on Payroll runs say why.`, 'error');
      else toast.push(`${name} is calculated. Request its approval on Payroll runs.`, 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not calculate the run.');
    } finally {
      inFlight.current = false;
      setCalculating(false);
    }
  };

  return (
    <ErpSection
      title="Calculate a pay period"
      icon={CalculatorIcon}
      landmark
      padded
      description={ABOUT[runType]}
    >
      <ErpStack as="form" tight ref={formRef} onSubmit={(e) => void calculate(e)}>
        {bands.data?.total === 0 && (
          <Notice
            badge="Setup"
            badgeTone="warning"
            title="Add your income tax bands first"
            description={
              <>
                A run fails without them. One 0% band with no upper limit means no income tax.{' '}
                <Link
                  className={cn(focusRing, 'font-medium text-accent hover:underline')}
                  to={TAX_BRACKETS_PATH}
                >
                  Open tax brackets
                </Link>
              </>
            }
          />
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        <Segments
          label="What this run pays"
          options={
            canPickEmployees ? RUN_TYPES : RUN_TYPES.filter((item) => item.value !== 'final')
          }
          value={runType}
          disabled={calculating}
          onChange={(type) => {
            setRunType(type);
            setLeft(new Set());
            setLimited(false);
            setPayDate(type === 'regular' ? '' : localIsoDay());
            settle();
          }}
        />
        <div
          role="group"
          aria-label="Fill pay period"
          className="flex flex-wrap items-center gap-1"
        >
          {periods.map(({ name, start, end }) => {
            const active = periodStart === start && periodEnd === end;
            return (
              <Btn
                key={name}
                type="button"
                size="sm"
                variant={active ? 'quiet' : 'ghost'}
                aria-pressed={active}
                title={dayRangeLabel(start, end)}
                disabled={calculating}
                onClick={() => {
                  changePeriod(start, end);
                  if (runType === 'regular') setPayDate('');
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
                    changePeriod(e.target.value, periodEnd);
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
                    changePeriod(periodStart, e.target.value);
                  }}
                  required
                />
              </Field>
              <Field
                label="Pay date"
                required={runType !== 'regular'}
                className={DATE_FIELD}
                hint={runType === 'regular' && !payDate ? 'Blank: your usual pay day' : undefined}
              >
                <TextInput
                  type="date"
                  value={payDate}
                  disabled={calculating}
                  onChange={(e) => setPayDate(e.target.value)}
                  required={runType !== 'regular'}
                />
              </Field>
            </>
          }
          end={
            <Btn
              type="submit"
              variant="primary"
              icon={<CalculatorIcon className="size-3.5" />}
              disabled={!companyId || Boolean(overlap) || staleSelection}
              loading={calculating}
            >
              {calculating ? 'Calculating…' : 'Calculate run'}
            </Btn>
          }
        />
        {runType === 'off_cycle' && canPickEmployees && (
          <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
            <input
              type="checkbox"
              checked={limited}
              disabled={calculating}
              onChange={(event) => {
                setLimited(event.target.checked);
                setLeft(new Set());
                settle();
              }}
            />
            Limit this run to selected employees
          </label>
        )}
        {picking && !canPickEmployees && (
          <ErpFormError>Viewing employees is required for this run.</ErpFormError>
        )}
        {picking && validRange && canPickEmployees && (
          <>
            {employeeError && (
              <ErpFormError>
                Could not load employees. {employeeError}
                <Btn type="button" size="sm" variant="quiet" onClick={employees.reload}>
                  Retry
                </Btn>
              </ErpFormError>
            )}
            {!employees.loading && !employeeError && chosen.length !== left.size && (
              <ErpFormError>
                {countOf(left.size - chosen.length, 'selected employee')}{' '}
                {left.size - chosen.length === 1 ? 'is' : 'are'} not in the loaded employee list.{' '}
                <Btn
                  type="button"
                  size="sm"
                  variant="quiet"
                  onClick={() => {
                    setLeft(new Set(chosen));
                    settle();
                  }}
                >
                  Clear missing
                </Btn>
              </ErpFormError>
            )}
            {employees.data?.truncated && (
              <p className={cn(chromeText.sm, 'text-warn')}>
                Only {countOf(people.length, 'employee')} loaded. Check the selection before
                calculating.
              </p>
            )}
            {people.length > 0 ? (
              <RunEmployeeSelection
                key={`${runType}:${periodStart}:${periodEnd}`}
                people={people}
                selected={left}
                final={final}
                disabled={calculating || Boolean(employeeError)}
                onSelect={(next) => {
                  setLeft(next);
                  settle();
                }}
              />
            ) : (
              !employeeError && (
                <p className={cn(chromeText.sm, 'text-ink3')} role="status">
                  {employees.loading
                    ? 'Loading employees…'
                    : final
                      ? 'Nobody has a last day in this period. Set it on the employee first.'
                      : 'No employees are available.'}
                </p>
              )
            )}
          </>
        )}
        {submitted && (
          <Link
            className={cn(focusRing, 'font-medium text-accent hover:underline')}
            to={runDetailPath(String(submitted.id))}
          >
            {submitted['status'] === 'error' ? 'Review failed run' : 'Review calculated run'}{' '}
            {String(submitted['run_number'])}
          </Link>
        )}
        {overlap && (
          <p className={cn(chromeText.sm, 'text-warn')}>
            A regular run already covers some or all of this period. Choose different dates.
          </p>
        )}
        <div
          role="status"
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center justify-between gap-2 border-t border-edge pt-3 text-ink2',
          )}
        >
          {validRange && (
            <span>
              {`${dayRangeLabel(periodStart, periodEnd)} · ${payDate ? `Pay on ${dayMediumLabel(payDate)}` : 'Pay on your usual pay day'}`}
            </span>
          )}
          {runType === 'off_cycle' && items.data && (
            <Link className={cn(focusRing, 'text-accent hover:underline')} to={PAY_ITEMS_PATH}>
              {items.data.total > 0
                ? `${countOf(items.data.total, 'approved pay item')} due`
                : 'No approved pay items are due. Add one'}
            </Link>
          )}
          {matchingRun && matchingRun.id !== submitted?.id && (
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
  );
}
