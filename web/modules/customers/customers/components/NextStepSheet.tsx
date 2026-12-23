import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { finishFollowUp, type FollowUp } from '../lib/enquiries';

/** Closes an enquiry's step and writes down the one after it. */
export function NextStepSheet({
  item,
  today,
  onClose,
}: {
  readonly item: FollowUp;
  readonly today: string;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [step, setStep] = useState('');
  const [on, setOn] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const noDay = step.trim() !== '' && on === '';

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (noDay) {
      setError('Choose the day of the next step.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await finishFollowUp(item, { step, on });
      toast.push(on ? 'Next step saved' : 'Done', 'success');
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It was not saved.');
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : onClose}
      title={`What comes next for ${item.name || item.about}?`}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={onClose}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            {step.trim() || on ? 'Save next step' : 'Nothing for now'}
          </Btn>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Next step">
          <TextInput
            autoFocus
            value={step}
            maxLength={200}
            placeholder="Call about the quotation"
            onChange={(e) => setStep(e.target.value)}
          />
        </Field>
        <Field label="Do it on">
          <TextInput type="date" value={on} min={today} onChange={(e) => setOn(e.target.value)} />
        </Field>
      </form>
    </Sheet>
  );
}
