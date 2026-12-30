import { useState, type FormEvent } from 'react';
import { SaveIcon, SlidersHorizontalIcon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ModuleAutomationPanel } from '@erp/components/ModuleAutomationPanel';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import { NumberBox } from '@erp/components/NumberBox';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { errorText } from '../lib/errors';
import { changedSettings, needsPayAnchor } from '../lib/hrSettings';
import {
  CommissionPaySettings,
  type CommissionPayValues,
} from '../components/CommissionPaySettings';
import { LeavingSettings, type LeavingValues } from '../components/LeavingSettings';
import { TimePaySettings, type TimePayValues } from '../components/TimePaySettings';
import { WeekendDaysField } from '../components/WeekendDaysField';

interface HRSettings extends LeavingValues, TimePayValues, CommissionPayValues {
  readonly weekend_days?: readonly string[];
  readonly pay_frequency?: string;
  readonly pay_period_anchor?: string;
  readonly employee_number_auto?: boolean;
  readonly employee_number_prefix?: string;
  readonly employee_number_digits?: number;
  readonly next_employee_number?: string;
  readonly leave_manager_hours?: number;
  readonly workday_start?: string;
  readonly late_grace_minutes?: number;
  readonly pay_day?: number;
  readonly unpaid_leave_day_basis?: string;
  readonly standard_daily_hours?: number;
  readonly hourly_holiday_pay?: string;
  readonly staff_loan_requests?: boolean;
}

export default function HrSettingsPage() {
  const toast = useToast();
  const can = useErpCan();
  const canEdit = can('employee:configure');
  const settings = useErpResource('fn:getHRSettings:', (signal) =>
    callErpFunction<HRSettings>('getHRSettings', {}, signal),
  );
  const [draft, setDraft] = useState<Partial<HRSettings> | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const cur: HRSettings = { ...(settings.data ?? {}), ...(draft ?? {}) };
  const changes = Object.keys(changedSettings(settings.data ?? {}, draft)) as (keyof HRSettings)[];
  const dirty = changes.length > 0;
  const cannotSave =
    !canEdit || !dirty || saving || settings.loading || Boolean(settings.lastError);
  const { prompt } = useUnsavedChanges(dirty);
  const weekends = cur.weekend_days ?? ['friday', 'saturday'];
  const autoNumber = cur.employee_number_auto ?? true;

  const set = <K extends keyof HRSettings>(key: K, value: HRSettings[K]) =>
    setDraft((prev) => ({ ...(prev ?? {}), [key]: value }));

  const toggleWeekend = (day: string) =>
    set(
      'weekend_days',
      weekends.includes(day) ? weekends.filter((d) => d !== day) : [...weekends, day],
    );

  const payAnchorShown = needsPayAnchor(cur.pay_frequency);

  const handleSave = async (event: FormEvent) => {
    event.preventDefault();
    if (cannotSave) return;
    setSaving(true);
    setError(null);
    try {
      // Only what changed: the server keeps every setting a save leaves out.
      await callErpFunction('updateHRSettings', changedSettings(settings.data ?? {}, draft));
      toast.push('HR and payroll settings saved.', 'success');
      setDraft(null);
      settings.reload();
    } catch (err) {
      setError(errorText(err, 'Could not save HR settings.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpPage
      size="small"
      icon={SlidersHorizontalIcon}
      eyebrow="HR"
      title="HR & payroll settings"
      description="Configure work week, attendance grace period, automatic employee numbering, and payroll schedule."
      actions={
        <RefreshButton
          loading={settings.loading}
          onClick={settings.reload}
          updatedAt={settings.updatedAt}
        />
      }
    >
      {settings.error && !settings.data ? (
        <LoadFailed
          title="Could not load HR settings."
          error={settings.error}
          onRetry={settings.reload}
        />
      ) : !settings.data ? (
        <Skeleton className="h-72 w-full max-w-3xl" />
      ) : (
        <ErpStack as="form" onSubmit={(e) => void handleSave(e)} className="max-w-3xl">
          {settings.data && settings.lastError && (
            <RefreshFailed
              quiet
              what="the saved HR settings"
              error={settings.lastError}
              onRetry={settings.reload}
            />
          )}
          {dirty && canEdit && (
            <ErpSection title="Unsaved settings" count={changes.length} padded>
              <ul className="grid gap-1">
                {changes.map((key) => (
                  <li key={key} className="flex items-center justify-between">
                    <span>{key.replaceAll('_', ' ')}</span>
                    <Btn
                      type="button"
                      size="sm"
                      variant="quiet"
                      disabled={saving}
                      aria-label={`Undo ${key.replaceAll('_', ' ')}`}
                      onClick={() =>
                        setDraft((previous) => {
                          const next = { ...previous };
                          delete next[key];
                          return next;
                        })
                      }
                    >
                      Undo
                    </Btn>
                  </li>
                ))}
              </ul>
              <Btn
                type="button"
                size="sm"
                variant="quiet"
                disabled={saving}
                onClick={() => setDraft(null)}
              >
                Discard all changes
              </Btn>
            </ErpSection>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          <ErpSection
            title="Work week & attendance"
            description="Which days are off, when the day starts, and how fast leave is decided."
            padded
            stack
          >
            <WeekendDaysField value={weekends} disabled={!canEdit} onToggle={toggleWeekend} />
            <ErpGrid min="12rem">
              <Field label="Workday starts" hint="Blank: no clock-in is marked late.">
                <TextInput
                  type="time"
                  disabled={!canEdit}
                  value={cur.workday_start ?? ''}
                  onChange={(e) => set('workday_start', e.target.value)}
                />
              </Field>
              <Field
                label="Late grace (min)"
                hint="Minutes after the workday starts before a clock-in counts as late."
              >
                <TextInput
                  type="number"
                  min="0"
                  disabled={!canEdit}
                  value={String(cur.late_grace_minutes ?? 0)}
                  onChange={(e) => set('late_grace_minutes', Number(e.target.value))}
                />
              </Field>
              <Field
                label="Time to answer a leave request (hours)"
                hint="After this, administrators can answer the request too."
              >
                <TextInput
                  type="number"
                  min="1"
                  disabled={!canEdit}
                  value={String(cur.leave_manager_hours ?? 48)}
                  onChange={(e) => set('leave_manager_hours', Number(e.target.value))}
                />
              </Field>
            </ErpGrid>
          </ErpSection>

          <ErpSection
            title="Employee codes"
            description="How new employees are numbered."
            padded
            stack
          >
            <ErpSwitch
              label="Number new employees automatically"
              hint="A new employee without a code takes the next number."
              checked={autoNumber}
              disabled={!canEdit}
              onChange={(next) => set('employee_number_auto', next)}
            />
            <ErpGrid min="12rem">
              <Field label="Employee code prefix">
                <TextInput
                  disabled={!canEdit}
                  value={cur.employee_number_prefix ?? 'EMP-'}
                  onChange={(e) => set('employee_number_prefix', e.target.value)}
                />
              </Field>
              <Field label="Code digits">
                <TextInput
                  type="number"
                  min="1"
                  max="10"
                  disabled={!canEdit}
                  value={String(cur.employee_number_digits ?? 4)}
                  onChange={(e) => set('employee_number_digits', Number(e.target.value))}
                />
              </Field>
              <Field label="Next employee code">
                <TextInput disabled value={cur.next_employee_number ?? 'Auto'} />
              </Field>
            </ErpGrid>
          </ErpSection>

          <ErpSection
            title="Payroll"
            description="When staff are paid, and how days off change their pay."
            padded
          >
            <ErpGrid min="12rem">
              <Field label="Pay frequency">
                <select
                  className={INPUT_CLS}
                  disabled={!canEdit}
                  value={cur.pay_frequency ?? 'monthly'}
                  onChange={(e) => set('pay_frequency', e.target.value)}
                >
                  <option value="monthly">Monthly</option>
                  <option value="semi_monthly">Twice a month (1st–15th, 16th–end)</option>
                  <option value="biweekly">Every two weeks</option>
                  <option value="weekly">Weekly</option>
                </select>
              </Field>
              {payAnchorShown && (
                <Field
                  label="A pay period starts on"
                  required
                  hint="Any date a period starts; the others follow every one or two weeks."
                >
                  <TextInput
                    type="date"
                    required
                    disabled={!canEdit}
                    value={cur.pay_period_anchor ?? ''}
                    onChange={(e) => set('pay_period_anchor', e.target.value)}
                  />
                </Field>
              )}
              <Field
                label="Pay day of month"
                hint="0 pays on the last day of the period; 1–31 on that day of the month."
              >
                <TextInput
                  type="number"
                  min="0"
                  max="31"
                  disabled={!canEdit}
                  value={String(cur.pay_day ?? 0)}
                  onChange={(e) => set('pay_day', Number(e.target.value))}
                />
              </Field>
              <Field label="Unpaid leave deduction basis">
                <select
                  className={INPUT_CLS}
                  disabled={!canEdit}
                  value={cur.unpaid_leave_day_basis ?? 'working_days'}
                  onChange={(e) => set('unpaid_leave_day_basis', e.target.value)}
                >
                  <option value="working_days">Salary ÷ working days in the period</option>
                  <option value="calendar_30">Monthly salary ÷ 30</option>
                </select>
              </Field>
              <Field
                label="Hours in a working day"
                hint="What a day of approved paid leave pays hourly staff, less the hours their timesheet has for that day."
              >
                <NumberBox
                  min="1"
                  max="24"
                  step="0.25"
                  disabled={!canEdit}
                  value={cur.standard_daily_hours ?? 8}
                  onValue={(next) => set('standard_daily_hours', next)}
                />
              </Field>
              <Field
                label="Public holidays for hourly staff"
                hint="Holidays that fall on a day off of the week are not paid."
              >
                <select
                  className={INPUT_CLS}
                  disabled={!canEdit}
                  value={cur.hourly_holiday_pay ?? 'off'}
                  onChange={(e) => set('hourly_holiday_pay', e.target.value)}
                >
                  <option value="off">Not paid</option>
                  <option value="when_not_worked">Paid, less the hours worked that day</option>
                  <option value="always">Paid in full, on top of hours worked</option>
                </select>
              </Field>
              <Field
                label="Salary advances and loans"
                hint="Lets staff ask for one from their Me page. Someone who approves payroll still decides."
              >
                <select
                  className={INPUT_CLS}
                  disabled={!canEdit}
                  value={cur.staff_loan_requests ? 'on' : 'off'}
                  onChange={(e) => set('staff_loan_requests', e.target.value === 'on')}
                >
                  <option value="off">Written by payroll only</option>
                  <option value="on">Staff can ask for one</option>
                </select>
              </Field>
            </ErpGrid>
          </ErpSection>

          <TimePaySettings value={cur} disabled={!canEdit} onChange={set} />

          <CommissionPaySettings value={cur} disabled={!canEdit} onChange={set} />

          <LeavingSettings value={cur} disabled={!canEdit} onChange={set} />

          {canEdit && (
            <div className="flex justify-end">
              <Btn
                type="submit"
                variant="primary"
                disabled={cannotSave}
                loading={saving}
                icon={<SaveIcon className="size-3.5" />}
              >
                Save HR settings
              </Btn>
            </div>
          )}
        </ErpStack>
      )}
      <ModuleAutomationPanel
        moduleId="hr"
        className="mt-[var(--erp-section-gap,0.75rem)] max-w-3xl"
      />
      {prompt}
    </ErpPage>
  );
}
