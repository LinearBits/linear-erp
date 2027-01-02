import { useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, useToast } from '@linearbits/sdk/ui';
import { hasRefundableCredit } from '@erp/kit/refundCredit';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { OpenTillField } from '@erp/components/OpenTillField';
import { ErpStack } from '@erp/components/PageKit';
import { RefundCreditSheet, useRefundableCredit } from '@erp/components/RefundCreditSheet';
import {
  cancellationText,
  cancellationWhy,
  invalidateAfterSettling,
  outcomeLabel,
  outcomePermission,
  outcomes,
  returnsAtTill,
  settleRequest,
  useCancellation,
  type Cancellation,
  type Outcome,
  type SettleForm,
} from '../lib/cancellation';

const EMPTY: SettleForm = { reason: '', sessionId: '', registerId: '' };

function doneText(c: Cancellation, outcome: Outcome): string {
  if (outcome === 'reopen') return 'Open to decide again';
  if (outcome === 'close') return 'Nothing is given back';
  if (c.way === 'fee_invoice') return outcome === 'apply' ? 'Fee charged' : 'Fee let go';
  return outcome === 'apply' && c.give_back <= 0 ? 'Kept' : 'Given back';
}

function SettleStep({
  id,
  cancellation,
  outcome,
  onDone,
  onClose,
}: {
  readonly id: string;
  readonly cancellation: Cancellation;
  readonly outcome: Outcome;
  readonly onDone: () => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLElement>(null);
  const [form, setForm] = useState<SettleForm>(EMPTY);
  const [tried, setTried] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const label = outcomeLabel(cancellation, outcome);
  const reasonNeeded = outcome !== 'apply';
  const change = (patch: Partial<SettleForm>) => setForm((current) => ({ ...current, ...patch }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setTried(true);
    if (reasonNeeded && !form.reason.trim()) {
      requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    setError(null);
    setSaving(true);
    try {
      await callErpFunction(
        'settleBookingCancellation',
        settleRequest(id, cancellation, outcome, form),
      );
      toast.push(doneText(cancellation, outcome), 'success');
      invalidateAfterSettling();
      onDone();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Nothing was recorded.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpStack
      as="form"
      ref={formRef}
      noValidate
      aria-label={label}
      onSubmit={(e) => void submit(e)}
    >
      {outcome === 'apply' &&
        (cancellation.way === 'fee_invoice' ||
          (cancellation.way === 'credit_note' && cancellation.give_back > 0)) && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {cancellation.way === 'fee_invoice'
              ? 'This sends the customer’s account an invoice with the fee, plus any tax you charge on it.'
              : 'This issues a credit note. If the invoice was already paid, pay the credit back next.'}
          </p>
        )}
      {returnsAtTill(cancellation, outcome) && (
        <>
          <OpenTillField
            label="Till"
            value={form.sessionId ? form : null}
            disabled={saving}
            onChange={(till) =>
              change({ sessionId: till?.sessionId ?? '', registerId: till?.registerId ?? '' })
            }
          />
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            The money goes back the way it was paid. Cash comes out of this till; give a card
            payment back on the card terminal.
          </p>
        </>
      )}
      <Field
        label={reasonNeeded ? 'Reason' : 'Note'}
        required={reasonNeeded}
        error={tried && reasonNeeded && !form.reason.trim() ? 'Say why.' : undefined}
      >
        <TextArea
          placeholder="The customer is ill and calls back to rebook."
          rows={2}
          maxLength={500}
          disabled={saving}
          value={form.reason}
          onChange={(e) => change({ reason: e.target.value })}
        />
      </Field>
      {error && <ErpFormError>{error}</ErpFormError>}
      <div className="flex flex-wrap gap-2">
        <Btn type="submit" size="sm" variant="primary" loading={saving}>
          {label}
        </Btn>
        <Btn size="sm" variant="quiet" disabled={saving} onClick={onClose}>
          Cancel
        </Btn>
      </div>
    </ErpStack>
  );
}

/** Pays the customer the credit the credit note left them, when there is any. */
function PayBack({ customerId }: { readonly customerId: string }) {
  const credit = useRefundableCredit('receivable', customerId, true);
  const [open, setOpen] = useState(false);
  if (!credit.data || !hasRefundableCredit(credit.data)) return null;
  return (
    <>
      <div data-print="hide">
        <Btn size="sm" variant="primary" onClick={() => setOpen(true)}>
          Refund credit
        </Btn>
      </div>
      {open && (
        <RefundCreditSheet
          side="receivable"
          partyId={customerId}
          credit={credit.data}
          onClose={() => setOpen(false)}
          onRefunded={credit.reload}
        />
      )}
    </>
  );
}

/**
 * What a cancelled or missed booking still owes or gets back, under the company's
 * cancellation rule or its no-show fee, and the decision.
 */
export function CancellationPanel({
  recordId,
  onChanged,
}: {
  readonly recordId: string;
  readonly onChanged: () => void;
}) {
  const can = useErpCan();
  const cancellation = useCancellation(recordId);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  if (cancellation.error && !cancellation.data) {
    return (
      <LoadFailed
        bare
        title="Could not load the fee and refund of this booking."
        error={cancellation.error}
        onRetry={cancellation.reload}
      />
    );
  }
  if (!cancellation.data) {
    return (
      <Skeleton className="h-10 w-full" ariaLabel="Loading the fee and refund of this booking" />
    );
  }
  const current = cancellation.data;
  const why = cancellationWhy(current);
  const allowed = outcomes(current).filter((step) => {
    const needs = outcomePermission(current, step);
    return can('appointments:edit') && (!needs || can(needs));
  });
  return (
    <div className="flex flex-col gap-2">
      <p className={cn(chromeText.sm, 'm-0 text-ink')}>{cancellationText(current)}</p>
      {why && (
        <p
          className={cn(chromeText.xs, 'm-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-ink3')}
        >
          <span>{why}</span>
          <LogicFlowInlineLink
            target={{
              kind: 'rule',
              id: 'bookings.cancellation_policy',
              title: 'Booking cancellation policy',
              entityType: 'Appointment',
              entityId: recordId,
            }}
          >
            View rule flow
          </LogicFlowInlineLink>
        </p>
      )}
      {current.note && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{`Note: ${current.note}`}</p>
      )}
      {current.settled_by === 'credit_note' && current.customer_id && can('payment:create') && (
        <PayBack customerId={current.customer_id} />
      )}
      {outcome && allowed.includes(outcome) ? (
        <SettleStep
          key={outcome}
          id={recordId}
          cancellation={current}
          outcome={outcome}
          onClose={() => setOutcome(null)}
          onDone={() => {
            setOutcome(null);
            cancellation.reload();
            onChanged();
          }}
        />
      ) : (
        allowed.length > 0 && (
          <div className="flex flex-wrap gap-2" data-print="hide">
            {allowed.map((step, i) => (
              <Btn
                key={step}
                size="sm"
                variant={i === 0 && step === 'apply' ? 'primary' : 'quiet'}
                onClick={() => setOutcome(step)}
              >
                {outcomeLabel(current, step)}
              </Btn>
            ))}
          </div>
        )
      )}
    </div>
  );
}
