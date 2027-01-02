import { useRef, useState } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { localDayOf, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { ErpApiError } from '@erp-platform/api/http';
import { effectiveCardStatus, errorText, formatDay } from '../lib/giftCards';
import { invalidateGiftCards, setGiftCardExpiry } from '../lib/giftCardsApi';

/**
 * A card's expiry in its sheet, with "Change expiry" for editors on an active
 * or expired card. A later date (or none) brings an expired card back; if its
 * balance was taken to income, the server puts it back on the card (a manager
 * only) and says so here. No card's expiry moves before today (the company's
 * day): a card is ended early by cancelling it.
 */
export function ExpiryField({
  card,
  mayEdit,
  currency,
}: {
  readonly card: ErpRecord;
  readonly mayEdit: boolean;
  readonly currency: string | undefined;
}) {
  const toast = useToast();
  const current = localDayOf(card['expiry_date']) ?? '';
  const [editing, setEditing] = useState(false);
  const [day, setDay] = useState(current);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const [version, setVersion] = useState(card['updated_at']);
  const [invalid, setInvalid] = useState<string | undefined>();
  const status = String(card['status'] ?? '').toUpperCase();
  const expired = String(effectiveCardStatus(card)).toUpperCase() === 'EXPIRED';
  const shown = card['expiry_date'] ? formatDay(card['expiry_date']) : 'Never';
  if (
    !mayEdit ||
    (status !== 'ACTIVE' && status !== 'EXPIRED' && status !== 'EXHAUSTED') ||
    typeof card.id !== 'string'
  ) {
    return <>{shown}</>;
  }
  const cardId = card.id;
  const before = Number(card['balance']) || 0;

  const save = async () => {
    if (submitting.current) return;
    if (version !== card['updated_at']) {
      setInvalid('The card changed. Close this editor and review its latest expiry.');
      return;
    }
    if (day && day < localIsoDay()) {
      setInvalid(
        expired
          ? 'Pick today or a later day to bring the card back.'
          : 'The expiry cannot be before today; to end a gift card early, cancel it.',
      );
      return;
    }
    submitting.current = true;
    setSaving(true);
    try {
      const saved =
        typeof version === 'string'
          ? await setGiftCardExpiry(cardId, day, version)
          : await setGiftCardExpiry(cardId, day);
      const after = Number(saved['balance']) || 0;
      invalidateGiftCards();
      setEditing(false);
      toast.push(
        after > before
          ? `Expiry saved; ${formatMoney(after - before, currency)} is back on the card`
          : 'Expiry saved',
        'success',
      );
    } catch (err) {
      if (err instanceof ErpApiError && (err.status === 409 || err.status === 412)) {
        invalidateGiftCards();
        setEditing(false);
      }
      toast.push(errorText(err, 'The expiry was not saved.'), 'error');
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  if (!editing) {
    return (
      <span className="inline-flex flex-wrap items-center gap-1.5">
        {shown}
        <Btn
          size="xs"
          variant="ghost"
          onClick={() => {
            setDay(current);
            setVersion(card['updated_at']);
            setInvalid(undefined);
            setEditing(true);
          }}
        >
          {expired ? 'Extend expiry' : 'Change expiry'}
        </Btn>
      </span>
    );
  }
  return (
    <div className="flex flex-col gap-1.5">
      <Field label="New expiry date" dense error={invalid}>
        <TextInput
          type="date"
          autoFocus
          value={day}
          onChange={(e) => {
            setDay(e.target.value);
            setInvalid(undefined);
          }}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return;
            e.preventDefault();
            void save();
          }}
        />
      </Field>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        Leave it empty for no expiry. If this card’s expired balance was taken to income, a later
        date puts it back on the card; only a manager can do that.
      </p>
      <div className="flex gap-1.5">
        <Btn size="xs" variant="primary" loading={saving} onClick={() => void save()}>
          Save expiry
        </Btn>
        <Btn size="xs" variant="quiet" disabled={saving} onClick={() => setEditing(false)}>
          Cancel
        </Btn>
      </div>
    </div>
  );
}
