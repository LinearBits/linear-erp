import { useState } from 'react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { errorText } from '@erp/components/useEntityTableParams';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { OpenTillField, type OpenTill } from '@erp/components/OpenTillField';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { inEntryBatches, type EntriesResponse } from '../lib/approval';
import { payOutRefusal, type PayOut } from '../lib/payOut';

type Method = 'till' | 'cash' | 'bank';

const WITH_TILLS = [
  { value: 'till', label: 'Cash from a till' },
  { value: 'cash', label: 'Other cash' },
  { value: 'bank', label: 'Bank' },
] as const;
const WITHOUT_TILLS = [
  { value: 'cash', label: 'Cash' },
  { value: 'bank', label: 'Bank' },
] as const;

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
  const can = useErpCan();
  const moduleOn = useBackendModuleOn();
  const tills = moduleOn('pos') && can('cashier_sessions:view');
  const [method, setMethod] = useState<Method>(tills ? 'till' : 'cash');
  const [till, setTill] = useState<OpenTill | null>(null);
  const [tillMissing, setTillMissing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [settled, setSettled] = useState(false);

  const pay = async () => {
    if (busy || settled) return;
    if (method === 'till' && !till) {
      setTillMissing(true);
      return;
    }
    setBusy(true);
    setRefusal(null);
    try {
      const response = await inEntryBatches(asked.ids, (ids) =>
        callErpFunction<EntriesResponse | null>('markCommissionEntriesPaid', {
          ids,
          payment_method: method === 'bank' ? 'bank' : 'cash',
          ...(method === 'till' && till
            ? { register_id: till.registerId, session_id: till.sessionId }
            : {}),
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
      if (method === 'till') {
        invalidateErpResources('entity:CashierSession:');
        invalidateErpResources('entity:CashMovement:');
      }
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
          options={tills ? WITH_TILLS : WITHOUT_TILLS}
        />
        {method === 'till' && (
          <OpenTillField
            label="Till"
            value={till}
            error={tillMissing && !till ? 'Choose the till the cash comes out of.' : undefined}
            instead="other cash or bank"
            onChange={setTill}
          />
        )}
        {tills && method === 'cash' && (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            From the safe or petty cash. No till is changed.
          </p>
        )}
      </div>
    </Sheet>
  );
}
