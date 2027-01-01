import { useCallback, useRef, useState, type ReactNode } from 'react';
import {
  BanknoteIcon,
  CheckCircle2Icon,
  CopyIcon,
  CreditCardIcon,
  GiftIcon,
  LandmarkIcon,
  MessageCircleIcon,
  NotebookPenIcon,
  RepeatIcon,
  ScrollTextIcon,
  ShoppingBagIcon,
  SmartphoneIcon,
  SparklesIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { PrintHtmlPreview, PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { parseAmount, roundMoney } from '../lib/checkout';
import { lineQuantityLabel } from '../lib/measured';
import { offlineReceiptPreviewHtml, printOfflineReceipt } from '../lib/offlineReceipt';
import { verifyGiftCard, type VerifiedGiftCard } from '../lib/posApi';
import {
  buildReceiptShareText,
  whatsappShareUrl,
  type ShareableReceipt,
} from '../lib/receiptShare';
import type { TenderEntry } from '../lib/tender';
import type { Method } from '../lib/tillMethods';
import { GiftReceiptPreviewDialog } from './GiftReceiptPreviewDialog';
import { PrintedReceipt } from './PrintedReceipt';
import { errorText } from '../lib/errors';
import { taxIsIncluded, type SaleReceipt } from '../lib/receiptTypes';

export type { SaleReceipt };

export type { Method };

export const METHOD_ICON: Readonly<Record<Method, ReactNode>> = {
  cash: <BanknoteIcon className="size-3.5" />,
  card: <CreditCardIcon className="size-3.5" />,
  gift_card: <GiftIcon className="size-3.5" />,
  loyalty: <SparklesIcon className="size-3.5" />,
  store_credit: <WalletIcon className="size-3.5" />,
  exchange_credit: <RepeatIcon className="size-3.5" />,
  prepaid_order: <ShoppingBagIcon className="size-3.5" />,
  mobile_payment: <SmartphoneIcon className="size-3.5" />,
  bank_transfer: <LandmarkIcon className="size-3.5" />,
  check: <ScrollTextIcon className="size-3.5" />,
  account_credit: <NotebookPenIcon className="size-3.5" />,
};

export type TipSelection = 0 | 10 | 15 | 20 | 'custom';

/** Quick tip buttons + custom input; tip is recorded separately from revenue in backend POS accounting. */
export function TipPicker({
  tipPct,
  customTip,
  tipAmount,
  money,
  onSelectPct,
  onCustomChange,
}: {
  readonly tipPct: TipSelection;
  readonly customTip: string;
  readonly tipAmount: number;
  readonly money: (n: number) => string;
  readonly onSelectPct: (pct: TipSelection) => void;
  readonly onCustomChange: (value: string) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className={cn(chromeText.xs, 'font-medium text-ink2')}>
          Tip {tipAmount > 0 ? `· ${money(tipAmount)}` : ''}
        </span>
        <div className="flex flex-wrap items-center gap-1">
          {([0, 10, 15, 20, 'custom'] as const).map((opt) => (
            <Btn
              key={String(opt)}
              size="xs"
              variant={tipPct === opt ? 'primary' : 'quiet'}
              onClick={() => onSelectPct(opt)}
            >
              {opt === 0 ? 'None' : opt === 'custom' ? 'Custom' : `${opt}%`}
            </Btn>
          ))}
        </div>
      </div>
      {tipPct === 'custom' && (
        <TextInput
          inputMode="decimal"
          autoComplete="off"
          value={customTip}
          placeholder="0.00"
          aria-label="Custom tip amount"
          onChange={(e) => onCustomChange(e.target.value)}
        />
      )}
    </div>
  );
}

/** A fresh id for a tender on the sale (one per added payment). */
export const nextTenderId = () => `t-${crypto.randomUUID()}`;

function Row({
  label,
  value,
  strong,
}: {
  readonly label: ReactNode;
  readonly value: string;
  readonly strong?: boolean;
}) {
  return (
    <div className="contents">
      <dt className={strong ? 'font-semibold text-ink' : 'text-ink3'}>{label}</dt>
      <dd className={cn('erp-num m-0', strong ? 'font-semibold text-ink' : 'text-ink')}>{value}</dd>
    </div>
  );
}

function OfflineCopyButton({
  receipt,
  currency,
}: {
  readonly receipt: SaleReceipt;
  readonly currency: string;
}) {
  const company = useErpCompany();
  const [error, setError] = useState<string | null>(null);
  return (
    <>
      <Btn
        size="xs"
        variant="ghost"
        onClick={() => {
          setError(null);
          void printOfflineReceipt(receipt, company, currency).catch((err: unknown) =>
            setError(errorText(err, 'The receipt did not print.')),
          );
        }}
      >
        Print offline copy
      </Btn>
      {error && <ErpFormError>{error}</ErpFormError>}
    </>
  );
}

/** Quick Split-Even calculator (2 / 3 / 4 / N ways) that fills a tender share in one tap. */
export function SplitEvenBar({
  remaining,
  decimals,
  money,
  onPickShare,
}: {
  readonly remaining: number;
  readonly decimals: number;
  readonly money: (n: number) => string;
  readonly onPickShare: (share: number) => void;
}) {
  const [customWays, setCustomWays] = useState('');
  if (remaining <= 0) return null;
  const splitFor = (ways: number) => {
    if (!Number.isFinite(ways) || ways < 2) return;
    const share = roundMoney(remaining / ways, decimals);
    if (share > 0) onPickShare(share);
  };
  return (
    <div className="flex flex-wrap items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/60 px-2.5 py-2">
      <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 font-medium text-ink2')}>
        <UsersIcon className="size-3.5 text-ink3" aria-hidden="true" />
        Split even
      </span>
      {[2, 3, 4].map((ways) => {
        const share = roundMoney(remaining / ways, decimals);
        return (
          <Btn
            key={ways}
            size="xs"
            variant="ghost"
            onClick={() => splitFor(ways)}
            title={`Fill ${money(share)} (1/${ways} of remaining)`}
          >
            ÷{ways} · {money(share)}
          </Btn>
        );
      })}
      <form
        className="inline-flex items-center gap-1"
        onSubmit={(e) => {
          e.preventDefault();
          const n = Math.floor(Number(customWays));
          if (n >= 2) {
            splitFor(n);
            setCustomWays('');
          }
        }}
      >
        <input
          type="text"
          inputMode="numeric"
          aria-label="Custom split ways"
          placeholder="÷N"
          value={customWays}
          onChange={(e) => setCustomWays(e.target.value.replace(/\D/g, '').slice(0, 2))}
          className={cn(
            chromeText.xs,
            'h-7 w-11 rounded border border-edge bg-panel px-1.5 text-center tabular-nums text-ink outline-none focus:border-[var(--eh-line)]',
          )}
        />
      </form>
    </div>
  );
}

/** The booked sale: what was bought, how it was paid, the change, digital share, and gift receipt. */
export function ReceiptView({
  receipt,
  currency,
  extra,
  printRequest = 0,
}: {
  readonly receipt: SaleReceipt;
  readonly currency: string;
  /** Counts the times the till asked for a print; each one opens the printed receipt and prints it. */
  readonly printRequest?: number | undefined;
  /** Shown under the booked line, on either view (the gift cards the sale issued). */
  readonly extra?: ReactNode;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const [giftPreview, setGiftPreview] = useState<ShareableReceipt | null>(null);
  const claimed = useRef(0);
  const claimPrint = useCallback(() => {
    if (printRequest <= claimed.current) return false;
    claimed.current = printRequest;
    return true;
  }, [printRequest]);
  const money = (n: number) => formatMoney(n, currency || undefined);
  const sharePayload = {
    storeName: company?.name || 'Receipt',
    invoiceNumber: receipt.invoiceNumber || undefined,
    customer: receipt.customer,
    total: receipt.total,
    currency,
    lines: receipt.lines.map((l) => ({
      name: l.name,
      quantity: l.quantity,
      unit: l.unit,
      amount: l.amount,
    })),
  };
  const offlineHtml =
    !receipt.saleId && receipt.offline
      ? offlineReceiptPreviewHtml(receipt, company, currency)
      : '';
  const hasPreview = Boolean(receipt.saleId || offlineHtml);

  const summaryBody = (
    <div className="flex flex-col gap-3">
      <div
        role="status"
        className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-good"
      >
        <span className={cn(chromeText.sm, 'inline-flex items-center gap-2 font-medium')}>
          <CheckCircle2Icon aria-hidden="true" className="size-4" />
          {receipt.offline
            ? `Saved offline (${receipt.invoiceNumber || 'Pending sync'})`
            : `Sale ${receipt.invoiceNumber || 'booked'}`}
        </span>
        {receipt.change > 0 && (
          <span className="ms-auto text-end">
            <span className={cn(chromeText.xs, 'block')}>Change to give back</span>
            <strong className="block text-3xl leading-tight font-semibold tabular-nums">
              {money(receipt.change)}
            </strong>
          </span>
        )}
      </div>
      <div className="pos-elev-1 flex flex-wrap items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/50 px-2.5 py-2">
        <Btn
          size="xs"
          variant="ghost"
          icon={<GiftIcon className="size-3.5" />}
          onClick={() => setGiftPreview(sharePayload)}
        >
          Gift receipt (no prices)
        </Btn>
        <Btn
          size="xs"
          variant="ghost"
          icon={<CopyIcon className="size-3.5" />}
          onClick={() => {
            const text = buildReceiptShareText(sharePayload);
            void navigator.clipboard
              ?.writeText(text)
              .then(() => toast.push('Digital receipt copied', 'success'))
              .catch(() => toast.push('Could not copy receipt text.', 'warn'));
          }}
        >
          Copy text
        </Btn>
        <Btn
          size="xs"
          variant="ghost"
          icon={<MessageCircleIcon className="size-3.5" />}
          onClick={() => {
            const url = whatsappShareUrl(buildReceiptShareText(sharePayload));
            window.open(url, '_blank', 'noopener,noreferrer');
          }}
        >
          WhatsApp
        </Btn>
      </div>
      {receipt.offline && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-warn/40 bg-warnbg/40 px-3 py-2">
          <p className={cn(chromeText.xs, 'm-0 text-ink2')}>
            OFFLINE — PENDING SYNC. Give this temporary reference{' '}
            <strong className="font-mono text-ink">{receipt.invoiceNumber || 'Pending'}</strong>. It
            syncs automatically once connected and receives its final invoice number.
          </p>
          <OfflineCopyButton receipt={receipt} currency={currency} />
        </div>
      )}
      {extra}
      <p className={cn(chromeText.sm, 'text-ink3')}>{receipt.customer}</p>
      <dl className={cn(chromeText.sm, 'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5')}>
        {receipt.lines.map((line, i) => (
          <Row
            key={i}
            label={
              <>
                {`${lineQuantityLabel(line)} × `}
                <bdi>{line.name}</bdi>
              </>
            }
            value={money(line.amount)}
          />
        ))}
      </dl>
      <dl
        className={cn(
          chromeText.sm,
          'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 border-t border-edge pt-3',
        )}
      >
        <Row label="Subtotal" value={money(receipt.subtotal)} />
        {receipt.discount > 0 && <Row label="Discounts" value={`−${money(receipt.discount)}`} />}
        <Row label={taxIsIncluded(receipt) ? 'Tax included' : 'Tax'} value={money(receipt.tax)} />
        {receipt.tip !== undefined && receipt.tip > 0 && (
          <Row label="Tip" value={money(receipt.tip)} />
        )}
        <Row label="Total" value={money(receipt.total)} strong />
        {receipt.tenders.map((t, i) => (
          <Row key={i} label={t.label} value={money(t.amount)} />
        ))}
        {receipt.change > 0 && <Row label="Change" value={money(receipt.change)} strong />}
      </dl>
      {receipt.tickets && receipt.tickets.length > 0 && (
        <section aria-label="Event tickets" className="flex flex-col gap-1">
          <p className={cn(chromeText.sm, 'font-semibold text-ink')}>Event tickets</p>
          <ul className="flex flex-col gap-0.5">
            {receipt.tickets.map((ticket) => (
              <li key={ticket.code} className={cn(chromeText.sm, 'flex justify-between gap-3')}>
                <span className="text-ink2">{ticket.name || 'Ticket'}</span>
                <span className="font-mono font-semibold text-ink">{ticket.code}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {receipt.warnings.map((warning) => (
        <p key={warning} className={cn(chromeText.xs, 'text-warn')}>
          {warning}
        </p>
      ))}
    </div>
  );

  if (!hasPreview) {
    return (
      <>
        {summaryBody}
        <GiftReceiptPreviewDialog receipt={giftPreview} onClose={() => setGiftPreview(null)} />
      </>
    );
  }

  return (
    <>
      <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        {summaryBody}
        {receipt.saleId ? (
          <PrintPreviewPanel badge="Receipt">
            <PrintedReceipt saleId={receipt.saleId} receiptData={receipt} claimPrint={claimPrint} />
          </PrintPreviewPanel>
        ) : (
          <PrintHtmlPreview
            title="Offline receipt print preview"
            badge="72 mm offline copy"
            html={offlineHtml}
            maxWidth="22rem"
            hint="Temporary offline slip; final invoice number is assigned on sync."
          />
        )}
      </div>
      <GiftReceiptPreviewDialog receipt={giftPreview} onClose={() => setGiftPreview(null)} />
    </>
  );
}

/** Checks a gift card (number and PIN) and takes part or all of the sale from it. */
export function GiftCardForm({
  left,
  decimals,
  money,
  used,
  onAdd,
}: {
  readonly left: number;
  readonly decimals: number;
  readonly money: (n: number) => string;
  readonly used: readonly string[];
  readonly onAdd: (entry: TenderEntry) => void;
}) {
  const [code, setCode] = useState('');
  const [pin, setPin] = useState('');
  const [card, setCard] = useState<VerifiedGiftCard | null>(null);
  const [amount, setAmount] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const check = async () => {
    if (!code.trim()) return setError('Enter or scan the card number.');
    setBusy(true);
    setError(null);
    try {
      const verified = await verifyGiftCard(code, pin);
      if (used.includes(verified.id)) {
        setError('This card is already on the sale.');
      } else if (verified.status && verified.status !== 'active') {
        setError(`This card is ${verified.status}.`);
      } else {
        setCard(verified);
        setAmount(String(roundMoney(Math.min(verified.balance, left), decimals)));
      }
    } catch (err) {
      setError(errorText(err, 'The card was not accepted.'));
    } finally {
      setBusy(false);
    }
  };

  // A card pays no more than it holds, and no tender but cash pays more than what is left.
  const most = card ? roundMoney(Math.max(0, Math.min(card.balance, left)), decimals) : 0;
  const limit = card && card.balance <= left ? 'the balance on the card' : 'what is left to pay';
  const typed = parseAmount(amount, decimals);

  const add = () => {
    if (!card) return void check();
    if (most <= 0) {
      return setError(
        card.balance <= 0 ? 'This card has no balance left.' : 'Nothing is left to pay.',
      );
    }
    if (typed === null || typed <= 0) return setError('Enter the amount to take from the card.');
    onAdd({
      id: nextTenderId(),
      method: 'gift_card',
      amount: Math.min(typed, most),
      cardId: card.id,
      code: card.code,
      token: card.token,
      balance: card.balance,
    });
  };

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        add();
      }}
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {!card ? (
        <div className="grid grid-cols-[1fr_8rem] gap-2">
          <Field label="Card number">
            <TextInput
              value={code}
              autoFocus
              autoComplete="off"
              onChange={(e) => setCode(e.target.value)}
            />
          </Field>
          <Field label="PIN">
            <TextInput
              type="password"
              inputMode="numeric"
              autoComplete="off"
              value={pin}
              onChange={(e) => setPin(e.target.value)}
            />
          </Field>
        </div>
      ) : (
        <>
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Card {card.code} holds <strong className="tabular-nums">{money(card.balance)}</strong>.
          </p>
          <Field
            label="Take from the card"
            hint={
              typed !== null && typed > most
                ? `${money(most)} will be taken, not more: that is ${limit}.`
                : `At most ${money(most)}: ${limit}.`
            }
          >
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              value={amount}
              autoFocus
              onChange={(e) => setAmount(e.target.value)}
            />
          </Field>
        </>
      )}
      <div className="flex justify-end gap-2">
        {card && (
          <Btn
            size="xs"
            variant="quiet"
            onClick={() => {
              setCard(null);
              setPin('');
            }}
          >
            Another card
          </Btn>
        )}
        <Btn size="xs" variant="primary" type="submit" loading={busy}>
          {busy ? 'Checking…' : card ? 'Add gift card' : 'Check card'}
        </Btn>
      </div>
    </form>
  );
}
