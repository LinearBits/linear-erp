import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { PasswordStrengthBar } from '@erp/components/PasswordStrengthBar';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/format';

const MIN_LENGTH = 12;
const RULE_HINT = `At least ${MIN_LENGTH} characters, with an uppercase letter, a lowercase letter, a digit and a symbol.`;

/** The server's password rule (validation.PasswordStrength), checked before sending. */
function passwordProblem(value: string): string | null {
  if (value.length < MIN_LENGTH) return `Password must be at least ${MIN_LENGTH} characters.`;
  if (new TextEncoder().encode(value).length > 72) return 'Password must be at most 72 bytes.';
  const has = { upper: false, lower: false, digit: false, symbol: false };
  for (const ch of value) {
    if (ch >= 'A' && ch <= 'Z') has.upper = true;
    else if (ch >= 'a' && ch <= 'z') has.lower = true;
    else if (ch >= '0' && ch <= '9') has.digit = true;
    else has.symbol = true;
  }
  if (!has.upper || !has.lower || !has.digit || !has.symbol) {
    return 'Use an uppercase letter, a lowercase letter, a digit and a symbol.';
  }
  return null;
}

/** Sets a member's workspace password directly (`resetUserPassword`, users:admin). */
export function PasswordResetSheet({
  open,
  userId,
  name,
  onClose,
}: {
  readonly open: boolean;
  readonly userId: string;
  readonly name: string;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const submittingRef = useRef(false);
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [invalid, setInvalid] = useState<{
    readonly field: 'password' | 'confirm';
    readonly message: string;
  } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { guard, prompt } = useUnsavedChanges(open && (password !== '' || confirm !== ''));
  const close = () => guard(onClose);

  useEffect(() => {
    if (!open) return;
    setPassword('');
    setConfirm('');
    setInvalid(null);
    setError(null);
  }, [open]);

  const reject = (field: 'password' | 'confirm', message: string) => {
    setInvalid({ field, message });
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || submittingRef.current) return;
    const problem = passwordProblem(password);
    if (problem) {
      reject('password', problem);
      return;
    }
    if (password !== confirm) {
      reject('confirm', 'Passwords do not match.');
      return;
    }
    setInvalid(null);
    setError(null);
    submittingRef.current = true;
    setBusy(true);
    try {
      await callErpFunction('resetUserPassword', { user_id: userId, new_password: password });
      toast.push(`Password updated for ${name}.`, 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'Could not reset password.'));
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={() => !busy && close()}
      title={`Reset password for ${name}`}
      subtitle="Requires user:admin authority. Existing sessions should be revoked if compromised."
    >
      <form
        ref={formRef}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field
          label="New password"
          required
          hint={RULE_HINT}
          error={invalid?.field === 'password' ? invalid.message : null}
        >
          <TextInput
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value);
              setInvalid(null);
            }}
            required
          />
        </Field>
        <PasswordStrengthBar password={password} minLength={MIN_LENGTH} className="-mt-1" />
        <Field
          label="Confirm new password"
          required
          error={invalid?.field === 'confirm' ? invalid.message : null}
        >
          <TextInput
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => {
              setConfirm(e.target.value);
              setInvalid(null);
            }}
            required
          />
        </Field>
        <div className="flex items-center gap-2 pt-2">
          <Btn type="submit" variant="primary" loading={busy}>
            Set new password
          </Btn>
          <Btn type="button" variant="ghost" disabled={busy} onClick={close}>
            Cancel
          </Btn>
        </div>
      </form>
      {prompt}
    </Sheet>
  );
}
