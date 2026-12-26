import { useState } from 'react';
import { RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { JsonFormatter } from '@erp/components/JsonFormatter';
import { ErpStack } from '@erp/components/PageKit';
import { StatusCode } from '@erp/components/StatusCode';
import { ErrorCodeTooltip } from '@erp/components/studio/feedback/ErrorCodeTooltip';
import { TimestampInfo } from '@erp/components/TimestampInfo';
import { ToneDot } from '@erp/components/ToneDot';
import { webhookEventLabel } from '../lib/webhookEvents';
import {
  deliveryOutcome,
  formatDuration,
  readDeliveries,
  statusText,
  type DeliveryRow,
} from '../lib/webhookLogs';
import { errorText, formatDateTime } from '../lib/format';
import { DetailList } from '../components/DetailList';

/** One delivery: its outcome, timing, answer and body, with "Send again" once it gave up. */
export function DeliveryDetail({
  webhookId,
  row,
  onRetried,
}: {
  readonly webhookId: string;
  readonly row: DeliveryRow;
  readonly onRetried: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const full = useErpResource(`access:webhook-log:${row.id}`, async (signal) => {
    const { rows } = readDeliveries(
      await callErpFunction(
        'getWebhookLogs',
        { webhook_id: webhookId, log_id: row.id, page: 1, size: 1 },
        signal,
      ),
    );
    return rows[0] ?? row;
  });
  const shown = full.data ?? row;
  const outcome = deliveryOutcome(shown);

  const retry = async () => {
    setBusy(true);
    try {
      const result = await callErpFunction<{
        readonly success?: boolean;
        readonly message?: string;
      }>('retryDeadLetter', { log_id: row.id });
      invalidateErpResources(`access:webhook-deliveries:${webhookId}`);
      if (result?.success === false) {
        toast.push(result.message || 'It failed again.', 'error');
      } else {
        toast.push('Sent again, and it went through', 'success');
        onRetried();
      }
    } catch (err) {
      toast.push(errorText(err, 'Could not send it again.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpStack className={chromeText.sm}>
      <p className="flex items-center gap-2 text-ink2">
        <ToneDot tone={outcome.tone} />
        {outcome.label}
      </p>
      <DetailList
        items={[
          { label: 'Event', value: webhookEventLabel(shown.event) },
          {
            label: 'Sent',
            value: shown.createdAt ? (
              <TimestampInfo value={shown.createdAt} displayAs="absolute" copyable />
            ) : (
              formatDateTime(shown.createdAt, { seconds: true })
            ),
          },
          {
            label: 'Answer',
            value:
              shown.statusCode >= 400 || shown.statusCode <= 0 ? (
                <ErrorCodeTooltip
                  errorCode={shown.statusCode > 0 ? `HTTP ${shown.statusCode}` : 'TIMEOUT'}
                  service="webhooks"
                  description={
                    shown.error ||
                    (shown.statusCode >= 500
                      ? 'The receiving endpoint returned a server error. Verify uptime and retry delivery.'
                      : shown.statusCode >= 400
                        ? 'The receiving endpoint rejected the request. Check URL, signature secret, and payload schema.'
                        : 'No HTTP response was received before the delivery timed out.')
                  }
                >
                  <StatusCode code={shown.statusCode} fallbackText={statusText(shown)} />
                </ErrorCodeTooltip>
              ) : (
                <StatusCode code={shown.statusCode} fallbackText={statusText(shown)} />
              ),
          },
          { label: 'Took', value: formatDuration(shown.durationMs) },
          {
            label: 'Attempt',
            value: shown.isTest ? 'Test send, not retried' : formatCount(shown.attempt || 1),
          },
          { label: 'Address', value: shown.url, mono: true },
        ]}
      />
      {shown.error && <ErpFormError>{shown.error}</ErpFormError>}
      {shown.deadLetter && (
        <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]">
          <p className="min-w-0 flex-1 text-ink2">
            The ERP stopped trying after its last attempt. Fix the receiving end, then send it
            again.
          </p>
          <Btn
            variant="primary"
            size="sm"
            loading={busy}
            icon={<RotateCcwIcon className="size-3.5" />}
            onClick={() => void retry()}
          >
            Send again
          </Btn>
        </div>
      )}
      <section className="flex flex-col gap-1.5">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>What was sent</h3>
        {full.loading && !full.data ? (
          <Skeleton className="h-32 w-full" ariaLabel="Loading what was sent" />
        ) : shown.payload ? (
          <JsonFormatter value={shown.payload} label="Webhook payload" maxHeightClass="max-h-80" />
        ) : full.error && !full.data ? (
          <LoadFailed quiet what="what was sent" error={full.error} onRetry={full.reload} />
        ) : (
          <p className="text-ink3">The body of this delivery was not kept.</p>
        )}
      </section>
    </ErpStack>
  );
}
