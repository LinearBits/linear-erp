import { useState } from 'react';
import { MailIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { formatDateTime } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '@erp/components/useEntityTableParams';
import {
  customerVisitsKey,
  endCustomerPageVisits,
  listCustomerPageVisits,
  sendCustomerPageLink,
  type CustomerVisitRecord,
  type CustomerVisitState,
} from '../lib/customerPage';

const STATE = {
  sent: { label: 'Link sent', tone: 'default' },
  failed: { label: 'Not delivered', tone: 'bad' },
  expired: { label: 'Never opened', tone: 'muted' },
  inside: { label: 'Looking now', tone: 'good' },
  ended: { label: 'Ended', tone: 'muted' },
} as const satisfies Record<CustomerVisitState, { label: string; tone: string }>;

/** Lets staff email a customer the link to their page, and shows who opened it. */
export function CustomerPageVisits({
  customerId,
  name,
  email,
}: {
  readonly customerId: string;
  readonly name: string;
  readonly email: string;
}) {
  const can = useErpCan();
  const toast = useToast();
  const canSend = can('customers:edit');
  const visits = useErpResource(customerVisitsKey(customerId), (signal) =>
    listCustomerPageVisits(customerId, signal),
  );
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState<'send' | 'end' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const data = visits.data;
  const running = data?.visits.some((v) => v.state === 'sent' || v.state === 'inside') ?? false;

  const act = async (what: 'send' | 'end') => {
    setBusy(true);
    setError(null);
    try {
      await (what === 'send'
        ? sendCustomerPageLink(customerId)
        : endCustomerPageVisits(customerId));
      toast.push(what === 'send' ? 'The link is on its way.' : 'The visit has ended.', 'success');
      visits.reload();
    } catch (err) {
      setError(
        errorText(err, what === 'send' ? 'The link was not sent.' : 'The visit was not ended.'),
      );
    } finally {
      setBusy(false);
      setAsking(null);
    }
  };

  return (
    <ErpSection
      title="Their link"
      description={`Email ${name} a link to their own page. It works once, within a day.`}
      actions={
        canSend && data?.page_open ? (
          <Btn
            variant="ghost"
            icon={<MailIcon aria-hidden="true" className="size-3.5" />}
            disabled={busy || !email}
            onClick={() => setAsking('send')}
          >
            Email the link
          </Btn>
        ) : undefined
      }
      padded
      stack
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {visits.error && !data ? (
        <LoadFailed
          title="Could not load the visits."
          error={visits.error}
          onRetry={visits.reload}
        />
      ) : !data ? (
        <div role="status" aria-label="Loading the visits">
          <Skeleton className="h-10 w-full" />
        </div>
      ) : (
        <>
          {!data.page_open ? (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              Your customer page is closed, so nobody can be sent a link.
            </p>
          ) : canSend && !email ? (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              Add an email address to this customer first. The link goes there and nowhere else.
            </p>
          ) : data.visits.length === 0 ? (
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>No link was sent yet.</p>
          ) : null}
          {data.visits.length > 0 && (
            <ul aria-label="Links and visits" className="m-0 flex list-none flex-col gap-3 p-0">
              {data.visits.map((visit) => (
                <VisitRow key={visit.id} visit={visit} />
              ))}
            </ul>
          )}
          {canSend && running && (
            <Btn
              variant="ghost"
              size="sm"
              className="w-fit"
              disabled={busy}
              onClick={() => setAsking('end')}
            >
              End the visit
            </Btn>
          )}
        </>
      )}
      <ConfirmDialog
        open={asking !== null}
        title={asking === 'end' ? 'End the visit?' : `Email ${name} their link?`}
        body={
          asking === 'end'
            ? 'Their page closes at once, and a link they have not opened yet stops working.'
            : `It goes to ${email}. Whoever reads that mailbox can see this customer’s invoices, orders, points and support requests.`
        }
        confirmLabel={asking === 'end' ? 'End it' : 'Send the link'}
        tone={asking === 'end' ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => {
          if (asking) void act(asking);
        }}
        onClose={() => setAsking(null)}
      />
    </ErpSection>
  );
}

function VisitRow({ visit }: { readonly visit: CustomerVisitRecord }) {
  const state = STATE[visit.state];
  return (
    <li className="flex min-w-0 flex-wrap items-start justify-between gap-2">
      <span className={cn(chromeText.sm, 'min-w-0 wrap-anywhere text-ink')}>
        {`Sent to ${visit.sent_to} on ${formatDateTime(visit.sent_at)}`}
        <span className="block text-ink3">
          {visit.sent_by ? `By ${visit.sent_by}` : 'Asked for on the page'}
        </span>
        {visit.opened_at && (
          <span className="block text-ink3">
            {`Opened ${formatDateTime(visit.opened_at)}`}
            {[visit.device, visit.ip_address].filter(Boolean).map((part) => `, ${part}`)}
          </span>
        )}
        {visit.mail_error && <span className="block text-bad">{visit.mail_error}</span>}
      </span>
      <Chip tone={state.tone}>{state.label}</Chip>
    </li>
  );
}
