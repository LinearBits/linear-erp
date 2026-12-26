import { useId, useRef, useState, type FormEvent } from 'react';
import { StoreIcon } from 'lucide-react';
import { chromeText, cn, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ChoiceCards, ListHelp } from '../components/AdminControls';
import { getPosSecurity, savePosSecurity, type PosSecurity } from '../lib/workspace';
import { PAIRING_OPTIONS, parseCidrList, type PairingMode } from '../lib/workspaceAdmin';
import { errorText } from '../lib/format';
import {
  SettingForm,
  SettingRow,
  SettingsSection,
  SettingsSkeleton,
} from '../components/SettingsSection';

function PosForm({ saved, canEdit }: { readonly saved: PosSecurity; readonly canEdit: boolean }) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const modeId = useId();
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

  const cancel = () => {
    setMode(base.pairingMode);
    setTtl(base.deviceTtlDays ? String(base.deviceTtlDays) : '');
    setText(base.allowedCidrs.join('\n'));
    setFingerprint(base.fingerprintRequired);
    setTtlError(null);
    setError(null);
  };

  return (
    <SettingForm
      ref={formRef}
      onSubmit={(e) => void submit(e)}
      error={error}
      dirty={dirty}
      saving={saving}
      saveLabel="Save till security"
      canEdit={canEdit}
      onCancel={cancel}
    >
      <SettingRow label={<span id={modeId}>How a till is paired</span>}>
        <ChoiceCards
          labelledBy={modeId}
          options={PAIRING_OPTIONS}
          value={mode}
          onChange={setMode}
          disabled={locked}
        />
      </SettingRow>
      <SettingRow
        label="Keep a till paired for (days)"
        hint="Empty or 0 uses the standard period. A till pairs again after this."
        error={ttlError}
      >
        {(id) => (
          <TextInput
            id={id}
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
        )}
      </SettingRow>
      <SettingRow
        label="Till network addresses"
        hint={
          <ListHelp unread={parsed.invalid}>
            Tills pair only from these ranges. Empty allows any.
          </ListHelp>
        }
      >
        {(id) => (
          <TextArea
            id={id}
            rows={3}
            value={text}
            disabled={locked}
            spellCheck={false}
            className="font-mono"
            onChange={(e) => setText(e.target.value)}
            aria-invalid={parsed.invalid.length > 0}
          />
        )}
      </SettingRow>
      <ErpSwitch
        checked={fingerprint}
        onChange={setFingerprint}
        disabled={locked}
        label="Require a device fingerprint"
        hint="A paired till must keep presenting the same device to stay signed in."
      />
      {!canEdit && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          Till security applies to every company; only the workspace owner changes it.
        </p>
      )}
    </SettingForm>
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
      rows={Boolean(pos.data)}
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
