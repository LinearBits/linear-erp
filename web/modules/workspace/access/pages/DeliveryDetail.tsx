import { useRef, useState } from 'react';
import { RefreshCwIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ConfirmDialog } from '@erp/components/Sheet';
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

async function readDelivery(webhookId: string, id: string, signal?: AbortSignal) {
  const { rows } = readDeliveries(
    await callErpFunction(
      'getWebhookLogs',
      { webhook_id: webhookId, log_id: id, page: 1, size: 1 },
      signal,
    ),
  );
  const delivery = rows.find((item) => item.id === id && item.webhookId === webhookId);
  if (!delivery) throw new Error('This delivery could not be verified for this webhook.');
  return delivery;
}

function canRetry(row: DeliveryRow) {
  return row.deadLetter && !row.success && !row.isTest && Boolean(row.event && row.payload);
}

/** One delivery: its outcome, timing, answer and body, with "Send again" once it gave up. */
export function DeliveryDetail({
  webhookId,
  row,
  deliveryId,
  retryUrl,
  onRetried,
}: {
  readonly webhookId: string;
  readonly row?: DeliveryRow | undefined;
  readonly deliveryId?: string;
  readonly retryUrl?: string | undefined;
  readonly onRetried: () => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const [busy, setBusy] = useState(false);
  const [confirmUrl, setConfirmUrl] = useState('');
  const [accepted, setAccepted] = useState(false);
  const sending = useRef(false);
  const id = deliveryId ?? row?.id ?? '';
  const full = useErpResource(id ? `access:webhook-log:${id}` : null, (signal) =>
    readDelivery(webhookId, id, signal),
  );
  const exact = full.data?.id === id && full.data.webhookId === webhookId ? full.data : undefined;
  const shown =
    exact ?? (row?.id === id && (!row.webhookId || row.webhookId === webhookId) ? row : undefined);
  if (!shown) {
    return full.error || full.data ? (
      <LoadFailed
        what="this delivery"
        error={full.error ?? 'The delivery does not match this webhook.'}
        onRetry={full.reload}
      />
    ) : (
      <Skeleton className="h-40 w-full" ariaLabel="Loading delivery" />
    );
  }
  const outcome = deliveryOutcome(shown);
  const ready = Boolean(
    exact &&
    canRetry(exact) &&
    retryUrl &&
    can('settings:configure') &&
    !full.error &&
    !full.loading &&
    !busy &&
    !accepted,
  );

  const retry = async () => {
    if (!ready || sending.current || !confirmUrl || retryUrl !== confirmUrl) return;
    sending.current = true;
    setBusy(true);
    try {
      const [current, hooks] = await Promise.all([
        readDelivery(webhookId, id),
        callErpFunction<{
          readonly items?: readonly { id: string; url: string; status: string }[];
        }>('listWebhooks', { webhook_id: webhookId, page: 1, size: 1 }),
      ]);
      const hook = hooks?.items?.find((item) => item.id === webhookId);
      if (
        !canRetry(current) ||
        current.event !== shown.event ||
        hook?.status !== 'active' ||
        hook.url !== confirmUrl
      ) {
        toast.push(
          'The delivery or destination changed. Review the latest details before retrying.',
          'error',
        );
        return;
      }
      const result = await callErpFunction<{
        readonly success?: boolean;
        readonly message?: string;
      }>('retryDeadLetter', { log_id: id });
      if (result?.success !== true) {
        toast.push(
          result?.message || 'The retry was not confirmed. Check the latest delivery log.',
          'error',
        );
      } else {
        setAccepted(true);
        toast.push('Sent again, and it went through', 'success');
      }
    } catch (err) {
      toast.push(errorText(err, 'Could not send it again.'), 'error');
    } finally {
      invalidateErpResources(`access:webhook-deliveries:${webhookId}`);
      invalidateErpResources('access:webhook-dead-letters');
      full.reload();
      onRetried();
      setConfirmUrl('');
      sending.current = false;
      setBusy(false);
    }
  };

  return (
    <ErpStack className={chromeText.sm}>
      <p className="flex flex-wrap items-center gap-2 text-ink2">
        <ToneDot tone={accepted ? 'good' : outcome.tone} />
        {accepted ? 'Accepted on retry' : outcome.label}
        <Btn
          size="sm"
          variant="quiet"
          icon={<RefreshCwIcon className="size-3.5" />}
          aria-disabled={busy || full.loading}
          onClick={() => {
            if (!busy && !full.loading) full.reload();
          }}
        >
          Refresh status
        </Btn>
      </p>
      <DetailList
        items={[
          { label: 'Delivery ID', value: id, mono: true },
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
      {shown.deadLetter &&
        !shown.isTest &&
        !shown.success &&
        !accepted &&
        can('settings:configure') && (
          <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]">
            <p className="min-w-0 flex-1 text-ink2">
              {retryUrl
                ? `Retry destination: ${retryUrl}`
                : 'An active webhook is required to retry this delivery.'}
            </p>
            <Btn
              variant="primary"
              size="sm"
              aria-disabled={!ready}
              icon={<RotateCcwIcon className="size-3.5" />}
              onClick={() => {
                if (ready && retryUrl) setConfirmUrl(retryUrl);
              }}
            >
              Send again
            </Btn>
          </div>
        )}
      <section className="flex flex-col gap-1.5">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>What was sent</h3>
        {full.loading && !exact ? (
          <Skeleton className="h-32 w-full" ariaLabel="Loading what was sent" />
        ) : full.error ? (
          <LoadFailed quiet what="what was sent" error={full.error} onRetry={full.reload} />
        ) : exact?.payload ? (
          <JsonFormatter value={exact.payload} label="Webhook payload" maxHeightClass="max-h-80" />
        ) : (
          <p className="text-ink3">The body of this delivery was not kept.</p>
        )}
      </section>
      <ConfirmDialog
        open={Boolean(confirmUrl) && (busy || (ready && retryUrl === confirmUrl))}
        title="Send this delivery again?"
        body={`Send ${webhookEventLabel(shown.event)} to ${confirmUrl}. The receiving service may process the event again.`}
        confirmLabel="Send again"
        busy={busy}
        onConfirm={() => void retry()}
        onClose={() => setConfirmUrl('')}
      />
    </ErpStack>
  );
}
