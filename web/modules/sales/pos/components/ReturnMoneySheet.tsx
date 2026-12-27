import { useState } from 'react';
import { chromeText, cn, Field, TextArea, TextInput } from '@linearbits/sdk/ui';
import { depositAmount, type OrderDeposits } from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { approvalNeedFrom, type ApprovalNeed } from '../lib/approval';
import { currencyDecimals } from '../lib/checkout';
import { errorText } from '../lib/errors';
import { openDrawerForCash, type TillOrderResult } from '../lib/orderSlip';
import { isReferenced } from '../lib/tender';
import {
  invalidateTillOrders,
  layawaySplit,
  referenceProblem,
  tillPayload,
  type TillOrderRef,
} from '../lib/tillOrders';
import { useAttemptKey } from '../lib/usePos';
import { useFieldErrors } from './focusHelpers';
import { MethodFields, type Methods } from './TakeMoneySheet';
import { SheetForm } from './TillSheetParts';

/**
 * Pays money held for an order back at the till, or cancels goods set aside:
 * they go back on sale and the shop keeps only what was agreed. A manager
 * approves what the cashier's role may not pay back alone.
 */
export function ReturnMoneySheet({
  session,
  target,
  order,
  methods,
  cancelling,
  onClose,
  onDone,
}: {
  readonly session: ErpRecord;
  readonly target: TillOrderRef;
  readonly order: OrderDeposits;
  readonly methods: Methods;
  /** Cancels goods set aside instead of paying a deposit back. */
  readonly cancelling: boolean;
  readonly onClose: () => void;
  readonly onDone: (result: TillOrderResult) => void;
}) {
  const decimals = currencyDecimals(order.currency);
  const attempt = useAttemptKey(cancelling ? 'layaway-cancel' : 'deposit-refund');
  const free = Math.max(order.held - order.awaiting_refund, 0);
  const { kept, back } = layawaySplit(
    order.held,
    cancelling ? (order.layaway?.keep_percent ?? 0) : 0,
    decimals,
  );
  const [amount, setAmount] = useState(free.toFixed(decimals));
  const [method, setMethod] = useState(methods[0]?.value ?? 'cash');
  const [reference, setReference] = useState('');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [approval, setApproval] = useState<ApprovalNeed | null>(null);
  const fields = useFieldErrors<'amount' | 'reference' | 'reason'>();
  const money = (n: number) => formatMoney(n, order.currency || undefined);
  const paysBack = !cancelling || back > 0;

  const submit = async (approvalToken?: string) => {
    const typed = cancelling
      ? { amount: back }
      : depositAmount(amount, free, order.currency, decimals);
    if ('error' in typed) return fields.fail('amount', typed.error);
    const missing = paysBack ? referenceProblem({ method, reference }) : null;
    if (missing) return fields.fail('reference', missing);
    if (!reason.trim())
      return fields.fail(
        'reason',
        cancelling ? 'Say why it is cancelled.' : 'Say why the money goes back.',
      );
    fields.clear();
    setBusy(true);
    setApproval(null);
    setError(null);
    const payload = {
      ...tillPayload(
        session,
        target,
        paysBack ? { method, reference: isReferenced(method) ? reference : '' } : undefined,
      ),
      ...(cancelling ? {} : { amount: typed.amount }),
      reason: reason.trim(),
    };
    try {
      await callErpFunction(cancelling ? 'cancelLayaway' : 'refundOrderDeposit', {
        ...payload,
        idempotency_key: attempt.keyFor(JSON.stringify(payload)),
        ...(approvalToken ? { approval_token: approvalToken } : {}),
      });
      attempt.done();
      if (paysBack) openDrawerForCash(method);
      invalidateTillOrders();
      const returned = typed.amount > 0 ? `${money(typed.amount)} paid back.` : '';
      onDone({
        said: cancelling
          ? ['Cancelled. The goods are back on sale.', returned].filter(Boolean).join(' ')
          : returned,
        event: cancelling
          ? { kind: 'cancelled', amount: typed.amount, method, kept }
          : { kind: 'standing' },
      });
    } catch (err) {
      const need = approvalNeedFrom(err);
      if (need?.action === 'refund_deposit') setApproval(need);
      else
        setError(
          errorText(
            err,
            cancelling
              ? 'It was not cancelled. Try again.'
              : 'The money was not paid back. Try again.',
          ),
        );
    } finally {
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      approval={
        approval
          ? {
              need: approval,
              session,
              reason: [order.number, order.customer_name, reason.trim()]
                .filter(Boolean)
                .join(' · '),
              money,
              onApproved: (token) => void submit(token),
              onEdit: () => setApproval(null),
            }
          : undefined
      }
      title={cancelling ? 'Cancel this layaway' : 'Pay money back'}
      subtitle={[order.number, order.customer_name].filter(Boolean).join(' · ')}
      submitLabel={
        cancelling
          ? back > 0
            ? `Cancel and pay back ${money(back)}`
            : 'Cancel the layaway'
          : 'Pay back'
      }
      busy={busy}
      dirty={reason.trim() !== '' || reference.trim() !== ''}
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {!cancelling
          ? `${money(free)} is held for this order. The order stays open.`
          : order.held <= 0
            ? 'The goods go back on sale. Nothing is held to pay back.'
            : kept > 0
              ? `The goods go back on sale. Of the ${money(order.held)} paid, the shop keeps ${money(kept)} (${formatQuantity(order.layaway?.keep_percent ?? 0)}%, as agreed when they were set aside) and pays back ${money(back)}.`
              : `The goods go back on sale and the customer gets back all of the ${money(order.held)} paid.`}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      {!cancelling && (
        <Field label="Amount" required error={fields.errorOf('amount')}>
          <TextInput
            name="amount"
            inputMode="decimal"
            autoComplete="off"
            required
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
          />
        </Field>
      )}
      {paysBack && (
        <MethodFields
          label="How it is paid back"
          methods={methods}
          method={method}
          reference={reference}
          referenceError={fields.errorOf('reference')}
          onMethod={setMethod}
          onReference={setReference}
        />
      )}
      <Field label="Reason" required error={fields.errorOf('reason')}>
        <TextArea
          placeholder="The item arrived damaged."
          rows={2}
          name="reason"
          required
          maxLength={500}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </Field>
    </SheetForm>
  );
}
