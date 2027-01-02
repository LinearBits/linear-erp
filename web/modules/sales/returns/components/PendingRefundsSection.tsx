import { useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { CheckCircle2Icon, HourglassIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatMoney, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { methodLabel } from '../lib/returnsHub';
import { errorText } from './shared';

interface PendingRefund {
  readonly payment_id?: string;
  readonly id?: string;
  readonly return_number?: string;
  readonly sale_number?: string;
  readonly amount?: number;
  readonly currency?: string;
  readonly payment_method?: string;
  readonly created_at?: string;
  /** Where the refund stands that goes back to the card by itself. */
  readonly card_refund?: 'sending' | 'sent' | 'unsure' | 'refused';
  readonly card_problem?: string;
}

const CARD_REFUND: Readonly<
  Record<
    NonNullable<PendingRefund['card_refund']>,
    { readonly label: string; readonly hint: string }
  >
> = {
  sending: { label: 'Going to the card', hint: 'This refund is sent to the card by itself.' },
  sent: {
    label: 'Back on the card',
    hint: 'Press Retry refund under Settings > Online payments to finish the record.',
  },
  unsure: {
    label: 'Not confirmed',
    hint: 'The payment service did not answer, so the money may already be on its way. Press Retry refund under Settings > Online payments to find out.',
  },
  refused: { label: 'Card refund failed', hint: '' },
};

export interface PendingRefundList {
  readonly items?: readonly PendingRefund[];
  readonly total?: number;
}

export function loadPendingRefunds(signal: AbortSignal) {
  return callErpFunction<PendingRefundList>('listPendingRefunds', { page: 1, size: 25 }, signal);
}

interface Settling {
  readonly paymentId: string;
  readonly label: string;
  readonly amount: number;
  readonly currency?: string | undefined;
}

/**
 * Refunds a card terminal or gateway has not paid back yet, each of which can
 * be marked settled by hand with the external reference. Nothing shows while
 * none are pending; a failed read says so with a retry, quietly over the
 * refunds still shown when it was a refresh. Once one is settled here, the
 * section stays (saying when none are left) and focus moves to the row now in
 * the settled one's place.
 */
export function PendingRefundsSection({
  data,
  error,
  onRetry,
  currency,
  onSettled,
}: {
  readonly data: PendingRefundList | undefined;
  readonly error: string | null | undefined;
  readonly onRetry: () => void;
  readonly currency: string | undefined;
  readonly onSettled: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [settling, setSettling] = useState<Settling | null>(null);
  const [manualRef, setManualRef] = useState('');
  const [manualNote, setManualNote] = useState('');
  const [refMissing, setRefMissing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [settledHere, setSettledHere] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const items = data?.items ?? [];
  const typed = manualRef.trim() !== '' || manualNote.trim() !== '';
  const listed = items.length > 0 || (settledHere && data !== undefined);
  const refreshFailed = (className?: string) =>
    error && data ? (
      <RefreshFailed
        quiet
        what="pending external refunds"
        error={error}
        onRetry={onRetry}
        className={className}
      />
    ) : null;
  const { guard, prompt } = useUnsavedChanges(settling !== null && typed);

  useFocusRescue(listRef, { control: 'button' });

  const close = () => {
    setSettling(null);
    setRefMissing(false);
  };

  const markManualRefund = async (event: FormEvent) => {
    event.preventDefault();
    if (!settling || busy) return;
    if (!manualRef.trim()) {
      flushSync(() => setRefMissing(true));
      focusFirstInvalid(formRef.current);
      return;
    }
    setBusy(true);
    try {
      await callErpFunction('markPendingRefundManual', {
        payment_id: settling.paymentId,
        reference: manualRef.trim(),
        note: manualNote.trim() || undefined,
      });
      toast.push('Pending refund marked as settled manually.', 'success');
      setSettledHere(true);
      onSettled();
      close();
      setManualRef('');
      setManualNote('');
    } catch (err) {
      toast.push(errorText(err, 'Could not mark refund as settled.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      {error && !data && (
        <LoadFailed
          title="Could not load pending external refunds."
          error={error}
          onRetry={onRetry}
        />
      )}
      {!listed && refreshFailed()}
      {listed && (
        <ErpSection
          title="Pending external refunds"
          icon={HourglassIcon}
          count={data?.total ?? items.length}
          description="Refunds a card terminal or gateway has not paid back yet."
          landmark
          bodyClassName="p-1.5"
        >
          {refreshFailed('mb-1.5')}
          <div ref={listRef} tabIndex={-1} className="outline-none">
            {items.length === 0 ? (
              <EmptyState
                className="py-5"
                icon={<CheckCircle2Icon />}
                title="No refunds are waiting"
                hint="Every external refund has been paid back or settled."
              />
            ) : (
              <ul aria-label="Pending external refunds" className="divide-y divide-edge">
                {items.map((pr, index) => {
                  const pid = pr.payment_id || pr.id || String(index);
                  const label = pr.return_number || pr.sale_number || pid;
                  const amount = Number(pr.amount ?? 0);
                  const card = pr.card_refund && CARD_REFUND[pr.card_refund];
                  const byHand = !card || pr.card_refund === 'refused';
                  const hint = card && (card.hint || pr.card_problem);
                  return (
                    <li
                      key={pid}
                      data-row-key={pid}
                      className="flex flex-wrap items-center gap-2 px-2 py-2"
                    >
                      <span
                        className={cn(
                          chromeText.sm,
                          'min-w-0 flex-1 truncate font-medium text-ink',
                        )}
                      >
                        {label}
                      </span>
                      <span className={cn(chromeText.xs, 'text-ink3')}>
                        {methodLabel(pr.payment_method || 'card')}
                      </span>
                      <span className={cn(chromeText.sm, 'erp-num min-w-24 text-ink')}>
                        {formatMoney(amount, pr.currency || currency)}
                      </span>
                      <Chip tone="warn" icon={null}>
                        {card ? card.label : 'Awaiting refund'}
                      </Chip>
                      {byHand && can('sales:void') && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          data-print="hide"
                          icon={<CheckCircle2Icon className="size-3" />}
                          onClick={() => {
                            setManualRef('');
                            setManualNote('');
                            setRefMissing(false);
                            setSettling({
                              paymentId: pid,
                              label,
                              amount,
                              currency: pr.currency || currency,
                            });
                          }}
                        >
                          Mark refunded manually
                        </Btn>
                      )}
                      {hint && <p className={cn(chromeText.xs, 'm-0 w-full text-ink3')}>{hint}</p>}
                    </li>
                  );
                })}
              </ul>
            )}
            {(data?.total ?? 0) > items.length && items.length > 0 && (
              <p className={cn(chromeText.xs, 'px-2 py-1.5 text-ink3 tabular-nums')}>
                {showingOf(items.length, data?.total ?? 0, 'pending refund')}
              </p>
            )}
          </div>
        </ErpSection>
      )}

      <ErpDialog
        open={settling !== null}
        size="small"
        hue="emerald"
        busy={busy}
        onClose={() => guard(close)}
        title="Mark pending refund settled"
        subtitle={
          settling
            ? `${settling.label} · ${formatMoney(settling.amount, settling.currency)}`
            : undefined
        }
      >
        <form
          ref={formRef}
          onSubmit={(e) => void markManualRefund(e)}
          className="flex flex-col gap-3"
        >
          <Field
            label="External refund reference"
            required
            hint="Card terminal receipt ID, gateway refund ID, or bank transfer reference."
            error={refMissing ? 'Enter the reference the refund was paid under.' : undefined}
          >
            <TextInput
              disabled={busy}
              value={manualRef}
              onChange={(e) => {
                setManualRef(e.target.value);
                setRefMissing(false);
              }}
              placeholder="e.g. TXN-REF-9921"
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
          <Field label="Notes">
            <TextArea
              disabled={busy}
              placeholder="Sent to the card used for the sale."
              rows={2}
              value={manualNote}
              onChange={(e) => setManualNote(e.target.value)}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Btn variant="ghost" type="button" disabled={busy} onClick={() => guard(close)}>
              Cancel
            </Btn>
            <Btn type="submit" variant="primary" loading={busy}>
              Confirm manual refund
            </Btn>
          </div>
        </form>
      </ErpDialog>
      {prompt}
    </>
  );
}
