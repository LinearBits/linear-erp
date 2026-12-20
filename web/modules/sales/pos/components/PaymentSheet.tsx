import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Printer, X } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { focusLanding, rescueFocus } from '@erp/components/focusRescue';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { parseAmount, roundMoney } from '../lib/checkout';
import { printerManager } from '../lib/hardware/printerManager';
import type { IssuedGiftCard } from '../lib/giftCardSale';
import type { TillTenders } from '../lib/posApi';
import {
  maxPointsFor,
  POINTS_NOT_REDEEMABLE,
  pointsRedeemable,
  pointsValue,
  quickCash,
  summarizeTenders,
  tenderLines,
  type TenderEntry,
  type TenderSummary,
} from '../lib/tender';
import {
  GiftCardForm,
  METHOD_ICON,
  nextTenderId,
  ReceiptView,
  TipPicker,
  type Method,
  type SaleReceipt,
  type TipSelection,
} from './PaymentParts';
import { IssuedGiftCards } from './GiftCardSale';

export interface TillLoyalty {
  readonly points: number;
  readonly tier: string;
  /** Money one point is worth at checkout: the server's rate, 0 when points cannot be redeemed. */
  readonly rate: number;
}

/**
 * Takes payment for a sale: any mix of cash, card, gift cards, and loyalty
 * points, with the change due worked out as checkout does. Completing books
 * the sale; the receipt follows, with the printed copy one tab away.
 */
export const UNSETTLED_PAYMENT =
  'This payment may have gone through. Retry it to find out: the same sale is never booked twice.';

export function PaymentSheet({
  total,
  currency,
  decimals,
  hasCustomer,
  loyalty,
  storeCreditBalance = 0,
  exchangeCredit = null,
  accepted,
  tips = true,
  initialAmount,
  receipt,
  issuedCards = [],
  error,
  busy,
  approval,
  onPay,
  onClose,
  onNewSale,
  unsettled = false,
  onRetry,
}: {
  readonly total: number;
  readonly currency: string;
  readonly decimals: number;
  readonly hasCustomer: boolean;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance?: number | undefined;
  readonly exchangeCredit?:
    | {
        readonly amount: number;
        readonly returnId: string;
        readonly originalSaleId: string;
        readonly returnNumber: string;
      }
    | null
    | undefined;
  readonly accepted: TillTenders;
  /** Whether the till takes tips (the Tips app is on). */
  readonly tips?: boolean | undefined;
  readonly initialAmount?: string | undefined;
  readonly receipt: SaleReceipt | null;
  /** Gift cards the sale issued, with their one-time PINs (memory only). */
  readonly issuedCards?: readonly IssuedGiftCard[] | undefined;
  readonly error: string | null;
  readonly busy: boolean;
  /** "Ask a manager" when checkout refused a step over the cashier's limit. */
  readonly approval?: ReactNode;
  readonly onPay: (
    tenders: readonly TenderEntry[],
    summary: TenderSummary,
    notes: string,
    tipAmount?: number,
  ) => void;
  readonly onClose: () => void;
  readonly onNewSale: () => void;
  /**
   * The last payment failed in a way that may have booked it. Until a retry of the
   * same request settles it, the cart and payments are frozen: any change would get
   * a new idempotency key and could book the sale twice.
   */
  readonly unsettled?: boolean | undefined;
  readonly onRetry?: (() => void) | undefined;
}) {
  const money = (n: number) => formatMoney(n, currency || undefined);
  const methods: { value: Method; label: string }[] = [
    ...(accepted.cash ? [{ value: 'cash' as const, label: 'Cash' }] : []),
    ...(accepted.card ? [{ value: 'card' as const, label: 'Card' }] : []),
    ...(accepted.storeCredit !== false && hasCustomer && storeCreditBalance > 0
      ? [{ value: 'store_credit' as const, label: 'Store credit' }]
      : []),
    ...(exchangeCredit && exchangeCredit.amount > 0
      ? [{ value: 'exchange_credit' as const, label: 'Exchange' }]
      : []),
    ...(accepted.giftCard !== false ? [{ value: 'gift_card' as const, label: 'Gift card' }] : []),
    ...(hasCustomer && loyalty && loyalty.points > 0 && pointsRedeemable(loyalty.rate)
      ? [{ value: 'loyalty' as const, label: 'Points' }]
      : []),
  ];
  const pointsIdle =
    hasCustomer && !!loyalty && loyalty.points > 0 && !pointsRedeemable(loyalty.rate);
  const [method, setMethod] = useState<Method>(methods[0]?.value ?? 'gift_card');
  const [entries, setEntries] = useState<readonly TenderEntry[]>([]);
  const [tipPct, setTipPct] = useState<TipSelection>(0);
  const [customTip, setCustomTip] = useState('');
  const [amount, setAmount] = useState(initialAmount ?? '');
  const [reference, setReference] = useState('');
  const [points, setPoints] = useState('');
  const [notes, setNotes] = useState('');
  const [problem, setProblem] = useState<string | null>(null);
  const [printRequest, setPrintRequest] = useState(0);
  const [autoPrinted, setAutoPrinted] = useState('');
  if (receipt?.saleId && autoPrinted !== receipt.saleId) {
    setAutoPrinted(receipt.saleId);
    if (printerManager.isConnected() && printerManager.getConfig()?.autoPrintReceipt) {
      setPrintRequest((n) => n + 1);
    }
  }
  const body = useRef<HTMLDivElement>(null);
  const completeRef = useRef<HTMLButtonElement>(null);
  const newSaleRef = useRef<HTMLButtonElement>(null);
  const { guard, prompt } = useUnsavedChanges(!receipt && entries.length > 0, {
    title: 'Drop these payments?',
    body: 'The payments added so far come off this sale.',
  });
  const back = () => guard(onClose);

  const tipAmount =
    tipPct === 'custom'
      ? Math.max(0, parseAmount(customTip, decimals) ?? 0)
      : tipPct > 0
        ? roundMoney((total * tipPct) / 100, decimals)
        : 0;
  const dueTotal = roundMoney(total + tipAmount, decimals);

  const summary = summarizeTenders(dueTotal, entries, decimals, money, total);
  const left = summary.outstanding;
  // Stored value pays for goods only; the tip is paid with cash or card.
  const storedRoom = roundMoney(
    Math.max(
      0,
      total - summary.giftCards - summary.loyalty - summary.storeCredit - summary.exchangeCredit,
    ),
    decimals,
  );
  const leftForStored = Math.min(left, storedRoom);
  const pointsUsed = entries.reduce((s, e) => (e.method === 'loyalty' ? s + e.points : s), 0);
  const roomForPoints = Math.min(
    roundMoney(Math.max(0, dueTotal - summary.giftCards - summary.loyalty), decimals),
    storedRoom,
  );
  const maxPoints = loyalty
    ? maxPointsFor(roomForPoints, loyalty.points - pointsUsed, loyalty.rate)
    : 0;
  const creditRemaining = roundMoney(
    Math.max(0, storeCreditBalance - summary.storeCredit),
    decimals,
  );
  const exchangeRemaining = exchangeCredit
    ? roundMoney(Math.max(0, exchangeCredit.amount - summary.exchangeCredit), decimals)
    : 0;

  const add = (entry: TenderEntry) => {
    setEntries((list) => [...list, entry]);
    setAmount('');
    setReference('');
    setPoints('');
    setProblem(null);
  };

  const addCurrent = (preset?: number) => {
    if (method === 'loyalty') {
      const n = Math.floor(Number(points || maxPoints));
      if (!loyalty || !(n > 0)) return setProblem('Enter how many points to redeem.');
      if (n > loyalty.points - pointsUsed) return setProblem('The customer has fewer points.');
      return add({
        id: nextTenderId(),
        method: 'loyalty',
        points: n,
        amount: pointsValue(n, loyalty.rate, decimals),
      });
    }
    const defaultAmt =
      method === 'store_credit'
        ? Math.min(leftForStored, creditRemaining)
        : method === 'exchange_credit'
          ? Math.min(leftForStored, exchangeRemaining)
          : left;
    const value = preset ?? (amount.trim() === '' ? defaultAmt : parseAmount(amount, decimals));
    if (value === null || value <= 0) return setProblem('Enter an amount above zero.');
    if (method === 'store_credit') {
      if (value > creditRemaining) {
        return setProblem(`Store credit has only ${money(creditRemaining)} available.`);
      }
      if (value > leftForStored) {
        return setProblem(`Store credit can take at most ${money(leftForStored)}.`);
      }
      return add({
        id: nextTenderId(),
        method: 'store_credit',
        amount: value,
        balance: storeCreditBalance,
      });
    }
    if (method === 'exchange_credit' && exchangeCredit) {
      if (value > exchangeRemaining) {
        return setProblem(`Exchange credit has only ${money(exchangeRemaining)} available.`);
      }
      if (value > leftForStored) {
        return setProblem(`Exchange credit can take at most ${money(leftForStored)}.`);
      }
      return add({
        id: nextTenderId(),
        method: 'exchange_credit',
        amount: value,
        balance: exchangeCredit.amount,
        returnId: exchangeCredit.returnId,
        originalSaleId: exchangeCredit.originalSaleId,
      });
    }
    if (method === 'card') {
      if (value > left) return setProblem(`A card can take at most ${money(left)}.`);
      return add({ id: nextTenderId(), method: 'card', amount: value, reference });
    }
    add({ id: nextTenderId(), method: 'cash', amount: value });
  };

  const pay = () => {
    if (!summary.ready) {
      return setProblem(summary.problems[0] ?? `${money(left)} is still to pay.`);
    }
    setProblem(null);
    onPay(entries, summary, notes, tipAmount);
  };

  // A tender that pays the rest takes its amount field away, and booking disables Complete:
  // focus goes on to Complete, then New sale, so the keyboard can finish the sale.
  useEffect(() => {
    rescueFocus(() => {
      const next = receipt ? newSaleRef.current : completeRef.current;
      return next && !next.disabled ? next : body.current;
    });
  }, [entries.length, busy, receipt]);

  const shownError = problem ?? error;
  return (
    <Sheet
      open
      onClose={busy || (unsettled && !receipt) ? () => undefined : receipt ? onNewSale : back}
      title={receipt ? 'Receipt' : `Take ${money(dueTotal)}`}
      subtitle={
        receipt
          ? undefined
          : tipAmount > 0
            ? `Sale ${money(total)} + tip ${money(tipAmount)}`
            : 'Payment'
      }
      footer={
        receipt ? (
          <>
            {receipt.saleId && (
              <Btn
                variant="ghost"
                icon={<Printer className="size-3.5" />}
                onClick={() => setPrintRequest((n) => n + 1)}
              >
                Print receipt
              </Btn>
            )}
            <Btn ref={newSaleRef} variant="primary" onClick={onNewSale} autoFocus>
              New sale
            </Btn>
          </>
        ) : unsettled ? (
          <>
            <p role="status" className={cn(chromeText.xs, 'm-0 mr-auto text-ink2')}>
              {UNSETTLED_PAYMENT}
            </p>
            <Btn variant="good" onClick={onRetry} loading={busy} autoFocus>
              {busy ? 'Checking…' : 'Retry payment'}
            </Btn>
          </>
        ) : (
          <>
            <Btn variant="quiet" onClick={back} disabled={busy}>
              Back to the cart
            </Btn>
            <Btn
              ref={completeRef}
              variant="good"
              onClick={pay}
              disabled={!summary.ready}
              loading={busy}
            >
              {busy
                ? 'Completing…'
                : summary.change > 0
                  ? `Complete · change ${money(summary.change)}`
                  : 'Complete sale'}
            </Btn>
          </>
        )
      }
    >
      {receipt ? (
        <ReceiptView
          receipt={receipt}
          currency={currency}
          printRequest={printRequest}
          extra={<IssuedGiftCards cards={issuedCards} money={money} />}
        />
      ) : (
        <div
          ref={body}
          tabIndex={-1}
          inert={unsettled || undefined}
          className="flex flex-col gap-3 outline-none"
        >
          <dl className="m-0 grid grid-cols-[repeat(auto-fit,minmax(6.5rem,1fr))] gap-2">
            {[
              ['Due', money(summary.due), ''],
              ['Paid', money(summary.paid), ''],
              summary.change > 0
                ? ['Change due', money(summary.change), 'text-good']
                : ['Left to pay', money(left), left > 0 ? 'text-[var(--eh-ink)]' : 'text-good'],
            ].map(([label, value, tone]) => (
              <div
                key={label}
                className="rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-1.5"
              >
                <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                <dd
                  className={cn(chromeText.title, 'm-0 font-semibold tabular-nums text-ink', tone)}
                >
                  {value}
                </dd>
              </div>
            ))}
          </dl>
          {shownError && <ErpFormError>{shownError}</ErpFormError>}
          {approval}
          {summary.problems
            .filter((p) => p !== shownError)
            .map((p) => (
              <p key={p} className={cn(chromeText.xs, 'text-warn')}>
                {p}
              </p>
            ))}
          {entries.length > 0 && (
            <ul
              aria-label="Payments"
              className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge"
            >
              {tenderLines(entries).map((t, i) => {
                const entry = entries[i];
                return (
                  <li key={entry?.id ?? i} className="flex items-center gap-2 px-2.5 py-1.5">
                    <span aria-hidden="true" className="text-[var(--eh-ink)]">
                      {entry ? METHOD_ICON[entry.method] : null}
                    </span>
                    <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                      {t.label}
                    </span>
                    <span className={cn(chromeText.sm, 'erp-num text-ink')}>{money(t.amount)}</span>
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`Remove ${t.label}`}
                      icon={<X className="size-3" />}
                      disabled={busy}
                      onClick={() => {
                        setEntries((list) => list.filter((e) => e.id !== entry?.id));
                        if (body.current) focusLanding(body.current);
                      }}
                    />
                  </li>
                );
              })}
            </ul>
          )}
          {(left > 0 || entries.length === 0) && (
            <>
              {tips && (
                <TipPicker
                  tipPct={tipPct}
                  customTip={customTip}
                  tipAmount={tipAmount}
                  money={money}
                  onSelectPct={setTipPct}
                  onCustomChange={setCustomTip}
                />
              )}
              <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-2.5">
                <Segments<Method>
                  label="Payment method"
                  options={methods}
                  value={method}
                  onChange={(m) => {
                    setMethod(m);
                    setProblem(null);
                  }}
                />
                {pointsIdle && (
                  <p className={cn(chromeText.xs, 'text-ink3')}>{POINTS_NOT_REDEEMABLE}</p>
                )}
                {method === 'gift_card' ? (
                  <GiftCardForm
                    key={entries.length}
                    left={leftForStored}
                    decimals={decimals}
                    money={money}
                    used={entries.flatMap((e) => (e.method === 'gift_card' ? [e.cardId] : []))}
                    onAdd={add}
                  />
                ) : method === 'loyalty' && loyalty ? (
                  <form
                    className="flex flex-col gap-2"
                    onSubmit={(e) => {
                      e.preventDefault();
                      addCurrent();
                    }}
                  >
                    <p className={cn(chromeText.sm, 'text-ink2')}>
                      {countOf(loyalty.points - pointsUsed, 'point')}
                      {loyalty.tier ? ` · ${loyalty.tier}` : ''} · each worth {money(loyalty.rate)}
                    </p>
                    <Field
                      label="Points to redeem"
                      hint={`Up to ${formatCount(maxPoints)} on this sale.`}
                    >
                      <TextInput
                        inputMode="numeric"
                        autoComplete="off"
                        value={points}
                        placeholder={String(maxPoints)}
                        onChange={(e) => setPoints(e.target.value)}
                      />
                    </Field>
                    <div className="flex items-center justify-between gap-2">
                      <span className={cn(chromeText.sm, 'tabular-nums text-ink2')}>
                        Worth{' '}
                        {money(
                          pointsValue(Number(points || maxPoints) || 0, loyalty.rate, decimals),
                        )}
                      </span>
                      <Btn size="xs" variant="primary" type="submit" disabled={maxPoints <= 0}>
                        Redeem points
                      </Btn>
                    </div>
                  </form>
                ) : (
                  <form
                    className="flex flex-col gap-2"
                    onSubmit={(e) => {
                      e.preventDefault();
                      addCurrent();
                    }}
                  >
                    {method === 'store_credit' && (
                      <p className={cn(chromeText.sm, 'text-ink2')}>
                        Available store credit:{' '}
                        <strong className="tabular-nums">{money(creditRemaining)}</strong>
                      </p>
                    )}
                    {method === 'exchange_credit' && exchangeCredit && (
                      <p className={cn(chromeText.sm, 'text-ink2')}>
                        Exchange credit ({exchangeCredit.returnNumber}):{' '}
                        <strong className="tabular-nums">{money(exchangeRemaining)}</strong>
                      </p>
                    )}
                    <div
                      className={cn(
                        'grid gap-2',
                        method === 'card' ? 'grid-cols-2' : 'grid-cols-1',
                      )}
                    >
                      <Field
                        label={
                          method === 'cash'
                            ? 'Cash received'
                            : method === 'store_credit'
                              ? 'Store credit to apply'
                              : method === 'exchange_credit'
                                ? 'Exchange credit to apply'
                                : 'Amount on the card'
                        }
                        hint="Leave empty for what is left."
                      >
                        <TextInput
                          inputMode="decimal"
                          autoComplete="off"
                          value={amount}
                          autoFocus
                          placeholder={money(
                            method === 'store_credit'
                              ? Math.min(left, creditRemaining)
                              : method === 'exchange_credit'
                                ? Math.min(left, exchangeRemaining)
                                : left,
                          )}
                          onChange={(e) => setAmount(e.target.value)}
                        />
                      </Field>
                      {method === 'card' && (
                        <Field label="Terminal reference" hint="The approval code it printed.">
                          <TextInput
                            value={reference}
                            autoComplete="off"
                            onChange={(e) => setReference(e.target.value)}
                          />
                        </Field>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {method === 'cash' &&
                        quickCash(left, decimals).map((value, i) => (
                          <Btn
                            key={value}
                            size="xs"
                            variant="ghost"
                            onClick={() => addCurrent(value)}
                          >
                            {i === 0 ? `Exact ${money(value)}` : money(value)}
                          </Btn>
                        ))}
                      <Btn size="xs" variant="primary" type="submit" className="ms-auto">
                        {method === 'cash'
                          ? 'Add cash'
                          : method === 'store_credit'
                            ? 'Apply credit'
                            : method === 'exchange_credit'
                              ? 'Apply exchange'
                              : 'Add card'}
                      </Btn>
                    </div>
                  </form>
                )}
              </div>
            </>
          )}
          <Field label="Note on the sale">
            <TextInput value={notes} onChange={(e) => setNotes(e.target.value)} />
          </Field>
        </div>
      )}
      {prompt}
    </Sheet>
  );
}
