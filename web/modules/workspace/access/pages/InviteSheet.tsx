import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { UserPlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { createInvitation, isEmailTaken, type CreatedInvitation } from '../api';
import { CopyValue } from '../CopyValue';
import { grantableRoles } from '../roles';
import { useErpAuthMode } from '../authMode';
import { errorText } from '../lib/format';

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export type InviteState =
  | { readonly kind: 'closed' }
  | { readonly kind: 'form' }
  | { readonly kind: 'invited' | 'renewed'; readonly invitation: CreatedInvitation };

/**
 * Invite a person: creates their ERP account (`createUserWithDetails`), or a
 * company invitation when the email already has one.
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
  const roles = useMemo(() => grantableRoles(callerRole), [callerRole]);
  const [email, setEmail] = useState('');
  const [fullName, setFullName] = useState('');
  const [role, setRole] = useState('');
  const [emailError, setEmailError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const fallbackRole = roles.at(-1)?.value ?? '';
  const chosen = roles.some((r) => r.value === role) ? role : fallbackRole;
  const roleHint = roles.find((r) => r.value === chosen)?.hint;
  const dirty =
    state.kind === 'form' &&
    (email.trim() !== '' || fullName.trim() !== '' || chosen !== fallbackRole);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);

  useEffect(() => {
    if (state.kind !== 'form') return;
    setEmail('');
    setFullName('');
    setRole('');
    setEmailError(null);
    setError(null);
  }, [state.kind]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const address = email.trim().toLowerCase();
    if (!EMAIL_RE.test(address)) {
      setEmailError('Enter a valid email address.');
      window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    if (!chosen) return;
    setBusy(true);
    setEmailError(null);
    setError(null);
    try {
      const created = await callErpFunction<{ readonly setup_email_sent?: boolean } | null>(
        'createUserWithDetails',
        {
          email: address,
          full_name: fullName.trim(),
          role: chosen,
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
          const invitation = await createInvitation(companyId, { email: address, role: chosen });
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
  return (
    <Sheet
      open={state.kind !== 'closed'}
      onClose={busy ? () => undefined : close}
      title={
        state.kind === 'renewed'
          ? 'Invitation renewed'
          : invited
            ? 'Invitation created'
            : 'Invite a person'
      }
      subtitle={invited ? invited.email : 'They get the role you choose in this company.'}
      footer={
        invited ? (
          <Btn variant="primary" onClick={onClose}>
            Done
          </Btn>
        ) : (
          <>
            <Btn variant="quiet" disabled={busy} onClick={close}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              form={formId}
              variant="primary"
              disabled={!chosen}
              loading={busy}
              icon={<UserPlusIcon className="size-3.5" />}
            >
              Invite
            </Btn>
          </>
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
          {roles.length === 0 && (
            <ErpFormError>Your role cannot give anyone access in this company.</ErpFormError>
          )}
          <Field
            label="Email"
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
          <Field label="Role" required {...(roleHint ? { hint: roleHint } : {})}>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={chosen}
              required
              onChange={(e) => setRole(e.target.value)}
            >
              {roles.map((r) => (
                <option key={r.value} value={r.value}>
                  {r.label}
                </option>
              ))}
            </select>
          </Field>
        </form>
      )}
      {prompt}
    </Sheet>
  );
}
