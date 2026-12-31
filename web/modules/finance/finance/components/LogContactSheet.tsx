import { useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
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
          <DialogShortcutHint label="to save" className="me-auto" />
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
        <div className="flex flex-col gap-1">
          <span
            id="log-contact-channel-label"
            className={cn(chromeText.xs, 'font-medium text-ink2')}
          >
            How you reached them
          </span>
          <PillChoiceGroup
            aria-labelledby="log-contact-channel-label"
            value={draft.channel}
            onChange={(value) => change({ channel: value })}
            showIndicator={false}
            options={CONTACT_CHANNELS.map(([value, label]) => ({ value, label }))}
          />
        </div>
        <div className="flex flex-col gap-1">
          <span
            id="log-contact-outcome-label"
            className={cn(chromeText.xs, 'font-medium text-ink2')}
          >
            What came of it
          </span>
          <PillChoiceGroup
            aria-labelledby="log-contact-outcome-label"
            value={draft.outcome}
            onChange={(value) => change({ outcome: value as ContactOutcome })}
            showIndicator={false}
            options={CONTACT_OUTCOMES.map(([value, label]) => ({ value, label }))}
          />
          {promised ? (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Automatic reminders wait until that day has passed.
            </span>
          ) : draft.outcome === 'disputed' ? (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Automatic reminders stop until you log another contact.
            </span>
          ) : null}
        </div>
        {promised && (
          <Field
            label="Pays by"
            required
            afterLabel={<SyntaxClauseChip>date</SyntaxClauseChip>}
            error={checked && !draft.promised_date ? 'Enter the day they promised.' : undefined}
            quickFill={
              <QuickFillChips
                label="Quick promised dates"
                activeValue={draft.promised_date}
                onPick={(value) => change({ promised_date: value })}
                options={[3, 7, 14, 30].map((days) => {
                  const d = new Date();
                  d.setDate(d.getDate() + days);
                  const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                  return { label: `+${days}d`, value: iso };
                })}
              />
            }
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
