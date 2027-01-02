import { useId, useState, type FormEvent, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { Btn, chromeText, cn, Field, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { text } from '../lib/customer360';
import { convertEnquiry, fetchLikelyCustomers } from '../lib/enquiries';
import { profilePath } from '../lib/format';
import { CardFacts } from './MergeSheet';

const ADD = 'new';
const PICK = 'pick';

/** Makes whoever asked a customer, new or known, and starts their quotation. */
export function ConvertEnquirySheet({
  record,
  onClose,
}: {
  readonly record: ErpRecord;
  readonly onClose: () => void;
}) {
  const recordId = text(record.id);
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const formId = useId();
  const known = text(record['customer_id']);
  const name = text(record['organisation']) || text(record['person_name']);
  const mayAdd = can('customers:create') && Boolean(name);
  const mayQuote = can('quotations:create') && !text(record['quotation_id']);
  const likely = useErpResource(known ? null : `customers:enquiry-likely:${recordId}`, (signal) =>
    fetchLikelyCustomers(recordId, signal),
  );
  const matches = likely.data ?? [];
  const [chosen, setChosen] = useState<string | null>(null);
  const [picked, setPicked] = useState('');
  const [quotation, setQuotation] = useState(mayQuote);
  const dirty = useEdited(chosen, picked, quotation);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const waiting = !known && likely.loading && !likely.data;
  const choice = chosen ?? matches[0]?.id ?? (mayAdd && !likely.error ? ADD : PICK);
  const customerId = known || (choice === PICK ? picked : choice === ADD ? '' : choice);
  const ready =
    !waiting &&
    can('customerenquiry:edit') &&
    record['status'] !== 'lost' &&
    (known ? mayQuote && quotation : (choice === ADD && mayAdd) || customerId !== '');

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    setError(null);
    try {
      const done = await convertEnquiry(recordId, { customerId, quotation: quotation && mayQuote });
      toast.push(
        done.customer_added ? 'Customer added' : 'Enquiry linked to the customer',
        'success',
      );
      onClose();
      if (quotation && mayQuote && done.quotation_id) {
        void navigate(
          `${erpModulePath('sales', 'compose')}?type=quotation&id=${encodeURIComponent(done.quotation_id)}`,
        );
      } else {
        void navigate(profilePath(done.customer_id));
      }
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Nothing was changed.');
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      title={known ? 'Start a quotation' : 'Make them a customer'}
      footer={
        <>
          <SheetCancel />
          <Btn type="submit" form={formId} variant="primary" loading={busy} disabled={!ready}>
            Continue
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        inert={busy}
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-4"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        {!known && likely.error && (
          <LoadFailed
            bare
            title="Could not check for existing customers."
            error={likely.error}
            onRetry={likely.reload}
          />
        )}
        {waiting ? (
          <Skeleton className="h-24 w-full" />
        ) : (
          <>
            {!known && (
              <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
                <legend className={cn(chromeText.sm, 'mb-1.5 p-0 font-medium text-ink')}>
                  {matches.length > 0 ? 'They may be a customer already' : 'Who are they?'}
                </legend>
                {matches.map((card) => (
                  <Choice key={card.id} value={card.id} chosen={choice} onChoose={setChosen}>
                    <CardFacts card={card} />
                  </Choice>
                ))}
                {mayAdd && (
                  <Choice value={ADD} chosen={choice} onChoose={setChosen}>
                    Add {name} as a new customer
                  </Choice>
                )}
                <Choice value={PICK} chosen={choice} onChoose={setChosen}>
                  Another customer
                </Choice>
              </fieldset>
            )}
            {!known && choice === PICK && (
              <Field label="Customer">
                <RefPicker
                  entity="Customer"
                  name="enquiry-customer"
                  label="Customer"
                  value={picked}
                  onChange={setPicked}
                  allowCreate={false}
                  placeholder="Name, email, or phone"
                />
              </Field>
            )}
            {!known && can('customers:create') && !name && (
              <p className={cn(chromeText.sm, 'text-ink3')}>
                Add a name or business to the enquiry before creating a customer.
              </p>
            )}
            {mayQuote && !known && (
              <ErpSwitch
                label="Start a quotation for them"
                checked={quotation}
                onChange={setQuotation}
              />
            )}
            {known && mayQuote && (
              <p className={cn(chromeText.sm, 'text-ink2')}>
                Start a draft quotation for the linked customer. The enquiry title becomes its note.
              </p>
            )}
          </>
        )}
      </form>
    </Sheet>
  );
}

function Choice({
  value,
  chosen,
  onChoose,
  children,
}: {
  readonly value: string;
  readonly chosen: string;
  readonly onChoose: (value: string) => void;
  readonly children: ReactNode;
}) {
  return (
    <label
      className={cn(
        chromeText.sm,
        'flex cursor-pointer items-start gap-2.5 rounded-[var(--radius)] border px-3 py-2 text-ink',
        value === chosen ? 'border-[var(--eh-accent)] bg-[var(--eh-soft)]' : 'border-edge',
      )}
    >
      <input
        type="radio"
        name="enquiry-choice"
        checked={value === chosen}
        onChange={() => onChoose(value)}
        className={cn(focusRing, 'mt-1')}
      />
      <span className="min-w-0">{children}</span>
    </label>
  );
}
