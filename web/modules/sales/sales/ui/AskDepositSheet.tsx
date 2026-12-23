import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import type { DepositDocument } from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { updateEntity } from '@erp-platform/api/client';
import { invalidateAfterDeposit } from '@erp/components/DepositFields';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { askOf, askPatch, type AskKind } from '../lib/deposits';
import { text } from '../lib/documents';
import { errorText } from '../lib/format';

/** What an order or a quotation asks for ahead: a share of its total, an amount, or nothing. */
export function AskDepositSheet({
  document,
  record,
  onClose,
}: {
  readonly document: DepositDocument;
  readonly record: ErpRecord;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [start] = useState(() => {
    const now = askOf(record);
    return now.kind === 'none' ? { kind: 'percent' as AskKind, value: '' } : now;
  });
  const [kind, setKind] = useState<AskKind>(start.kind);
  const [value, setValue] = useState(start.value);
  const [invalid, setInvalid] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const noun = document === 'order' ? 'order' : 'quotation';

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setError(null);
    const patch = askPatch(kind, value);
    if (typeof patch === 'string') {
      setInvalid(patch);
      return;
    }
    setInvalid(null);
    setBusy(true);
    try {
      await updateEntity(
        document === 'order' ? 'SalesOrder' : 'Quotation',
        String(record.id),
        patch,
        text(record['updated_at']) || undefined,
      );
      invalidateAfterDeposit();
      toast.push(kind === 'none' ? 'No deposit is asked for' : 'Deposit asked for', 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'The deposit asked for was not saved. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={() => !busy && onClose()}
      title="Deposit to ask for"
      subtitle={`Printed on the ${noun}. Money already taken stays as it is.`}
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
        <Segments<AskKind>
          label="Ask for"
          value={kind}
          onChange={(next) => {
            setKind(next);
            setValue(next === start.kind ? start.value : '');
            setInvalid(null);
          }}
          options={[
            { value: 'percent', label: 'Percent of the total' },
            { value: 'amount', label: 'Amount' },
            { value: 'none', label: 'None' },
          ]}
        />
        {kind === 'none' ? (
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {`The ${noun} asks for no deposit. You can still take one.`}
          </p>
        ) : (
          <Field
            label={kind === 'percent' ? 'Percent' : 'Amount'}
            required
            error={invalid ?? undefined}
            hint={kind === 'percent' ? 'Of the total with tax.' : undefined}
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={value}
              onChange={(e) => {
                setValue(e.target.value);
                setInvalid(null);
              }}
            />
          </Field>
        )}
      </form>
    </Sheet>
  );
}
