import { useId, useState } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import type { DepositDocument, OrderDeposits } from '@erp/kit/deposits';
import { TakeDepositForm } from '@erp/components/DepositFields';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';

/** "Take deposit" on an order or a quotation, at the office. */
export function TakeDepositSheet({
  document,
  id,
  order,
  onClose,
}: {
  readonly document: DepositDocument;
  readonly id: string;
  readonly order: OrderDeposits;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The deposit you started has not been recorded.',
  });
  const close = () => {
    if (!busy) guard(onClose);
  };
  return (
    <Sheet
      open
      onClose={close}
      title="Take deposit"
      subtitle={[order.number, order.customer_name].filter(Boolean).join(' · ')}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            {busy ? 'Recording…' : 'Record deposit'}
          </Btn>
        </>
      }
    >
      <TakeDepositForm
        formId={formId}
        document={document}
        id={id}
        order={order}
        onBusy={setBusy}
        onDirty={setDirty}
        onTaken={onClose}
      />
      {prompt}
    </Sheet>
  );
}
