import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { RepeatIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  focusRing,
  INPUT_CLS,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { text } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  firstRepeatDay,
  RECURRING_FREQUENCIES,
  scheduleProblem,
  scheduleText,
} from '../lib/recurring';

const FORM_ID = 'sales-repeat-invoice-form';

/** The schedule that repeats the invoice, while it has not ended; null when there is none. */
function useSchedule(invoiceId: string) {
  return useErpResource(`entity:RecurringInvoice:of:${invoiceId}`, async (signal) => {
    const { items } = await listEntities('RecurringInvoice', {
      filter: { source_invoice_id: invoiceId },
      sort: '-created_at',
      size: 5,
      signal,
    });
    return items.find((row) => row['status'] !== 'ended') ?? null;
  });
}

/** Makes an invoice repeat on a schedule. Hidden once it does. */
export function RepeatInvoiceButton({ record }: { readonly record: ErpRecord }) {
  const schedule = useSchedule(String(record.id));
  const [open, setOpen] = useState(false);
  if ((schedule.data === undefined && !schedule.error) || (schedule.data && !open)) return null;
  return (
    <>
      <Btn variant="ghost" icon={<RepeatIcon className="size-3.5" />} onClick={() => setOpen(true)}>
        Make recurring
      </Btn>
      {open && <RepeatInvoiceSheet record={record} onClose={() => setOpen(false)} />}
    </>
  );
}

function RepeatInvoiceSheet({
  record,
  onClose,
}: {
  readonly record: ErpRecord;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const today = localIsoDay();
  const [first] = useState(() => firstRepeatDay(record, today));
  const [name, setName] = useState(text(record['customer_name']));
  const [frequency, setFrequency] = useState('monthly');
  const [next, setNext] = useState(first);
  const [end, setEnd] = useState('');
  const [issue, setIssue] = useState(true);
  const [email, setEmail] = useState(false);
  const [wrong, setWrong] = useState<Readonly<Record<string, string>>>({});
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const tabIds = useMemo(() => ['schedule', 'delivery'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: String(record.id) });
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  const { guard, prompt } = useUnsavedChanges(
    next !== first || end !== '' || frequency !== 'monthly' || !issue || email,
    { body: 'The invoice does not repeat yet.' },
  );
  const close = () => {
    if (!saving) guard(onClose);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setError(null);
    const problems = {
      ...(name.trim() ? {} : { name: 'Give it a name.' }),
      ...(!next
        ? { next: 'Choose the date of the first one.' }
        : next < today
          ? { next: 'Choose today or a later day.' }
          : {}),
      ...(end && next && end < next ? { end: 'This is before the first one.' } : {}),
    };
    setWrong(problems);
    if (Object.keys(problems).length > 0) {
      tabs.setActiveTab('schedule');
      setFailedTries((n) => n + 1);
      return;
    }
    setSaving(true);
    try {
      await callErpFunction('makeInvoiceRecurring', {
        invoice_id: record.id,
        name: name.trim(),
        frequency,
        next_date: next,
        ...(end ? { end_date: end } : {}),
        auto_issue: issue,
        auto_email: issue && email,
      });
      toast.push('The invoice now repeats', 'success');
      onClose();
      invalidateErpResources('entity:RecurringInvoice:');
    } catch (err) {
      setError(errorText(err, 'The schedule was not saved.'));
    } finally {
      setSaving(false);
    }
  };
  const check = cn(chromeText.sm, 'flex items-start gap-2 text-ink');
  const scheduleErrCount = Object.keys(wrong).length;
  const scheduleReady = Boolean(name.trim() && next);
  const freqLabel = RECURRING_FREQUENCIES.find((o) => o.value === frequency)?.label ?? frequency;
  const stepTabItems: readonly DialogStepTabItem<'schedule' | 'delivery'>[] = [
    {
      id: 'schedule',
      label: 'Schedule',
      description:
        scheduleErrCount > 0
          ? `${scheduleErrCount} ${scheduleErrCount === 1 ? 'error' : 'errors'}`
          : scheduleReady
            ? freqLabel
            : 'Required',
      status: scheduleErrCount > 0 ? 'error' : scheduleReady ? 'complete' : 'pending',
    },
    {
      id: 'delivery',
      label: 'Delivery',
      description: !issue ? 'Save as drafts' : email ? 'Auto-issue & email' : 'Auto-issue',
      status: 'complete',
    },
  ];

  return (
    <Sheet
      size="lg"
      open
      onClose={close}
      title="Make this invoice recurring"
      subtitle="New invoices with the same customer, lines and terms. This one stays as it is."
      scrollResetKey={tabs.activeTab}
      tabs={
        <DialogStepTabs
          idPrefix={FORM_ID}
            surface="overlay"
          aria-label="Recurring invoice sections"
          items={stepTabItems}
          value={tabs.activeTab}
          onChange={tabs.setActiveTab}
        />
      }
      shortcutHint={null}
      footer={
        <DialogStepFooter
          stepIndex={tabs.stepIndex}
          stepCount={tabs.stepCount}
          nextStepLabel={tabs.nextTabId === 'delivery' ? 'Delivery' : undefined}
          onBack={tabs.goBack}
          onNext={tabs.goNext}
          onCancel={close}
          formId={FORM_ID}
          submitLabel="Make recurring"
          submittingLabel="Saving…"
          submitting={saving}
          allowEarlySubmit
        />
      }
    >
      <form
        ref={formRef}
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        {tabs.activeTab === 'schedule' ? (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'schedule')}>
            <Field label="Name" required error={wrong['name']}>
              <TextInput
                placeholder="Monthly retainer"
                value={name}
                maxLength={120}
                required
                disabled={saving}
                onChange={(e) => setName(e.target.value)}
              />
            </Field>
            <Field label="Repeats">
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={frequency}
                disabled={saving}
                onChange={(e) => setFrequency(e.target.value)}
              >
                {RECURRING_FREQUENCIES.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field
              label="First new invoice"
              required
              hint="Later ones fall on the same day."
              error={wrong['next']}
            >
              <TextInput
                type="date"
                value={next}
                min={today}
                required
                disabled={saving}
                onChange={(e) => setNext(e.target.value)}
              />
            </Field>
            <Field
              label="Last date"
              hint="Leave it blank if it goes on until you end it."
              error={wrong['end']}
            >
              <TextInput
                type="date"
                value={end}
                disabled={saving}
                onChange={(e) => setEnd(e.target.value)}
              />
            </Field>
          </div>
        ) : (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'delivery')}>
            <label className={check}>
              <input
                type="checkbox"
                className="mt-0.5"
                checked={issue}
                disabled={saving}
                onChange={(e) => setIssue(e.target.checked)}
              />
              Issue each invoice by itself. Off, each one waits as a draft.
            </label>
            <label className={cn(check, !issue && 'text-ink3')}>
              <input
                type="checkbox"
                className="mt-0.5"
                checked={issue && email}
                disabled={saving || !issue}
                onChange={(e) => setEmail(e.target.checked)}
              />
              Email each one to the customer, with its PDF
            </label>
          </div>
        )}
      </form>
      {prompt}
    </Sheet>
  );
}

/** The schedule an invoice repeats on, in its details. */
export function RepeatInvoiceState({ id }: { readonly id: string }) {
  const schedule = useSchedule(id);
  if (!schedule.data && !schedule.error) return null;
  const problem = schedule.data ? scheduleProblem(schedule.data) : '';
  return (
    <ErpSection title="Repeats" level={3} flush padded bodyClassName="flex flex-col gap-1.5">
      {schedule.data ? (
        <>
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{scheduleText(schedule.data)}</p>
          {problem && (
            <p className={cn(chromeText.sm, 'm-0 text-warn [overflow-wrap:anywhere]')}>
              The one that is due was not made. {problem}
            </p>
          )}
          <Link
            to={`${erpModulePath('sales', 'recurring')}?record=${encodeURIComponent(String(schedule.data.id))}`}
            className={cn(
              chromeText.sm,
              focusRing,
              'self-start rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            Open the schedule
          </Link>
        </>
      ) : (
        <LoadFailed quiet what="its schedule" error={schedule.error} onRetry={schedule.reload} />
      )}
    </ErpSection>
  );
}
