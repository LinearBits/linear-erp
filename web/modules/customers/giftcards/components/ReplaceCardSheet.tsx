import { useId, useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import {
  cardCurrency,
  errorText,
  REPLACE_REASONS,
  type ReplacedCard,
  type ReplaceReason,
} from '../lib/giftCards';
import { invalidateGiftCards, replaceGiftCard } from '../lib/giftCardsApi';

/**
 * Replaces a lost, stolen, or damaged card that still holds money: a new card
 * takes its balance, currency, customer, and expiry, and this one is
 * cancelled. Only a manager may; the server checks and its refusal is shown.
 */
export function ReplaceCardSheet({
  card,
  currency,
  onClose,
  onReplaced,
}: {
  readonly card: ErpRecord;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onReplaced: (replacement: ReplacedCard) => void;
}) {
  const formId = useId();
  const [reason, setReason] = useState<ReplaceReason>('lost');
  const [saving, setSaving] = useState(false);
  const submitted = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const code = String(card['card_number'] ?? '');
  const held = formatMoney(Number(card['balance']) || 0, cardCurrency(card, currency));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitted.current) return;
    submitted.current = true;
    setSaving(true);
    setError(null);
    try {
      const replacement = await replaceGiftCard(String(card.id), reason);
      if (
        (replacement.replacedId && replacement.replacedId !== card.id) ||
        (replacement.replacedCardNumber && replacement.replacedCardNumber !== code) ||
        replacement.id === card.id
      ) {
        invalidateGiftCards();
        setError(
          'The returned card does not match this replacement. Refresh the ledger before continuing.',
        );
        return;
      }
      onReplaced(replacement);
    } catch (err) {
      submitted.current = false;
      setError(errorText(err, 'The card was not replaced.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      open
      onClose={saving ? () => undefined : onClose}
      title={`Replace ${code || 'gift card'}`}
      subtitle="The balance moves to a new card; this one is cancelled."
      footer={
        <>
          <Btn variant="quiet" onClick={onClose} disabled={saving}>
            Keep card
          </Btn>
          <Btn
            variant="primary"
            type="submit"
            form={formId}
            loading={saving}
            disabled={submitted.current}
          >
            Replace card
          </Btn>
        </>
      }
    >
      <ErpStack as="form" id={formId} noValidate onSubmit={(event) => void submit(event)}>
        <div className="flex flex-col gap-1">
          <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Why</span>
          <Segments<ReplaceReason>
            label="Why"
            value={reason}
            onChange={setReason}
            options={REPLACE_REASONS}
          />
        </div>
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {`A new card is issued with this card’s ${held}, customer, and expiry, and this card stops working at once. The new card’s PIN is shown only once.`}
        </p>
        <p className={cn(chromeText.xs, 'text-ink3')}>Only a manager can replace a card.</p>
        {error && <ErpFormError>{error}</ErpFormError>}
      </ErpStack>
    </Sheet>
  );
}
