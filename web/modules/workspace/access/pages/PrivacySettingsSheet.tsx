import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  getPrivacySettings,
  namesRule,
  PRIVACY_KEY,
  savePrivacySettings,
  type PrivacySettings,
} from '../lib/privacy';
import { errorText } from '../lib/format';
import { SettingsSkeleton } from '../components/SettingsSection';

/** The company's rules: what stands where a name was, how long documents keep it, days to answer. */
export function PrivacySettingsSheet({
  canEdit,
  onClose,
}: {
  readonly canEdit: boolean;
  readonly onClose: () => void;
}) {
  const saved = useErpResource(`${PRIVACY_KEY}settings`, getPrivacySettings);
  if (saved.data) return <SettingsForm saved={saved.data} canEdit={canEdit} onClose={onClose} />;
  return (
    <Sheet open onClose={onClose} title="Privacy rules">
      {saved.error ? (
        <LoadFailed
          bare
          title="The rules could not load"
          error={saved.error}
          onRetry={saved.reload}
        />
      ) : (
        <SettingsSkeleton />
      )}
    </Sheet>
  );
}

function SettingsForm({
  saved,
  canEdit,
  onClose,
}: {
  readonly saved: PrivacySettings;
  readonly canEdit: boolean;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [customer, setCustomer] = useState(saved.customer_name);
  const [employee, setEmployee] = useState(saved.employee_name);
  const [years, setYears] = useState(String(saved.keep_names_years));
  const [days, setDays] = useState(String(saved.answer_days));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(
    customer !== saved.customer_name ||
      employee !== saved.employee_name ||
      years !== String(saved.keep_names_years) ||
      days !== String(saved.answer_days),
  );
  const close = () => guard(onClose);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canEdit || busy) return;
    setBusy(true);
    setError(null);
    try {
      await savePrivacySettings({
        customer_name: customer.trim(),
        employee_name: employee.trim(),
        keep_names_years: Number(years),
        answer_days: Number(days),
      });
      toast.push('Privacy rules saved', 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'The rules did not save.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : close}
      title="Privacy rules"
      subtitle="For this company. They count from the next erasure."
      footer={
        canEdit ? (
          <>
            <Btn variant="quiet" disabled={busy} onClick={close}>
              Cancel
            </Btn>
            <Btn type="submit" form={formId} variant="primary" disabled={busy} loading={busy}>
              Save rules
            </Btn>
          </>
        ) : (
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
        )
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)}>
        <fieldset
          disabled={!canEdit || busy}
          className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          <Field label="An erased customer is called" required>
            <TextInput
              required
              maxLength={80}
              value={customer}
              onChange={(e) => setCustomer(e.target.value)}
            />
          </Field>
          <Field label="An erased employee is called" required>
            <TextInput
              required
              maxLength={80}
              value={employee}
              onChange={(e) => setEmployee(e.target.value)}
            />
          </Field>
          <Field
            label="Years invoices and payslips keep the name"
            required
            hint={
              /^\d+$/.test(years)
                ? namesRule(Number(years), customer.trim() || saved.customer_name)
                : 'From 0 to 30.'
            }
          >
            <TextInput
              type="number"
              inputMode="numeric"
              required
              min={0}
              max={30}
              step={1}
              value={years}
              onChange={(e) => setYears(e.target.value)}
            />
          </Field>
          <Field
            label="Days to answer a request"
            required
            hint="Many countries give a business about a month."
          >
            <TextInput
              type="number"
              inputMode="numeric"
              required
              min={1}
              max={365}
              step={1}
              value={days}
              onChange={(e) => setDays(e.target.value)}
            />
          </Field>
        </fieldset>
      </form>
      {prompt}
    </Sheet>
  );
}
