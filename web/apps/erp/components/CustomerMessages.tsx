import { useEffect } from 'react';
import {
  AlertTriangleIcon,
  BanIcon,
  CheckIcon,
  Clock3Icon,
  SendIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from './ButtonLink';
import { LoadFailed } from './CommerceBlocks';
import { Timestamp } from './Timestamp';

interface CustomerMessage {
  readonly kind: string;
  readonly to: string;
  readonly status: 'queued' | 'sent' | 'failed' | 'cancelled';
  readonly send_at: string;
  readonly sent_at?: string | null;
  readonly error?: string;
}

interface MessagesResponse {
  readonly on: boolean;
  readonly to: string;
  readonly messages: readonly CustomerMessage[];
}

/** The records whose customer is emailed, and the function that lists the emails. */
const LISTED_BY: Readonly<Record<string, string>> = {
  Appointment: 'listAppointmentMessages',
  Reservation: 'listReservationMessages',
};

const MESSAGE: Readonly<Record<string, string>> = {
  confirmation: 'Confirmation',
  change: 'Change',
  cancellation: 'Cancellation',
  reminder: 'Reminder',
};

const STATUS: Readonly<
  Record<CustomerMessage['status'], { icon: LucideIcon; tone: string; label: string }>
> = {
  queued: { icon: SendIcon, tone: 'text-ink3', label: 'Sending' },
  sent: { icon: CheckIcon, tone: 'text-good', label: 'Sent' },
  failed: { icon: AlertTriangleIcon, tone: 'text-bad', label: 'Not delivered' },
  cancelled: { icon: BanIcon, tone: 'text-ink3', label: 'Not needed any more' },
};

const SENDING_RECHECK_MS = 3000;
const SENDING_SOON_MS = 2 * 60_000;

function MessageRow({ message }: { readonly message: CustomerMessage }) {
  const waits = message.status === 'queued' && Date.parse(message.send_at) > Date.now();
  const meta = waits
    ? { icon: Clock3Icon, tone: 'text-ink3', label: 'Goes out' }
    : STATUS[message.status];
  const Icon = meta.icon;
  const at = message.status === 'sent' ? message.sent_at : waits ? message.send_at : null;
  const name = MESSAGE[message.kind.slice(message.kind.lastIndexOf('_') + 1)] ?? 'Email';
  return (
    <li className={cn(chromeText.sm, 'flex flex-wrap items-baseline gap-x-2 gap-y-0.5 py-1')}>
      <span className="font-medium text-ink">{name}</span>
      <span className={cn(chromeText.xs, 'min-w-0 flex-1 break-all text-ink3')}>{message.to}</span>
      <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 font-medium', meta.tone)}>
        <Icon aria-hidden="true" className="size-3 shrink-0" />
        {meta.label}
        {at && <Timestamp value={at} className="font-normal text-ink3 tabular-nums" />}
      </span>
      {message.status === 'failed' && message.error && (
        <span className={cn(chromeText.xs, 'w-full text-ink2')}>{message.error}</span>
      )}
    </li>
  );
}

/**
 * What the customer of an appointment or reservation was emailed: each
 * message, where it went and whether it arrived. Nothing for other records.
 */
export function CustomerMessages({
  entity,
  id,
}: {
  readonly entity: string;
  readonly id: string | undefined;
}) {
  const fn = LISTED_BY[entity];
  const can = useErpCan();
  const messages = useErpResource(fn && id ? `entity:${entity}:messages:${id}` : null, (signal) =>
    callErpFunction<MessagesResponse>(fn ?? '', { id }, signal),
  );
  const { data, reload, updatedAt } = messages;
  const sending = data?.messages.some(
    (m) =>
      m.status === 'queued' &&
      Date.parse(m.send_at) <= Date.now() &&
      Date.now() - Date.parse(m.send_at) < SENDING_SOON_MS,
  );
  useEffect(() => {
    if (!sending) return undefined;
    const timer = window.setTimeout(reload, SENDING_RECHECK_MS);
    return () => window.clearTimeout(timer);
  }, [sending, updatedAt, reload]);

  if (!fn || !id) return null;
  const empty = !data
    ? ''
    : !data.on
      ? 'Customers are not emailed. Switch it on in the bookings settings.'
      : !data.to
        ? 'Add an email address to let the customer know about changes.'
        : 'No emails yet. The next change is sent to the customer.';
  return (
    <section
      aria-label="Emails to the customer"
      className="rounded-lg border border-edge/70 bg-panel2/45 px-2.5 py-2"
    >
      <h3 className={cn(chromeText.xs, 'm-0 font-medium text-ink2')}>Emails to the customer</h3>
      {!data && messages.error ? (
        <LoadFailed quiet what="the emails" error={messages.error} onRetry={reload} />
      ) : !data ? (
        <Skeleton className="mt-1.5 h-5 w-full" />
      ) : data.messages.length > 0 ? (
        <ul className="m-0 list-none divide-y divide-edge/50 p-0">
          {data.messages.map((message, index) => (
            <MessageRow key={`${message.kind}:${message.send_at}:${index}`} message={message} />
          ))}
        </ul>
      ) : (
        <p className={cn(chromeText.xs, 'm-0 mt-1 text-ink3')}>{empty}</p>
      )}
      {data && !data.on && canReadModuleSettings('bookings', can) && (
        <ButtonLink
          to={erpModulePath('settings', 'configure/bookings')}
          size="xs"
          variant="quiet"
          className="mt-1"
        >
          Bookings settings
        </ButtonLink>
      )}
    </section>
  );
}
