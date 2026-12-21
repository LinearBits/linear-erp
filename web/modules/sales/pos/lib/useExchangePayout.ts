import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { approvalNeedFrom, type ApprovalNeed } from './approval';
import { errorText } from './errors';
import { getSaleExchangeCredit, refundExchangeCredit } from './posResolutionApi';

/** Credit just given back, for the cashier to hand over. */
export interface ExchangePaidOut {
  readonly saleId: string;
  readonly amount: number;
  readonly method: 'cash' | 'store_credit';
}

/**
 * Exchange credit earlier returns left on a sale, and paying it out of this
 * till in cash or to store credit. A failed payout goes to `onError`, which
 * each new payout clears first. A payout over the cashier's refund limit asks
 * for a manager's approval (`approval`) and retries with it.
 */
export function useExchangePayout({
  session,
  saleId,
  onError,
}: {
  readonly session: ErpRecord;
  readonly saleId: string;
  readonly onError: (message: string | null) => void;
}) {
  const toast = useToast();
  const credit = useErpResource(saleId ? `pos:exchange-credit:${saleId}` : null, (signal) =>
    getSaleExchangeCredit(saleId, signal),
  );
  const [payingId, setPayingId] = useState<string | null>(null);
  const [paidOut, setPaidOut] = useState<ExchangePaidOut | null>(null);
  const [approval, setApproval] = useState<{
    readonly need: ApprovalNeed;
    readonly retry: (token: string) => void;
  } | null>(null);

  const payout = async (
    returnId: string,
    method: 'cash' | 'store_credit',
    tokens: Readonly<Record<string, string>> = {},
  ) => {
    const amount = credit.data?.credits.find((c) => c.returnId === returnId)?.amount ?? 0;
    setPayingId(returnId);
    setPaidOut(null);
    setApproval(null);
    onError(null);
    try {
      await refundExchangeCredit({
        returnId,
        refundMethod: method,
        registerId: String(session['register_id'] ?? ''),
        sessionId: String(session.id ?? ''),
        approvalToken: tokens['approval_token'],
        cashRefundApprovalToken: tokens['cash_refund_approval_token'],
      });
      setPaidOut({ saleId, amount, method });
      toast.push(
        method === 'store_credit'
          ? 'Exchange credit issued to store credit'
          : 'Exchange credit paid out in cash',
        'success',
      );
      invalidateErpResources(`pos:exchange-credit:${saleId}`);
      invalidateErpResources('entity:Return:');
      invalidateErpResources('entity:CashierSession:');
      invalidateErpResources('pos:shift-report:');
      invalidateErpResources('pos:till-summary:');
    } catch (err) {
      const message = errorText(err, 'Could not refund the exchange credit.');
      const need = approvalNeedFrom(err, { saleId });
      if (need) {
        onError(need.refused ? null : `${message}.`);
        setApproval({
          need,
          retry: (token) => void payout(returnId, method, { ...tokens, [need.tokenField]: token }),
        });
      } else onError(message);
    } finally {
      setPayingId(null);
    }
  };

  return {
    credit,
    payingId,
    payout,
    approval,
    paidOut: paidOut?.saleId === saleId ? paidOut : null,
  };
}
