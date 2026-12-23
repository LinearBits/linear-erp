import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { depositDocument, type DepositDocument, type DepositUse } from '@erp/kit/deposits';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateAfterDeposit } from '@erp/components/DepositFields';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '../lib/format';

/** Takes back the decision to keep part of a deposit. */
export function ReturnKeptDialog({
  document,
  id,
  currency,
  use,
  onClose,
}: {
  readonly document: DepositDocument;
  readonly id: string;
  readonly currency: string;
  readonly use: DepositUse;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const amount = formatMoney(use.amount, currency);
  const run = async () => {
    setBusy(true);
    try {
      await callErpFunction('returnKeptDeposit', {
        ...depositDocument(document, id),
        use_id: use.id,
      });
      invalidateAfterDeposit();
      toast.push(`${amount} is held for the customer again`, 'success');
      onClose();
    } catch (err) {
      toast.push(errorText(err, 'That did not go through. Try again.'), 'error');
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open
      title="Hold this deposit again?"
      body={`${amount} comes off ${use.account_name || 'the income account'} and is held for the customer again, to use on an invoice or refund.`}
      confirmLabel="Hold it again"
      tone="primary"
      busy={busy}
      onConfirm={() => void run()}
      onClose={() => !busy && onClose()}
    />
  );
}
