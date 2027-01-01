import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  chromeText,
  cn,
  dialogTabPanelProps,
  Field,
  focusRing,
  TextInput,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { countOf } from '@erp/kit/format';
import {
  holdsPreset,
  secretProblem,
  togglePreset,
  WEBHOOK_EVENT_GROUPS,
  WEBHOOK_PRESETS,
  type WebhookPreset,
} from '../lib/webhookEvents';
import { errorText } from '../lib/format';

const DEFAULT_EVENTS: readonly string[] = ['sale.created'];

type Invalid = { readonly field: 'url' | 'secret' | 'events'; readonly message: string } | null;

export type WebhookFormTab = 'endpoint' | 'events';

export interface WebhookFormTabSummary {
  readonly endpointReady: boolean;
  readonly endpointErr: boolean;
  readonly eventsCount: number;
  readonly eventsErr: boolean;
}

/**
 * Registers a webhook (`registerWebhook`): its https address, signing secret
 * and events, with ready sets of events to start from. `onDirtyChange` reports a filled-in form, so the
 * sheet around it can ask before it closes.
 */
export function NewWebhookForm({
  formId,
  activeTab,
  onJumpTab,
  onSummaryChange,
  onBusy,
  onCreated,
  onDirtyChange,
}: {
  readonly formId: string;
  readonly activeTab?: WebhookFormTab | undefined;
  readonly onJumpTab?: ((tab: WebhookFormTab) => void) | undefined;
  readonly onSummaryChange?: ((summary: WebhookFormTabSummary) => void) | undefined;
  readonly onBusy: (busy: boolean) => void;
  readonly onCreated: () => void;
  readonly onDirtyChange: (dirty: boolean) => void;
}) {
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const eventsErrorId = useId();
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [events, setEvents] = useState<readonly string[]>(DEFAULT_EVENTS);
  const [secret, setSecret] = useState('');
  const [example, setExample] = useState('https://example.com/hooks/linearbits');
  const [invalid, setInvalid] = useState<Invalid>(null);
  const [error, setError] = useState<string | null>(null);
  const untouchedEvents =
    events.length === DEFAULT_EVENTS.length && events.every((e) => DEFAULT_EVENTS.includes(e));
  const dirty = name.trim() !== '' || url.trim() !== '' || secret !== '' || !untouchedEvents;

  const endpointReady = url.trim().length > 0 && secret.trim().length >= 16;
  const endpointErr = invalid?.field === 'url' || invalid?.field === 'secret';
  const eventsErr = invalid?.field === 'events';
  const eventsCount = events.length;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    onSummaryChange?.({ endpointReady, endpointErr, eventsCount, eventsErr });
  }, [endpointReady, endpointErr, eventsCount, eventsErr, onSummaryChange]);

  const reject = (field: NonNullable<Invalid>['field'], message: string) => {
    setInvalid({ field, message });
    onJumpTab?.(field === 'events' ? 'events' : 'endpoint');
    window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting.current) return;
    const address = url.trim();
    if (!/^https:\/\//i.test(address)) {
      reject('url', 'The address must start with https://.');
      return;
    }
    const parsed = URL.canParse(address) ? new URL(address) : null;
    if (!parsed || parsed.username || parsed.password || parsed.hash || /[\s\\]/.test(address)) {
      reject('url', 'Enter a valid HTTPS endpoint without credentials or a fragment.');
      return;
    }
    const badSecret = secretProblem(secret.trim());
    if (badSecret) {
      reject('secret', badSecret);
      return;
    }
    if (events.length === 0) {
      reject('events', 'Choose at least one event to send.');
      return;
    }
    setInvalid(null);
    setError(null);
    submitting.current = true;
    onBusy(true);
    try {
      const cleanName = name.trim();
      await callErpFunction('registerWebhook', {
        ...(cleanName ? { name: cleanName } : {}),
        url: address,
        events,
        secret: secret.trim(),
      });
      invalidateErpResources('access:webhooks');
      onCreated();
    } catch (err) {
      setError(errorText(err, 'Could not add the webhook.'));
    } finally {
      submitting.current = false;
      onBusy(false);
    }
  };

  const pickPreset = (preset: WebhookPreset) => {
    if (untouchedEvents || !holdsPreset(events, preset)) setExample(preset.address);
    setEvents(togglePreset(events, preset, untouchedEvents));
    if (invalid?.field === 'events') setInvalid(null);
  };

  const eventsInvalid = invalid?.field === 'events';
  const showEndpoint = !activeTab || activeTab === 'endpoint';
  const showEvents = !activeTab || activeTab === 'events';
  return (
    <form
      ref={formRef}
      id={formId}
      noValidate
      onSubmit={(e) => void submit(e)}
      className="flex flex-col gap-4"
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {showEndpoint && (
        <div
          className="flex flex-col gap-4"
          {...(activeTab ? dialogTabPanelProps(formId, 'endpoint') : {})}
        >
          <Field label="Name" hint="A short label so you recognize this endpoint (optional).">
            <TextInput
              autoComplete="off"
              placeholder="Order notifications"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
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
              placeholder={example}
              value={url}
              onChange={(e) => {
                setUrl(e.target.value);
                if (invalid?.field === 'url') setInvalid(null);
              }}
            />
          </Field>
          <Field
            label="Signing secret"
            required
            hint="At least 16 characters. Give the receiver the same one, so it can check a delivery came from here."
            error={invalid?.field === 'secret' ? invalid.message : null}
          >
            <TextInput
              type="password"
              autoComplete="new-password"
              required
              placeholder="A long random text"
              value={secret}
              onChange={(e) => {
                setSecret(e.target.value);
                if (invalid?.field === 'secret') setInvalid(null);
              }}
            />
          </Field>
        </div>
      )}
      {showEvents && (
        <div
          className="flex flex-col gap-4"
          {...(activeTab ? dialogTabPanelProps(formId, 'events') : {})}
        >
          <fieldset className="flex min-w-0 flex-col gap-1.5">
            <legend className={cn(chromeText.sm, 'mb-1 font-medium text-ink2')}>Start from</legend>
            <div className="grid gap-1.5 sm:grid-cols-2">
              {WEBHOOK_PRESETS.map((preset) => {
                const on = !untouchedEvents && holdsPreset(events, preset);
                return (
                  <button
                    key={preset.id}
                    tabIndex={0}
                    type="button"
                    aria-pressed={on}
                    onClick={() => pickPreset(preset)}
                    className={cn(
                      focusRing,
                      'flex min-h-11 flex-col gap-0.5 rounded-[var(--radius)] border px-2.5 py-1.5 text-start transition-colors motion-reduce:transition-none',
                      on
                        ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                        : 'border-edge bg-panel hover:bg-panel2',
                    )}
                  >
                    <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                      {preset.title}
                    </span>
                    <span className={cn(chromeText.xs, 'text-ink3')}>{preset.hint}</span>
                  </button>
                );
              })}
            </div>
            <p role="status" className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {`${countOf(events.length, 'event')} chosen. Change them below.`}
            </p>
          </fieldset>
          {WEBHOOK_EVENT_GROUPS.map((group) => (
            <fieldset
              key={group.title}
              className="flex flex-col gap-1.5"
              aria-describedby={eventsInvalid ? eventsErrorId : undefined}
            >
              <legend className={cn(chromeText.sm, 'mb-1 font-medium text-ink2')}>
                {group.title}
              </legend>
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
            <p
              id={eventsErrorId}
              role="alert"
              className={cn(chromeText.xs, 'font-medium text-bad')}
            >
              {invalid.message}
            </p>
          )}
        </div>
      )}
    </form>
  );
}
