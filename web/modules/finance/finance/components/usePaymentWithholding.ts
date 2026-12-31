import { useEffect, useState } from 'react';
import { currencyMinorUnits } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { Kind } from '../lib/paymentForm';
import {
  NO_WITHHOLDING_EDITS,
  withholdingDraft,
  withholdingPayload,
  type PaymentWithholding,
  type WithholdingDraft,
  type WithholdingEdits,
} from '../lib/withholding';

const TYPING_PAUSE_MS = 300;

export interface PaymentWithholdingState {
  /** The types the payment may use; empty when the company deducts no tax. */
  readonly types: PaymentWithholding['types'];
  readonly draft: WithholdingDraft;
  readonly belowMinimum: boolean;
  /** The tax shown is not yet the one for what was typed. */
  readonly pending: boolean;
  readonly error: string | null;
  readonly retry: () => void;
  readonly edit: (patch: Partial<WithholdingEdits>) => void;
  readonly payload: ReturnType<typeof withholdingPayload>;
}

/** The tax deducted from a payment being recorded, worked out by the server as it is typed. */
export function usePaymentWithholding({
  enabled,
  kind,
  amount,
  currency,
  documentId,
  partyId,
}: {
  readonly enabled: boolean;
  readonly kind: Kind;
  readonly amount: number;
  readonly currency: string | undefined;
  readonly documentId: string;
  readonly partyId: string;
}): PaymentWithholdingState {
  const paid = Number.isFinite(amount) && amount > 0 ? amount : 0;
  const subject = `${kind}:${documentId}:${partyId}:${currency}`;
  const [edits, setEdits] = useState<WithholdingEdits & { readonly of: string }>({
    ...NO_WITHHOLDING_EDITS,
    of: '',
  });
  // A corrected figure belongs to the amount it was corrected for; the type
  // chosen stays while the payment is for the same document and party.
  const mine = edits.of.startsWith(`${subject}|`);
  const current: WithholdingEdits = {
    typeId: mine ? edits.typeId : null,
    base: mine && edits.of === `${subject}|${paid}` ? edits.base : null,
    tax: mine && edits.of === `${subject}|${paid}` ? edits.tax : null,
  };
  const wanted = `${subject}:${current.typeId ?? 'auto'}:${paid}`;
  const [asked, setAsked] = useState(wanted);
  useEffect(() => {
    const timer = window.setTimeout(() => setAsked(wanted), TYPING_PAUSE_MS);
    return () => window.clearTimeout(timer);
  }, [wanted]);

  const settled = asked === wanted;
  // A company with no types is asked once; the rest is worked out per payment.
  const offered = useErpResource<PaymentWithholding>(
    enabled ? `fn:getPaymentWithholding:types:${kind}` : null,
    (signal) => callErpFunction('getPaymentWithholding', { payment_type: kind }, signal),
  );
  const types = offered.data?.types ?? [];
  const answer = useErpResource<PaymentWithholding>(
    enabled && settled && types.length > 0 ? `fn:getPaymentWithholding:${wanted}` : null,
    (signal) =>
      callErpFunction(
        'getPaymentWithholding',
        {
          payment_type: kind,
          amount: paid,
          ...(currency ? { currency } : {}),
          ...(documentId ? { invoice_id: documentId } : {}),
          ...(partyId ? { [kind === 'receipt' ? 'customer_id' : 'supplier_id']: partyId } : {}),
          ...(current.typeId === null ? {} : { withholding_type_id: current.typeId }),
        },
        signal,
      ),
  );

  // The last answer stays on screen while the next one is worked out, never after an error.
  const [last, setLast] = useState<{ readonly of: string; readonly answer?: PaymentWithholding }>({
    of: subject,
  });
  if (answer.data && last.answer !== answer.data) setLast({ of: subject, answer: answer.data });
  const offeredError = offered.error ?? offered.lastError ?? null;
  const shown =
    answer.data ??
    (answer.error ? offered.data : last.of === subject ? last.answer : undefined) ??
    offered.data;

  const draft = withholdingDraft(shown, current, paid, currencyMinorUnits(currency));
  return {
    types,
    draft,
    belowMinimum: shown?.below_minimum === true,
    pending:
      (offered.loading && !offered.data) ||
      (types.length > 0 && (!settled || (answer.loading && !answer.data))),
    error: offeredError ?? (answer.data ? null : answer.error),
    retry: offeredError ? offered.reload : answer.reload,
    edit: (patch) =>
      setEdits({
        ...current,
        ...('typeId' in patch ? { base: null, tax: null } : {}),
        ...('base' in patch ? { tax: null } : {}),
        ...patch,
        of: `${subject}|${paid}`,
      }),
    payload: withholdingPayload(draft, paid),
  };
}
