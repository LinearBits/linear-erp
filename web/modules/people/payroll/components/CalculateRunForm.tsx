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
  localIsoDay,
  monthEnd,
  monthStart,
} from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { PAY_ITEMS_PATH, runDetailPath, TAX_BRACKETS_PATH } from '../lib/paths';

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

/** The runs already made for exactly this period and type, that still count. */
function sameRun(
  runs: readonly ErpRecord[],
  start: string,
  end: string,
  type: RunType,
): ErpRecord | undefined {
  return runs.find(
    (record) =>
      record.id &&
      String(record['period_start'] ?? '').slice(0, 10) === start &&
      String(record['period_end'] ?? '').slice(0, 10) === end &&
      String(record['run_type'] ?? 'regular') === type &&
      !['cancelled', 'canceled', 'reversed'].includes(String(record['status'] ?? '').toLowerCase()),
  );
}

/** The Calculate card of Run payroll: a period, what kind of run it is, and who it pays. */
export function CalculateRunForm({
  companyId,
  runs,
}: {
  readonly companyId: string | undefined;
  /** The latest runs, to point at one already made for the period. */
  readonly runs: readonly ErpRecord[];
}) {
  const toast = useToast();
  const month = useMemo(thisMonth, []);
  // A final settlement links here with who left and their last day.
  const [linkedLeaver] = useQueryParam('final', '');
  const [linkedDay] = useQueryParam('day', '');
  const leaver = isoDayOf(linkedDay) ? linkedLeaver.trim() : '';
  const [runType, setRunType] = useState<RunType>(leaver ? 'final' : 'regular');
  const [periodStart, setPeriodStart] = useState(leaver ? monthStart(linkedDay) : month.start);
  const [periodEnd, setPeriodEnd] = useState(leaver ? monthEnd(linkedDay) : month.end);
  const [payDate, setPayDate] = useState(leaver ? localIsoDay() : '');
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set(leaver ? [leaver] : []));
  const [calculating, setCalculating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rangeError, setRangeError] = useState<string | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const formRef = useRef<HTMLElement>(null);

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const validRange = Boolean(periodStart && periodEnd && periodEnd >= periodStart);
  const leavers = useReviewResource(
    runType === 'final' && validRange ? `entity:Employee:left:${periodStart}:${periodEnd}` : null,
    (signal) =>
      listEntities('Employee', {
        filter: {
          termination_date: { $gte: periodStart, $lte: periodEnd },
          include_archived: true,
        },
        sort: 'termination_date',
        size: 200,
        fields: ['id', 'full_name', 'termination_date'],
        signal,
      }),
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
  const people = leavers.data?.items ?? [];
  const chosen = people.map((p) => String(p.id ?? '')).filter((id) => left.has(id));

  const previous = addDays(month.start, -1);
  const next = addDays(month.end, 1);
  const periods = [
    { name: 'Last month', start: monthStart(previous), end: previous },
    { name: 'This month', ...month },
    { name: 'Next month', start: next, end: monthEnd(next) },
  ];
  const matchingRun = validRange ? sameRun(runs, periodStart, periodEnd, runType) : undefined;
  const settle = () => {
    setRangeError(null);
    setError(null);
  };

  const calculate = async (event: FormEvent) => {
    event.preventDefault();
    if (!companyId || calculating) return;
    if (!validRange) {
      setError(null);
      setRangeError('The period cannot end before it starts.');
      setFailedTries((n) => n + 1);
      return;
    }
    if (runType === 'final' && chosen.length === 0) {
      setError('Choose who left and is paid now.');
      return;
    }
    setCalculating(true);
    settle();
    try {
      const result = await callErpFunction<{
        readonly run_number?: string;
        readonly status?: string;
      } | null>('processPayroll', {
        company_id: companyId,
        period_start: periodStart,
        period_end: periodEnd,
        ...(payDate ? { pay_date: payDate } : {}),
        ...(runType === 'regular' ? {} : { run_type: runType }),
        ...(runType === 'final' ? { employee_ids: chosen } : {}),
      });
      invalidateErpResources('entity:PayrollRun:');
      invalidateErpResources('entity:Payslip:');
      invalidateErpResources('entity:PayrollPayItem:');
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
          options={RUN_TYPES}
          value={runType}
          disabled={calculating}
          onChange={(type) => {
            setRunType(type);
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
                  setPeriodStart(start);
                  setPeriodEnd(end);
                  if (runType === 'regular') setPayDate('');
                  settle();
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
              disabled={!companyId}
              loading={calculating}
            >
              {calculating ? 'Calculating…' : 'Calculate run'}
            </Btn>
          }
        />
        {runType === 'final' && (
          <fieldset className="flex flex-col gap-1 border-0 p-0" disabled={calculating}>
            <legend className={cn(chromeText.xs, 'pb-1 font-medium text-ink2')}>
              Who is paid now
            </legend>
            {people.map((person) => {
              const id = String(person.id ?? '');
              return (
                <label key={id} className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}>
                  <input
                    type="checkbox"
                    checked={left.has(id)}
                    onChange={() =>
                      setLeft((prior) => {
                        const nextLeft = new Set(prior);
                        if (!nextLeft.delete(id)) nextLeft.add(id);
                        return nextLeft;
                      })
                    }
                  />
                  <span>{String(person['full_name'] ?? 'Employee')}</span>
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    Last day {dayMediumLabel(String(person['termination_date'] ?? '').slice(0, 10))}
                  </span>
                </label>
              );
            })}
            {people.length === 0 && (
              <p className={cn(chromeText.sm, 'text-ink3')} role="status">
                {leavers.error
                  ? 'Could not load who left. Change the period to try again.'
                  : leavers.loading
                    ? 'Loading who left…'
                    : 'Nobody has a last day in this period. Set it on the employee first.'}
              </p>
            )}
          </fieldset>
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
  );
}
