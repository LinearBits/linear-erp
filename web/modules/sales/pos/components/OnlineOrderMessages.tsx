import { useState } from 'react';
import {
  AlertTriangleIcon,
  BanIcon,
  CheckIcon,
  ChevronDownIcon,
  Clock3Icon,
  MailIcon,
  SendIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { listOnlineOrderMessages, type OnlineOrderMessage } from '../lib/onlineOrders';

const KIND_LABELS: Readonly<Record<string, string>> = {
  online_order_received: 'Order received',
  online_order_accepted: 'Accepted',
  online_order_ready: 'Ready',
  online_order_declined: 'Declined',
  online_order_payment_back: 'Refund started',
};

const STATUS_META: Readonly<
  Record<OnlineOrderMessage['status'], { icon: LucideIcon; tone: string; label: string }>
> = {
  queued: { icon: SendIcon, tone: 'text-ink3', label: 'Sending' },
  sent: { icon: CheckIcon, tone: 'text-good', label: 'Sent' },
  failed: { icon: AlertTriangleIcon, tone: 'text-bad', label: 'Not delivered' },
  cancelled: { icon: BanIcon, tone: 'text-ink3', label: 'Skipped' },
};

function MessageRow({
  message,
  channel,
}: {
  readonly message: OnlineOrderMessage;
  readonly channel: 'Email' | 'Text';
}) {
  const waits = message.status === 'queued' && Date.parse(message.send_at) > Date.now();
  const meta = waits
    ? { icon: Clock3Icon, tone: 'text-ink3', label: 'Scheduled' }
    : STATUS_META[message.status];
  const Icon = meta.icon;
  const at = message.status === 'sent' ? message.sent_at : waits ? message.send_at : null;
  const title = KIND_LABELS[message.kind] ?? channel;
  return (
    <li className={cn(chromeText.xs, 'flex flex-wrap items-baseline gap-x-2 gap-y-0.5 py-1')}>
      <span className="font-medium text-ink">
        {channel} · {title}
      </span>
      <span className="min-w-0 flex-1 break-all text-ink3">{message.to}</span>
      <span className={cn('inline-flex items-center gap-1 font-medium', meta.tone)}>
        <Icon aria-hidden="true" className="size-3 shrink-0" />
        {meta.label}
        {at && <Timestamp value={at} className="font-normal text-ink3 tabular-nums" />}
      </span>
      {message.status === 'failed' && message.error && (
        <span className="w-full text-ink2">{message.error}</span>
      )}
    </li>
  );
}

/**
 * Lazy-loaded log of emails and texts sent to the guest of an online order.
 * Only queries the server once staff expand the panel.
 */
export function OnlineOrderMessages({
  registerId,
  orderId,
}: {
  readonly registerId: string;
  readonly orderId: string;
}) {
  const [open, setOpen] = useState(false);
  const res = useErpResource(
    open ? `pos:online-order-messages:${registerId}:${orderId}` : null,
    (signal) => listOnlineOrderMessages(registerId, orderId, signal),
  );
  const rows = [
    ...(res.data?.messages ?? []).map((message) => ({ channel: 'Email' as const, message })),
    ...(res.data?.texts ?? []).map((message) => ({ channel: 'Text' as const, message })),
  ];

  return (
    <div className="border-t border-edge/60 pt-2">
      <button
        type="button"
        tabIndex={0}
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          chromeText.xs,
          focusRing,
          'inline-flex w-full items-center justify-between gap-2 rounded-md px-1.5 py-1 font-medium text-ink2 hover:bg-surface-200 hover:text-ink',
        )}
      >
        <span className="inline-flex items-center gap-1.5">
          <MailIcon aria-hidden="true" className="size-3.5" />
          Messages sent
        </span>
        <ChevronDownIcon
          aria-hidden="true"
          className={cn('size-3.5 transition-transform', !open && '-rotate-90')}
        />
      </button>
      {open && (
        <div className="mt-1.5 px-1.5">
          {res.loading && !res.data ? (
            <Skeleton className="h-5 w-full" ariaLabel="Loading order messages" />
          ) : res.error && !res.data ? (
            <LoadFailed quiet what="the messages" error={res.error} onRetry={res.reload} />
          ) : rows.length === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              No emails or texts have been sent for this order yet.
            </p>
          ) : (
            <ul
              aria-label="Messages sent for this order"
              className="m-0 list-none divide-y divide-edge/50 p-0"
            >
              {rows.map((row, idx) => (
                <MessageRow
                  key={`${row.channel}:${row.message.kind}:${row.message.send_at}:${idx}`}
                  channel={row.channel}
                  message={row.message}
                />
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
