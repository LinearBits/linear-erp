import { useState, type FormEvent } from 'react';
import { Btn, Field, INPUT_CLS, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  CONTACT_CHANNELS,
  CONTACT_OUTCOMES,
  accountName,
  type CollectionAccount,
  type ContactOutcome,
} from '../lib/collections';

const FORM_ID = 'collection-contact-form';
const EMPTY = {
  channel: 'call',
  outcome: 'promised' as ContactOutcome,
  promised_date: '',
  note: '',
};

/** Keeps a call about late payment, with the day promised, in the customer's log (`logCollectionContact`). */
export function LogContactSheet({
  account,
  onClose,
}: {
  readonly account: CollectionAccount;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [draft, setDraft] = useState(EMPTY);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [checked, setChecked] = useState(false);
  const promised = draft.outcome === 'promised';
  const { guard, prompt } = useUnsavedChanges(draft !== EMPTY, {
    body: 'What the customer said has not been saved.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  const change = (patch: Partial<typeof EMPTY>) =>
    setDraft((current) => ({ ...current, ...patch }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setChecked(true);
    if (promised && !draft.promised_date) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('logCollectionContact', {
        customer_id: account.party_id,
        channel: draft.channel,
        outcome: draft.outcome,
        note: draft.note.trim(),
        ...(promised ? { promised_date: draft.promised_date } : {}),
      });
      invalidateErpResources('entity:Invoice:collections');
      invalidateErpResources(`fn:getCollectionHistory:${account.party_id}`);
      invalidateErpResources('entity:CustomerInteraction:');
      toast.push('Saved in the customer’s log', 'success');
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It was not saved. Try again.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={`Log a contact with ${accountName(account)}`}
      subtitle="It is kept in the customer’s log."
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={busy}>
            {busy ? 'Saving…' : 'Save'}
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
        <Field label="How you reached them">
          <select
            value={draft.channel}
            onChange={(e) => change({ channel: e.target.value })}
            className={INPUT_CLS}
          >
            {CONTACT_CHANNELS.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </Field>
        <Field
          label="What came of it"
          hint={
            promised
              ? 'Automatic reminders wait until that day has passed.'
              : draft.outcome === 'disputed'
                ? 'Automatic reminders stop until you log another contact.'
                : undefined
          }
        >
          <select
            value={draft.outcome}
            onChange={(e) => change({ outcome: e.target.value as ContactOutcome })}
            className={INPUT_CLS}
          >
            {CONTACT_OUTCOMES.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </Field>
        {promised && (
          <Field
            label="Pays by"
            required
            error={checked && !draft.promised_date ? 'Enter the day they promised.' : undefined}
          >
            <TextInput
              type="date"
              value={draft.promised_date}
              min={localIsoDay()}
              onChange={(e) => change({ promised_date: e.target.value })}
            />
          </Field>
        )}
        <Field label="Note">
          <TextArea
            placeholder="Pays on Friday. Asked for a copy of the invoice."
            rows={3}
            value={draft.note}
            maxLength={2000}
            onChange={(e) => change({ note: e.target.value })}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
