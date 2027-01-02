import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { KeyRoundIcon, RefreshCwIcon, UserPlusIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  DialogTemplateRail,
  dialogTabPanelProps,
  Field,
  FormProgressPill,
  SyntaxClauseChip,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useOwnBranches } from '@erp/hooks/useRoleView';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { createInvitation, isEmailTaken, type CreatedInvitation } from '../lib/api';
import { CopyValue } from '../components/CopyValue';
import { useErpAuthMode } from '../lib/authMode';
import { errorText } from '../lib/format';
import { missingBranches, roleGrant, sameList, useRoleChoices } from '../lib/roleChoices';
import { PairWarning } from '../components/PairWarning';
import { BranchesField, RoleChecklist } from '../components/RoleChecklist';
import {
  generateStrongPassword,
  INVITE_ROLE_PRESETS,
  POS_CAPABLE_ROLE_TYPES,
  toInviteTemplateRailItems,
} from './invitePresets';

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const PIN_RE = /^\d{4,8}$/;

export type InviteState =
  | { readonly kind: 'closed' }
  | { readonly kind: 'form' }
  | { readonly kind: 'invited' | 'renewed'; readonly invitation: CreatedInvitation };

/**
 * Unified person provisioning dialog: creates an Admin, Manager, Employee, or
 * Cashier account (`createUserWithDetails`) with linked HR employee details,
 * optional immediate password + POS till PIN, and side-column role templates.
 */
export function InviteSheet({
  state,
  callerRole,
  companyId,
  canInvite,
  onClose,
  onInvited,
}: {
  readonly state: InviteState;
  readonly callerRole: string | undefined;
  readonly companyId: string;
  readonly canInvite: boolean;
  readonly onClose: () => void;
  readonly onInvited: (invitation: CreatedInvitation) => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const linearbits = useErpAuthMode() === 'linearbits';
  const choices = useRoleChoices(state.kind === 'form', callerRole);
  const ownBranches = useOwnBranches();
  const [email, setEmail] = useState('');
  const [fullName, setFullName] = useState('');
  const [position, setPosition] = useState('');
  const [department, setDepartment] = useState('');
  const [mobile, setMobile] = useState('');
  const [password, setPassword] = useState('');
  const [posPin, setPosPin] = useState('');
  const [activePresetId, setActivePresetId] = useState<string | null>(null);
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [branches, setBranches] = useState<readonly string[]>([]);
  const [rolesError, setRolesError] = useState<string | null>(null);
  const [emailError, setEmailError] = useState<string | null>(null);
  const [pinError, setPinError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const availablePresets = useMemo(
    () => INVITE_ROLE_PRESETS.filter((preset) => Boolean(choices.find(preset.roleKey))),
    [choices],
  );
  const railItems = useMemo(() => toInviteTemplateRailItems(availablePresets), [availablePresets]);

  const dirty =
    state.kind === 'form' &&
    (email.trim() !== '' ||
      fullName.trim() !== '' ||
      position.trim() !== '' ||
      department.trim() !== '' ||
      mobile.trim() !== '' ||
      password !== '' ||
      posPin !== '' ||
      picked.length > 0 ||
      !sameList(branches, ownBranches));
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);
  const tabIds = useMemo(() => ['person', 'access'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: state.kind });

  const ownBranchesRef = useRef(ownBranches);
  ownBranchesRef.current = ownBranches;
  const ownBranchesKey = ownBranches.join(',');
  useEffect(() => {
    if (state.kind !== 'form') return;
    setEmail('');
    setFullName('');
    setPosition('');
    setDepartment('');
    setMobile('');
    setPassword('');
    setPosPin('');
    setActivePresetId(null);
    setPicked([]);
    setBranches(ownBranchesRef.current);
    setRolesError(null);
    setEmailError(null);
    setPinError(null);
    setError(null);
  }, [state.kind, ownBranchesKey]);

  const applyPreset = (presetId: string) => {
    if (busy) return;
    const preset = availablePresets.find((item) => item.id === presetId);
    if (!preset) return;
    setActivePresetId(preset.id);
    setPicked([preset.roleKey]);
    setPosition(preset.position);
    setDepartment(preset.department);
    setRolesError(null);
  };

  const pickedChoices = picked.flatMap((key) => choices.find(key) ?? []);
  const hasPosRole = pickedChoices.some((choice) => POS_CAPABLE_ROLE_TYPES.has(choice.roleType));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const address = email.trim().toLowerCase();
    if (!EMAIL_RE.test(address)) {
      setEmailError('Enter a valid email address.');
      tabs.setActiveTab('person');
      window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    const roles = picked.flatMap((key) => {
      const choice = choices.find(key);
      return choice ? [{ ...roleGrant(choice), warehouse_ids: branches }] : [];
    });
    if (roles.length === 0) {
      setRolesError('Tick at least one role.');
      tabs.setActiveTab('access');
      return;
    }
    const missing = missingBranches(picked.map(choices.find), branches);
    if (missing) {
      setRolesError(missing);
      tabs.setActiveTab('access');
      return;
    }
    const cleanPin = posPin.trim();
    if (cleanPin && !PIN_RE.test(cleanPin)) {
      setPinError('POS PIN must be 4 to 8 digits.');
      tabs.setActiveTab('access');
      return;
    }
    setBusy(true);
    setRolesError(null);
    setEmailError(null);
    setPinError(null);
    setError(null);
    try {
      const activePreset = availablePresets.find((item) => item.id === activePresetId);
      const created = await callErpFunction<{
        readonly setup_email_sent?: boolean;
        readonly pin_set?: boolean;
      } | null>('createUserWithDetails', {
        email: address,
        full_name: fullName.trim(),
        position: position.trim() || undefined,
        department_name: department.trim() || undefined,
        mobile: mobile.trim() || undefined,
        password: !linearbits && password.trim() ? password.trim() : undefined,
        pos_role: activePreset?.posRole !== undefined ? activePreset.posRole : undefined,
        pos_pin: hasPosRole && cleanPin ? cleanPin : undefined,
        roles,
        company_id: companyId,
      });
      invalidateErpResources('access:people');
      invalidateErpResources('entity:Employee');
      if (linearbits) {
        toast.push(
          `${address} is in${created?.pin_set ? ' with a till PIN' : ''}. They open this workspace from their LinearBits account.`,
          'success',
        );
      } else if (password.trim()) {
        toast.push(
          `${address} is ready to sign in${created?.pin_set ? ' (and use the till PIN)' : ''}.`,
          'success',
        );
      } else if (created?.setup_email_sent === false) {
        toast.push(
          `${address} is in, but no setup email could be sent. Set their password from their page and share it with them.`,
          'warn',
        );
      } else {
        toast.push(`${address} is in. They get an email to set up their sign-in.`, 'success');
      }
      onClose();
    } catch (err) {
      if (isEmailTaken(err) && canInvite) {
        try {
          const invitation = await createInvitation(companyId, { email: address, roles });
          invalidateErpResources('access:invitations');
          onInvited(invitation);
        } catch (inviteErr) {
          setError(errorText(inviteErr, 'Could not invite this person.'));
        }
      } else {
        setError(errorText(err, 'Could not add this person.'));
      }
    } finally {
      setBusy(false);
    }
  };

  const invited = state.kind === 'invited' || state.kind === 'renewed' ? state.invitation : null;
  const emailValid = EMAIL_RE.test(email.trim().toLowerCase());
  const requiredDone = (emailValid ? 1 : 0) + (picked.length > 0 ? 1 : 0);
  const stepTabItems: readonly DialogStepTabItem<'person' | 'access'>[] = [
    {
      id: 'person',
      label: 'Person & Employee',
      description: emailError ? '1 error' : emailValid ? email.trim() : 'Required',
      status: emailError ? 'error' : emailValid ? 'complete' : 'pending',
    },
    {
      id: 'access',
      label: 'Roles & Sign-in',
      description:
        rolesError || pinError
          ? '1 error'
          : picked.length > 0
            ? `${picked.length} ${picked.length === 1 ? 'role' : 'roles'}`
            : 'Select roles',
      status: rolesError || pinError ? 'error' : picked.length > 0 ? 'complete' : 'pending',
    },
  ];

  return (
    <Sheet
      size="lg"
      open={state.kind !== 'closed'}
      onClose={busy ? () => undefined : close}
      onSubmitShortcut={
        invited
          ? undefined
          : () => {
              if (!busy && choices.builtIn.length > 0) formRef.current?.requestSubmit();
            }
      }
      title={
        state.kind === 'renewed'
          ? 'Invitation renewed'
          : invited
            ? 'Invitation created'
            : 'Add person & employee'
      }
      subtitle={
        invited
          ? invited.email
          : 'Creates their login, links an HR employee record, and assigns company roles.'
      }
      scrollResetKey={!invited ? tabs.activeTab : undefined}
      defaultSideRailOpen={!invited && railItems.length > 0}
      sideRailCount={!invited ? railItems.length : 0}
      sideRail={
        !invited && railItems.length > 0 ? (
          <DialogTemplateRail
            title="Role templates"
            items={railItems}
            activeId={activePresetId}
            searchPlaceholder="Search Admin, Cashier, Staff…"
            onSelect={(item) => applyPreset(item.id)}
          />
        ) : undefined
      }
      tabs={
        !invited ? (
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Add person sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        ) : undefined
      }
      shortcutHint={!invited ? null : undefined}
      footer={
        invited ? (
          <Btn variant="primary" onClick={onClose}>
            Done
          </Btn>
        ) : (
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={tabs.nextTabId === 'access' ? 'Roles & Sign-in' : undefined}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={close}
            formId={formId}
            submitLabel="Add person"
            submitIcon={<UserPlusIcon className="size-3.5" />}
            submitDisabled={busy || choices.builtIn.length === 0}
            submitting={busy}
            allowEarlySubmit={choices.builtIn.length > 0}
          />
        )
      }
    >
      {invited ? (
        <div className={cn(chromeText.sm, 'flex flex-col gap-3 text-ink2')}>
          <p>
            {state.kind === 'renewed'
              ? 'The earlier link has been replaced.'
              : 'Their invitation is ready.'}{' '}
            {invited.emailQueued ? 'The invitation email was queued.' : 'Share the link with them.'}
          </p>
          <p>
            If they sign in to LinearBits with that email, the invitation waits for them under ERP,
            where they accept it in one click.
          </p>
          {invited.inviteUrl && (
            <>
              <p>Otherwise, send them this link. It works once and only for {invited.email}.</p>
              <CopyValue label="Invite link" value={invited.inviteUrl} />
            </>
          )}
        </div>
      ) : (
        <form
          ref={formRef}
          id={formId}
          noValidate
          onSubmit={(e) => void submit(e)}
          className="flex flex-col gap-3"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          <fieldset disabled={busy} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0">
            <FormProgressPill
              completed={requiredDone}
              total={2}
              nextLabel={
                !emailValid ? 'Valid email' : picked.length === 0 ? 'At least one role' : undefined
              }
            />
            {choices.builtIn.length === 0 && (
              <ErpFormError>Your role cannot give anyone access in this company.</ErpFormError>
            )}
            {tabs.activeTab === 'person' ? (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'person')}>
                <Field
                  label="Email"
                  afterLabel={<SyntaxClauseChip>login</SyntaxClauseChip>}
                  required
                  error={emailError}
                  hint={
                    linearbits
                      ? 'The address they sign in to LinearBits with. Also linked to their HR Employee record.'
                      : 'Used to sign in and automatically linked to their HR Employee record.'
                  }
                >
                  <TextInput
                    type="email"
                    inputMode="email"
                    required
                    autoComplete="off"
                    value={email}
                    onChange={(e) => {
                      setEmail(e.target.value);
                      if (emailError) setEmailError(null);
                    }}
                  />
                </Field>
                <Field label="Full name">
                  <TextInput
                    value={fullName}
                    autoComplete="off"
                    placeholder="e.g. Sara Mahmoud"
                    onChange={(e) => setFullName(e.target.value)}
                  />
                </Field>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <Field label="Job title">
                    <TextInput
                      value={position}
                      autoComplete="off"
                      placeholder="e.g. POS Cashier"
                      onChange={(e) => setPosition(e.target.value)}
                    />
                  </Field>
                  <Field label="Department">
                    <TextInput
                      value={department}
                      autoComplete="off"
                      placeholder="e.g. Sales & POS"
                      onChange={(e) => setDepartment(e.target.value)}
                    />
                  </Field>
                </div>
                <Field label="Mobile">
                  <TextInput
                    type="tel"
                    inputMode="tel"
                    autoComplete="off"
                    placeholder="Optional phone number"
                    value={mobile}
                    onChange={(e) => setMobile(e.target.value)}
                  />
                </Field>
              </div>
            ) : (
              <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'access')}>
                <RoleChecklist
                  choices={choices}
                  picked={picked}
                  onChange={(next) => {
                    setPicked(next);
                    setActivePresetId(null);
                  }}
                />
                {rolesError && (
                  <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
                    {rolesError}
                  </p>
                )}
                <PairWarning
                  who="They"
                  question={
                    pickedChoices.length > 0 ? { roles: pickedChoices.map(roleGrant) } : null
                  }
                />
                {!linearbits && (
                  <Field
                    label="Initial password"
                    afterLabel={
                      <span className="inline-flex items-center gap-1.5">
                        <SyntaxClauseChip tone="accent">optional</SyntaxClauseChip>
                        <Btn
                          type="button"
                          size="xs"
                          variant="quiet"
                          onClick={() => setPassword(generateStrongPassword())}
                          title="Generate strong password"
                        >
                          <RefreshCwIcon className="size-3" aria-hidden="true" />
                          Generate
                        </Btn>
                        {password.trim() ? (
                          <CopyButton value={password.trim()} label="Copy initial password" />
                        ) : null}
                      </span>
                    }
                    hint="Leave blank to email a setup link, or set one now for immediate sign-in."
                  >
                    <TextInput
                      type="text"
                      autoComplete="new-password"
                      placeholder="Leave blank for email setup, or generate"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="font-mono"
                    />
                  </Field>
                )}
                {hasPosRole && (
                  <Field
                    label="POS till PIN"
                    afterLabel={
                      <SyntaxClauseChip tone="good">
                        <KeyRoundIcon className="me-1 inline size-3" aria-hidden="true" />
                        4–8 digits
                      </SyntaxClauseChip>
                    }
                    error={pinError}
                    hint="Optional fast clock-in & cashier switch PIN for paired shop tills."
                  >
                    <TextInput
                      type="password"
                      inputMode="numeric"
                      autoComplete="new-password"
                      maxLength={8}
                      placeholder="e.g. 4829"
                      value={posPin}
                      onChange={(e) => {
                        setPosPin(e.target.value.replace(/\D/g, '').slice(0, 8));
                        if (pinError) setPinError(null);
                      }}
                    />
                  </Field>
                )}
                <BranchesField
                  legend="Branches these roles cover"
                  picked={branches}
                  needed={picked.some((key) => choices.find(key)?.needsBranches)}
                  onChange={setBranches}
                />
              </div>
            )}
          </fieldset>
        </form>
      )}
      {prompt}
    </Sheet>
  );
}
