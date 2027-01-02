import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from 'react';
import { PrinterIcon, StickyNoteIcon, WalletCardsIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { focusLanding, rescueFocus } from '@erp/components/focusRescue';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { parseAmount, roundMoney } from '../lib/checkout';
import { printerManager } from '../lib/hardware/printerManager';
import type { IssuedGiftCard } from '../lib/giftCardSale';
import { buildImplicitFinalTender, buildNextTenderEntry } from '../lib/paymentComposer';
import type { TillTenders } from '../lib/posApi';
import {
  maxPointsFor,
  POINTS_NOT_REDEEMABLE,
  pointsRedeemable,
  summarizeTenders,
  type TenderEntry,
  type TenderSummary,
} from '../lib/tender';
import { tillMethods, type Method, type TillAccount } from '../lib/tillMethods';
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
  SplitEvenBar,
  TipPicker,
  type SaleReceipt,
  type TipSelection,
} from './PaymentParts';
import { IssuedGiftCards } from './GiftCardSale';
import { prepaidNote } from './OnlineOrderNotes';
import { PaymentFigures, PaymentList } from './PaymentTotals';
import { AmountForm, MethodPicker, OfflinePayments, PointsForm } from './TenderForms';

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
  tippableTotal,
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
  onMethod,
  onPay,
  onClose,
  onNewSale,
  onPayOutExchange,
  unsettled = false,
  onRetry,
}: {
  readonly total: number;
  /** Sale total excluding gift card face value, used as the percentage tip base. */
  readonly tippableTotal?: number | undefined;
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
  /** The way to pay on screen, as the sheet opens and each time it changes. */
  readonly onMethod?: ((method: Method) => void) | undefined;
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
  useEffect(() => {
    if (usable.length > 0 && !usable.some((m) => m.value === method)) {
      setMethod(usable[0]!.value);
    }
  }, [usable, method]);
  const sayMethod = useEffectEvent(() => onMethod?.(method));
  useEffect(() => sayMethod(), [method]);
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

  const tipBase = Math.max(0, tippableTotal ?? total);
  const tipAmount =
    tipPct === 'custom'
      ? Math.max(0, parseAmount(customTip, decimals) ?? 0)
      : tipPct > 0
        ? roundMoney((tipBase * tipPct) / 100, decimals)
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
    const built = buildNextTenderEntry({
      method,
      amount,
      reference,
      points,
      decimals,
      suggested,
      left,
      leftForStored,
      creditRemaining,
      storeCreditBalance,
      exchangeRemaining,
      exchangeCredit,
      accountRemaining,
      accountLeft,
      loyalty,
      pointsUsed,
      maxPoints,
      money,
      nextId: nextTenderId,
    });
    if (!built.ok) return setProblem(built.problem);
    add(built.entry);
  };

  // Most ways to pay the rest need no "Add" first: what is typed (or, left empty, what is
  // left to pay) is taken as the last payment when the sale is completed.
  const last = buildImplicitFinalTender({
    method,
    amount,
    reference,
    suggested,
    left,
    decimals,
    accountRemaining,
  });
  const settled = last ? [...entries, last] : entries;
  const final = last ? summarizeTenders(dueTotal, settled, decimals, money, total) : summary;
  /** The figures on screen: what was added, with the amount being typed on top. */
  const shown = amount.trim() === '' ? summary : final;

  const takesPrepaid = entries.some((e) => e.id === PREPAID_ENTRY);
  const pay = () => {
    if (busy || awaitingApproval) return;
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
    <ErpDialog
      open
      size="xlarge"
      hue="emerald"
      padded={Boolean(receipt)}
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
      leading={
        !receipt ? (
          <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
            <WalletCardsIcon className="size-4" aria-hidden="true" />
          </span>
        ) : undefined
      }
      footer={
        receipt ? (
          <>
            {receipt.saleId && (
              <Btn
                variant="ghost"
                className="min-h-11 flex-1 justify-center text-sm"
                icon={<PrinterIcon className="size-4" />}
                onClick={() => setPrintRequest((n) => n + 1)}
              >
                Print receipt
              </Btn>
            )}
            <Btn
              ref={newSaleRef}
              variant="primary"
              className="min-h-11 flex-1 justify-center text-sm"
              onClick={onNewSale}
              autoFocus
            >
              New sale
            </Btn>
          </>
        ) : unsettled ? (
          <>
            <p role="status" className={cn(chromeText.xs, 'm-0 me-auto text-ink2')}>
              {UNSETTLED_PAYMENT}
            </p>
            <Btn variant="good" onClick={onRetry} loading={busy} autoFocus>
              {busy ? 'Checking…' : 'Retry payment'}
            </Btn>
          </>
        ) : (
          <>
            <Btn variant="quiet" className="min-h-10" onClick={back} disabled={busy}>
              Back to the cart
            </Btn>
            <Btn
              ref={completeRef}
              variant="primary"
              className="min-h-10 flex-1 justify-center text-sm sm:flex-initial sm:min-w-52"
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
          className="grid grid-cols-1 divide-y divide-edge outline-none lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:divide-x lg:divide-y-0"
        >
          <div className="flex flex-col gap-3 bg-panel2/30 p-4">
            <PaymentFigures shown={shown} money={money} />
            {takesPrepaid && (
              <p role="status" className={cn(chromeText.xs, 'm-0 text-ink2')}>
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
            {left > 0 && !unsettled && (
              <SplitEvenBar
                remaining={left}
                decimals={decimals}
                money={money}
                onPickShare={(share) => {
                  setProblem(null);
                  setAmount(share.toFixed(decimals));
                }}
              />
            )}
            {tips && !unsettled && (
              <TipPicker
                tipPct={tipPct}
                customTip={customTip}
                tipAmount={tipAmount}
                money={money}
                onSelectPct={setTipPct}
                onCustomChange={setCustomTip}
              />
            )}
            {notesOpen || notes ? (
              <Field dense label="Note on the sale">
                <TextInput
                  placeholder="Gift wrapped"
                  value={notes}
                  autoFocus={notesOpen}
                  onChange={(e) => setNotes(e.target.value)}
                />
              </Field>
            ) : (
              <Btn
                size="xs"
                variant="quiet"
                className="self-start"
                icon={<StickyNoteIcon className="size-3.5" />}
                onClick={() => setNotesOpen(true)}
              >
                Note on the sale
              </Btn>
            )}
          </div>

          <div className="flex flex-col gap-3 p-4">
            {shownError && <ErpFormError>{shownError}</ErpFormError>}
            {approval}
            {final.problems
              .filter((p) => p !== shownError)
              .map((p) => (
                <p key={p} className={cn(chromeText.xs, 'm-0 text-warn')}>
                  {p}
                </p>
              ))}
            {(left > 0 || entries.length === 0) && (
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
                <OfflinePayments methods={methods} />
                {pointsIdle && (
                  <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{POINTS_NOT_REDEEMABLE}</p>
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
            )}
          </div>
        </div>
      )}
      {prompt}
    </ErpDialog>
  );
}
