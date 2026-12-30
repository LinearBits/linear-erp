import { useState } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, TextInput } from '@linearbits/sdk/ui';
import { depositAmount } from '@erp/kit/deposits';
import { isIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import type { CartLine } from '../lib/cart';
import { currencyDecimals, roundMoney } from '../lib/checkout';
import { businessDay } from '../lib/endOfDay';
import { errorText } from '../lib/errors';
import { openDrawerForCash } from '../lib/orderSlip';
import { isReferenced } from '../lib/tender';
import type { TillTenders } from '../lib/posApi';
import {
  depositMethods,
  invalidateTillOrders,
  layawayLines,
  layawaySplit,
  referenceProblem,
  type LayawayQuote,
  type TillOrder,
} from '../lib/tillOrders';
import { useAttemptKey } from '../lib/usePos';
import { useFieldErrors } from './focusHelpers';
import { MethodFields } from './TakeMoneySheet';
import { refusalReason, SheetForm } from './TillSheetParts';

/** The order just set aside, and the first payment taken for it. */
export interface SetAside {
  readonly id: string;
  readonly depositId: string;
}

/**
 * Sets the goods of the order in hand aside for its customer: the server's
 * price of them, the first payment, and the last day to pay the rest.
 * `problem` says why this order cannot be set aside.
 */
export function LayawaySheet({
  session,
  lines,
  customerId,
  customerName,
  accepted,
  promotions,
  problem,
  onClose,
  onDone,
}: {
  readonly session: ErpRecord;
  readonly lines: readonly CartLine[];
  readonly customerId: string;
  readonly customerName: string;
  readonly accepted: TillTenders | null | undefined;
  /** Whether the order in hand gets a promotion, which goods set aside do not. */
  readonly promotions: boolean;
  readonly problem: string | null;
  readonly onClose: () => void;
  readonly onDone: (made: SetAside) => void;
}) {
  const goods = layawayLines(lines);
  const asked = {
    register_id: String(session['register_id'] ?? ''),
    session_id: String(session.id ?? ''),
    customer_id: customerId,
    lines: goods,
  };
  const quote = useErpResource(
    problem ? null : `pos:till-orders:quote:${JSON.stringify(asked)}`,
    (signal) => callErpFunction<LayawayQuote>('quoteLayaway', asked, signal),
  );
  if (problem || !quote.data)
    return (
      <Sheet
        open
        onClose={onClose}
        title="Set goods aside"
        subtitle={customerName || undefined}
        footer={<Btn onClick={onClose}>Close</Btn>}
      >
        {problem ? (
          <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
            {problem}
          </p>
        ) : quote.error ? (
          <LoadFailed
            title="These goods cannot be set aside."
            error={quote.error}
            onRetry={quote.reload}
          />
        ) : (
          <Skeleton className="h-40 w-full" ariaLabel="Working out the price" />
        )}
      </Sheet>
    );
  return (
    <LayawayForm
      key={JSON.stringify([asked, quote.data.currency, quote.data.total])}
      asked={asked}
      quote={quote.data}
      customerName={customerName}
      accepted={accepted}
      promotions={promotions}
      onRequote={quote.reload}
      refreshing={quote.loading}
      refreshError={quote.lastError ?? null}
      onClose={onClose}
      onDone={onDone}
    />
  );
}

function LayawayForm({
  asked,
  quote,
  customerName,
  accepted,
  promotions,
  onRequote,
  refreshing,
  refreshError,
  onClose,
  onDone,
}: {
  readonly asked: Readonly<Record<string, unknown>>;
  readonly quote: LayawayQuote;
  readonly customerName: string;
  readonly accepted: TillTenders | null | undefined;
  readonly promotions: boolean;
  readonly onRequote: () => void;
  readonly refreshing: boolean;
  readonly refreshError: string | null;
  readonly onClose: () => void;
  readonly onDone: (made: SetAside) => void;
}) {
  const decimals = currencyDecimals(quote.currency);
  const methods = depositMethods(accepted);
  const attempt = useAttemptKey('layaway');
  const zone = useErpCompany()?.timezone;
  const today = businessDay(new Date(), zone);
  const start = quote.first_payment > 0 ? quote.first_payment.toFixed(decimals) : '';
  const [amount, setAmount] = useState(start);
  const [method, setMethod] = useState(methods[0]?.value ?? '');
  const [reference, setReference] = useState('');
  const [day, setDay] = useState(quote.collect_by);
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'amount' | 'reference' | 'day'>();
  const money = (n: number) => formatMoney(n, quote.currency || undefined);
  const typed = depositAmount(amount, quote.total, quote.currency, decimals);
  const validPayment =
    'amount' in typed && typed.amount >= quote.first_payment ? typed.amount : null;
  const split =
    validPayment === null ? null : layawaySplit(validPayment, quote.keep_percent, decimals);
  const methodAvailable = methods.some((option) => option.value === method);
  const changeAmount = (next: string) => {
    fields.clear();
    setAmount(next);
  };
  const changeDay = (next: string) => {
    fields.clear();
    setDay(next);
  };

  const submit = async () => {
    if (busy || refreshing || refreshError || !methodAvailable) return;
    if ('error' in typed) return fields.fail('amount', typed.error);
    if (typed.amount < quote.first_payment)
      return fields.fail('amount', `The first payment is at least ${money(quote.first_payment)}.`);
    const missing = referenceProblem({ method, reference });
    if (missing) return fields.fail('reference', missing);
    if (!isIsoDay(day) || day < businessDay(new Date(), zone) || day > quote.collect_by)
      return fields.fail('day', 'Choose a day from today to the last day the shop gives.');
    fields.clear();
    setBusy(true);
    setError(null);
    const payload = {
      ...asked,
      total: quote.total,
      collect_by: day,
      amount: typed.amount,
      payment_method: method,
      ...(isReferenced(method) ? { reference: reference.trim() } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
    };
    try {
      const made = await callErpFunction<TillOrder & { readonly deposit: { readonly id: string } }>(
        'createLayaway',
        { ...payload, idempotency_key: attempt.keyFor(JSON.stringify(payload)) },
      );
      attempt.done();
      openDrawerForCash(method);
      invalidateTillOrders();
      onDone({ id: made.order.sales_order_id ?? '', depositId: made.deposit.id });
    } catch (err) {
      setError(errorText(err, 'The goods were not set aside. Try again.'));
      if (refusalReason(err) === 'total_changed') onRequote();
    } finally {
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      title="Set goods aside"
      subtitle={customerName || undefined}
      submitLabel="Set aside and take payment"
      busy={busy || refreshing}
      dirty={
        amount !== start ||
        day !== quote.collect_by ||
        notes.trim() !== '' ||
        method !== (methods[0]?.value ?? '') ||
        reference.trim() !== ''
      }
      formRef={fields.formRef}
      onSubmit={() => void submit()}
    >
      <ul aria-label="Goods to set aside" className="m-0 flex list-none flex-col gap-1 p-0">
        {quote.lines.map((line) => (
          <li key={line.line} className={cn(chromeText.sm, 'flex justify-between gap-3 text-ink')}>
            <span className="min-w-0 break-words">
              {`${formatQuantity(line.quantity)} × ${line.name}`}
            </span>
            <span className="erp-num shrink-0">{money(line.total)}</span>
          </li>
        ))}
      </ul>
      <dl className={cn(chromeText.sm, 'm-0 flex flex-col gap-1 border-t border-edge pt-2')}>
        {quote.tax > 0 && (
          <div className="flex justify-between gap-3">
            <dt className="text-ink3">Tax</dt>
            <dd className="erp-num m-0 text-ink">{money(quote.tax)}</dd>
          </div>
        )}
        <div className="flex justify-between gap-3 font-semibold text-ink">
          <dt>Total</dt>
          <dd className="erp-num m-0">{money(quote.total)}</dd>
        </div>
      </dl>
      {promotions && (
        <p className={cn(chromeText.xs, 'm-0 text-warn')}>
          Promotions are not taken off goods set aside. This is the full price.
        </p>
      )}
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        {`The goods stay in the shop until they are paid in full. ${
          quote.keep_percent > 0
            ? `If the customer cancels, the shop keeps ${formatQuantity(quote.keep_percent)}% of what was paid.`
            : 'If the customer cancels, everything paid goes back.'
        }`}
      </p>
      {refreshError && (
        <LoadFailed
          title="Could not refresh the layaway price."
          error={refreshError}
          onRetry={onRequote}
        />
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field
        label="First payment"
        required
        error={fields.errorOf('amount')}
        hint={quote.first_payment > 0 ? `At least ${money(quote.first_payment)}.` : undefined}
      >
        <TextInput
          name="amount"
          inputMode="decimal"
          autoComplete="off"
          required
          autoFocus
          value={amount}
          onChange={(e) => changeAmount(e.target.value)}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        {start && (
          <Btn
            size="sm"
            variant="quiet"
            type="button"
            disabled={busy}
            onClick={() => changeAmount(start)}
          >
            Minimum {money(quote.first_payment)}
          </Btn>
        )}
        <Btn
          size="sm"
          variant="quiet"
          type="button"
          disabled={busy}
          onClick={() => changeAmount(quote.total.toFixed(decimals))}
        >
          Pay in full
        </Btn>
      </div>
      {validPayment !== null && split && (
        <div aria-live="polite" className={cn(chromeText.sm, 'text-ink2')}>
          <p className="m-0">
            Remaining balance {money(roundMoney(quote.total - validPayment, decimals))}
          </p>
          {quote.keep_percent > 0 && (
            <p className="m-0">
              If cancelled now, the shop keeps {money(split.kept)} and returns {money(split.back)}.
            </p>
          )}
        </div>
      )}
      {!methodAvailable && (
        <ErpFormError>
          {methods.length
            ? 'Choose an available payment method.'
            : 'No payment method is available at this till.'}
        </ErpFormError>
      )}
      <MethodFields
        label="How it is paid"
        methods={methods}
        method={method}
        reference={reference}
        referenceError={fields.errorOf('reference')}
        onMethod={setMethod}
        onReference={setReference}
      />
      <Field label="Pay the rest and collect by" required error={fields.errorOf('day')}>
        <TextInput
          type="date"
          name="collect_by"
          required
          min={today}
          max={quote.collect_by}
          value={day}
          onChange={(e) => changeDay(e.target.value)}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Btn
          size="sm"
          variant="quiet"
          type="button"
          disabled={busy || today > quote.collect_by}
          onClick={() => changeDay(today)}
        >
          Today
        </Btn>
        <Btn
          size="sm"
          variant="quiet"
          type="button"
          disabled={busy}
          onClick={() => changeDay(quote.collect_by)}
        >
          Latest allowed date
        </Btn>
      </div>
      <Field label="Notes">
        <TextArea
          placeholder="Picks it up before the holidays."
          rows={2}
          name="notes"
          maxLength={500}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
        />
      </Field>
    </SheetForm>
  );
}
