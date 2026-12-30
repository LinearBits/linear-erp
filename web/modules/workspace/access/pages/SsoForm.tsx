import { useId, useRef, useState, type FormEvent } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CopyValue } from '../components/CopyValue';
import { removeSsoConfig, updateSsoConfig, type SsoConfig, type SsoPatch } from '../lib/workspace';
import { parseDomains } from '../lib/workspaceAdmin';
import { errorText } from '../lib/format';
import { SettingForm, SettingRow } from '../components/SettingsSection';

function validIssuer(value: string) {
  if (!/^https:\/\//i.test(value) || /[\s\\?#]/.test(value)) return false;
  try {
    const url = new URL(value);
    return Boolean(url.hostname && !url.username && !url.password);
  } catch {
    return false;
  }
}

/** Only the fields that changed, so a save never overwrites what the form did not touch. */
function patchOf(
  saved: SsoConfig,
  form: {
    enabled: boolean;
    label: string;
    issuer: string;
    clientId: string;
    secret: string;
    domains: readonly string[];
    trust: boolean;
  },
): SsoPatch {
  const patch: { -readonly [K in keyof SsoPatch]: SsoPatch[K] } = {};
  if (form.enabled !== saved.enabled) patch.enabled = form.enabled;
  if (form.label.trim() !== saved.providerLabel) patch.provider_label = form.label.trim();
  if (form.issuer.trim() !== saved.issuer) patch.issuer = form.issuer.trim();
  if (form.clientId.trim() !== saved.clientId) patch.client_id = form.clientId.trim();
  if (form.secret.trim()) patch.client_secret = form.secret.trim();
  if (form.domains.join(',') !== saved.domainAllowlist.join(','))
    patch.domain_allowlist = form.domains;
  if (form.trust !== saved.trustProviderEmail) patch.trust_provider_email = form.trust;
  return patch;
}

type SsoField = 'issuer' | 'clientId' | 'secret' | 'domains';

export function SsoForm({
  saved,
  canEdit,
  blocked,
  refresh,
}: {
  readonly saved: SsoConfig;
  readonly canEdit: boolean;
  readonly blocked: boolean;
  readonly refresh: number;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const [base, setBase] = useState(saved);
  const [lastRead, setLastRead] = useState(saved);
  const [lastRefresh, setLastRefresh] = useState(refresh);
  const [conflict, setConflict] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const writing = useRef(false);
  const [enabled, setEnabled] = useState(saved.enabled);
  const [label, setLabel] = useState(saved.providerLabel);
  const [issuer, setIssuer] = useState(saved.issuer);
  const [clientId, setClientId] = useState(saved.clientId);
  const [secret, setSecret] = useState('');
  const [domainText, setDomainText] = useState(saved.domainAllowlist.join('\n'));
  const [trust, setTrust] = useState(saved.trustProviderEmail);
  const [invalid, setInvalid] = useState<{
    readonly field: SsoField;
    readonly message: string;
  } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [removing, setRemoving] = useState<'ask' | 'busy' | null>(null);
  const redirectHintId = useId();
  const domains = parseDomains(domainText);
  const patch = patchOf(base, {
    enabled,
    label,
    issuer,
    clientId,
    secret,
    domains: domains.valid,
    trust,
  });
  const dirty = Object.keys(patch).length > 0 || domains.invalid.length > 0;
  const off = !canEdit || saving || blocked || conflict || removing !== null || confirming;
  const identityChanged = issuer.trim() !== base.issuer || clientId.trim() !== base.clientId;
  const mustReplace = base.hasClientSecret && identityChanged;
  const hasSecret = base.hasClientSecret && !mustReplace;
  const reset = (next: SsoConfig) => {
    setBase(next);
    setEnabled(next.enabled);
    setLabel(next.providerLabel);
    setIssuer(next.issuer);
    setClientId(next.clientId);
    setSecret('');
    setDomainText(next.domainAllowlist.join('\n'));
    setTrust(next.trustProviderEmail);
    setInvalid(null);
    setError(null);
    setConflict(false);
    setConfirming(false);
    setRemoving(null);
  };
  if (lastRead !== saved || refresh !== lastRefresh) {
    setLastRead(saved);
    setLastRefresh(refresh);
    setSecret('');
    setConfirming(false);
    setRemoving(null);
    if (JSON.stringify(saved) !== JSON.stringify(lastRead)) {
      if (dirty && !saving) setConflict(true);
      else reset(saved);
    }
  }
  useUnsavedChanges(dirty && !saving && canEdit);
  const errorOf = (field: SsoField) => (invalid?.field === field ? invalid.message : null);
  const edited = (field: SsoField) => {
    if (invalid?.field === field) setInvalid(null);
    setError(null);
  };

  const reject = (field: SsoField, message: string) => {
    setInvalid({ field, message });
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (off || !dirty || writing.current) return;
    if (domains.invalid.length > 0) {
      reject('domains', `Not an email domain: ${domains.invalid.join(', ')}`);
      return;
    }
    if (patch.domain_allowlist && patch.domain_allowlist.length === 0) {
      reject(
        'domains',
        'The domain list cannot be emptied here. Keep at least one domain, or remove the configuration.',
      );
      return;
    }
    if (issuer.trim() && !validIssuer(issuer.trim())) {
      reject('issuer', 'The issuer is the identity provider’s https address.');
      return;
    }
    const missing: SsoField | null = !enabled
      ? null
      : !issuer.trim()
        ? 'issuer'
        : !clientId.trim()
          ? 'clientId'
          : !hasSecret && !secret.trim()
            ? 'secret'
            : null;
    if (mustReplace && !secret.trim()) {
      reject('secret', 'Enter a new secret for this issuer and client ID.');
      return;
    }
    if (missing) {
      reject(
        missing,
        'Turning single sign-on on needs the issuer, the client ID and the client secret.',
      );
      return;
    }
    if ((enabled && !base.enabled) || (trust && !base.trustProviderEmail)) {
      setConfirming(true);
      return;
    }
    await save();
  };

  const save = async () => {
    if (!canEdit || blocked || conflict || writing.current || !dirty) return;
    writing.current = true;
    setConfirming(false);
    setSaving(true);
    setInvalid(null);
    setError(null);
    try {
      await updateSsoConfig(patch);
      reset({
        ...base,
        enabled,
        providerLabel: label.trim(),
        issuer: issuer.trim(),
        clientId: clientId.trim(),
        domainAllowlist: domains.valid,
        trustProviderEmail: trust,
        hasClientSecret: base.hasClientSecret || Boolean(secret.trim()),
      });
      invalidateErpResources('access:sso');
      toast.push(enabled ? 'Single sign-on saved' : 'Single sign-on settings saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Single sign-on did not save.'));
    } finally {
      writing.current = false;
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!canEdit || blocked || conflict || writing.current || removing !== 'ask') return;
    writing.current = true;
    setRemoving('busy');
    try {
      reset(await removeSsoConfig());
      invalidateErpResources('access:sso');
      toast.push('Single sign-on removed: everyone signs in with a password', 'success');
      setRemoving(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not remove single sign-on.'), 'error');
      setRemoving('ask');
    } finally {
      writing.current = false;
    }
  };

  const cancel = () => {
    reset(conflict ? saved : base);
  };

  return (
    <>
      <SettingForm
        ref={formRef}
        noValidate
        onSubmit={(e) => void submit(e)}
        error={
          conflict
            ? 'Single sign-on changed elsewhere. Load the latest configuration before saving.'
            : error
        }
        dirty={dirty}
        saving={saving}
        saveLabel="Save"
        canEdit={canEdit && !blocked && !conflict}
        onCancel={cancel}
        actions={
          (base.enabled || base.issuer || base.clientId) && (
            <Btn
              variant="quiet"
              icon={<Trash2Icon className="size-3.5" />}
              disabled={off}
              onClick={() => setRemoving('ask')}
            >
              Remove configuration
            </Btn>
          )
        }
      >
        {conflict && (
          <Btn type="button" variant="quiet" disabled={blocked || saving} onClick={cancel}>
            Load latest configuration
          </Btn>
        )}
        <ErpSwitch
          checked={enabled}
          onChange={setEnabled}
          disabled={off}
          label="Allow sign-in through the identity provider"
          hint="People with an allowed email domain can sign in to the workspace with their company account."
        />
        <SettingRow
          label="Provider name"
          hint="Shown on the sign-in button, e.g. Okta or Microsoft."
        >
          {(id) => (
            <TextInput
              id={id}
              value={label}
              maxLength={80}
              disabled={off}
              onChange={(e) => setLabel(e.target.value)}
            />
          )}
        </SettingRow>
        <SettingRow
          label="Issuer"
          hint="The provider’s https address (its OpenID configuration lives under it)."
          error={errorOf('issuer')}
        >
          {(id) => (
            <TextInput
              id={id}
              type="url"
              inputMode="url"
              autoComplete="off"
              value={issuer}
              disabled={off}
              spellCheck={false}
              placeholder="https://login.example.com"
              onChange={(e) => {
                if (e.target.value.trim() !== issuer.trim()) setSecret('');
                setIssuer(e.target.value);
                edited('issuer');
              }}
            />
          )}
        </SettingRow>
        <SettingRow label="Client ID" error={errorOf('clientId')}>
          {(id) => (
            <TextInput
              id={id}
              value={clientId}
              autoComplete="off"
              disabled={off}
              spellCheck={false}
              onChange={(e) => {
                if (e.target.value.trim() !== clientId.trim()) setSecret('');
                setClientId(e.target.value);
                edited('clientId');
              }}
            />
          )}
        </SettingRow>
        <SettingRow
          label="Client secret"
          hint={
            mustReplace
              ? 'Changing the issuer or client ID requires a new secret.'
              : hasSecret
                ? 'A secret is saved. Enter a new one only to replace it.'
                : 'Required before turning sign-on on.'
          }
          error={errorOf('secret')}
        >
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="new-password"
              value={secret}
              disabled={off}
              placeholder={hasSecret ? 'Saved' : ''}
              onChange={(e) => {
                setSecret(e.target.value);
                edited('secret');
              }}
            />
          )}
        </SettingRow>
        <SettingRow
          label="Allowed email domains"
          hint="Use one domain per line or separate domains with commas."
          error={errorOf('domains')}
        >
          {(id) => (
            <TextArea
              id={id}
              rows={3}
              value={domainText}
              disabled={off}
              spellCheck={false}
              placeholder="example.com"
              onChange={(e) => {
                setDomainText(e.target.value);
                edited('domains');
              }}
              aria-invalid={domains.invalid.length > 0 || invalid?.field === 'domains'}
            />
          )}
        </SettingRow>
        <p role="status" className={cn(chromeText.sm, 'px-3 text-ink2')}>
          {domains.valid.length
            ? `Allowed domains: ${domains.valid.join(', ')}`
            : 'No domain restrictions entered.'}
          {domains.invalid.length > 0 && ` Check: ${domains.invalid.join(', ')}`}
        </p>
        <ErpSwitch
          checked={trust}
          onChange={setTrust}
          disabled={off}
          label="Trust the provider’s email address"
          hint="For providers that do not mark emails as verified (Microsoft Entra ID): links existing members by email."
        />
        {saved.signInRedirectUri && (
          <SettingRow
            label="Redirect address"
            hint={
              <span id={redirectHintId}>
                Register this with the identity provider as the sign-in redirect URI.
              </span>
            }
          >
            <CopyValue
              label="Redirect address"
              value={saved.signInRedirectUri}
              describedBy={redirectHintId}
            />
          </SettingRow>
        )}
      </SettingForm>
      <ConfirmDialog
        open={removing !== null && canEdit && !blocked && !conflict}
        title="Remove single sign-on?"
        body="Clears the provider, client details and domains. Everyone signs in with their password from then on."
        confirmLabel="Remove"
        busy={removing === 'busy'}
        onClose={() => setRemoving(null)}
        onConfirm={() => void remove()}
      />
      <ConfirmDialog
        open={confirming && canEdit && !blocked && !conflict}
        title="Save sign-in changes?"
        body={`${enabled ? 'Single sign-on will be enabled.' : 'Single sign-on will stay off.'} ${trust ? 'The provider’s email can link existing members without a verified-email claim.' : ''} ${domains.valid.length ? `Allowed domains: ${domains.valid.join(', ')}.` : 'No domain restrictions are set.'}`}
        confirmLabel="Save changes"
        busy={saving}
        onClose={() => setConfirming(false)}
        onConfirm={() => void save()}
      />
    </>
  );
}
