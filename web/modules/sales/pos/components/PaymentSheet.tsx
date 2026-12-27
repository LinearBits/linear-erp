import { useEffect, useRef, useState, type ReactNode } from 'react';
import { PrinterIcon, StickyNoteIcon } from 'lucide-react';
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
  isReferenced,
  maxPointsFor,
  POINTS_NOT_REDEEMABLE,
  pointsRedeemable,
  pointsValue,
  REFERENCE_MISSING,
  summarizeTenders,
  type TenderEntry,
  type TenderSummary,
} from '../lib/tender';
import { paysTheRest, tillMethods, type Method, type TillAccount } from '../lib/tillMethods';
import {
  EXCHANGE_ENTRY,
  firstTenders,
  PREPAID_ENTRY,
  PREPAID_NEEDS_SERVER,
  takeTitle,
} from '../lib/firstTenders';
import {
  GiftCardForm,
  nextTenderId,
  ReceiptView,
  TipPicker,
  type SaleReceipt,
  type TipSelection,
} from './PaymentParts';
import { IssuedGiftCards } from './GiftCardSale';
import { prepaidNote } from './OnlineOrderNotes';
import { PaymentFigures, PaymentList } from './PaymentTotals';
import { AmountForm, MethodPicker, PointsForm } from './TenderForms';

export interface TillLoyalty {
  readonly points: number;
  readonly tier: string;
  /** Money one point is worth at checkout: the server's rate, 0 when points cannot be redeemed. */
  readonly rate: number;
}

const OFFLINE_PAYMENTS =
  'No connection. On account, store credit, gift cards and points need one, because the server holds the balance. Cash, cards, wallets, bank transfers and checks still work.';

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
  prepaid = 0,
  account = null,
  online = true,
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
  /** What the guest of the online order in the cart paid on the ordering page. */
  readonly prepaid?: number | undefined;
  /** What the customer owes and may still charge; null when they may not buy on account. */
  readonly account?: TillAccount | null | undefined;
  /** Without a connection, balances the server holds cannot pay. */
  readonly online?: boolean | undefined;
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
  const methods = tillMethods({
    accepted,
    hasCustomer,
    storeCredit: storeCreditBalance,
    exchangeCredit: exchangeCredit?.amount ?? 0,
    account,
    points: loyalty?.points ?? 0,
    pointsRate: loyalty?.rate ?? 0,
    online,
  });
  const usable = methods.filter((m) => !m.offline);
  const pointsIdle =
    hasCustomer && !!loyalty && loyalty.points > 0 && !pointsRedeemable(loyalty.rate);
  const [method, setMethod] = useState<Method>(
    usable.find((m) => m.value === initialMethod)?.value ?? usable[0]?.value ?? 'gift_card',
  );
  const [entries, setEntries] = useState<readonly TenderEntry[]>(() =>
    firstTenders(total, prepaid, exchangeCredit, decimals),
  );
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
    !receipt && entries.some((e) => e.id !== EXCHANGE_ENTRY && e.id !== PREPAID_ENTRY),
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
      total -
        summary.giftCards -
        summary.loyalty -
        summary.storeCredit -
        summary.exchangeCredit -
        summary.prepaid -
        summary.account,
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
  /** Null when the company's own credit rule decides at checkout. */
  const accountLeft = account ? account.left : 0;
  const accountRemaining =
    accountLeft === null ? null : roundMoney(Math.max(0, accountLeft - summary.account), decimals);
  /** The most this way can still pay: left empty, the amount is this. */
  const suggested =
    method === 'store_credit'
      ? Math.min(leftForStored, creditRemaining)
      : method === 'exchange_credit'
        ? Math.min(leftForStored, exchangeRemaining)
        : method === 'account_credit'
          ? Math.min(leftForStored, accountRemaining ?? leftForStored)
          : left;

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
    if (method === 'account_credit' && accountRemaining !== null && accountRemaining <= 0) {
      return setProblem('This customer has used all of their credit limit.');
    }
    const value = amount.trim() === '' ? suggested : parseAmount(amount, decimals);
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
    if (method === 'account_credit') {
      if (accountRemaining !== null && value > accountRemaining) {
        return setProblem(`The credit limit leaves only ${money(accountRemaining)}.`);
      }
      if (value > leftForStored) {
        return setProblem(`The account can take at most ${money(leftForStored)}.`);
      }
      return add({ id: nextTenderId(), method, amount: value, balance: accountLeft });
    }
    if (isReferenced(method)) {
      if (!reference.trim()) return setProblem(REFERENCE_MISSING[method]);
      if (value > left) return setProblem(`This payment can take at most ${money(left)}.`);
      return add({ id: nextTenderId(), method, amount: value, reference });
    }
    add({ id: nextTenderId(), method: 'cash', amount: value });
  };

  // Most ways to pay the rest need no "Add" first: what is typed (or, left empty, what is
  // left to pay) is taken as the last payment when the sale is completed.
  const typedAmount = amount.trim() === '' ? suggested : parseAmount(amount, decimals);
  const last: TenderEntry | null =
    paysTheRest(method) && left > 0 && typedAmount !== null && typedAmount > 0
      ? method === 'card' || isReferenced(method)
        ? { id: 'last', method, amount: typedAmount, reference }
        : method === 'account_credit'
          ? { id: 'last', method, amount: typedAmount, balance: accountRemaining }
          : { id: 'last', method: 'cash', amount: typedAmount }
      : null;
  const settled = last ? [...entries, last] : entries;
  const final = last ? summarizeTenders(dueTotal, settled, decimals, money, total) : summary;
  /** The figures on screen: what was added, with the amount being typed on top. */
  const shown = amount.trim() === '' ? summary : final;

  const takesPrepaid = entries.some((e) => e.id === PREPAID_ENTRY);
  const pay = () => {
    if (awaitingApproval) return;
    if (takesPrepaid && !online) return setProblem(PREPAID_NEEDS_SERVER);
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
      title={receipt ? 'Receipt' : takeTitle(dueTotal, summary.prepaid, decimals, money)}
      subtitle={
        receipt
          ? undefined
          : tipAmount > 0
            ? `Sale ${money(total)} + tip ${money(tipAmount)}`
            : takesPrepaid && left <= 0
              ? 'Paid online: nothing more to collect'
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
          <PaymentFigures shown={shown} money={money} />
          {shownError && <ErpFormError>{shownError}</ErpFormError>}
          {approval}
          {final.problems
            .filter((p) => p !== shownError)
            .map((p) => (
              <p key={p} className={cn(chromeText.xs, 'text-warn')}>
                {p}
              </p>
            ))}
          {takesPrepaid && (
            <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {prepaidNote(prepaid, total, money)}
            </p>
          )}
          <PaymentList
            entries={entries}
            busy={busy}
            money={money}
            fixed={PREPAID_ENTRY}
            onRemove={(id) => {
              setEntries((list) => list.filter((e) => e.id !== id));
              if (body.current) focusLanding(body.current);
            }}
          />
          {(left > 0 || entries.length === 0) && (
            <>
              <div className="flex flex-col gap-3">
                <MethodPicker
                  methods={methods}
                  value={method}
                  onChange={(next) => {
                    setMethod(next);
                    setAmount('');
                    setReference('');
                    setProblem(null);
                  }}
                />
                {methods.some((m) => m.offline) && (
                  <p role="status" className={cn(chromeText.xs, 'm-0 text-ink2')}>
                    {OFFLINE_PAYMENTS}
                  </p>
                )}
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
                ) : method === 'loyalty' || method === 'prepaid_order' ? null : (
                  <AmountForm
                    method={method}
                    amount={amount}
                    reference={reference}
                    suggested={suggested}
                    account={account}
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
