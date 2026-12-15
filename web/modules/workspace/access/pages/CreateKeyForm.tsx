import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { API_KEY_SCOPES, createApiKey } from '../api';
import { errorText } from '../lib/format';

const DEFAULT_SCOPES: readonly string[] = ['read:sales'];

type Invalid = { readonly field: 'name' | 'scopes' | 'expires'; readonly message: string } | null;

/**
 * Creates an API key (`createApiKey`): its name, what it may do, and an
 * optional last day. `onDirtyChange` reports a filled-in form, so the sheet
 * around it can ask before it closes.
 */
export function CreateKeyForm({
  formId,
  companyId,
  onCreated,
  onBusy,
  onDirtyChange,
}: {
  readonly formId: string;
  readonly companyId: string;
  readonly onCreated: (name: string, secret: string) => void;
  readonly onBusy: (busy: boolean) => void;
  readonly onDirtyChange: (dirty: boolean) => void;
}) {
  const formRef = useRef<HTMLFormElement>(null);
  const scopesErrorId = useId();
  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<readonly string[]>(DEFAULT_SCOPES);
  const [expires, setExpires] = useState('');
  const [invalid, setInvalid] = useState<Invalid>(null);
  const [error, setError] = useState<string | null>(null);
  const dirty =
    name.trim() !== '' ||
    expires !== '' ||
    scopes.length !== DEFAULT_SCOPES.length ||
    scopes.some((s) => !DEFAULT_SCOPES.includes(s));

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  const reject = (field: NonNullable<Invalid>['field'], message: string) => {
    setInvalid({ field, message });
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return reject('name', 'Name the key after what uses it.');
    if (scopes.length === 0) return reject('scopes', 'Choose at least one thing the key may do.');
    const expiresAt = expires ? new Date(`${expires}T23:59:59`) : null;
    if (expiresAt && expiresAt.getTime() <= Date.now())
      return reject('expires', 'The expiry date must be in the future.');
    setInvalid(null);
    setError(null);
    onBusy(true);
    try {
      const created = await createApiKey(companyId, {
        name: name.trim(),
        scopes,
        ...(expiresAt ? { expiresAt: expiresAt.toISOString() } : {}),
      });
      invalidateErpResources('access:api-keys');
      onCreated(created.key.name || name.trim(), created.secret);
    } catch (err) {
      setError(errorText(err, 'Could not create the key.'));
    } finally {
      onBusy(false);
    }
  };

  const scopesInvalid = invalid?.field === 'scopes';
  return (
    <form
      ref={formRef}
      id={formId}
      noValidate
      onSubmit={(e) => void submit(e)}
      className="flex flex-col gap-3"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field
        label="Name"
        required
        hint="Say what uses it, like “Website orders”."
        error={invalid?.field === 'name' ? invalid.message : null}
      >
        <TextInput
          required
          autoComplete="off"
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            if (invalid?.field === 'name') setInvalid(null);
          }}
        />
      </Field>
      <fieldset
        className="flex flex-col gap-1.5"
        aria-describedby={scopesInvalid ? scopesErrorId : undefined}
      >
        <legend className={cn(chromeText.sm, 'mb-1 font-medium text-ink2')}>
          It may
          <span aria-hidden="true" className="ms-0.5 text-bad">
            *
          </span>
        </legend>
        {API_KEY_SCOPES.map((scope) => (
          <label
            key={scope.value}
            className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}
          >
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              aria-invalid={scopesInvalid || undefined}
              checked={scopes.includes(scope.value)}
              onChange={(e) => {
                setScopes((prev) =>
                  e.target.checked
                    ? [...prev, scope.value]
                    : prev.filter((value) => value !== scope.value),
                );
                if (scopesInvalid) setInvalid(null);
              }}
            />
            {scope.label}
          </label>
        ))}
        {scopesInvalid ? (
          <p id={scopesErrorId} role="alert" className={cn(chromeText.xs, 'font-medium text-bad')}>
            {invalid.message}
          </p>
        ) : (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            A key can never do more than you can yourself.
          </p>
        )}
      </fieldset>
      <Field
        label="Expires"
        hint="Leave empty for a key that does not expire."
        error={invalid?.field === 'expires' ? invalid.message : null}
      >
        <TextInput
          type="date"
          value={expires}
          onChange={(e) => {
            setExpires(e.target.value);
            if (invalid?.field === 'expires') setInvalid(null);
          }}
        />
      </Field>
    </form>
  );
}
