import { chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import type { Kind } from '../lib/paymentForm';
import type { WithholdingField } from '../lib/withholding';
import type { PaymentWithholdingState } from './usePaymentWithholding';

/**
 * The tax deducted from a payment: which type, from what amount, and what is
 * left to move as cash. Shown only to a company that entered withholding types.
 */
export function PaymentWithholdingFields({
  kind,
  currency,
  state,
  invalid,
}: {
  readonly kind: Kind;
  readonly currency: string | undefined;
  readonly state: PaymentWithholdingState;
  readonly invalid: { readonly field: WithholdingField; readonly error: string } | null;
}) {
  const { types, draft, edit } = state;
  if (state.error) {
    return <LoadFailed quiet what="the tax to deduct" error={state.error} onRetry={state.retry} />;
  }
  if (types.length === 0) return null;
  const errorOf = (field: WithholdingField) =>
    invalid?.field === field ? invalid.error : undefined;
  return (
    <>
      <Field
        label="Withholding tax"
        hint={
          kind === 'receipt'
            ? 'Tax the customer kept back from this payment. The invoice is still settled in full.'
            : 'Tax you keep back from the supplier and owe to the tax authority. The bill is still settled in full.'
        }
      >
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          name="withholding_type_id"
          value={draft.typeId}
          onChange={(e) => edit({ typeId: e.target.value })}
        >
          <option value="">No tax deducted</option>
          {types.map((type) => (
            <option key={type.id} value={type.id}>
              {`${type.name} (${type.rate}%)`}
            </option>
          ))}
        </select>
      </Field>
      {draft.typeId && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="Amount before VAT" error={errorOf('withholding_base')}>
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              name="withholding_base"
              value={draft.base}
              onChange={(e) => edit({ base: e.target.value })}
            />
          </Field>
          <Field label="Tax deducted" error={errorOf('withholding_amount')}>
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              name="withholding_amount"
              value={draft.tax}
              onChange={(e) => edit({ base: draft.base, tax: e.target.value })}
            />
          </Field>
        </div>
      )}
      <p className={cn(chromeText.sm, 'text-ink2')} role="status">
        {state.pending
          ? 'Working out the tax…'
          : draft.typeId
            ? `${formatMoney(draft.net, currency)} ${kind === 'receipt' ? 'comes in' : 'goes out'}, after the tax.`
            : state.belowMinimum
              ? 'No tax: the amount is below the smallest one the tax applies to.'
              : 'The whole amount is paid.'}
      </p>
    </>
  );
}
