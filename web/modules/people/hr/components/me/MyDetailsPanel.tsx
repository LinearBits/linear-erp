import { useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../../lib/errors';
import type { MyProfile } from '../../lib/selfService';

/** Self-service contact fields (`updateMyEmployeeProfile`); everything else is HR's. */
export function MyDetailsPanel({ profile }: { readonly profile: MyProfile }) {
  const toast = useToast();
  const [phone, setPhone] = useState(profile.phone);
  const [emergencyName, setEmergencyName] = useState(profile.emergencyName);
  const [emergencyPhone, setEmergencyPhone] = useState(profile.emergencyPhone);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const changed =
    phone !== profile.phone ||
    emergencyName !== profile.emergencyName ||
    emergencyPhone !== profile.emergencyPhone;
  const [saved, setSaved] = useState(false);
  const { prompt } = useUnsavedChanges(changed && !saved);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!changed || saving) return;
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('updateMyEmployeeProfile', {
        phone: phone.trim(),
        emergency_contact_name: emergencyName.trim(),
        emergency_contact_phone: emergencyPhone.trim(),
      });
      setSaved(true);
      invalidateErpResources('hr:my-profile');
      invalidateErpResources('entity:Employee:');
      toast.push('Your details are saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save your details.'));
    } finally {
      setSaving(false);
    }
  };
  return (
    <ErpSection
      title="My contact details"
      description="Your phone and who to call in an emergency."
      padded
    >
      <ErpStack as="form" tight onSubmit={(e) => void save(e)}>
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Phone" dense>
          <TextInput
            type="tel"
            autoComplete="tel"
            value={phone}
            maxLength={32}
            disabled={saving}
            onChange={(e) => {
              setPhone(e.target.value);
              setSaved(false);
            }}
          />
        </Field>
        <ErpGrid min="12rem" fit>
          <Field label="Emergency contact" dense>
            <TextInput
              autoComplete="off"
              value={emergencyName}
              maxLength={200}
              disabled={saving}
              onChange={(e) => {
                setEmergencyName(e.target.value);
                setSaved(false);
              }}
            />
          </Field>
          <Field label="Their phone" dense>
            <TextInput
              type="tel"
              autoComplete="off"
              value={emergencyPhone}
              maxLength={32}
              disabled={saving}
              onChange={(e) => {
                setEmergencyPhone(e.target.value);
                setSaved(false);
              }}
            />
          </Field>
        </ErpGrid>
        <div className="flex flex-wrap items-center gap-2">
          <p className={cn(chromeText.xs, 'flex-1 text-ink3')}>
            HR keeps your job, pay and bank details.
          </p>
          <Btn type="submit" variant="primary" disabled={!changed || saving} loading={saving}>
            Save
          </Btn>
        </div>
      </ErpStack>
      {prompt}
    </ErpSection>
  );
}
