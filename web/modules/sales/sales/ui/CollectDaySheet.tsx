import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateAfterDeposit } from '@erp/components/DepositFields';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { errorText, mediumDay } from '../lib/format';

/** Gives the customer more, or less, time to pay for goods set aside at the till. */
export function CollectDaySheet({
  orderId,
  collectBy,
  onClose,
}: {
  readonly orderId: string;
  readonly collectBy: string;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [day, setDay] = useState(collectBy);
  const [invalid, setInvalid] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setError(null);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) {
      setInvalid('Choose the last day to collect.');
      return;
    }
    setBusy(true);
    try {
      await callErpFunction('changeLayawayDate', { sales_order_id: orderId, collect_by: day });
      invalidateAfterDeposit();
      toast.push(`Set aside until ${mediumDay(day)}`, 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'The day was not changed. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={() => !busy && onClose()}
      title="Last day to collect"
      subtitle="The goods stay reserved after this day too, until somebody cancels them at the till."
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={onClose}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Save
          </Btn>
        </>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Collect by" required error={invalid ?? undefined}>
          <TextInput
            type="date"
            value={day}
            onChange={(e) => {
              setDay(e.target.value);
              setInvalid(null);
            }}
          />
        </Field>
      </form>
    </Sheet>
  );
}
