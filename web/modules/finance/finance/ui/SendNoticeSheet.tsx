import { useState, type FormEvent } from 'react';
import {
  Btn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  chromeText,
  cn,
  useToast,
} from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  NOTICE_STAGES,
  accountName,
  daysLabel,
  noticeStageFor,
  stageCopy,
  type CollectionAccount,
  type NoticeDraft,
  type NoticeStage,
} from '../lib/collections';
import { PanelSkeleton } from './ReportParts';

const FORM_ID = 'collection-notice-form';

type Words = Pick<NoticeDraft, 'to' | 'subject' | 'message'>;

/** Reads, changes and emails a reminder to a late payer (`sendCollectionNotice`). */
export function SendNoticeSheet({
  account,
  onClose,
}: {
  readonly account: CollectionAccount;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [stage, setStage] = useState<NoticeStage>(() => noticeStageFor(account.stage));
  const [changes, setChanges] = useState<Partial<Words>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [checked, setChecked] = useState(false);
  const preview = useErpResource(
    `fn:previewCollectionNotice:${account.party_id}:${stage}`,
    (signal) =>
      callErpFunction<NoticeDraft>(
        'previewCollectionNotice',
        { customer_id: account.party_id, stage },
        signal,
      ),
  );
  const draft = preview.data?.stage === stage ? preview.data : undefined;
  const words: Words = {
    to: changes.to ?? draft?.to ?? '',
    subject: changes.subject ?? draft?.subject ?? '',
    message: changes.message ?? draft?.message ?? '',
  };
  const { guard, prompt } = useUnsavedChanges(Object.keys(changes).length > 0, {
    body: 'The reminder has not been sent.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const change = (patch: Partial<Words>) => setChanges((current) => ({ ...current, ...patch }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !draft?.email_ready) return;
    setChecked(true);
    if (!words.to.trim() || !words.subject.trim() || !words.message.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const sent = await callErpFunction<{
        to_email?: string;
        not_delivered?: string;
      } | null>('sendCollectionNotice', {
        customer_id: account.party_id,
        stage,
        to: words.to.trim(),
        subject: words.subject.trim(),
        message: words.message.trim(),
      });
      invalidateErpResources('entity:Invoice:collections');
      const done = `${stageCopy(stage).label} sent to ${sent?.to_email || words.to.trim()}`;
      if (sent?.not_delivered) {
        toast.push(`${done}. It could not be delivered to ${sent.not_delivered}.`, 'error');
      } else {
        toast.push(done, 'success');
      }
      onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'The email was not sent. Try again.',
      );
    } finally {
      invalidateErpResources(`fn:getCollectionHistory:${account.party_id}`);
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={`Remind ${accountName(account)}`}
      subtitle="Read it and change it before it goes. The invoices are added below your message."
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn
            type="submit"
            form={FORM_ID}
            variant="primary"
            loading={busy}
            disabled={!draft?.email_ready}
          >
            {busy ? 'Sending…' : 'Send email'}
          </Btn>
        </>
      }
    >
      <form
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3 p-4"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        {draft && !draft.email_ready && (
          <ErpFormError>
            Email is not set up on this server, so the reminder cannot be sent from here.
          </ErpFormError>
        )}
        <Field label="Kind of reminder">
          <select
            value={stage}
            disabled={busy}
            onChange={(e) => {
              setStage(e.target.value as NoticeStage);
              setError(null);
              setChanges(({ to }) => (to === undefined ? {} : { to }));
            }}
            className={INPUT_CLS}
          >
            {NOTICE_STAGES.map((value) => (
              <option key={value} value={value}>
                {stageCopy(value).label}
              </option>
            ))}
          </select>
        </Field>
        {preview.error !== null && !draft && (
          <LoadFailed
            title="Could not write the reminder"
            error={preview.error}
            onRetry={preview.reload}
          />
        )}
        {!draft && preview.error === null && <PanelSkeleton label="Writing the reminder" />}
        {draft && (
          <>
            <Field
              label="To"
              required
              error={checked && !words.to.trim() ? 'Enter an email address.' : undefined}
              hint={
                draft.to
                  ? 'Put a comma between several addresses.'
                  : 'This customer has no email address you can see. Enter one.'
              }
            >
              <TextInput
                type="email"
                multiple
                value={words.to}
                autoComplete="off"
                onChange={(e) => change({ to: e.target.value })}
              />
            </Field>
            <Field
              label="Subject"
              required
              error={checked && !words.subject.trim() ? 'Enter a subject.' : undefined}
            >
              <TextInput
                value={words.subject}
                maxLength={200}
                onChange={(e) => change({ subject: e.target.value })}
              />
            </Field>
            <Field
              label="Message"
              required
              error={checked && !words.message.trim() ? 'Enter a message.' : undefined}
            >
              <TextArea
                rows={11}
                value={words.message}
                maxLength={4000}
                onChange={(e) => change({ message: e.target.value })}
              />
            </Field>
            {draft.totals.map((total) => (
              <section
                key={total.currency}
                aria-label={`Invoices in ${total.currency}`}
                className={cn(chromeText.sm, 'rounded-card border border-line p-3 text-ink')}
              >
                <ul className="m-0 flex list-none flex-col gap-1 p-0">
                  {total.invoices.map((invoice) => (
                    <li key={invoice.id} className="flex flex-wrap justify-between gap-x-3">
                      <span>
                        {invoice.number || invoice.id}{' '}
                        <span className="text-ink3">
                          due {dayLongLabel(invoice.due)}, {daysLabel(invoice.days_overdue)} late
                        </span>
                      </span>
                      <span className="erp-num">{formatMoney(invoice.amount, total.currency)}</span>
                    </li>
                  ))}
                  <li className="flex justify-between gap-3 font-semibold">
                    <span>Total past due</span>
                    <span className="erp-num">{formatMoney(total.overdue, total.currency)}</span>
                  </li>
                </ul>
              </section>
            ))}
          </>
        )}
      </form>
      {prompt}
    </Sheet>
  );
}
