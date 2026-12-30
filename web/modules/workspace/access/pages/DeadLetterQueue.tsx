import { useRef, useState } from 'react';
import { AlertTriangleIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useFocusRescue, type FocusTarget } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { StatusCode } from '@erp/components/StatusCode';
import { webhookEventLabel } from '../lib/webhookEvents';
import { errorText, hostOf } from '../lib/format';
import { deadLetterRetryLabel } from '../lib/webhookLogs';

const LIST_LABEL = 'Failed deliveries';

interface DeadLetter {
  readonly id?: string;
  readonly event?: string;
  readonly url?: string;
  readonly status_code?: number;
  readonly error_message?: string;
  readonly created_at?: string;
}

/**
 * Deliveries the ERP stopped retrying (`listDeadLetterLogs`), each with a
 * retry. Shown only when there is one, or when the queue failed to load;
 * `pageFailed` keeps that failure quiet when the page already announced one.
 * `fallback` takes focus when retrying the last one takes the queue away.
 */
export function DeadLetterQueue({
  pageFailed,
  fallback,
}: {
  readonly pageFailed: boolean;
  readonly fallback?: FocusTarget;
}) {
  const toast = useToast();
  const [retryingLogId, setRetryingLogId] = useState<string | null>(null);
  const submitting = useRef(false);
  const deadLetters = useReviewResource('access:webhook-dead-letters', (signal) =>
    callErpFunction<{ items?: readonly DeadLetter[]; total?: number }>(
      'listDeadLetterLogs',
      { page: 1, size: 15 },
      signal,
    ),
  );
  const deadItems = deadLetters.data?.items ?? [];
  const readError = deadLetters.lastError ?? deadLetters.error;
  const blocked = Boolean(readError || deadLetters.loading);
  const listRef = useRef<HTMLUListElement>(null);
  const rescue = useFocusRescue(listRef, { fallback });

  const retryDeadLetter = async (logId: string) => {
    if (blocked || submitting.current || !deadItems.some((item) => item.id === logId)) return;
    submitting.current = true;
    setRetryingLogId(logId);
    try {
      const result = await callErpFunction<{
        readonly success?: boolean;
        readonly message?: string;
      } | null>('retryDeadLetter', { log_id: logId });
      if (result?.success === false) toast.push(result.message || 'It failed again.', 'error');
      else toast.push('Delivery sent again.', 'success');
      rescue();
      invalidateErpResources('access:webhook-deliveries:');
      invalidateErpResources(`access:webhook-log:${logId}`);
      deadLetters.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not send it again. Try again.'), 'error');
    } finally {
      submitting.current = false;
      setRetryingLogId(null);
    }
  };

  if (deadItems.length === 0 && !readError) return null;
  return (
    <ErpSection
      title="Failed deliveries"
      icon={AlertTriangleIcon}
      count={deadLetters.data ? (deadLetters.data.total ?? deadItems.length) : undefined}
      description="Messages the ERP gave up sending. Fix the address that receives them, then send again."
      landmark
    >
      {readError ? (
        <LoadFailed
          bare
          quiet={pageFailed}
          title="Could not load the failed deliveries"
          error={readError}
          onRetry={deadLetters.reload}
        />
      ) : (
        <ul
          ref={listRef}
          aria-label={LIST_LABEL}
          className="m-0 list-none divide-y divide-edge p-0"
        >
          {deadItems.map((item, idx) => (
            <li
              key={item.id ?? `dead-${idx}`}
              data-row-key={item.id}
              className="flex flex-wrap items-center justify-between gap-2 px-[var(--erp-panel-pad,0.75rem)] py-[var(--erp-cell-y,0.5rem)]"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                    {webhookEventLabel(item.event ?? '')}
                  </span>
                  {item.status_code !== undefined && <StatusCode code={item.status_code} />}
                  <span className={cn(chromeText.xs, 'break-all font-mono text-ink3')}>
                    {item.url ? hostOf(item.url) : '—'}
                  </span>
                </div>
                {item.error_message && (
                  <p className={cn(chromeText.xs, 'truncate text-bad')}>{item.error_message}</p>
                )}
              </div>
              {item.id && (
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={blocked || (retryingLogId !== null && retryingLogId !== item.id)}
                  loading={retryingLogId === item.id}
                  aria-label={deadLetterRetryLabel(item)}
                  icon={<RotateCcwIcon className="size-3" />}
                  onClick={() => item.id && void retryDeadLetter(item.id)}
                >
                  Retry
                </Btn>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
