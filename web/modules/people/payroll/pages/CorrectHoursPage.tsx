import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ClockIcon, ListPlusIcon } from 'lucide-react';
import {
  Btn,
  Button,
  Field,
  Notice,
  Sheet,
  SheetCancel,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { RefPicker } from '@erp/components/RefPicker';
import { useReviewResource } from '@erp/components/useReviewResource';
import { loadFailureKind } from '../lib/failure';
import { PAY_ITEMS_PATH } from '../lib/paths';
import { num, text } from '../lib/values';
import { SectionLoadFailed } from '../components/SectionLoadFailed';

interface PaidDay {
  readonly employeeName: string;
  readonly timesheetHours: number;
  readonly correctedHours: number;
  readonly hours: number;
  readonly rate: number;
  readonly currency: string;
}

interface Corrected {
  readonly employeeName: string;
  readonly day: string;
  readonly kind: string;
  readonly amount: number;
  readonly currency: string;
  readonly hours: number;
}

const APPROVED = { status: 'approved' } as const;
const hoursOf = (n: number) => `${formatQuantity(n)} h`;

function parseHours(input: string): number | null {
  const value = input.trim();
  if (!value) return null;
  const clock = /^(\d{1,2}):([0-5]\d)$/.exec(value);
  const hours = clock
    ? Number(clock[1]) + Number(clock[2]) / 60
    : /^(?:\d+(?:\.\d*)?|\.\d+)$/.test(value)
      ? Number(value)
      : NaN;
  return hours <= 24 ? Math.round(hours * 100) / 100 : NaN;
}

function readPaidDay(payload: unknown): PaidDay {
  const row = (payload ?? {}) as Record<string, unknown>;
  if (
    (typeof row['hours'] !== 'number' && !text(row['hours'])) ||
    !Number.isFinite(Number(row['hours'])) ||
    num(row['hourly_rate']) <= 0
  ) {
    throw new Error(
      'The paid hours or hourly rate are missing. Refresh this day before correcting it.',
    );
  }
  return {
    employeeName: text(row['employee_name']),
    timesheetHours: num(row['timesheet_hours']),
    correctedHours: num(row['corrected_hours']),
    hours: num(row['hours']),
    rate: num(row['hourly_rate']),
    currency: text(row['currency']),
  };
}

/** `/erp/payroll/correct-hours`: settles a day whose hours were wrong when payroll paid them. */
export default function CorrectHoursPage() {
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const timesheet = params.get('timesheet') ?? '';
  const dayParam = params.get('day') ?? '';
  const suggested = params.get('hours') ?? '';
  const [done, setDone] = useState<Corrected | null>(null);
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The correction for this day has not been saved.',
  });
  const day = isIsoDay(dayParam) ? dayParam : '';
  const changeDay = (field: 'timesheet' | 'day', value: string) => {
    if (busy || value === params.get(field)) return;
    guard(() => {
      const next = new URLSearchParams(params);
      if (value) next.set(field, value);
      else next.delete(field);
      next.delete('hours');
      setDone(null);
      setParams(next, { replace: true });
    });
  };
  const key = timesheet && day ? `entity:PayrollPayItem:paid-hours:${timesheet}:${day}` : null;
  const paid = useReviewResource(key, async (signal) =>
    readPaidDay(
      await callErpFunction<unknown>(
        'getPaidHours',
        { timesheet_id: timesheet, work_date: day },
        signal,
      ),
    ),
  );
  const readError = paid.error ?? paid.lastError ?? null;
  return (
    <ErpPage
      icon={ClockIcon}
      eyebrow="Payroll"
      title="Correct paid hours"
      description="Fix a day that was paid with the wrong hours. The payslip stays as it is; the next run pays or takes back the difference."
      actions={
        <Button asChild variant="quiet" size="sm">
          <Link to={PAY_ITEMS_PATH}>
            <ListPlusIcon aria-hidden="true" className="size-3.5" />
            Pay items
          </Link>
        </Button>
      }
    >
      <Sheet
        open
        size="lg"
        title="Correct paid hours"
        subtitle="Fix a day that was paid with the wrong hours. The next payroll run adjusts the difference."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <ClockIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        headerActions={
          <Button asChild variant="quiet" size="sm">
            <Link to={PAY_ITEMS_PATH}>
              <ListPlusIcon aria-hidden="true" className="size-3.5" />
              Pay items
            </Link>
          </Button>
        }
        dirty={dirty}
        busy={busy}
        discardBody="The correction for this day has not been saved."
        onClose={() => void navigate(PAY_ITEMS_PATH)}
        footer={<SheetCancel>{done ? 'Close' : 'Cancel'}</SheetCancel>}
      >
        <div className="flex flex-col gap-5">
          {done && (
            <Notice
              badge="Done"
              badgeTone="success"
              title={`${done.employeeName}: ${dayMediumLabel(done.day)} is now ${hoursOf(done.hours)}`}
              description={`A draft pay item ${done.kind === 'deduction' ? 'takes back' : 'adds'} ${formatMoney(done.amount, done.currency)}. Someone else approves it on Pay items, then the next payroll run includes it.`}
            />
          )}
          <section className="flex flex-col gap-3">
            <p className="m-0 text-xs text-ink3">
              Choose an approved timesheet that payroll has paid. One it has not paid yet is
              reopened instead.
            </p>
            <fieldset
              disabled={busy}
              className="m-0 grid min-w-0 grid-cols-1 gap-x-5 gap-y-4 border-0 p-0 sm:grid-cols-2"
            >
              <Field label="Timesheet" required>
                <RefPicker
                  entity="Timesheet"
                  name="timesheet_id"
                  label="Timesheet"
                  filter={APPROVED}
                  allowCreate={false}
                  value={timesheet}
                  onChange={(id) => changeDay('timesheet', id)}
                />
              </Field>
              <Field label="Day" required>
                <TextInput
                  type="date"
                  value={day}
                  onChange={(e) => changeDay('day', e.target.value)}
                />
              </Field>
            </fieldset>
          </section>
          {key && (
            <section className="flex flex-col gap-3 border-t border-edge pt-4">
              <div className="flex items-baseline justify-between gap-2">
                <h3 className="m-0 text-xs font-semibold uppercase tracking-wide text-ink3">
                  {paid.data?.employeeName || 'Hours paid'}
                </h3>
                <span className="text-xs text-ink3">{dayMediumLabel(day)}</span>
              </div>
              <SectionLoadFailed
                kind={loadFailureKind([{ data: paid.data, error: readError }])}
                what="the hours paid for this day"
                error={readError}
                onRetry={paid.reload}
              />
              {paid.data ? (
                <CorrectionForm
                  key={key}
                  timesheet={timesheet}
                  day={day}
                  paid={paid.data}
                  suggested={suggested}
                  stale={paid.loading || Boolean(readError)}
                  onRefresh={paid.reload}
                  busy={busy}
                  onBusy={setBusy}
                  onDirty={setDirty}
                  onSaved={(result) => {
                    setDone(result);
                    invalidateErpResources('entity:PayrollPayItem:');
                    invalidateErpResources('entity:Attendance:');
                    paid.reload();
                  }}
                />
              ) : (
                !readError && (
                  <div role="status" aria-label="Loading the hours paid">
                    <Skeleton className="h-24 w-full" />
                  </div>
                )
              )}
            </section>
          )}
        </div>
      </Sheet>
      {prompt}
    </ErpPage>
  );
}

function CorrectionForm({
  timesheet,
  day,
  paid,
  suggested,
  stale,
  onRefresh,
  busy,
  onBusy,
  onDirty,
  onSaved,
}: {
  readonly timesheet: string;
  readonly day: string;
  readonly paid: PaidDay;
  readonly suggested: string;
  readonly stale: boolean;
  readonly onRefresh: () => void;
  readonly busy: boolean;
  readonly onBusy: (busy: boolean) => void;
  readonly onDirty: (dirty: boolean) => void;
  readonly onSaved: (result: Corrected) => void;
}) {
  const toast = useToast();
  const hint = parseHours(suggested);
  const start = hint !== null && Number.isFinite(hint) && hint !== paid.hours ? String(hint) : '';
  const [hours, setHours] = useState(start);
  const [reason, setReason] = useState('');
  const saving = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const dirty = !saved && (hours !== start || Boolean(reason.trim()));
  useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);
  const typed = parseHours(hours);
  const wrongHours =
    typed !== null && !Number.isFinite(typed) ? 'Between 0 and 24 hours.' : undefined;
  const delta = typed === null || wrongHours ? null : Math.round((typed - paid.hours) * 100) / 100;
  const updateHours = (value: string) => {
    setHours(value);
    setError(null);
    setSaved(false);
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || saving.current || stale || saved || wrongHours || delta === 0) return;
    if (typed === null || !reason.trim()) {
      setError('Enter the hours really worked, and why they change.');
      return;
    }
    saving.current = true;
    onBusy(true);
    setError(null);
    try {
      const answer = await callErpFunction<{
        readonly kind?: string;
        readonly amount?: number;
        readonly hours_after?: number;
      }>('correctPaidHours', {
        timesheet_id: timesheet,
        work_date: day,
        hours: typed,
        reason: reason.trim(),
      });
      setSaved(true);
      toast.push('Correction saved as a draft pay item', 'success');
      onSaved({
        employeeName: paid.employeeName,
        day,
        kind: text(answer.kind),
        amount: num(answer.amount),
        currency: paid.currency,
        hours: answer.hours_after ?? typed,
      });
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The correction did not save.');
      onRefresh();
    } finally {
      saving.current = false;
      onBusy(false);
    }
  };

  return (
    <form
      noValidate
      onSubmit={(e) => void save(e)}
      className="flex max-w-xl flex-col gap-3"
      aria-label="Correct the hours"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <p className="text-ink2">
        {`Paid as ${hoursOf(paid.hours)} at ${formatMoney(paid.rate, paid.currency)} an hour.`}
        {paid.correctedHours !== 0 &&
          ` The timesheet has ${hoursOf(paid.timesheetHours)}; the rest was corrected before.`}
      </p>
      <Field
        label="Hours really worked"
        required
        error={wrongHours}
        hint="Use decimal hours or hours and minutes, such as 7.5 or 7:30."
      >
        <TextInput
          placeholder="7.5"
          inputMode="text"
          autoComplete="off"
          value={hours}
          required
          disabled={busy}
          onChange={(e) => updateHours(e.target.value)}
        />
      </Field>
      {paid.correctedHours !== 0 && (
        <div>
          <Btn
            variant="quiet"
            disabled={busy || typed === paid.timesheetHours}
            onClick={() => updateHours(String(paid.timesheetHours))}
          >
            Use timesheet hours ({hoursOf(paid.timesheetHours)})
          </Btn>
        </div>
      )}
      {!saved && delta !== null && (
        <p role="status" className="text-ink2">
          {delta === 0
            ? 'This day is already paid for those hours.'
            : `${hoursOf(Math.abs(delta))} ${delta > 0 ? 'to add' : 'to deduct'}. Payroll calculates the amount using the applicable overtime rules.`}
        </p>
      )}
      <Field label="Why" required hint="Kept on the pay item.">
        <TextInput
          placeholder="Forgot to clock out on Tuesday."
          value={reason}
          maxLength={500}
          disabled={busy}
          required
          onChange={(e) => {
            setReason(e.target.value);
            setError(null);
          }}
        />
      </Field>
      <div>
        <Btn
          type="submit"
          variant="primary"
          loading={busy}
          disabled={saved || stale || Boolean(wrongHours) || delta === 0}
        >
          {busy ? 'Saving…' : 'Save correction'}
        </Btn>
      </div>
    </form>
  );
}
