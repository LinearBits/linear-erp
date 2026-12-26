import { useId, useRef, useState, type FormEvent } from 'react';
import { GlobeIcon, LockIcon } from 'lucide-react';
import { Chip, TextArea, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ChoiceCards, ListHelp } from '../components/AdminControls';
import {
  getIpAllowlist,
  getMfaPolicy,
  saveIpAllowlist,
  saveMfaPolicy,
  type IpAllowlist,
} from '../lib/workspace';
import { MFA_OPTIONS, parseCidrList, type MfaEnforcement } from '../lib/workspaceAdmin';
import { errorText } from '../lib/format';
import {
  SettingForm,
  SettingRow,
  SettingRows,
  SettingsSection,
  SettingsSkeleton,
} from '../components/SettingsSection';

const STRICTNESS: readonly MfaEnforcement[] = ['off', 'admins', 'all'];

/** Who must use two-step sign-in; a change is confirmed before it applies. */
export function MfaSection({ canEdit }: { readonly canEdit: boolean }) {
  const toast = useToast();
  const policyId = useId();
  const policy = useErpResource('access:security:mfa', getMfaPolicy);
  const [pending, setPending] = useState<MfaEnforcement | null>(null);
  const [saving, setSaving] = useState(false);
  const current = policy.data ?? 'off';
  const label = (v: MfaEnforcement) => MFA_OPTIONS.find((o) => o.value === v)?.label ?? v;

  const apply = async () => {
    if (!pending) return;
    setSaving(true);
    try {
      await saveMfaPolicy(pending);
      invalidateErpResources('access:security:mfa');
      toast.push(`Two-step sign-in: ${label(pending)}`, 'success');
      setPending(null);
    } catch (err) {
      toast.push(errorText(err, 'The policy did not save.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <SettingsSection
      title="Two-step sign-in"
      icon={LockIcon}
      description="Who must confirm a code after their password when signing in to the workspace directly. Opening the workspace from LinearBits uses your LinearBits sign-in."
      badge={
        policy.data && (
          <Chip tone={current === 'off' ? 'muted' : 'good'} icon={null}>
            {label(current)}
          </Chip>
        )
      }
      rows={Boolean(policy.data)}
    >
      {policy.error && !policy.data ? (
        <LoadFailed
          bare
          title="The policy could not load"
          error={policy.error}
          onRetry={policy.reload}
        />
      ) : !policy.data ? (
        <SettingsSkeleton />
      ) : (
        <SettingRows>
          <SettingRow label={<span id={policyId}>Who must use two-step sign-in</span>}>
            <ChoiceCards
              labelledBy={policyId}
              options={MFA_OPTIONS}
              value={current}
              disabled={!canEdit || saving}
              onChange={(value) => value !== current && setPending(value)}
            />
          </SettingRow>
        </SettingRows>
      )}
      <ConfirmDialog
        open={pending !== null}
        title="Change two-step sign-in"
        body={`From ${label(current)} to ${pending ? label(pending) : ''}. Members may be asked to set it up the next time they sign in.`}
        confirmLabel="Apply"
        tone={
          pending && STRICTNESS.indexOf(pending) < STRICTNESS.indexOf(current)
            ? 'danger'
            : 'primary'
        }
        busy={saving}
        onClose={() => setPending(null)}
        onConfirm={() => void apply()}
      />
    </SettingsSection>
  );
}

function AllowlistForm({
  tenantId,
  saved,
  canEdit,
}: {
  readonly tenantId: string;
  readonly saved: IpAllowlist;
  readonly canEdit: boolean;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);
  const [base, setBase] = useState(saved);
  const [text, setText] = useState(saved.allowedCidrs.join('\n'));
  const [web, setWeb] = useState(saved.enforceOnWeb);
  const [api, setApi] = useState(saved.enforceOnApi);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const parsed = parseCidrList(text);
  const dirty =
    parsed.valid.join('\n') !== base.allowedCidrs.join('\n') ||
    parsed.invalid.length > 0 ||
    web !== base.enforceOnWeb ||
    api !== base.enforceOnApi;
  useUnsavedChanges(dirty);

  const reject = (message: string) => {
    setError(message);
    window.requestAnimationFrame(() => {
      if (!focusFirstInvalid(formRef.current)) textRef.current?.focus();
    });
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (parsed.invalid.length > 0) {
      reject(`Not an address or range: ${parsed.invalid.join(', ')}`);
      return;
    }
    if ((web || api) && parsed.valid.length === 0) {
      reject('Add at least one address range before enforcing the list.');
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const next = await saveIpAllowlist(tenantId, {
        allowedCidrs: parsed.valid,
        enforceOnWeb: web,
        enforceOnApi: api,
      });
      setBase(next);
      setText(next.allowedCidrs.join('\n'));
      invalidateErpResources('access:security:allowlist');
      toast.push('Address allow-list saved', 'success');
    } catch (err) {
      setError(errorText(err, 'The allow-list did not save.'));
    } finally {
      setSaving(false);
    }
  };

  const cancel = () => {
    setText(base.allowedCidrs.join('\n'));
    setWeb(base.enforceOnWeb);
    setApi(base.enforceOnApi);
    setError(null);
  };

  return (
    <SettingForm
      ref={formRef}
      onSubmit={(e) => void submit(e)}
      error={error}
      dirty={dirty}
      saving={saving}
      saveLabel="Save allow-list"
      canEdit={canEdit}
      onCancel={cancel}
    >
      <SettingRow
        label="Allowed addresses"
        hint={
          <ListHelp unread={parsed.invalid}>
            One address or CIDR range per line, e.g. 203.0.113.0/24. A single address is saved as
            /32.
          </ListHelp>
        }
      >
        {(id) => (
          <TextArea
            id={id}
            ref={textRef}
            rows={4}
            value={text}
            disabled={!canEdit || saving}
            spellCheck={false}
            className="font-mono"
            placeholder={'203.0.113.0/24\n198.51.100.7'}
            onChange={(e) => setText(e.target.value)}
            aria-invalid={parsed.invalid.length > 0}
          />
        )}
      </SettingRow>
      <ErpSwitch
        checked={web}
        onChange={setWeb}
        disabled={!canEdit || saving}
        label="Enforce for people"
        hint="Browser sessions, including the workspace opened from LinearBits. Your current address must be on the list."
      />
      <ErpSwitch
        checked={api}
        onChange={setApi}
        disabled={!canEdit || saving}
        label="Enforce for API keys"
        hint="Requests your own systems make with an API key."
      />
    </SettingForm>
  );
}

/** The network ranges people and API keys may reach the workspace from. */
export function AllowlistSection({
  tenantId,
  canEdit,
}: {
  readonly tenantId: string;
  readonly canEdit: boolean;
}) {
  const list = useErpResource(tenantId ? `access:security:allowlist:${tenantId}` : null, (signal) =>
    getIpAllowlist(tenantId, signal),
  );
  const on =
    list.data &&
    (list.data.enforceOnWeb || list.data.enforceOnApi) &&
    list.data.allowedCidrs.length > 0;
  return (
    <SettingsSection
      title="Address allow-list"
      icon={GlobeIcon}
      description="Only these network addresses can reach the workspace. An empty list, or no enforcement, lets anyone with access in from anywhere."
      badge={
        list.data && (
          <Chip tone={on ? 'good' : 'muted'} icon={null}>
            {on ? 'Enforced' : 'Off'}
          </Chip>
        )
      }
      rows={Boolean(list.data)}
    >
      {list.error && !list.data ? (
        <LoadFailed
          bare
          title="The allow-list could not load"
          error={list.error}
          onRetry={list.reload}
        />
      ) : !list.data ? (
        <SettingsSkeleton />
      ) : (
        <AllowlistForm
          key={`${list.data.allowedCidrs.join(',')}|${list.data.enforceOnWeb}|${list.data.enforceOnApi}`}
          tenantId={tenantId}
          saved={list.data}
          canEdit={canEdit}
        />
      )}
    </SettingsSection>
  );
}
