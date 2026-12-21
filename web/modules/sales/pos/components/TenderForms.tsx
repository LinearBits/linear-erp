import type { ReactNode } from 'react';
import { Btn, chromeText, cn, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { pressPad } from '../lib/keypad';
import { pointsValue, quickCash } from '../lib/tender';
import { NumberPad } from './NumberPad';
import { METHOD_ICON, type Method } from './PaymentParts';

/** The ways to pay this sale, each one tap. */
export function MethodPicker({
  methods,
  value,
  onChange,
}: {
  readonly methods: readonly { readonly value: Method; readonly label: string }[];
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
          onClick={() => onChange(option.value)}
          className={cn(
            chromeText.sm,
            focusRing,
            'flex min-h-12 touch-manipulation items-center justify-center gap-2 rounded-[var(--radius)] border px-2 font-medium transition-colors motion-reduce:transition-none',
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

type AmountMethod = Exclude<Method, 'gift_card' | 'loyalty'>;

const AMOUNT_LABEL: Record<AmountMethod, string> = {
  cash: 'Cash received',
  card: 'Amount on the card',
  store_credit: 'Store credit to apply',
  exchange_credit: 'Exchange credit to apply',
};

const ADD_LABEL: Record<AmountMethod, string> = {
  cash: 'Add cash',
  card: 'Add card',
  store_credit: 'Apply credit',
  exchange_credit: 'Apply exchange',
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
  money,
  onAmount,
  onReference,
  onAdd,
}: {
  readonly method: AmountMethod;
  readonly amount: string;
  /** The card terminal's approval code. */
  readonly reference: string;
  readonly suggested: number;
  readonly decimals: number;
  /** What the customer's credit still holds, for the ways that spend one. */
  readonly balance?: ReactNode;
  readonly money: (n: number) => string;
  readonly onAmount: (change: (current: string) => string) => void;
  readonly onReference: (reference: string) => void;
  /** Adds this part of a split payment. */
  readonly onAdd: () => void;
}) {
  const simple = method === 'cash' || method === 'card';
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onAdd();
      }}
    >
      {balance && <p className={cn(chromeText.sm, 'text-ink2')}>{balance}</p>}
      <div className={cn('grid gap-2', method === 'card' ? 'grid-cols-2' : 'grid-cols-1')}>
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
        {method === 'card' && (
          <Field label="Terminal reference">
            <TextInput
              value={reference}
              placeholder="Approval code"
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
            ) : (
              <p
                className={cn(
                  chromeText.sm,
                  'm-0 grid place-items-center rounded-[var(--radius)] bg-panel2 p-3 text-center text-ink2',
                )}
              >
                Charge the card on its terminal first, then complete the sale here.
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
