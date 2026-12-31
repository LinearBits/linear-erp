import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpGrid, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { SelectOrCustomInput } from '@erp/components/SelectOrCustomInput';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  draftProblem,
  FREQUENCIES,
  MAX_RECIPIENTS,
  MONTH_DAYS,
  periodOptions,
  saveBody,
  WEEKDAYS,
  whenLabel,
  withReport,
  zoneOptions,
  type DraftField,
  type Frequency,
  type ScheduleDraft,
  type SchedulesPageData,
} from '../lib/schedules';

const SELECT = cn(INPUT_CLS, 'erp-select');

/**
 * Adds an email schedule or changes one. The draft carries the id the
 * schedule gets, so a form sent twice adds one schedule.
 */
export function ScheduleSheet({
  start,
  page,
  onClose,
  onSaved,
  onKeep,
}: {
  readonly start: ScheduleDraft;
  readonly page: SchedulesPageData;
  readonly onClose: () => void;
  readonly onSaved: () => void;
  /** Keeps what is filled in as a template, without the addresses. */
  readonly onKeep: (draft: ScheduleDraft) => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLElement>(null);
  const [draft, setDraft] = useState(start);
  const [invalid, setInvalid] = useState<ReturnType<typeof draftProblem>>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const report = page.reports.find((r) => r.id === draft.report);
  const periods = periodOptions(report?.days);
  const { guard, prompt } = useUnsavedChanges(JSON.stringify(draft) !== JSON.stringify(start), {
    body: 'The schedule has not been saved.',
  });

  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);

  const edit = (patch: Partial<ScheduleDraft>) => {
    setDraft((now) => ({ ...now, ...patch }));
    setInvalid(null);
    setError(null);
  };
  const problemOf = (field: DraftField) => (invalid?.field === field ? invalid.error : undefined);
  const close = () => guard(onClose);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    const problem = draftProblem(draft);
    if (problem) {
      setInvalid(problem);
      setFailedTries((n) => n + 1);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('saveReportSchedule', saveBody(draft));
      toast.push(draft.isNew ? 'Schedule added.' : 'Schedule saved.', 'success');
      onSaved();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Could not save the schedule.');
      setSaving(false);
    }
  };

  return (
    <>
      <Sheet
        open
        onClose={saving ? () => undefined : close}
        title={draft.isNew ? 'New email schedule' : 'Change the schedule'}
        subtitle="The report goes out as an email with its tables attached as CSV files."
        footer={
          <>
            <DialogShortcutHint label="to save" className="me-auto" />
            <Btn variant="quiet" disabled={saving} onClick={() => onKeep(draft)}>
              Save as template
            </Btn>
            <Btn variant="quiet" onClick={close} disabled={saving}>
              Cancel
            </Btn>
            <Btn type="submit" form={formId} variant="primary" loading={saving}>
              {draft.isNew ? 'Add schedule' : 'Save'}
            </Btn>
          </>
        }
      >
        <ErpStack as="form" id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
          <Field label="Report" required error={problemOf('report')}>
            <select
              className={SELECT}
              value={draft.report}
              onChange={(e) => {
                const next = e.target.value;
                setDraft((now) => withReport(now, next, page.reports));
                setInvalid(null);
                setError(null);
              }}
            >
              {page.reports.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.title}
                </option>
              ))}
            </select>
          </Field>
          {periods.length > 0 ? (
            <Field label={report?.days === 'as_of' ? 'As it stood at' : 'Days it covers'}>
              <select
                className={SELECT}
                value={draft.period}
                onChange={(e) => edit({ period: e.target.value })}
              >
                {!periods.some((p) => p.value === draft.period) && (
                  <option value={draft.period}>The end of the day before</option>
                )}
                {periods.map((p) => (
                  <option key={p.value} value={p.value}>
                    {p.label}
                  </option>
                ))}
              </select>
            </Field>
          ) : (
            <Field label="Days it covers">
              <TextInput readOnly value="How things stand when it is sent" />
            </Field>
          )}
          <Segments<Frequency>
            label="How often"
            value={draft.frequency}
            onChange={(frequency) => edit({ frequency })}
            options={FREQUENCIES}
          />
          <ErpGrid min="10rem">
            {draft.frequency === 'weekly' && (
              <div className="flex flex-col gap-1 sm:col-span-2">
                <span
                  id="schedule-weekday-label"
                  className={cn(chromeText.xs, 'font-medium text-ink2')}
                >
                  On
                </span>
                <PillChoiceGroup
                  aria-labelledby="schedule-weekday-label"
                  value={String(draft.weekday)}
                  onChange={(value) => edit({ weekday: Number(value) })}
                  showIndicator={false}
                  options={WEEKDAYS.map((d) => ({
                    value: String(d.value),
                    label: d.label.slice(0, 3),
                    description: d.label,
                  }))}
                />
              </div>
            )}
            {draft.frequency === 'monthly' && (
              <Field label="On" hint="A shorter month sends on its last day.">
                <select
                  className={SELECT}
                  value={draft.monthDay}
                  onChange={(e) => edit({ monthDay: Number(e.target.value) })}
                >
                  {MONTH_DAYS.map((d) => (
                    <option key={d.value} value={d.value}>
                      {d.label}
                    </option>
                  ))}
                </select>
              </Field>
            )}
            <Field
              label="At"
              required
              error={problemOf('time')}
              quickFill={
                <QuickFillChips
                  label="Quick send times"
                  activeValue={draft.time}
                  onPick={(value) => edit({ time: value })}
                  options={['07:00', '08:00', '09:00', '18:00'].map((val) => ({
                    label: val,
                    value: val,
                  }))}
                />
              }
            >
              <TextInput
                type="time"
                value={draft.time}
                onChange={(e) => edit({ time: e.target.value })}
              />
            </Field>
            <Field label="Time zone" required error={problemOf('timeZone')}>
              <SelectOrCustomInput
                name="time_zone"
                value={draft.timeZone}
                suggestions={zoneOptions(page.time_zone)}
                required
                placeholder="Africa/Cairo"
                onChange={(timeZone) => edit({ timeZone })}
              />
            </Field>
          </ErpGrid>
          <Field
            label="Send to"
            required
            error={problemOf('recipients')}
            hint={`One email address per line, up to ${MAX_RECIPIENTS}. They see the figures without signing in, so check each address.`}
          >
            <TextArea
              rows={3}
              value={draft.recipients}
              placeholder="owner@example.com"
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => edit({ recipients: e.target.value })}
            />
          </Field>
          <Field label="Name" hint="Optional. It is the subject of the email.">
            <TextInput
              value={draft.name}
              maxLength={80}
              placeholder={report?.title}
              autoComplete="off"
              onChange={(e) => edit({ name: e.target.value })}
            />
          </Field>
          <ErpSwitch
            label="Send it on schedule"
            hint={
              draft.active
                ? `${whenLabel({ frequency: draft.frequency, weekday: draft.weekday, month_day: draft.monthDay, time: draft.time })}, for as long as you may open this report.`
                : 'Paused: it goes only when somebody presses Send now.'
            }
            checked={draft.active}
            onChange={(active) => edit({ active })}
          />
          {error && <ErpFormError>{error}</ErpFormError>}
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
