import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { WEBHOOK_EVENT_GROUPS } from '../lib/webhookEvents';
import { errorText } from '../lib/format';

const DEFAULT_EVENTS: readonly string[] = ['sale.created'];

type Invalid = { readonly field: 'url' | 'events'; readonly message: string } | null;

/**
 * Registers a webhook (`registerWebhook`): its https address, events and
 * optional signing secret. `onDirtyChange` reports a filled-in form, so the
 * sheet around it can ask before it closes.
 */
export function NewWebhookForm({
  formId,
  onBusy,
  onCreated,
  onDirtyChange,
}: {
  readonly formId: string;
  readonly onBusy: (busy: boolean) => void;
  readonly onCreated: () => void;
  readonly onDirtyChange: (dirty: boolean) => void;
}) {
  const formRef = useRef<HTMLFormElement>(null);
  const eventsErrorId = useId();
  const [url, setUrl] = useState('');
  const [events, setEvents] = useState<readonly string[]>(DEFAULT_EVENTS);
  const [secret, setSecret] = useState('');
  const [invalid, setInvalid] = useState<Invalid>(null);
  const [error, setError] = useState<string | null>(null);
  const dirty =
    url.trim() !== '' ||
    secret !== '' ||
    events.length !== DEFAULT_EVENTS.length ||
    events.some((e) => !DEFAULT_EVENTS.includes(e));

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  const reject = (field: NonNullable<Invalid>['field'], message: string) => {
    setInvalid({ field, message });
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const address = url.trim();
    if (!/^https:\/\//i.test(address)) {
      reject('url', 'The address must start with https://.');
      return;
    }
    if (events.length === 0) {
      reject('events', 'Choose at least one event to send.');
      return;
    }
    setInvalid(null);
    setError(null);
    onBusy(true);
    try {
      await callErpFunction('registerWebhook', {
        url: address,
        events,
        ...(secret.trim() ? { secret: secret.trim() } : {}),
      });
      invalidateErpResources('access:webhooks');
      onCreated();
    } catch (err) {
      setError(errorText(err, 'Could not add the webhook.'));
    } finally {
      onBusy(false);
    }
  };

  const eventsInvalid = invalid?.field === 'events';
  return (
    <form
      ref={formRef}
      id={formId}
      noValidate
      onSubmit={(e) => void submit(e)}
      className="flex flex-col gap-4"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field
        label="Address"
        required
        hint="Where each event is posted, as JSON."
        error={invalid?.field === 'url' ? invalid.message : null}
      >
        <TextInput
          type="url"
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          required
          placeholder="https://example.com/hooks/linearbits"
          value={url}
          onChange={(e) => {
            setUrl(e.target.value);
            if (invalid?.field === 'url') setInvalid(null);
          }}
        />
      </Field>
      <Field
        label="Signing secret"
        hint="Each delivery is signed with it so the receiver can check it came from here."
      >
        <TextInput
          type="password"
          autoComplete="new-password"
          value={secret}
          onChange={(e) => setSecret(e.target.value)}
        />
      </Field>
      {WEBHOOK_EVENT_GROUPS.map((group) => (
        <fieldset
          key={group.title}
          className="flex flex-col gap-1.5"
          aria-describedby={eventsInvalid ? eventsErrorId : undefined}
        >
          <legend className={cn(chromeText.sm, 'mb-1 font-medium text-ink2')}>{group.title}</legend>
          {group.events.map((option) => (
            <label
              key={option.value}
              className={cn(chromeText.sm, 'flex items-center gap-2 text-ink')}
            >
              <input
                type="checkbox"
                className="size-4 accent-[var(--accent)]"
                aria-invalid={eventsInvalid || undefined}
                checked={events.includes(option.value)}
                onChange={(e) => {
                  setEvents((prev) =>
                    e.target.checked
                      ? [...prev, option.value]
                      : prev.filter((value) => value !== option.value),
                  );
                  if (eventsInvalid) setInvalid(null);
                }}
              />
              {option.label}
            </label>
          ))}
        </fieldset>
      ))}
      {eventsInvalid && (
        <p id={eventsErrorId} role="alert" className={cn(chromeText.xs, 'font-medium text-bad')}>
          {invalid.message}
        </p>
      )}
    </form>
  );
}
