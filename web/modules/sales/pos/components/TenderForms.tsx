import type { ReactNode } from 'react';
import { Btn, chromeText, cn, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { parseAmount, roundMoney } from '../lib/checkout';
import { pressPad } from '../lib/keypad';
import { isReferenced, pointsValue, quickCash, REFERENCE_MISSING } from '../lib/tender';
import { paysTheRest, type TillAccount, type TillMethod } from '../lib/tillMethods';
import { NumberPad } from './NumberPad';
import { METHOD_ICON, type Method } from './PaymentParts';

/** The ways to pay this sale, each one tap. */
export function MethodPicker({
  methods,
  value,
  onChange,
}: {
  readonly methods: readonly TillMethod[];
  readonly value: Method;
  readonly onChange: (method: Method) => void;
}) {
  return (
    <div
      role="group"
      aria-label="Payment method"
      className="grid grid-cols-[repeat(auto-fit,minmax(6.5rem,1fr))] gap-2"
    >
      {methods.map((option) => (
        <button
          tabIndex={0}
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          disabled={option.offline}
          onClick={() => onChange(option.value)}
          className={cn(
            chromeText.sm,
            focusRing,
            'flex min-h-12 touch-manipulation items-center justify-center gap-2 rounded-[var(--radius)] border px-2 font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 motion-reduce:transition-none',
            option.value === value
              ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)] text-ink'
              : 'border-edge bg-panel text-ink2 hover:border-[var(--eh-ink)] hover:text-ink',
          )}
        >
          <span aria-hidden="true">{METHOD_ICON[option.value]}</span>
          {option.label}
        </button>
      ))}
    </div>
  );
}

/** Says why some ways to pay are off while the till has no connection. */
export function OfflinePayments({ methods }: { readonly methods: readonly TillMethod[] }) {
  if (!methods.some((m) => m.offline)) return null;
  return (
    <p role="status" className={cn(chromeText.xs, 'm-0 text-ink2')}>
      No connection. On account, store credit, gift cards and points need one, because the server
      holds the balance. Cash, cards, wallets, bank transfers and checks still work.
    </p>
  );
}

type AmountMethod = Exclude<Method, 'gift_card' | 'loyalty' | 'prepaid_order'>;

const AMOUNT_LABEL: Record<AmountMethod, string> = {
  cash: 'Cash received',
  card: 'Amount on the card',
  store_credit: 'Store credit to apply',
  exchange_credit: 'Exchange credit to apply',
  mobile_payment: 'Amount in the wallet',
  bank_transfer: 'Amount transferred',
  check: 'Amount on the check',
  account_credit: 'Amount to charge',
};

const ADD_LABEL: Record<AmountMethod, string> = {
  cash: 'Add cash',
  card: 'Add card',
  store_credit: 'Apply credit',
  exchange_credit: 'Apply exchange',
  mobile_payment: 'Add wallet payment',
  bank_transfer: 'Add transfer',
  check: 'Add check',
  account_credit: 'Add to account',
};

const REFERENCE_FIELD: Partial<Record<AmountMethod, { label: string; placeholder: string }>> = {
  card: { label: 'Terminal reference', placeholder: 'Approval code' },
  mobile_payment: { label: 'Transaction number', placeholder: 'From the wallet message' },
  bank_transfer: { label: 'Transfer reference', placeholder: 'From the bank message' },
  check: { label: 'Check number', placeholder: 'On the check' },
};

const BEFORE_COMPLETING: Partial<Record<AmountMethod, string>> = {
  card: 'Charge the card on its terminal first, then complete the sale here.',
  mobile_payment: 'Check the money reached the shop’s wallet, then complete the sale here.',
  bank_transfer: 'Check the money reached the shop’s bank account, then complete the sale here.',
  check: 'Check the name, the date and the amount on the check, then complete the sale here.',
};

/**
 * How much is paid this way: typed, tapped on the number pad, or, for cash,
 * one of the notes a customer is likely to hand over. Left empty it is
 * `suggested`, the most this way can still pay.
 */
export function AmountForm({
  method,
  amount,
  reference,
  suggested,
  decimals,
  balance,
  account = null,
  money,
  onAmount,
  onReference,
  onAdd,
}: {
  readonly method: AmountMethod;
  readonly amount: string;
  /** The card terminal's approval code, or the wallet, transfer or cheque number. */
  readonly reference: string;
  readonly suggested: number;
  readonly decimals: number;
  /** What the customer's credit still holds, for the ways that spend one. */
  readonly balance?: ReactNode;
  /** What the customer owes and may still charge, when paying on account. */
  readonly account?: TillAccount | null | undefined;
  readonly money: (n: number) => string;
  readonly onAmount: (change: (current: string) => string) => void;
  readonly onReference: (reference: string) => void;
  /** Adds this part of a split payment. */
  readonly onAdd: () => void;
}) {
  const simple = paysTheRest(method);
  const referenceField = REFERENCE_FIELD[method];
  const cashGiven = method === 'cash' ? parseAmount(amount, decimals) : null;
  const difference =
    cashGiven === null || cashGiven <= 0 ? null : roundMoney(cashGiven - suggested, decimals);
  const half = roundMoney(suggested / 2, decimals);
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onAdd();
      }}
    >
      {method === 'cash' && half > 0 && half < suggested && (
        <Btn type="button" size="sm" variant="quiet" onClick={() => onAmount(() => String(half))}>
          Half the remaining balance
        </Btn>
      )}
      {difference !== null && difference !== 0 && (
        <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
          {difference > 0 ? 'Change to give' : 'Left for another payment'} ·{' '}
          {money(Math.abs(difference))}
        </p>
      )}
      {balance && <p className={cn(chromeText.sm, 'text-ink2')}>{balance}</p>}
      <div className={cn('grid gap-2', referenceField ? 'grid-cols-2' : 'grid-cols-1')}>
        <Field
          label={AMOUNT_LABEL[method]}
          hint={simple ? undefined : 'Leave empty for what is left.'}
        >
          <TextInput
            inputMode={simple ? 'none' : 'decimal'}
            className={cn(simple && 'h-14 text-center text-2xl font-semibold tabular-nums')}
            autoComplete="off"
            value={amount}
            autoFocus
            placeholder={money(suggested)}
            onChange={(e) => {
              const { value } = e.target;
              onAmount(() => value);
            }}
          />
        </Field>
        {referenceField && (
          <Field
            label={referenceField.label}
            required={isReferenced(method)}
            hint={isReferenced(method) && !reference.trim() ? REFERENCE_MISSING[method] : undefined}
          >
            <TextInput
              value={reference}
              placeholder={referenceField.placeholder}
              className="h-14"
              autoComplete="off"
              onChange={(e) => onReference(e.target.value)}
            />
          </Field>
        )}
      </div>
      {simple && (
        <NumberPad
          label="Number pad"
          decimals={decimals > 0}
          onKey={(key) => onAmount((current) => pressPad(current, key, decimals))}
        >
          <div className="grid auto-rows-fr gap-1.5">
            {method === 'cash' ? (
              quickCash(suggested, decimals).map((value, i) => (
                <Btn
                  key={value}
                  variant="ghost"
                  className="min-h-9 justify-center text-sm font-semibold"
                  aria-pressed={amount !== '' && Number(amount) === value}
                  onClick={() => onAmount(() => String(value))}
                >
                  {i === 0 ? `Exact ${money(value)}` : money(value)}
                </Btn>
              ))
            ) : method === 'account_credit' && account ? (
              <dl
                aria-label="Customer account"
                className={cn(
                  chromeText.sm,
                  'm-0 grid grid-cols-[1fr_auto] content-center gap-x-3 gap-y-1.5 rounded-[var(--radius)] bg-panel2 p-3',
                )}
              >
                {(
                  [
                    ['Owes now', money(account.owes)],
                    ['Credit limit', account.limit === null ? 'None' : money(account.limit)],
                    [
                      'Can still charge',
                      account.left === null ? 'Your credit rule decides' : money(account.left),
                    ],
                  ] as const
                ).map(([label, value]) => (
                  <div key={label} className="contents">
                    <dt className="text-ink3">{label}</dt>
                    <dd className="erp-num m-0 font-medium text-ink">{value}</dd>
                  </div>
                ))}
              </dl>
            ) : (
              <p
                className={cn(
                  chromeText.sm,
                  'm-0 grid place-items-center rounded-[var(--radius)] bg-panel2 p-3 text-center text-ink2',
                )}
              >
                {BEFORE_COMPLETING[method]}
              </p>
            )}
          </div>
        </NumberPad>
      )}
      <div className="flex flex-wrap items-center justify-end gap-2">
        {simple && (
          <span className={cn(chromeText.xs, 'min-w-0 flex-1 text-ink3')}>
            Splitting the bill? Add this part, then the next one.
          </span>
        )}
        <Btn
          variant={simple ? 'ghost' : 'primary'}
          type="submit"
          className="min-h-10 pointer-coarse:min-h-11"
        >
          {ADD_LABEL[method]}
        </Btn>
      </div>
    </form>
  );
}

/** Loyalty points spent on the sale. */
export function PointsForm({
  available,
  tier,
  rate,
  points,
  maxPoints,
  decimals,
  money,
  onPoints,
  onAdd,
}: {
  readonly available: number;
  readonly tier: string;
  readonly rate: number;
  readonly points: string;
  readonly maxPoints: number;
  readonly decimals: number;
  readonly money: (n: number) => string;
  readonly onPoints: (points: string) => void;
  readonly onAdd: () => void;
}) {
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onAdd();
      }}
    >
      <p className={cn(chromeText.sm, 'text-ink2')}>
        {countOf(available, 'point')}
        {tier ? ` · ${tier}` : ''} · each worth {money(rate)}
      </p>
      <Field label="Points to redeem" hint={`Up to ${formatCount(maxPoints)} on this sale.`}>
        <TextInput
          inputMode="numeric"
          autoComplete="off"
          value={points}
          placeholder={String(maxPoints)}
          onChange={(e) => onPoints(e.target.value)}
        />
      </Field>
      <div className="flex items-center justify-between gap-2">
        <span className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
          Worth {money(pointsValue(Number(points || maxPoints) || 0, rate, decimals))}
        </span>
        <Btn
          variant="primary"
          type="submit"
          className="min-h-10 pointer-coarse:min-h-11"
          disabled={maxPoints <= 0}
        >
          Redeem points
        </Btn>
      </div>
    </form>
  );
}
