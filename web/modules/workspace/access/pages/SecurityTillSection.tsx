import { useId, useRef, useState, type FormEvent } from 'react';
import { StoreIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ChoiceCards, SettingSwitch } from '../AdminControls';
import { getPosSecurity, savePosSecurity, type PosSecurity } from '../workspace';
import { PAIRING_OPTIONS, parseCidrList, type PairingMode } from '../workspaceAdmin';
import { errorText } from '../lib/format';
import { SettingsSection, SettingsSkeleton } from '../ui/SettingsSection';

function PosForm({ saved, canEdit }: { readonly saved: PosSecurity; readonly canEdit: boolean }) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const invalidId = useId();
  const [base, setBase] = useState(saved);
  const [mode, setMode] = useState<PairingMode>(saved.pairingMode);
  const [ttl, setTtl] = useState(saved.deviceTtlDays ? String(saved.deviceTtlDays) : '');
  const [text, setText] = useState(saved.allowedCidrs.join('\n'));
  const [fingerprint, setFingerprint] = useState(saved.fingerprintRequired);
  const [ttlError, setTtlError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const parsed = parseCidrList(text);
  const ttlDays = ttl.trim() === '' ? 0 : Number(ttl);
  const locked = saving || !canEdit;
  const dirty =
    canEdit &&
    (mode !== base.pairingMode ||
      ttlDays !== base.deviceTtlDays ||
      parsed.valid.join('\n') !== base.allowedCidrs.join('\n') ||
      parsed.invalid.length > 0 ||
      fingerprint !== base.fingerprintRequired);
  useUnsavedChanges(dirty);

  const focusInvalid = () => window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canEdit) return;
    if (!Number.isInteger(ttlDays) || ttlDays < 0 || ttlDays > 3650) {
      setTtlError('Devices stay paired for 0 to 3650 days (0 uses the standard period).');
      focusInvalid();
      return;
    }
    if (parsed.invalid.length > 0) {
      setError(`Not an address or range: ${parsed.invalid.join(', ')}`);
      focusInvalid();
      return;
    }
    setSaving(true);
    setTtlError(null);
    setError(null);
    try {
      const sent = {
        pairingMode: mode,
        deviceTtlDays: ttlDays,
        allowedCidrs: parsed.valid,
        fingerprintRequired: fingerprint,
      };
      await savePosSecurity(sent);
      setBase({ ...base, ...sent });
      invalidateErpResources('access:security:pos');
      toast.push('Till security saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Till security did not save.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpStack as="form" tight ref={formRef} onSubmit={(e) => void submit(e)}>
      {error && <ErpFormError>{error}</ErpFormError>}
      <ChoiceCards
        legend="How a till is paired"
        options={PAIRING_OPTIONS}
        value={mode}
        onChange={setMode}
        disabled={locked}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <Field
          label="Keep a till paired for (days)"
          hint="Empty or 0 uses the standard period. A till pairs again after this."
          error={ttlError}
        >
          <TextInput
            inputMode="numeric"
            autoComplete="off"
            value={ttl}
            disabled={locked}
            placeholder="Standard"
            onChange={(e) => {
              setTtl(e.target.value.replace(/[^\d]/g, ''));
              setTtlError(null);
            }}
          />
        </Field>
        <Field
          label="Till network addresses"
          hint="Tills pair only from these ranges. Empty allows any."
        >
          <TextArea
            rows={3}
            value={text}
            disabled={locked}
            spellCheck={false}
            className="font-mono"
            onChange={(e) => setText(e.target.value)}
            aria-invalid={parsed.invalid.length > 0}
            aria-describedby={parsed.invalid.length > 0 ? invalidId : undefined}
          />
        </Field>
      </div>
      {parsed.invalid.length > 0 && (
        <p
          id={invalidId}
          className={cn(chromeText.xs, 'text-warn')}
        >{`Not recognised: ${parsed.invalid.join(', ')}`}</p>
      )}
      <SettingSwitch
        checked={fingerprint}
        onChange={setFingerprint}
        disabled={locked}
        label="Require a device fingerprint"
        hint="A paired till must keep presenting the same device to stay signed in."
      />
      {canEdit ? (
        <div className="flex flex-wrap items-center gap-2">
          <Btn type="submit" variant="primary" loading={saving}>
            Save till security
          </Btn>
          {dirty && !saving && (
            <span className={cn(chromeText.xs, 'text-ink3')}>Unsaved changes</span>
          )}
        </div>
      ) : (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          Till security applies to every company; only the workspace owner changes it.
        </p>
      )}
    </ErpStack>
  );
}

/**
 * How tills pair with the workspace and how long they stay trusted. Only the
 * workspace owner may change it (the server refuses anyone else).
 */
export function PosSection({ canEdit }: { readonly canEdit: boolean }) {
  const pos = useErpResource('access:security:pos', getPosSecurity);
  return (
    <SettingsSection
      title="Till security"
      icon={StoreIcon}
      description="How point-of-sale tills are paired to the workspace and how long they stay trusted."
    >
      {pos.error && !pos.data ? (
        <LoadFailed
          bare
          title="Till security could not load"
          error={pos.error}
          onRetry={pos.reload}
        />
      ) : !pos.data ? (
        <SettingsSkeleton />
      ) : (
        <PosForm key={String(pos.data.updatedAt)} saved={pos.data} canEdit={canEdit} />
      )}
    </SettingsSection>
  );
}
