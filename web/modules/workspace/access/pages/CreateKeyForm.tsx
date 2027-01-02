import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { chromeText, cn, dialogTabPanelProps, Field, TextInput } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { formatCount } from '@erp/kit/format';
import { createApiKey, loadKeyScopes } from '../lib/api';
import { API_KEY_SETS, areaScopes, type KeyAreaChoice } from '../lib/apiKeyAreas';
import { errorText } from '../lib/format';
import { KeyAreas } from '../components/KeyAreas';

const DEFAULT_SCOPES: readonly string[] = ['read:sales'];

type Invalid = {
  readonly field: 'name' | 'scopes' | 'expires' | 'limit';
  readonly message: string;
} | null;

export type CreateKeyTab = 'details' | 'permissions';

export interface CreateKeyTabSummary {
  readonly detailsReady: boolean;
  readonly detailsErr: boolean;
  readonly scopeCount: number;
  readonly scopesErr: boolean;
}

/**
 * Creates an API key (`createApiKey`): its name, what it may do, and optionally
 * its last day and a budget of requests. `onDirtyChange` reports a filled-in form, so the sheet
 * around it can ask before it closes.
 */
export function CreateKeyForm({
  formId,
  companyId,
  activeTab,
  onJumpTab,
  onSummaryChange,
  onCreated,
  onBusy,
  onDirtyChange,
}: {
  readonly formId: string;
  readonly companyId: string;
  readonly activeTab?: CreateKeyTab | undefined;
  readonly onJumpTab?: ((tab: CreateKeyTab) => void) | undefined;
  readonly onSummaryChange?: ((summary: CreateKeyTabSummary) => void) | undefined;
  readonly onCreated: (name: string, secret: string) => void;
  readonly onBusy: (busy: boolean) => void;
  readonly onDirtyChange: (dirty: boolean) => void;
}) {
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const scopesErrorId = useId();
  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<readonly string[]>(DEFAULT_SCOPES);
  const [areas, setAreas] = useState<KeyAreaChoice>({});
  const [expires, setExpires] = useState('');
  const [limit, setLimit] = useState('');
  const offered = useErpResource(`access:api-key-scopes:${companyId}`, (signal) =>
    loadKeyScopes(companyId, signal),
  );
  const most = offered.data?.requests_a_minute ?? 0;
  const [invalid, setInvalid] = useState<Invalid>(null);
  const [error, setError] = useState<string | null>(null);
  const dirty =
    name.trim() !== '' ||
    expires !== '' ||
    limit !== '' ||
    Object.keys(areas).length > 0 ||
    scopes.length !== DEFAULT_SCOPES.length ||
    scopes.some((s) => !DEFAULT_SCOPES.includes(s));

  const scopeCount = scopes.length + areaScopes(areas).length;
  const detailsReady = name.trim().length > 0;
  const detailsErr =
    invalid?.field === 'name' || invalid?.field === 'limit' || invalid?.field === 'expires';
  const scopesErr = invalid?.field === 'scopes';

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    onSummaryChange?.({ detailsReady, detailsErr, scopeCount, scopesErr });
  }, [detailsReady, detailsErr, scopeCount, scopesErr, onSummaryChange]);

  const reject = (field: NonNullable<Invalid>['field'], message: string) => {
    setInvalid({ field, message });
    onJumpTab?.(field === 'scopes' ? 'permissions' : 'details');
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting.current) return;
    if (!name.trim()) return reject('name', 'Name the key after what uses it.');
    const all = [...scopes, ...areaScopes(areas)];
    if (all.length === 0) return reject('scopes', 'Choose at least one thing the key may do.');
    const expiresAt = expires ? new Date(`${expires}T23:59:59`) : null;
    if (expiresAt && expiresAt.getTime() <= Date.now())
      return reject('expires', 'The expiry date must be in the future.');
    const perMinute = Number(limit);
    if (limit !== '' && !(Number.isInteger(perMinute) && perMinute > 0))
      return reject('limit', 'Enter a whole number of requests, or leave it empty.');
    if (most > 0 && perMinute > most)
      return reject('limit', `The server allows one key ${formatCount(most)} a minute.`);
    setInvalid(null);
    setError(null);
    submitting.current = true;
    onBusy(true);
    try {
      const created = await createApiKey(companyId, {
        name: name.trim(),
        scopes: all,
        ...(limit === '' ? {} : { perMinute }),
        ...(expiresAt ? { expiresAt: expiresAt.toISOString() } : {}),
      });
      invalidateErpResources('access:api-keys');
      onCreated(created.key.name || name.trim(), created.secret);
    } catch (err) {
      setError(errorText(err, 'Could not create the key.'));
    } finally {
      submitting.current = false;
      onBusy(false);
    }
  };

  const scopesInvalid = invalid?.field === 'scopes';
  const showDetails = !activeTab || activeTab === 'details';
  const showPermissions = !activeTab || activeTab === 'permissions';
  return (
    <form
      ref={formRef}
      id={formId}
      noValidate
      onSubmit={(e) => void submit(e)}
      className="flex flex-col gap-3"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {showDetails && (
        <div
          className="flex flex-col gap-3"
          {...(activeTab ? dialogTabPanelProps(formId, 'details') : {})}
        >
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
          <Field
            label="Requests a minute"
            hint={
              most > 0
                ? `Leave empty for the server’s limit, ${formatCount(most)}.`
                : 'Leave empty for no limit of its own.'
            }
            error={invalid?.field === 'limit' ? invalid.message : null}
          >
            <TextInput
              inputMode="numeric"
              autoComplete="off"
              value={limit}
              onChange={(e) => {
                setLimit(e.target.value.trim());
                if (invalid?.field === 'limit') setInvalid(null);
              }}
            />
          </Field>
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
        </div>
      )}
      {showPermissions && (
        <div
          className="flex flex-col gap-3"
          {...(activeTab ? dialogTabPanelProps(formId, 'permissions') : {})}
        >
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
            {API_KEY_SETS.map((scope) => (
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
              <p
                id={scopesErrorId}
                role="alert"
                className={cn(chromeText.xs, 'font-medium text-bad')}
              >
                {invalid.message}
              </p>
            ) : (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                A key can never do more than you can yourself.
              </p>
            )}
          </fieldset>
          {offered.error ? (
            <p role="status" className={cn(chromeText.xs, 'text-ink3')}>
              Could not load the single kinds of record. The choices above still work.
            </p>
          ) : (
            <KeyAreas
              areas={offered.data?.areas ?? []}
              choice={areas}
              onChange={(next) => {
                setAreas(next);
                if (scopesInvalid) setInvalid(null);
              }}
            />
          )}
        </div>
      )}
    </form>
  );
}
