import { useLayoutEffect, useRef, useState } from 'react';
import { currentSessionScope } from '@erp-platform/api/session';
import { HourglassIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '../lib/giftCards';
import {
  invalidateGiftCards,
  readGiftCardOutstanding,
  recognizeGiftCardBreakage,
} from '../lib/giftCardsApi';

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
  stale,
}: {
  readonly canRecognizeBreakage?: boolean | undefined;
  readonly expiredValue: number;
  readonly expiredCards: number;
  readonly currency: string | undefined;
  readonly stale: boolean;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [review, setReview] = useState<{
    amount: number;
    count: number;
    currency: string | undefined;
  } | null>(null);
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const reviewed = useRef(review);
  useLayoutEffect(() => {
    reviewed.current = review;
    return () => {
      reviewed.current = null;
    };
  }, [review]);
  const allowed =
    (canRecognizeBreakage ?? can('gift_cards:edit')) &&
    Boolean(currency) &&
    expiredValue > 0 &&
    expiredCards > 0;
  const changed =
    review &&
    (review.amount !== expiredValue ||
      review.count !== expiredCards ||
      review.currency !== currency);
  if (review && (stale || changed || !allowed)) setReview(null);
  if (!allowed) return null;
  const held = formatMoney(review?.amount ?? expiredValue, currency);

  const recognize = async () => {
    if (running.current || !review?.currency || stale || changed) return;
    const scope = currentSessionScope();
    running.current = true;
    setBusy(true);
    try {
      const fresh = await readGiftCardOutstanding();
      if (scope !== currentSessionScope() || reviewed.current !== review) return;
      if (
        fresh.expiredValue !== review.amount ||
        fresh.expiredCards !== review.count ||
        (fresh.currency && fresh.currency !== review.currency) ||
        fresh.canRecognizeBreakage === false
      ) {
        setReview(null);
        invalidateGiftCards();
        toast.push(
          'Expired balances or permissions changed. Review the latest figures before recognizing income.',
          'info',
        );
        return;
      }
      const res = await recognizeGiftCardBreakage({
        amount: review.amount,
        cards: review.count,
        currency: review.currency,
      });
      if (scope !== currentSessionScope()) return;
      setReview(null);
      invalidateGiftCards();
      if (res.cards === 0 && res.failed.length === 0) {
        toast.push('No expired balances were left to recognize.', 'info');
      } else {
        toast.push(
          `${formatMoney(res.amount, res.currency || currency)} from ${cardsWord(res.cards)} recognized as income`,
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
      if (scope === currentSessionScope()) {
        setReview(null);
        invalidateGiftCards();
        toast.push(errorText(err, 'The expired balances were not recognized.'), 'error');
      }
    } finally {
      running.current = false;
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        variant="quiet"
        icon={<HourglassIcon aria-hidden="true" className="size-3.5" />}
        disabled={stale || busy}
        onClick={() => setReview({ amount: expiredValue, count: expiredCards, currency })}
      >
        Recognize expired balances
      </Btn>
      <ConfirmDialog
        open={Boolean(review && !changed && !stale)}
        title="Recognize expired balances as income?"
        body={`${held} is left on ${cardsWord(expiredCards)} whose expiry has passed. It moves from gift card liability to gift card breakage income, dated today, and the cards are emptied. Extending a card’s expiry later puts its balance back.`}
        confirmLabel={`Recognize ${held}`}
        cancelLabel="Not now"
        tone="primary"
        busy={busy}
        onConfirm={() => void recognize()}
        onClose={() => setReview(null)}
      />
    </>
  );
}
