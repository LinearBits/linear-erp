import { useState } from 'react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { errorText } from '@erp/components/useEntityTableParams';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { inEntryBatches, type EntriesResponse } from '../lib/approval';
import { payOutRefusal, type PayOut } from '../lib/payOut';

type Method = 'cash' | 'bank';

/**
 * Records one employee's approved commission as paid, all of it in one
 * request: an adjustment that takes commission back is only paid together
 * with commission that covers it.
 */
export function PayOutSheet({
  payOut,
  name,
  money,
  onPaid,
  onClose,
}: {
  readonly payOut: PayOut;
  readonly name: string;
  readonly money: (value: number) => string;
  /** Entries may have been paid, also when the server refused some. */
  readonly onPaid: () => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  // What was on screen when it opened: the list behind it may refresh meanwhile.
  const [asked] = useState(payOut);
  const [method, setMethod] = useState<Method>('cash');
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [settled, setSettled] = useState(false);

  const pay = async () => {
    if (busy || settled) return;
    setBusy(true);
    setRefusal(null);
    try {
      const response = await inEntryBatches(asked.ids, (ids) =>
        callErpFunction<EntriesResponse | null>('markCommissionEntriesPaid', {
          ids,
          payment_method: method,
        }),
      );
      const refused = payOutRefusal(response, asked.ids.length);
      if (refused) {
        setRefusal(refused);
        setSettled(true);
        return;
      }
      toast.push(`Paid ${name} ${money(asked.net)}.`, 'success');
      onClose();
    } catch (err) {
      setRefusal(errorText(err, 'The payout was not recorded. Try again.'));
    } finally {
      onPaid();
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : onClose}
      title={`Pay out ${name}`}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={onClose}>
            {settled ? 'Close' : 'Cancel'}
          </Btn>
          {!settled && (
            <Btn variant="primary" loading={busy} onClick={() => void pay()}>
              {`Record ${money(asked.net)} as paid`}
            </Btn>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {refusal && <ErpFormError>{refusal}</ErpFormError>}
        <div>
          <p className={cn(chromeText.title, 'erp-num m-0 text-ink')}>{money(asked.net)}</p>
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {`${countOf(asked.ids.length, 'approved entry', 'approved entries')}, less anything taken back.`}
          </p>
        </div>
        <Segments<Method>
          label="Paid by"
          value={method}
          onChange={setMethod}
          options={[
            { value: 'cash', label: 'Cash' },
            { value: 'bank', label: 'Bank' },
          ]}
        />
      </div>
    </Sheet>
  );
}
