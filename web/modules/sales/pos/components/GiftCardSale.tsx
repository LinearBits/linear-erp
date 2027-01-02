import { useEffect, useId, useState } from 'react';
import { GiftIcon, KeyRoundIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import { ErpApiError } from '@erp-platform/api/http';
import type { CartLine } from '../lib/cart';
import { parseAmount } from '../lib/checkout';
import { errorText } from '../lib/errors';
import {
  GIFT_CARD_MAX_VALUE,
  GIFT_CARDS_OFFLINE,
  giftCardAmountProblem,
  giftCardLine,
  normalizeCardNumber,
  type IssuedGiftCard,
} from '../lib/giftCardSale';
import { giftCardBalance } from '../lib/posApi';
import { useFieldErrors } from './focusHelpers';

/** Whether the browser has a connection (`online`/`offline` events). */
export function useOnline(): boolean {
  const [online, setOnline] = useState(
    () => typeof navigator === 'undefined' || navigator.onLine !== false,
  );
  useEffect(() => {
    const up = () => setOnline(true);
    const down = () => setOnline(false);
    window.addEventListener('online', up);
    window.addEventListener('offline', down);
    return () => {
      window.removeEventListener('online', up);
      window.removeEventListener('offline', down);
    };
  }, []);
  return online;
}

type Mode = 'new' | 'top_up';
type GiftField = 'amount' | 'number';

/** A card can be loaded while it is active, or spent down to nothing. */
const LOADABLE = new Set(['active', 'exhausted', '']);

/**
 * Sells a gift card on the sale in hand: a new card for an amount, or a top-up
 * of a card by its number (checked first). The card is issued or loaded when
 * the sale completes, online only.
 */
export function GiftCardSaleSheet({
  currency,
  decimals,
  money,
  topUps,
  online,
  onAdd,
  onClose,
}: {
  readonly currency: string;
  readonly decimals: number;
  readonly money: (n: number) => string;
  /** Card numbers already topped up on this sale. */
  readonly topUps: readonly string[];
  readonly online: boolean;
  readonly onAdd: (line: CartLine) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const fields = useFieldErrors<GiftField>();
  const [mode, setMode] = useState<Mode>('new');
  const [amount, setAmount] = useState('');
  const [number, setNumber] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const add = async () => {
    setError(null);
    if (!online) return setError(GIFT_CARDS_OFFLINE);
    const value = parseAmount(amount, decimals);
    const problem = giftCardAmountProblem(value, decimals, money);
    if (problem || value === null) return fields.fail('amount', problem ?? 'Enter the amount.');
    if (mode === 'new') {
      fields.clear();
      return onAdd(giftCardLine({ amount: value, decimals }));
    }
    const code = normalizeCardNumber(number);
    if (!code) return fields.fail('number', 'Enter or scan the card number.');
    if (topUps.includes(code)) {
      return fields.fail('number', 'This card is already topped up on this sale.');
    }
    fields.clear();
    setBusy(true);
    try {
      const card = await giftCardBalance(code);
      if (!card) return fields.fail('number', `No gift card has the number ${code}.`);
      if (!LOADABLE.has(card.status)) {
        return fields.fail('number', `This card is ${card.status}: it cannot be topped up.`);
      }
      if (card.currency && currency && card.currency.toUpperCase() !== currency.toUpperCase()) {
        return fields.fail('number', `This card is in ${card.currency}, not ${currency}.`);
      }
      onAdd(giftCardLine({ amount: value, number: card.code || code, decimals }));
    } catch (err) {
      // A cashier who may not look cards up still tops one up: checkout checks the card.
      if (err instanceof ErpApiError && err.status === 403) {
        onAdd(giftCardLine({ amount: value, number: code, decimals }));
      } else {
        setError(errorText(err, 'Could not look the card up.'));
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      onClose={onClose}
      dirty={amount.trim() !== '' || number.trim() !== ''}
      busy={busy}
      title="Gift card"
      subtitle="Sell a new card or top one up"
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" type="submit" form={formId} loading={busy} disabled={!online}>
            {mode === 'new' ? 'Add gift card' : busy ? 'Checking…' : 'Add top-up'}
          </Btn>
        </>
      }
    >
      <form
        ref={fields.formRef}
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!busy) void add();
        }}
      >
        {!online && <ErpFormError>{GIFT_CARDS_OFFLINE}</ErpFormError>}
        {error && online && <ErpFormError>{error}</ErpFormError>}
        <Segments<Mode>
          label="Gift card"
          value={mode}
          onChange={(next) => {
            setMode(next);
            setError(null);
            fields.clear();
          }}
          options={[
            { value: 'new', label: 'New card' },
            { value: 'top_up', label: 'Top up a card' },
          ]}
        />
        {mode === 'top_up' && (
          <Field label="Card number" required error={fields.errorOf('number')}>
            <TextInput
              value={number}
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              autoFocus
              onChange={(e) => setNumber(e.target.value.toUpperCase())}
            />
          </Field>
        )}
        <Field
          label={mode === 'new' ? 'Amount on the card' : 'Amount to add'}
          required
          error={fields.errorOf('amount')}
          hint={`Up to ${money(GIFT_CARD_MAX_VALUE)} on one card.`}
        >
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            autoFocus={mode === 'new'}
            onChange={(e) => setAmount(e.target.value)}
          />
        </Field>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {mode === 'new'
            ? 'The card is issued when the sale completes. Its number and PIN are shown once, on the receipt screen.'
            : 'The value is loaded onto the card when the sale completes.'}{' '}
          Gift card value is never discounted or taxed, earns no points, and cannot be returned.
        </p>
      </form>
    </ErpDialog>
  );
}

/** A gift card line in the cart: its value as is, and a way to take it off. */
export function GiftCardCartLine({
  line,
  amount,
  money,
  onRemove,
}: {
  readonly line: CartLine;
  readonly amount: number;
  readonly money: (n: number) => string;
  readonly onRemove: () => void;
}) {
  return (
    <li className="flex items-center gap-2 border-b border-edge px-3 py-2">
      <GiftIcon aria-hidden="true" className="size-3.5 shrink-0 text-[var(--eh-ink)]" />
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
          {line.name}
        </span>
        <span className={cn(chromeText.xs, 'block text-ink3')}>
          Gift card value · no discount or tax
        </span>
      </span>
      <Btn
        size="xs"
        variant="quiet"
        aria-label={`Remove ${line.name}`}
        icon={<XIcon className="size-3" />}
        className="min-h-9 min-w-9 justify-center pointer-coarse:min-h-11 pointer-coarse:min-w-11"
        onClick={onRemove}
      />
      <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>{money(amount)}</span>
    </li>
  );
}

/**
 * The cards a completed sale issued or topped up. A new card's PIN is shown
 * here once: it lives only in this screen's memory and is gone with it (and a
 * printed page leaves it out).
 */
export function IssuedGiftCards({
  cards,
  money,
}: {
  readonly cards: readonly IssuedGiftCard[];
  readonly money: (n: number) => string;
}) {
  if (cards.length === 0) return null;
  const pins = cards.some((c) => c.pin);
  const withheld = cards.some((c) => c.pinWithheld);
  return (
    <section
      aria-label="Gift cards"
      data-print="hide"
      className="flex flex-col gap-2 rounded-[var(--radius)] border border-warn/40 bg-warnbg/40 p-3"
    >
      <p className={cn(chromeText.sm, 'flex items-center gap-2 font-semibold text-ink')}>
        <GiftIcon aria-hidden="true" className="size-4" />
        Gift cards on this sale
      </p>
      {pins && (
        <p role="note" className={cn(chromeText.sm, 'flex gap-2 text-ink2')}>
          <KeyRoundIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-warn" />
          <span>
            <strong className="text-ink">Shown once.</strong> Give the customer each card’s number
            and PIN now: the PIN is not printed, kept, or shown again. A manager can reset a lost
            PIN from Gift cards.
          </span>
        </p>
      )}
      <ul className="flex flex-col divide-y divide-edge">
        {cards.map((card, i) => (
          <li key={card.cardId || card.number || i} className="flex flex-col gap-0.5 py-1.5">
            <span className={cn(chromeText.sm, 'flex items-baseline justify-between gap-3')}>
              <span className="font-mono font-semibold text-ink">{card.number || 'Gift card'}</span>
              <span className="erp-num text-ink">
                {card.reloaded ? `+${money(card.amount)}` : money(card.amount)}
              </span>
            </span>
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {card.reloaded ? (
                `Topped up · balance ${money(card.balance)}`
              ) : card.pin ? (
                <>
                  PIN <span className="font-mono text-sm font-semibold text-ink">{card.pin}</span>
                </>
              ) : (
                'New card · its PIN was already shown when the sale was first completed.'
              )}
            </span>
          </li>
        ))}
      </ul>
      {withheld && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          A PIN shown before cannot be shown again: reset it from Gift cards if the customer does
          not have it.
        </p>
      )}
    </section>
  );
}
