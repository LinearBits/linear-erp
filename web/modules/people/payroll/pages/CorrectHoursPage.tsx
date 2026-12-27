import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ClockIcon, ListPlusIcon } from 'lucide-react';
import { Btn, Button, Field, Notice, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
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

function readPaidDay(payload: unknown): PaidDay {
  const row = (payload ?? {}) as Record<string, unknown>;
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
  const [timesheet, setTimesheet] = useQueryParam('timesheet', '');
  const [dayParam, setDay] = useQueryParam('day', '');
  const [suggested] = useQueryParam('hours', '');
  const [done, setDone] = useState<Corrected | null>(null);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The correction for this day has not been saved.',
  });
  const day = isIsoDay(dayParam) ? dayParam : '';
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
      <ErpStack>
        {done && (
          <Notice
            badge="Done"
            badgeTone="success"
            title={`${done.employeeName}: ${dayMediumLabel(done.day)} is now ${hoursOf(done.hours)}`}
            description={`A draft pay item ${done.kind === 'deduction' ? 'takes back' : 'adds'} ${formatMoney(done.amount, done.currency)}. Someone else approves it on Pay items, then the next payroll run includes it.`}
          />
        )}
        <ErpSection
          title="Which day"
          icon={ClockIcon}
          landmark
          padded
          description="Choose an approved timesheet that payroll has paid. One it has not paid yet is reopened instead."
        >
          <ErpToolbar
            label="Paid day"
            align="end"
            start={
              <>
                <Field label="Timesheet" required className="w-72 max-w-full">
                  <RefPicker
                    entity="Timesheet"
                    name="timesheet_id"
                    label="Timesheet"
                    filter={APPROVED}
                    allowCreate={false}
                    value={timesheet}
                    onChange={(id) => guard(() => setTimesheet(id || null))}
                  />
                </Field>
                <Field label="Day" required>
                  <TextInput
                    type="date"
                    value={day}
                    onChange={(e) => {
                      const { value } = e.target;
                      guard(() => setDay(value || null));
                    }}
                  />
                </Field>
              </>
            }
          />
        </ErpSection>
        {key && (
          <ErpSection
            title={paid.data?.employeeName || 'Hours paid'}
            landmark
            padded
            description={dayMediumLabel(day)}
          >
            <SectionLoadFailed
              kind={loadFailureKind([paid])}
              what="the hours paid for this day"
              error={paid.error}
              onRetry={paid.reload}
            />
            {paid.data ? (
              <CorrectionForm
                key={`${key}:${paid.data.hours}`}
                timesheet={timesheet}
                day={day}
                paid={paid.data}
                suggested={suggested}
                onDirty={setDirty}
                onSaved={(result) => {
                  setDone(result);
                  invalidateErpResources('entity:PayrollPayItem:');
                  invalidateErpResources('entity:Attendance:');
                }}
              />
            ) : (
              !paid.error && (
                <div role="status" aria-label="Loading the hours paid">
                  <Skeleton className="h-24 w-full" />
                </div>
              )
            )}
          </ErpSection>
        )}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}

function CorrectionForm({
  timesheet,
  day,
  paid,
  suggested,
  onDirty,
  onSaved,
}: {
  readonly timesheet: string;
  readonly day: string;
  readonly paid: PaidDay;
  readonly suggested: string;
  readonly onDirty: (dirty: boolean) => void;
  readonly onSaved: (result: Corrected) => void;
}) {
  const toast = useToast();
  const start = suggested !== '' && num(suggested) !== paid.hours ? String(num(suggested)) : '';
  const [hours, setHours] = useState(start);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const dirty = !saved && (hours !== start || Boolean(reason.trim()));
  useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);
  const typed = hours.trim() === '' ? null : Number(hours);
  const wrongHours =
    typed !== null && (!Number.isFinite(typed) || typed < 0 || typed > 24)
      ? 'Between 0 and 24 hours.'
      : undefined;

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || wrongHours) return;
    if (typed === null || !reason.trim()) {
      setError('Enter the hours really worked, and why they change.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const answer = await callErpFunction<{ readonly kind?: string; readonly amount?: number }>(
        'correctPaidHours',
        {
          timesheet_id: timesheet,
          work_date: day,
          hours: typed,
          reason: reason.trim(),
        },
      );
      setSaved(true);
      toast.push('Correction saved as a draft pay item', 'success');
      onSaved({
        employeeName: paid.employeeName,
        day,
        kind: text(answer.kind),
        amount: num(answer.amount),
        currency: paid.currency,
        hours: typed,
      });
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The correction did not save.');
    } finally {
      setBusy(false);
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
      <Field label="Hours really worked" required error={wrongHours}>
        <TextInput
          placeholder="7.5"
          inputMode="decimal"
          autoComplete="off"
          value={hours}
          required
          onChange={(e) => {
            setHours(e.target.value);
            setSaved(false);
          }}
        />
      </Field>
      <Field label="Why" required hint="Kept on the pay item.">
        <TextInput
          placeholder="Forgot to clock out on Tuesday."
          value={reason}
          maxLength={500}
          required
          onChange={(e) => {
            setReason(e.target.value);
            setSaved(false);
          }}
        />
      </Field>
      <div>
        <Btn type="submit" variant="primary" loading={busy}>
          {busy ? 'Saving…' : 'Save correction'}
        </Btn>
      </div>
    </form>
  );
}
