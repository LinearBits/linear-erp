import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { UserPlusIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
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

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export type InviteState =
  | { readonly kind: 'closed' }
  | { readonly kind: 'form' }
  | { readonly kind: 'invited' | 'renewed'; readonly invitation: CreatedInvitation };

/**
 * Invite a person with every role they need: creates their ERP account
 * (`createUserWithDetails`), or a company invitation when the email already
 * has one.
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
  const [picked, setPicked] = useState<readonly string[]>([]);
  const [branches, setBranches] = useState<readonly string[]>([]);
  const [rolesError, setRolesError] = useState<string | null>(null);
  const [emailError, setEmailError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const dirty =
    state.kind === 'form' &&
    (email.trim() !== '' ||
      fullName.trim() !== '' ||
      picked.length > 0 ||
      !sameList(branches, ownBranches));
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);
  const tabIds = useMemo(() => ['person', 'access'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: state.kind });

  useEffect(() => {
    if (state.kind !== 'form') return;
    setEmail('');
    setFullName('');
    setPicked([]);
    setBranches(ownBranches);
    setRolesError(null);
    setEmailError(null);
    setError(null);
  }, [state.kind, ownBranches]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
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
    setBusy(true);
    setRolesError(null);
    setEmailError(null);
    setError(null);
    try {
      const created = await callErpFunction<{ readonly setup_email_sent?: boolean } | null>(
        'createUserWithDetails',
        {
          email: address,
          full_name: fullName.trim(),
          roles,
          company_id: companyId,
        },
      );
      invalidateErpResources('access:people');
      if (linearbits) {
        toast.push(
          `${address} is in. They open this workspace from their LinearBits account.`,
          'success',
        );
      } else if (created?.setup_email_sent === false) {
        // No mail provider (or no workspace address): nobody was emailed.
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

  const pickedChoices = picked.flatMap((key) => choices.find(key) ?? []);
  const invited = state.kind === 'invited' || state.kind === 'renewed' ? state.invitation : null;
  const emailValid = EMAIL_RE.test(email.trim().toLowerCase());
  const requiredDone = (emailValid ? 1 : 0) + (picked.length > 0 ? 1 : 0);
  const stepTabItems: readonly DialogStepTabItem<'person' | 'access'>[] = [
    {
      id: 'person',
      label: 'Person',
      description: emailError ? '1 error' : emailValid ? email.trim() : 'Required',
      status: emailError ? 'error' : emailValid ? 'complete' : 'pending',
    },
    {
      id: 'access',
      label: 'Roles & Branches',
      description: rolesError
        ? '1 error'
        : picked.length > 0
          ? `${picked.length} ${picked.length === 1 ? 'role' : 'roles'}`
          : 'Select roles',
      status: rolesError ? 'error' : picked.length > 0 ? 'complete' : 'pending',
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
            : 'Invite a person'
      }
      subtitle={invited ? invited.email : 'They get the roles you tick, in this company.'}
      scrollResetKey={!invited ? tabs.activeTab : undefined}
      tabs={
        !invited ? (
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Invite sections"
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
            nextStepLabel={tabs.nextTabId === 'access' ? 'Roles & Branches' : undefined}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={close}
            formId={formId}
            submitLabel="Invite"
            submitIcon={<UserPlusIcon className="size-3.5" />}
            submitDisabled={choices.builtIn.length === 0}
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
                    ? 'The address they sign in to LinearBits with. The workspace appears in their account.'
                    : 'They get an email at this address to set up their sign-in.'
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
              <Field label="Name">
                <TextInput
                  value={fullName}
                  autoComplete="off"
                  onChange={(e) => setFullName(e.target.value)}
                />
              </Field>
            </div>
          ) : (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'access')}>
              <RoleChecklist choices={choices} picked={picked} onChange={setPicked} />
              {rolesError && (
                <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
                  {rolesError}
                </p>
              )}
              <PairWarning
                who="They"
                question={pickedChoices.length > 0 ? { roles: pickedChoices.map(roleGrant) } : null}
              />
              <BranchesField
                legend="Branches these roles cover"
                picked={branches}
                needed={picked.some((key) => choices.find(key)?.needsBranches)}
                onChange={setBranches}
              />
            </div>
          )}
        </form>
      )}
      {prompt}
    </Sheet>
  );
}
