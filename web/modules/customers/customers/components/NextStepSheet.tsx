import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { addDays, isIsoDay } from '@erp/kit/days';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { finishFollowUp, type FollowUp } from '../lib/enquiries';

/** Closes an enquiry's step and writes down the one after it. */
export function NextStepSheet({
  item,
  today,
  onClose,
  scheduling = false,
}: {
  readonly item: FollowUp;
  readonly today: string;
  readonly onClose: () => void;
  readonly scheduling?: boolean;
}) {
  const toast = useToast();
  const formId = useId();
  const [step, setStep] = useState(scheduling ? (item.todo ?? '') : '');
  const [on, setOn] = useState(scheduling ? item.due_on : '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const noDay = step.trim() !== '' && !on;
  const noStep = Boolean(on && !step.trim());
  const invalidDay = Boolean(on && (!isIsoDay(on) || on < today));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (noDay) {
      setError('Choose the day of the next step.');
      return;
    }
    if (noStep || invalidDay) {
      setError(noStep ? 'Describe the next step.' : 'Choose today or a later day.');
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
      onClose={onClose}
      dirty={
        scheduling
          ? step !== (item.todo ?? '') || on !== item.due_on
          : step.trim() !== '' || on !== ''
      }
      busy={busy}
      title={
        scheduling
          ? `Follow up with ${item.name || item.about}`
          : `What comes next for ${item.name || item.about}?`
      }
      footer={
        <>
          <SheetCancel />
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            {step.trim() || on
              ? 'Save next step'
              : scheduling
                ? 'Clear next step'
                : 'Nothing for now'}
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        inert={busy}
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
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
        <div className="flex flex-wrap gap-1">
          {[
            { label: 'Today', days: 0 },
            { label: 'Tomorrow', days: 1 },
            { label: 'In a week', days: 7 },
          ].map(({ label, days }) => (
            <Btn
              key={label}
              size="xs"
              variant="quiet"
              disabled={busy}
              onClick={() => {
                setOn(addDays(today, days));
                setError(null);
              }}
            >
              {label}
            </Btn>
          ))}
        </div>
      </form>
    </Sheet>
  );
}
