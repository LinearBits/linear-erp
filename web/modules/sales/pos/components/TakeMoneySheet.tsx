import { useState } from 'react';
import {
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  TextInput,
} from '@linearbits/sdk/ui';
import {
  depositAmount,
  startingDeposit,
  type Deposit,
  type OrderDeposits,
} from '@erp/kit/deposits';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { currencyDecimals } from '../lib/checkout';
import { errorText } from '../lib/errors';
import { openDrawerForCash, type TillOrderResult } from '../lib/orderSlip';
import { isReferenced } from '../lib/tender';
import {
  invalidateTillOrders,
  referenceProblem,
  tillPayload,
  type TillOrderRef,
} from '../lib/tillOrders';
import { useAttemptKey } from '../lib/usePos';
import { useFieldErrors } from './focusHelpers';
import { SheetForm } from './TillSheetParts';

export type Methods = readonly { readonly value: string; readonly label: string }[];

/** How money moves at the till, and the number on it when it is no cash or card. */
export function MethodFields({
  label,
  methods,
  method,
  reference,
  referenceError,
  onMethod,
  onReference,
}: {
  readonly label: string;
  readonly methods: Methods;
  readonly method: string;
  readonly reference: string;
  readonly referenceError?: string | undefined;
  readonly onMethod: (method: string) => void;
  readonly onReference: (reference: string) => void;
}) {
  return (
    <>
      {methods.length <= 5 ? (
        <div className="flex flex-col gap-1.5">
          <span className={cn(chromeText.sm, 'font-medium text-ink')}>{label}</span>
          <PillChoiceGroup
            aria-label={label}
            value={method}
            onChange={onMethod}
            options={methods.map((option) => ({ value: option.value, label: option.label }))}
          />
        </div>
      ) : (
        <Field label={label} required>
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            name="payment_method"
            value={method}
            onChange={(e) => onMethod(e.target.value)}
          >
            {methods.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </Field>
      )}
      {isReferenced(method) && (
        <Field label="Transfer, wallet or check number" required error={referenceError}>
          <TextInput
            placeholder="TRF-20418"
            name="reference"
            maxLength={120}
            autoComplete="off"
            required
            value={reference}
            onChange={(e) => onReference(e.target.value)}
          />
        </Field>
      )}
    </>
  );
}

/** Takes money at the till for an order, a quotation or goods set aside. */
export function TakeMoneySheet({
  session,
  target,
  order,
  methods,
  onClose,
  onDone,
}: {
  readonly session: ErpRecord;
  readonly target: TillOrderRef;
  readonly order: OrderDeposits;
  readonly methods: Methods;
  readonly onClose: () => void;
  readonly onDone: (result: TillOrderResult) => void;
}) {
  const decimals = currencyDecimals(order.currency);
  const attempt = useAttemptKey('deposit');
  const [start] = useState(() =>
    order.layaway ? order.left_to_pay.toFixed(decimals) : startingDeposit(order, decimals),
  );
  const [amount, setAmount] = useState(start);
  const [method, setMethod] = useState(methods[0]?.value ?? 'cash');
  const [reference, setReference] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'amount' | 'reference'>();
  const money = (n: number) => formatMoney(n, order.currency || undefined);

  const submit = async () => {
    const typed = depositAmount(amount, order.left_to_pay, order.currency, decimals);
    if ('error' in typed) return fields.fail('amount', typed.error);
    const missing = referenceProblem({ method, reference });
    if (missing) return fields.fail('reference', missing);
    fields.clear();
    setBusy(true);
    setError(null);
    const payload = {
      ...tillPayload(session, target, {
        method,
        reference: isReferenced(method) ? reference : '',
      }),
      amount: typed.amount,
    };
    try {
      await callErpFunction<{ deposit: Deposit }>('takeOrderDeposit', {
        ...payload,
        idempotency_key: attempt.keyFor(JSON.stringify(payload)),
      });
      attempt.done();
      openDrawerForCash(method);
      invalidateTillOrders();
      onDone({
        said: `${money(typed.amount)} taken.`,
        event: { kind: 'paid', amount: typed.amount, method },
      });
    } catch (err) {
      setError(errorText(err, 'The payment was not recorded. Try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      title="Take payment"
      subtitle={[order.number, order.customer_name].filter(Boolean).join(' · ')}
      submitLabel="Take payment"
      busy={busy}
      dirty={amount !== start || reference.trim() !== ''}
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {`${money(order.left_to_pay)} of ${money(order.total)} is left to pay. The money is kept for this ${target.document === 'order' ? 'order' : 'quotation'} only.`}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-col gap-1.5">
        <Field
          label="Amount"
          required
          error={fields.errorOf('amount')}
          hint={
            order.asked_left > 0 && !order.layaway
              ? `${money(order.asked_left)} of the deposit asked for is still to come.`
              : undefined
          }
        >
          <TextInput
            name="amount"
            inputMode="decimal"
            autoComplete="off"
            required
            autoFocus
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
          />
        </Field>
        {order.left_to_pay > 0 && (
          <QuickFillChips
            label="Quick payment amounts"
            activeValue={amount}
            onPick={setAmount}
            options={[
              ...(order.asked_left > 0 && !order.layaway && order.asked_left < order.left_to_pay
                ? [
                    {
                      label: `Deposit ${money(order.asked_left)}`,
                      value: order.asked_left.toFixed(decimals),
                    },
                  ]
                : []),
              {
                label: '50%',
                value: (order.left_to_pay * 0.5).toFixed(decimals),
              },
              {
                label: 'Full balance',
                value: order.left_to_pay.toFixed(decimals),
              },
            ]}
          />
        )}
      </div>
      <MethodFields
        label="How it is paid"
        methods={methods}
        method={method}
        reference={reference}
        referenceError={fields.errorOf('reference')}
        onMethod={setMethod}
        onReference={setReference}
      />
    </SheetForm>
  );
}
