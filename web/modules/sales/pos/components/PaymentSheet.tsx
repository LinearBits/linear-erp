import { useEffect, useRef, useState, type ReactNode } from 'react';
import { PrinterIcon, StickyNoteIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { focusLanding, rescueFocus } from '@erp/components/focusRescue';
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
import { AmountForm, MethodPicker, PointsForm } from './TenderForms';

export interface TillLoyalty {
  readonly points: number;
  readonly tier: string;
  /** Money one point is worth at checkout: the server's rate, 0 when points cannot be redeemed. */
  readonly rate: number;
}

const EXCHANGE_ENTRY = 'exchange';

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
  initialMethod,
  receipt,
  issuedCards = [],
  error,
  busy,
  approval,
  awaitingApproval = false,
  onPay,
  onClose,
  onNewSale,
  onPayOutExchange,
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
  /** The way to pay it opens on, when the till takes it. */
  readonly initialMethod?: Method | undefined;
  readonly receipt: SaleReceipt | null;
  /** Gift cards the sale issued, with their one-time PINs (memory only). */
  readonly issuedCards?: readonly IssuedGiftCard[] | undefined;
  readonly error: string | null;
  readonly busy: boolean;
  /** "Ask a manager" for a step over the cashier's limit, or that one approved it. */
  readonly approval?: ReactNode;
  /** The sale cannot be completed before a manager approves it. */
  readonly awaitingApproval?: boolean | undefined;
  readonly onPay: (
    tenders: readonly TenderEntry[],
    summary: TenderSummary,
    notes: string,
    tipAmount?: number,
  ) => void;
  readonly onClose: () => void;
  readonly onNewSale: () => void;
  /** Opens the sale the goods came back from, to pay out the credit this sale left unspent. */
  readonly onPayOutExchange?: ((originalSaleId: string) => void) | undefined;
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
  const [method, setMethod] = useState<Method>(
    methods.find((m) => m.value === initialMethod)?.value ?? methods[0]?.value ?? 'gift_card',
  );
  // Goods brought back pay for the new ones first: the shopper is never asked for it again.
  const [entries, setEntries] = useState<readonly TenderEntry[]>(() => {
    const covered = exchangeCredit
      ? roundMoney(Math.min(total, exchangeCredit.amount), decimals)
      : 0;
    return exchangeCredit && covered > 0
      ? [
          {
            id: EXCHANGE_ENTRY,
            method: 'exchange_credit',
            amount: covered,
            balance: exchangeCredit.amount,
            returnId: exchangeCredit.returnId,
            originalSaleId: exchangeCredit.originalSaleId,
          },
        ]
      : [];
  });
  const [tipPct, setTipPct] = useState<TipSelection>(0);
  const [customTip, setCustomTip] = useState('');
  const [amount, setAmount] = useState(initialAmount ?? '');
  const [reference, setReference] = useState('');
  const [points, setPoints] = useState('');
  const [notes, setNotes] = useState('');
  const [notesOpen, setNotesOpen] = useState(false);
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
  const { guard, prompt } = useUnsavedChanges(
    !receipt && entries.some((e) => e.id !== EXCHANGE_ENTRY),
    {
      title: 'Drop these payments?',
      body: 'The payments added so far come off this sale.',
    },
  );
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

  const addCurrent = () => {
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
    const value = amount.trim() === '' ? defaultAmt : parseAmount(amount, decimals);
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

  // Cash or a card for the rest needs no "Add" first: what is typed (or, left empty, what is
  // left to pay) is taken as the last payment when the sale is completed.
  const simple = method === 'cash' || method === 'card';
  const typedAmount = amount.trim() === '' ? left : parseAmount(amount, decimals);
  const last: TenderEntry | null =
    simple && left > 0 && typedAmount !== null && typedAmount > 0
      ? method === 'card'
        ? { id: 'last', method: 'card', amount: typedAmount, reference }
        : { id: 'last', method: 'cash', amount: typedAmount }
      : null;
  const settled = last ? [...entries, last] : entries;
  const final = last ? summarizeTenders(dueTotal, settled, decimals, money, total) : summary;
  /** The figures on screen: what was added, with the amount being typed on top. */
  const shown = amount.trim() === '' ? summary : final;

  const pay = () => {
    if (awaitingApproval) return;
    if (!final.ready) {
      return setProblem(final.problems[0] ?? `${money(final.outstanding)} is still to pay.`);
    }
    setProblem(null);
    onPay(settled, final, notes, tipAmount);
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
                className="min-h-12 flex-1 justify-center text-base"
                icon={<PrinterIcon className="size-4" />}
                onClick={() => setPrintRequest((n) => n + 1)}
              >
                Print receipt
              </Btn>
            )}
            <Btn
              ref={newSaleRef}
              variant="primary"
              className="min-h-12 flex-1 justify-center text-base"
              onClick={onNewSale}
              autoFocus
            >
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
            <Btn variant="quiet" className="min-h-12" onClick={back} disabled={busy}>
              Back to the cart
            </Btn>
            <Btn
              ref={completeRef}
              variant="primary"
              className="min-h-12 flex-1 justify-center text-base"
              onClick={pay}
              disabled={!final.ready || awaitingApproval}
              loading={busy}
            >
              {busy
                ? 'Completing…'
                : awaitingApproval
                  ? 'Waiting for approval'
                  : final.change > 0
                    ? `Complete · change ${money(final.change)}`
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
          extra={
            <>
              {exchangeCredit && exchangeRemaining > 0 && onPayOutExchange && (
                <div
                  role="status"
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-3"
                >
                  <p className={cn(chromeText.sm, 'm-0 text-ink')}>
                    <strong>{money(exchangeRemaining)}</strong> of the exchange credit is left to
                    give back.
                  </p>
                  <Btn
                    variant="primary"
                    onClick={() => onPayOutExchange(exchangeCredit.originalSaleId)}
                  >
                    Give it back
                  </Btn>
                </div>
              )}
              <IssuedGiftCards cards={issuedCards} money={money} />
            </>
          }
        />
      ) : (
        <div
          ref={body}
          tabIndex={-1}
          inert={unsettled || undefined}
          className="flex flex-col gap-3 outline-none"
        >
          <dl className="m-0 grid grid-cols-2 gap-2">
            {[
              ['Paid', money(shown.paid), 'text-ink2'],
              shown.change > 0
                ? ['Change due', money(shown.change), 'text-good']
                : [
                    'Left to pay',
                    money(shown.outstanding),
                    shown.outstanding > 0 ? 'text-ink' : 'text-good',
                  ],
            ].map(([label, value, tone]) => (
              <div
                key={label}
                className="rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2"
              >
                <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                <dd className={cn('m-0 text-2xl leading-tight font-semibold tabular-nums', tone)}>
                  {value}
                </dd>
              </div>
            ))}
          </dl>
          {shownError && <ErpFormError>{shownError}</ErpFormError>}
          {approval}
          {final.problems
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
                      icon={<XIcon className="size-3" />}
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
              <div className="flex flex-col gap-3">
                <MethodPicker
                  methods={methods}
                  value={method}
                  onChange={(next) => {
                    setMethod(next);
                    setAmount('');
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
                  <PointsForm
                    available={loyalty.points - pointsUsed}
                    tier={loyalty.tier}
                    rate={loyalty.rate}
                    points={points}
                    maxPoints={maxPoints}
                    decimals={decimals}
                    money={money}
                    onPoints={setPoints}
                    onAdd={addCurrent}
                  />
                ) : method === 'loyalty' ? null : (
                  <AmountForm
                    method={method}
                    amount={amount}
                    reference={reference}
                    suggested={
                      method === 'store_credit'
                        ? Math.min(left, creditRemaining)
                        : method === 'exchange_credit'
                          ? Math.min(left, exchangeRemaining)
                          : left
                    }
                    decimals={decimals}
                    balance={
                      method === 'store_credit' ? (
                        <>
                          Available store credit:{' '}
                          <strong className="tabular-nums">{money(creditRemaining)}</strong>
                        </>
                      ) : method === 'exchange_credit' && exchangeCredit ? (
                        <>
                          Exchange credit ({exchangeCredit.returnNumber}):{' '}
                          <strong className="tabular-nums">{money(exchangeRemaining)}</strong>
                        </>
                      ) : undefined
                    }
                    money={money}
                    onAmount={(change) => {
                      setProblem(null);
                      setAmount(change);
                    }}
                    onReference={setReference}
                    onAdd={addCurrent}
                  />
                )}
              </div>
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
            </>
          )}
          {notesOpen || notes ? (
            <Field label="Note on the sale">
              <TextInput
                value={notes}
                autoFocus={notesOpen}
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
          ) : (
            <Btn
              variant="quiet"
              className="min-h-10 self-start pointer-coarse:min-h-11"
              icon={<StickyNoteIcon className="size-3.5" />}
              onClick={() => setNotesOpen(true)}
            >
              Note on the sale
            </Btn>
          )}
        </div>
      )}
      {prompt}
    </Sheet>
  );
}
