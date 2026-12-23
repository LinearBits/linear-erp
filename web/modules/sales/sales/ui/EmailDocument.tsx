import { useState } from 'react';
import { MailIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import type { DocumentSpec } from '../lib/documents';
import { errorText } from '../lib/format';

/**
 * Emails the document, with its PDF, to the customer: an invoice to the people
 * who get their invoices, anything else to the customer's own address.
 */
export function EmailDocumentButton({
  spec,
  id,
  draft,
}: {
  readonly spec: DocumentSpec;
  readonly id: string;
  readonly draft: boolean;
}) {
  const toast = useToast();
  const [asking, setAsking] = useState(false);
  const [sending, setSending] = useState(false);
  const noun = spec.title.toLowerCase();
  const send = async () => {
    if (sending) return;
    setSending(true);
    try {
      const result = await callErpFunction<{ to?: string; not_delivered?: string } | null>(
        'emailSalesDocument',
        { document: spec.emailDocument, id },
      );
      const sent = result?.to ? `Sent to ${result.to}` : 'Sent to the customer';
      if (result?.not_delivered) {
        toast.push(`${sent}. It could not be delivered to ${result.not_delivered}.`, 'error');
      } else {
        toast.push(sent, 'success');
      }
      setAsking(false);
      invalidateErpResources(`entity:${spec.entity}:`);
    } catch (err) {
      toast.push(errorText(err, 'The email was not sent.'), 'error');
    } finally {
      setSending(false);
      invalidateErpResources('sales:invoice-email:');
    }
  };
  return (
    <>
      <Btn
        variant="ghost"
        icon={<MailIcon className="size-3.5" />}
        disabled={sending}
        onClick={() => setAsking(true)}
      >
        Email
      </Btn>
      <ConfirmDialog
        open={asking}
        title={`Email this ${noun}?`}
        body={
          spec.kind === 'quotation' && draft
            ? 'Sends it with its PDF to the customer’s email address on file, and marks the quotation as sent.'
            : spec.emailDocument === 'invoice'
              ? 'Sends it with its PDF to the people who get this customer’s invoices, or to the customer’s own email address when nobody is chosen.'
              : 'Sends it with its PDF to the customer’s email address on file.'
        }
        confirmLabel="Send"
        tone="primary"
        busy={sending}
        onConfirm={() => void send()}
        onClose={() => setAsking(false)}
      />
    </>
  );
}

/** `getInvoiceEmail`: where an invoice's email to its customer stands. */
export interface InvoiceEmail {
  readonly state: string;
  readonly sent_to?: string;
  readonly sent_at?: string;
  readonly next_attempt_at?: string;
  readonly problem?: string;
}

/** What came of the email, in a sentence; null when none was asked for. */
export function invoiceEmailText(email: InvoiceEmail): string | null {
  switch (email.state) {
    case 'queued':
      return email.problem && email.next_attempt_at
        ? `Could not be delivered yet. It is tried again at ${formatDateTime(email.next_attempt_at)}.`
        : 'Waiting to be sent to the customer.';
    case 'sending':
      return 'Being sent to the customer now.';
    case 'sent':
      return `Sent to ${email.sent_to ?? 'the customer'}${email.sent_at ? ` on ${formatDateTime(email.sent_at)}` : ''}. ${email.problem ?? ''}`.trim();
    case 'failed':
      return `Not sent. ${email.problem ?? ''}`.trim();
    default:
      return null;
  }
}

/** The email of an invoice in its details, once it was sent or is to be. */
export function InvoiceEmailState({ id }: { readonly id: string }) {
  const email = useErpResource(`sales:invoice-email:${id}`, (signal) =>
    callErpFunction<InvoiceEmail>('getInvoiceEmail', { invoice_id: id }, signal),
  );
  const said = email.data ? invoiceEmailText(email.data) : null;
  if (!said && !email.error) return null;
  return (
    <ErpSection title="Email" level={3} flush padded>
      {said ? (
        <p
          className={cn(
            chromeText.sm,
            'm-0 [overflow-wrap:anywhere]',
            email.data?.state === 'failed' || (email.data?.state === 'sent' && email.data.problem)
              ? 'text-warn'
              : 'text-ink2',
          )}
        >
          {said}
        </p>
      ) : (
        <LoadFailed quiet what="its email" error={email.error} onRetry={email.reload} />
      )}
    </ErpSection>
  );
}
