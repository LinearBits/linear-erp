import { useId, useState } from 'react';
import { Btn, chromeText, cn, Field, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { formatDecimal, formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import {
  fetchMergePreview,
  mergeCustomers,
  movedRecords,
  previewKey,
  takenOver,
  type CustomerCard,
} from '../lib/merge';
import { formatDate } from '../lib/format';

/**
 * Makes two cards of one customer into one. `first` is the card it was opened
 * from; the other is picked here unless `second` names it.
 */
export function MergeSheet({
  first,
  second = '',
  onClose,
  onMerged,
}: {
  readonly first: string;
  readonly second?: string;
  readonly onClose: () => void;
  /** Called with the customer that was kept. */
  readonly onMerged: (kept: string) => void;
}) {
  const toast = useToast();
  const [other, setOther] = useState(second);
  const [keepOther, setKeepOther] = useState(false);
  const dirty = useEdited(other, keepOther);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const keep = keepOther ? other : first;
  const join = keepOther ? first : other;
  const same = other === first;
  const preview = useErpResource(other && !same ? previewKey(keep, join) : null, (signal) =>
    fetchMergePreview(keep, join, signal),
  );
  const plan = preview.data;
  const moved = plan ? movedRecords(plan.records) : '';
  const taken = plan ? takenOver(plan.takes_over) : '';

  const merge = async () => {
    setBusy(true);
    setError(null);
    try {
      await mergeCustomers(keep, join);
      toast.push(`${nameOf(plan?.keep)} now has everything from both`, 'success');
      onMerged(keep);
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'The customers were not merged.',
      );
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      title="Merge two customers"
      footer={
        <>
          <SheetCancel />
          <Btn
            variant="primary"
            loading={busy}
            disabled={!plan || Boolean(plan.blocked) || preview.loading}
            onClick={() => void merge()}
          >
            Merge
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-4" inert={busy}>
        {error && <ErpFormError>{error}</ErpFormError>}
        {!second && (
          <Field
            label="The other customer"
            hint="The same person or business on a second card."
            error={same ? 'Choose a different customer.' : undefined}
          >
            <RefPicker
              entity="Customer"
              name="merge-with"
              label="The other customer"
              value={other}
              onChange={(id) => {
                setOther(id);
                setKeepOther(false);
                setError(null);
              }}
              allowCreate={false}
              placeholder="Name, email, or phone"
            />
          </Field>
        )}
        {preview.error ? (
          <LoadFailed
            bare
            title="Could not compare these customers."
            error={preview.error}
            onRetry={preview.reload}
          />
        ) : !other || same ? null : !plan ? (
          <Skeleton className="h-32 w-full" />
        ) : (
          <>
            <KeepChoice
              cards={keepOther ? [plan.joined, plan.keep] : [plan.keep, plan.joined]}
              kept={plan.keep.id}
              onKeep={(id) => setKeepOther(id === other)}
            />
            {plan.blocked ? (
              <ErpFormError>{plan.blocked}</ErpFormError>
            ) : (
              <div className={cn(chromeText.sm, 'flex flex-col gap-2 text-ink2')}>
                <p className="m-0">
                  {moved
                    ? `${nameOf(plan.keep)} also gets: ${moved}.`
                    : 'The other card has no records of its own.'}
                </p>
                {taken && <p className="m-0">Missing details are filled in: {taken}.</p>}
                <p className="m-0">
                  Prices, group and credit terms stay as they are on the card you keep. The other
                  card is archived. This cannot be undone.
                </p>
              </div>
            )}
          </>
        )}
      </div>
    </Sheet>
  );
}

const nameOf = (card: CustomerCard | undefined) => card?.full_name?.trim() || 'The customer';

function KeepChoice({
  cards,
  kept,
  onKeep,
}: {
  readonly cards: readonly CustomerCard[];
  readonly kept: string;
  readonly onKeep: (id: string) => void;
}) {
  const name = useId();
  return (
    <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
      <legend className={cn(chromeText.sm, 'mb-1.5 p-0 font-medium text-ink')}>
        Which card do you keep?
      </legend>
      {cards.map((card) => (
        <label
          key={card.id}
          className={cn(
            'flex cursor-pointer items-start gap-2.5 rounded-[var(--radius)] border px-3 py-2',
            card.id === kept ? 'border-[var(--eh-accent)] bg-[var(--eh-soft)]' : 'border-edge',
          )}
        >
          <input
            type="radio"
            name={name}
            checked={card.id === kept}
            onChange={() => onKeep(card.id)}
            className={cn(focusRing, 'mt-1')}
          />
          <CardFacts card={card} />
        </label>
      ))}
    </fieldset>
  );
}

/** What tells two cards of one customer apart. */
export function CardFacts({ card }: { readonly card: CustomerCard }) {
  const currency = useErpCurrency();
  const reach = [card.customer_number && `#${card.customer_number}`, card.phone, card.email];
  const holds = [
    card.account_balance ? `Owes ${formatMoney(card.account_balance, currency)}` : null,
    card.store_credit_balance
      ? `Store credit ${formatMoney(card.store_credit_balance, currency)}`
      : null,
    card.loyalty_points ? `${formatDecimal(card.loyalty_points)} points` : null,
    card.last_purchase_date ? `Last bought ${formatDate(card.last_purchase_date)}` : null,
    card.created_at ? `Added ${formatDate(card.created_at)}` : null,
  ];
  return (
    <span className="flex min-w-0 flex-col gap-0.5">
      <span className={cn(chromeText.sm, 'break-words text-ink')}>{nameOf(card)}</span>
      <span className={cn(chromeText.xs, 'break-all text-ink2')}>
        {reach.filter(Boolean).join(' · ')}
      </span>
      <span className={cn(chromeText.xs, 'text-ink3')}>{holds.filter(Boolean).join(' · ')}</span>
    </span>
  );
}
