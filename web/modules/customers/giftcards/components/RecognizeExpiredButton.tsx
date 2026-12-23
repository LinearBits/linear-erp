import { useState } from 'react';
import { HourglassIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '../lib/giftCards';
import { invalidateGiftCards, recognizeGiftCardBreakage } from '../lib/giftCardsApi';

const cardsWord = (n: number) => `${formatCount(n)} ${n === 1 ? 'card' : 'cards'}`;

/**
 * "Recognise expired balances": a manager takes the value left on expired
 * cards to income (gift card breakage). Shown to editors while expired cards
 * hold value; the server refuses anyone who is not a manager.
 */
export function RecognizeExpiredButton({
  canRecognizeBreakage,
  expiredValue,
  expiredCards,
  currency,
}: {
  readonly canRecognizeBreakage?: boolean | undefined;
  readonly expiredValue: number;
  readonly expiredCards: number;
  readonly currency: string | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  if (!(canRecognizeBreakage ?? can('gift_cards:edit')) || expiredValue <= 0) return null;
  const held = formatMoney(expiredValue, currency);

  const recognize = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const res = await recognizeGiftCardBreakage();
      setOpen(false);
      invalidateGiftCards();
      if (res.cards === 0 && res.failed.length === 0) {
        toast.push('No expired balances were left to recognise.', 'info');
      } else {
        toast.push(
          `${formatMoney(res.amount, res.currency || currency)} from ${cardsWord(res.cards)} recognised as income`,
          'success',
        );
      }
      if (res.failed.length > 0) {
        const first = res.failed[0];
        toast.push(
          `${cardsWord(res.failed.length)} kept ${res.failed.length === 1 ? 'its' : 'their'} balance: ${first?.cardNumber ? `${first.cardNumber}, ` : ''}${first?.reason ?? ''}`,
          'error',
        );
      }
    } catch (err) {
      toast.push(errorText(err, 'The expired balances were not recognised.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        variant="quiet"
        icon={<HourglassIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => setOpen(true)}
      >
        Recognise expired balances
      </Btn>
      <ConfirmDialog
        open={open}
        title="Recognise expired balances as income?"
        body={`${held} is left on ${cardsWord(expiredCards)} whose expiry has passed. It moves from gift card liability to gift card breakage income, dated today, and the cards are emptied. Extending a card’s expiry later puts its balance back.`}
        confirmLabel={`Recognise ${held}`}
        cancelLabel="Not now"
        tone="primary"
        busy={busy}
        onConfirm={() => void recognize()}
        onClose={() => setOpen(false)}
      />
    </>
  );
}
