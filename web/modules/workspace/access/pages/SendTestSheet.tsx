import { useId, useRef, useState } from 'react';
import { SendIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { ToneDot } from '@erp/components/ToneDot';
import { webhookEventLabel } from '../lib/webhookEvents';
import { formatDuration } from '../lib/webhookLogs';
import {
  defaultTestEvent,
  readTestResult,
  testEventOptions,
  testResultHeadline,
  type TestSendResult,
} from '../lib/webhookTest';
import { errorText, hostOf } from '../lib/format';
import { DetailList } from '../components/DetailList';

export interface TestableWebhook {
  readonly id: string;
  readonly url: string;
  readonly events?: readonly string[] | null;
  readonly status?: string;
}

/**
 * "Send test event" for one webhook (`sendTestWebhook`): pick an event (its
 * first one by default), post a signed sample now, and read the answer in
 * place. Closed while `hook` is null.
 */
export function SendTestSheet({
  hook,
  onClose,
  onSent,
  onOpenLog,
}: {
  readonly hook: TestableWebhook | null;
  readonly onClose: () => void;
  readonly onSent?: ((result: TestSendResult) => void) | undefined;
  /** Called when "See it in the delivery log" is followed. */
  readonly onOpenLog?: (() => void) | undefined;
}) {
  const formId = useId();
  const [busy, setBusy] = useState(false);
  return (
    <Sheet
      open={hook !== null}
      onClose={busy ? () => undefined : onClose}
      title="Send test event"
      subtitle={hook ? hostOf(hook.url) : undefined}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={onClose}>
            Close
          </Btn>
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            loading={busy}
            icon={<SendIcon className="size-3.5" />}
          >
            Send test event
          </Btn>
        </>
      }
    >
      {hook && (
        <SendTestForm
          key={hook.id}
          formId={formId}
          hook={hook}
          busy={busy}
          onBusy={setBusy}
          onSent={onSent}
          onOpenLog={onOpenLog}
        />
      )}
    </Sheet>
  );
}

function SendTestForm({
  formId,
  hook,
  busy,
  onBusy,
  onSent,
  onOpenLog,
}: {
  readonly formId: string;
  readonly hook: TestableWebhook;
  readonly busy: boolean;
  readonly onBusy: (busy: boolean) => void;
  readonly onSent?: ((result: TestSendResult) => void) | undefined;
  readonly onOpenLog?: (() => void) | undefined;
}) {
  const events = hook.events ?? [];
  const options = testEventOptions(events);
  const groups = [...new Set(options.map((o) => o.group))];
  const [event, setEvent] = useState(() => defaultTestEvent(events));
  const sending = useRef(false);
  const [result, setResult] = useState<TestSendResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const send = async () => {
    if (busy || sending.current || !event) return;
    sending.current = true;
    onBusy(true);
    setError(null);
    try {
      const next = readTestResult(
        await callErpFunction('sendTestWebhook', { webhook_id: hook.id, event }),
      );
      setResult(next);
      invalidateErpResources(`access:webhook-deliveries:${hook.id}`);
      onSent?.(next);
    } catch (err) {
      setResult(null);
      setError(errorText(err, 'Could not send the test. Try again.'));
    } finally {
      sending.current = false;
      onBusy(false);
    }
  };

  const renderOption = (o: (typeof options)[number]) => (
    <option key={o.value} value={o.value}>
      {o.label}
    </option>
  );

  return (
    <ErpStack className={chromeText.sm}>
      <form
        id={formId}
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
        className="flex flex-col gap-3"
      >
        <p className="text-ink2">
          Posts a sample event to <span className="font-mono break-all text-ink">{hook.url}</span>{' '}
          now, signed with this webhook’s secret like a real delivery. It shows in the delivery log
          as a test, is not retried, and does not count as a failure.
        </p>
        {hook.status && hook.status !== 'active' && (
          <p className="text-ink2">
            This webhook is paused. The test still goes out; events do not until you resume it.
          </p>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Event" hint="The receiver gets this event’s headers with a made-up record.">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={event}
            disabled={busy}
            onChange={(e) => setEvent(e.target.value)}
          >
            {groups.length > 1 || groups[0]
              ? groups.map((group) => (
                  <optgroup key={group} label={group}>
                    {options.filter((o) => o.group === group).map(renderOption)}
                  </optgroup>
                ))
              : options.map(renderOption)}
          </select>
        </Field>
      </form>
      {result && <TestResultPanel webhookId={hook.id} result={result} onOpenLog={onOpenLog} />}
    </ErpStack>
  );
}

/** What the endpoint did with a test: its answer, timing and the start of its reply, or why there was none. */
export function TestResultPanel({
  webhookId,
  result,
  onOpenLog,
}: {
  readonly webhookId: string;
  readonly result: TestSendResult;
  readonly onOpenLog?: (() => void) | undefined;
}) {
  const headline = testResultHeadline(result);
  return (
    <section
      aria-label="Test result"
      className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]"
    >
      <p role="status" className="flex items-center gap-2 font-semibold text-ink">
        <ToneDot tone={headline.tone} />
        {headline.title}
      </p>
      <DetailList
        items={[
          { label: 'Event', value: webhookEventLabel(result.event) },
          {
            label: 'Answer',
            value: result.statusCode > 0 ? `HTTP ${result.statusCode}` : 'No response',
          },
          { label: 'Took', value: formatDuration(result.durationMs) },
        ]}
      />
      {!result.success && result.error && <ErpFormError quiet>{result.error}</ErpFormError>}
      {result.responseBody && (
        <div className="flex flex-col gap-1">
          <p className="font-medium text-ink2">
            {result.responseTruncated ? 'Start of the reply' : 'Reply'}
          </p>
          <pre className="max-h-48 overflow-auto rounded-[var(--radius)] border border-edge bg-panel p-2 font-mono text-xs break-all whitespace-pre-wrap text-ink">
            {result.responseBody}
          </pre>
        </div>
      )}
      {result.logId && (
        <ButtonLink
          size="xs"
          variant="quiet"
          className="self-start"
          to={`${erpModulePath('access', `webhooks/${encodeURIComponent(webhookId)}`)}?outcome=test&delivery=${encodeURIComponent(result.logId)}`}
          onClick={onOpenLog}
        >
          See it in the delivery log
        </ButtonLink>
      )}
    </section>
  );
}
