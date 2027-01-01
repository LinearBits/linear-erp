import { useEffect, useEffectEvent, useId, useRef, useState } from 'react';
import { CheckCircle2Icon, CloudOffIcon, MinusIcon, PlusIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { formatPercent, formatQuantity } from '@erp/kit/format';
import { NO_PICKS } from '@erp/kit/trackingPicks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { ErpSwitch } from '@erp/components/PageKit';
import { TrackingPicker } from '@erp/components/SellableTracking';
import { parseAmount } from '../lib/checkout';
import { formatMeasure, roundMeasure, type MeasuredUnit } from '../lib/measured';
import type { ReturnPolicyResult } from '../lib/posPolicies';
import type { SaleExchangeCreditSummary } from '../lib/posResolutionApi';
import type { ExchangePaidOut } from '../lib/useExchangePayout';
import {
  RETURN_CONDITIONS,
  refundedThrough,
  refundLabel,
  returnedUnits,
  returnedUnitsError,
  type ReturnCondition,
  type ReturnPick,
  type ReturnPreview,
  type ReturnRefund,
  type SaleLine,
} from '../lib/returns';

type Money = (n: number) => string;

export interface ReturnDoneSummary {
  /** Saved to the offline queue: it books when the till reconnects. */
  readonly offline?: boolean | undefined;
  readonly returnId?: string | undefined;
  readonly number: string;
  readonly net: number;
  /** The server's split of the refund by tender (`processReturn` `refunds`). */
  readonly refunds: readonly ReturnRefund[];
}

/**
 * The refunded return: its number, each refund by tender as the server paid
 * it, and the cash to hand back, which is only the cash part: a share the sale
 * took in points goes back as points.
 */
export function ReturnDone({
  done,
  money,
}: {
  readonly done: ReturnDoneSummary;
  readonly money: Money;
}) {
  if (done.offline) {
    const card = done.refunds.some((r) => r.method === 'card');
    return (
      <div className="flex flex-col gap-3">
        <p
          role="status"
          className={cn(
            chromeText.sm,
            'flex items-center gap-2 rounded-md border border-warn/40 bg-warnbg px-3 py-2 text-warn',
          )}
        >
          <CloudOffIcon aria-hidden="true" className="size-4" />
          Refund saved offline · {money(done.net)}
        </p>
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {card
            ? 'The card refund you gave on the terminal is recorded when the till reconnects.'
            : 'Hand the cash back from this till’s drawer. The return is recorded when the till reconnects.'}{' '}
          If the server refuses it then, a supervisor resolves it in the offline queue.
        </p>
      </div>
    );
  }
  const cash = refundedThrough(done.refunds, 'cash');
  const points = refundedThrough(done.refunds, 'loyalty_points');
  return (
    <div className="flex flex-col gap-3">
      <p
        role="status"
        className={cn(
          chromeText.sm,
          'flex items-center gap-2 rounded-md border border-good/40 bg-goodbg px-3 py-2 text-good',
        )}
      >
        <CheckCircle2Icon aria-hidden="true" className="size-4" />
        Return {done.number || 'recorded'} · {money(done.net)}
      </p>
      <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5')}>
        {done.refunds.map((r, i) => (
          <div key={i} className="contents">
            <dt className="text-ink3">
              {refundLabel(r.method)}
              {r.status && r.status !== 'completed' ? ` (${r.status.replace(/_/g, ' ')})` : ''}
            </dt>
            <dd className="erp-num m-0 text-ink">{money(r.amount)}</dd>
          </div>
        ))}
      </dl>
      {cash > 0 && (
        <p className={cn(chromeText.sm, 'font-medium text-ink')}>
          Hand {money(cash)} back from this till’s drawer.
        </p>
      )}
      {points > 0 && (
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {money(points)} of it was paid with points and goes back to the customer as points, not in
          cash.
        </p>
      )}
    </div>
  );
}

/** Exchange credit left on the sale from earlier returns, paid out in cash or to store credit. */
export function ExchangeCredits({
  summary,
  money,
  payingId,
  onPayout,
  onRingUpExchange,
}: {
  readonly summary: SaleExchangeCreditSummary;
  readonly money: Money;
  readonly payingId: string | null;
  readonly onPayout: (returnId: string, method: 'cash' | 'store_credit') => void;
  readonly onRingUpExchange?:
    | ((credit: {
        readonly amount: number;
        readonly returnId: string;
        readonly returnNumber: string;
      }) => void)
    | undefined;
}) {
  return (
    <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-3">
      <p className={cn(chromeText.sm, 'font-medium text-ink')}>
        Unspent exchange credit · {money(summary.total)}
      </p>
      <ul aria-label="Unspent exchange credit" className="flex flex-col gap-1.5">
        {summary.credits.map((c) => (
          <li key={c.returnId} className="flex flex-wrap items-center justify-between gap-2">
            <span className={cn(chromeText.xs, 'text-ink2 tabular-nums')}>
              {c.returnNumber || 'Return without a number'} · {money(c.amount)}
            </span>
            <span className="flex items-center gap-1.5">
              {onRingUpExchange && (
                <Btn
                  size="xs"
                  variant="primary"
                  disabled={payingId === c.returnId}
                  onClick={() =>
                    onRingUpExchange({
                      amount: c.amount,
                      returnId: c.returnId,
                      returnNumber: c.returnNumber || 'an earlier return',
                    })
                  }
                >
                  Ring up exchange
                </Btn>
              )}
              <Btn
                size="xs"
                variant="ghost"
                disabled={payingId === c.returnId}
                aria-busy={payingId === c.returnId}
                onClick={() => onPayout(c.returnId, 'cash')}
              >
                Pay cash
              </Btn>
              {summary.hasCustomer && (
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={payingId === c.returnId}
                  aria-busy={payingId === c.returnId}
                  onClick={() => onPayout(c.returnId, 'store_credit')}
                >
                  Store credit
                </Btn>
              )}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** What to hand over once leftover exchange credit was given back. */
export function PaidOutCredit({
  paid,
  money,
}: {
  readonly paid: ExchangePaidOut;
  readonly money: Money;
}) {
  return (
    <p
      className={cn(
        chromeText.sm,
        'flex items-center gap-2 rounded-md border border-good/40 bg-goodbg px-3 py-2 font-medium text-good',
      )}
    >
      <CheckCircle2Icon aria-hidden="true" className="size-4 shrink-0" />
      {paid.method === 'cash'
        ? `Hand ${money(paid.amount)} back from this till’s drawer.`
        : `${money(paid.amount)} was added to the customer’s store credit.`}
    </p>
  );
}

const STAYS_OFF_SHELF: readonly ReturnCondition[] = ['damaged', 'defective'];

/** How much of a weighed line comes back, typed as the till weighs it (250 g): any part of what is left. */
function WeightBack({
  name,
  quantity,
  most,
  unit,
  onChange,
}: {
  readonly name: string;
  readonly quantity: number;
  readonly most: number;
  /** What the product is sold by; undefined while that is not known. */
  readonly unit: MeasuredUnit | undefined;
  readonly onChange: (quantity: number) => void;
}) {
  const problemId = useId();
  const per = unit?.small?.per ?? 1;
  const label = unit?.small?.label ?? unit?.id;
  const shown = (q: number) => (q > 0 ? String(roundMeasure(q * per)) : '');
  const [text, setText] = useState(shown(quantity));
  const [problem, setProblem] = useState<string | null>(null);
  const left = unit ? formatMeasure(most, unit) : formatQuantity(most);
  const current = useRef(quantity);
  useEffect(() => {
    if (current.current === quantity) return;
    current.current = quantity;
    setText(quantity > 0 ? String(roundMeasure(quantity * per)) : '');
    setProblem(null);
  }, [quantity, per]);
  const change = (next: number) => {
    if (next === quantity) return;
    current.current = next;
    onChange(next);
  };
  const commit = () => {
    const typed = text.trim() === '' ? 0 : parseAmount(text, 3);
    const next = typed === null ? null : roundMeasure(typed / per);
    if (next === null || next > most) {
      setProblem(next === null ? 'Enter a weight.' : `Only ${left} can come back.`);
      // What the box says cannot be refunded, so nothing is until it is put right.
      change(0);
      return;
    }
    setProblem(null);
    change(next);
  };
  // Taken after a pause too, so Refund is ready without leaving the box first.
  const commitTyped = useEffectEvent(() => {
    if (text !== shown(quantity)) commit();
  });
  useEffect(() => {
    const timer = window.setTimeout(commitTyped, 600);
    return () => window.clearTimeout(timer);
  }, [text]);
  return (
    <span className="flex flex-col items-end gap-0.5">
      <span className="flex items-center gap-1.5">
        <TextInput
          className="w-20 text-center tabular-nums"
          inputMode="decimal"
          autoComplete="off"
          aria-label={`How much ${name} comes back${label ? `, in ${label}` : ''}`}
          aria-invalid={problem ? true : undefined}
          aria-describedby={problem ? problemId : undefined}
          placeholder="0"
          value={text}
          onChange={(e) => setText(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return;
            e.preventDefault();
            commit();
          }}
        />
        <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
          {label ? `${label} of ${left}` : `of ${left}`}
        </span>
      </span>
      {problem && (
        <span id={problemId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {problem}
        </span>
      )}
    </span>
  );
}

/** Each line on the sale: how many come back, their condition, and whether they are restocked. */
export function ReturnLineList({
  lines,
  picks,
  units,
  money,
  onChange,
  onSelectAll,
}: {
  readonly lines: readonly SaleLine[];
  readonly picks: readonly ReturnPick[];
  /** What each weighed product is sold by, by product id. */
  readonly units?: ReadonlyMap<string, MeasuredUnit> | undefined;
  readonly money: Money;
  readonly onChange: (index: number, patch: Partial<ReturnPick>) => void;
  readonly onSelectAll?: (select: boolean) => void;
}) {
  return (
    <>
      {onSelectAll && (
        <div className="flex flex-wrap gap-2">
          <Btn size="sm" variant="quiet" type="button" onClick={() => onSelectAll(true)}>
            Select all remaining
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            type="button"
            disabled={!picks.some((pick) => pick.quantity > 0)}
            onClick={() => onSelectAll(false)}
          >
            Clear selection
          </Btn>
        </div>
      )}
      <ul aria-label="Items on the sale" className="flex flex-col divide-y divide-edge">
        {lines.map((line) => {
          const pick = picks.find((p) => p.index === line.index);
          const qty = pick?.quantity ?? 0;
          const offShelf = pick ? STAYS_OFF_SHELF.includes(pick.condition) : false;
          const unit = units?.get(line.productId);
          const amount = (q: number) => (unit ? formatMeasure(q, unit) : formatQuantity(q));
          return (
            <li key={line.index} className="flex flex-col gap-1.5 py-2">
              <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>{line.name}</span>
                  <span className={cn(chromeText.xs, 'block text-ink3 tabular-nums')}>
                    {money(line.unitPrice)} {unit ? `per ${unit.id}` : 'each'} · sold{' '}
                    {amount(line.sold)}
                    {line.returned > 0 ? ` · ${amount(line.returned)} back already` : ''}
                    {line.returnable > 0 ? ` · ${amount(line.returnable)} remaining` : ''}
                  </span>
                </span>
                {line.returnable === 0 ? (
                  <span className={cn(chromeText.xs, 'text-ink3')}>All returned</span>
                ) : (
                  <span className="flex items-center gap-1">
                    <Btn
                      variant="quiet"
                      className="min-h-10 min-w-10 justify-center pointer-coarse:min-h-11 pointer-coarse:min-w-11"
                      aria-label={`One less ${line.name}`}
                      icon={<MinusIcon className="size-4" />}
                      disabled={qty <= 0}
                      onClick={() => onChange(line.index, { quantity: Math.max(0, qty - 1) })}
                    />
                    {!unit && Number.isInteger(line.returnable) ? (
                      <span className={cn(chromeText.sm, 'w-12 text-center tabular-nums text-ink')}>
                        {formatQuantity(qty)}/{formatQuantity(line.returnable)}
                      </span>
                    ) : (
                      <WeightBack
                        key={unit?.id ?? ''}
                        unit={unit}
                        name={line.name}
                        quantity={qty}
                        most={line.returnable}
                        onChange={(quantity) => onChange(line.index, { quantity })}
                      />
                    )}
                    <Btn
                      variant="quiet"
                      className="min-h-10 min-w-10 justify-center pointer-coarse:min-h-11 pointer-coarse:min-w-11"
                      aria-label={`One more ${line.name}`}
                      icon={<PlusIcon className="size-4" />}
                      disabled={qty >= line.returnable}
                      onClick={() =>
                        onChange(line.index, { quantity: Math.min(line.returnable, qty + 1) })
                      }
                    />
                  </span>
                )}
              </div>
              {qty > 0 && pick && line.units && (
                <TrackingPicker
                  name={line.name}
                  options={line.units}
                  quantity={qty}
                  picks={pick.units ?? NO_PICKS}
                  chosen={returnedUnits(line.units, pick)}
                  error={returnedUnitsError(line, pick)}
                  onChange={(units) => onChange(line.index, { units })}
                />
              )}
              {qty > 0 && pick && (
                <div className="flex flex-wrap items-center gap-2 ps-1">
                  <select
                    aria-label={`Condition of ${line.name}`}
                    className={cn(INPUT_CLS, 'w-auto')}
                    value={pick.condition}
                    onChange={(e) =>
                      onChange(line.index, { condition: e.target.value as ReturnCondition })
                    }
                  >
                    {RETURN_CONDITIONS.map((c) => (
                      <option key={c.value} value={c.value}>
                        {c.label}
                      </option>
                    ))}
                  </select>
                  <ErpSwitch
                    className="gap-2"
                    label="Back on the shelf"
                    checked={pick.restock && !offShelf}
                    disabled={offShelf}
                    onChange={(next) => onChange(line.index, { restock: next })}
                  />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </>
  );
}

/**
 * The refund `validateReturn` works out for the picks: goods, tax, any fee, and
 * the total. The server's subtotal is already less the fee.
 */
export function RefundPreview({
  preview,
  error,
  money,
  onRetry,
}: {
  readonly preview: ReturnPreview | undefined;
  readonly error: string | null;
  readonly money: Money;
  readonly onRetry: () => void;
}) {
  return (
    <div
      aria-live="polite"
      className="rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-2.5"
    >
      {error ? (
        <p className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-bad')}>
          <span className="min-w-0 flex-1">{error}</span>
          <Btn
            size="xs"
            variant="ghost"
            icon={<RotateCcwIcon className="size-3" />}
            onClick={onRetry}
          >
            Try again
          </Btn>
        </p>
      ) : !preview ? (
        <Skeleton className="h-16 w-full" ariaLabel="Working out the refund" />
      ) : !preview.valid ? (
        <p className={cn(chromeText.sm, 'text-bad')}>
          {preview.reason || 'This return is not allowed.'}
          {preview.issues.length > 0 && ` ${preview.issues.join(' ')}`}
        </p>
      ) : (
        <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1')}>
          <dt className="text-ink3">Goods</dt>
          <dd className="erp-num m-0 text-ink">{money(preview.subtotal + preview.fee)}</dd>
          <dt className="text-ink3">Tax</dt>
          <dd className="erp-num m-0 text-ink">{money(preview.tax)}</dd>
          {preview.fee > 0 && (
            <>
              <dt className="text-ink3">Restocking fee</dt>
              <dd className="erp-num m-0 text-ink">−{money(preview.fee)}</dd>
            </>
          )}
          <dt className="font-semibold text-ink">Refund</dt>
          <dd className="erp-num m-0 font-semibold text-ink">{money(preview.net)}</dd>
        </dl>
      )}
    </div>
  );
}

/** What the store's return policy says about this return: a block, or a restocking fee. */
export function ReturnPolicyNote({ policy }: { readonly policy: ReturnPolicyResult | undefined }) {
  if (!policy) return null;
  if (!policy.allowed) {
    return (
      <ErpFormError>
        {policy.rejectionReason ||
          'Store return policy blocks this return — manager approval or override may be required.'}{' '}
        <LogicFlowInlineLink
          target={{ kind: 'rule', id: 'pos.return.policy', title: 'POS return policy' }}
        >
          View rule flow
        </LogicFlowInlineLink>
      </ErpFormError>
    );
  }
  return policy.restockingFeePct > 0 ? (
    <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-ink3')}>
      <span>
        Return policy note: {formatPercent(policy.restockingFeePct, 2)} restocking fee applies.
      </span>
      <LogicFlowInlineLink
        target={{ kind: 'rule', id: 'pos.return.policy', title: 'POS return policy' }}
      >
        View rule flow
      </LogicFlowInlineLink>
    </p>
  ) : null;
}

/** A refund to a card happens on the card terminal: the cashier confirms it and notes its reference. */
export function CardRefundConfirm({
  done,
  reference,
  onDone,
  onReference,
}: {
  readonly done: boolean;
  readonly reference: string;
  readonly onDone: (done: boolean) => void;
  readonly onReference: (reference: string) => void;
}) {
  return (
    <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-2.5">
      <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink2')}>
        <input type="checkbox" checked={done} onChange={(e) => onDone(e.target.checked)} />I
        refunded the card part on the card terminal
      </label>
      {done && (
        <Field label="Terminal reference">
          <TextInput value={reference} onChange={(e) => onReference(e.target.value)} />
        </Field>
      )}
    </div>
  );
}
