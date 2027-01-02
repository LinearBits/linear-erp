import { useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { ShoppingBasketIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { addDays, dayLongLabel, isIsoDay, localIsoDay, monthEnd } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { DraftLines } from '../components/DraftLines';
import { PurchaseTemplateBar } from '../components/PurchaseTemplateBar';
import { useDraftLines, validDraftQuantity } from '../components/useDraftLines';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { MAX_REQUEST_LINES } from '../lib/purchaseRequest';
import { REQUEST_STARTS } from '../lib/purchaseTemplateList';
import { REQUEST_FIELDS } from '../lib/purchaseTemplates';
import { refreshPurchasing } from '../lib/refresh';

/** Ask for something to be bought: what, how many, for which warehouse and by when. */
export default function NewRequestPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const [id] = useState(() => crypto.randomUUID());
  const [warehouse, setWarehouse] = useState('');
  const [neededBy, setNeededBy] = useState('');
  const [notes, setNotes] = useState('');
  const draft = useDraftLines('rfq');
  const { lines } = draft;
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const [error, setError] = useState('');
  const tooMany = lines.length > MAX_REQUEST_LINES;
  const ready = !tooMany && draft.ready === lines.length && (!neededBy || isIsoDay(neededBy));
  const today = localIsoDay();
  const invalidQuantity = lines.some((line) => !validDraftQuantity(line.quantity));
  useUnsavedChanges(
    Boolean(
      warehouse ||
      neededBy ||
      notes.trim() ||
      lines.some((line) => line.product || line.quantity !== '1'),
    ),
  );

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || submitting.current || !ready) return;
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      const request = await createRecordOnce('PurchaseRequest', id, {
        ...(warehouse ? { warehouse_id: warehouse } : {}),
        ...(neededBy ? { needed_by: neededBy } : {}),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
        items: lines.map((line) => ({
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          quantity: Number(line.quantity),
        })),
      });
      refreshPurchasing();
      toast.push(
        `Request ${String(request['request_number'] ?? '')} sent to the buyers`,
        'success',
      );
      navigate(
        `${erpModulePath('purchasing', 'request')}?id=${encodeURIComponent(String(request.id))}`,
      );
    } catch (cause) {
      setError(errorText(cause, 'The request could not be sent.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  return (
    <ErpPage
      size="default"
      icon={ShoppingBasketIcon}
      eyebrow="Purchasing"
      title="New purchase request"
      description="Say what you need. A buyer chooses the supplier and places the order."
    >
      <form onSubmit={(event) => void submit(event)} className="max-w-3xl">
        <fieldset disabled={busy} className="min-w-0">
          <ErpStack>
            <PurchaseTemplateBar
              surface="purchase-request"
              noun="purchase request"
              builtIn={REQUEST_STARTS}
              fields={REQUEST_FIELDS}
              form={{ warehouse, needed: neededBy, notes }}
              draft={draft}
              onForm={(next) => {
                setWarehouse(String(next['warehouse'] ?? ''));
                setNeededBy(String(next['needed'] ?? ''));
                setNotes(String(next['notes'] ?? ''));
              }}
            />
            <DraftLines draft={draft} />
            {draft.repeated && (
              <div className="flex flex-wrap items-center gap-2">
                <span className={cn(chromeText.sm, 'text-ink2')}>
                  Some products repeat with the same variant.
                </span>
                <Btn type="button" variant="quiet" size="sm" onClick={draft.mergeRepeatedItems}>
                  Combine quantities
                </Btn>
              </div>
            )}
            {draft.canUndoMerge && (
              <Btn
                type="button"
                variant="quiet"
                size="sm"
                className="self-start"
                onClick={draft.undoMerge}
              >
                Undo combine
              </Btn>
            )}
            <ErpSection title="Details" padded>
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="For warehouse">
                  <RefPicker
                    entity="Warehouse"
                    name="warehouse_id"
                    label="For warehouse"
                    value={warehouse}
                    onChange={setWarehouse}
                  />
                </Field>
                <div>
                  <Field label="Needed by">
                    <TextInput
                      name="needed_by"
                      type="date"
                      value={neededBy}
                      onChange={(event) => setNeededBy(event.target.value)}
                    />
                  </Field>
                  <div
                    role="group"
                    aria-label="Needed by shortcuts"
                    className="mt-1 flex flex-wrap gap-1"
                  >
                    {[
                      { label: 'Today', day: today },
                      { label: 'Tomorrow', day: addDays(today, 1) },
                      { label: 'In 7 days', day: addDays(today, 7) },
                      { label: 'Month end', day: monthEnd(today) },
                      { label: 'Clear date', day: '' },
                    ].map(({ label, day }) => (
                      <Btn
                        key={label}
                        type="button"
                        size="xs"
                        variant="quiet"
                        disabled={day === neededBy}
                        onClick={() => setNeededBy(day)}
                      >
                        {label}
                      </Btn>
                    ))}
                  </div>
                  {neededBy && !isIsoDay(neededBy) ? (
                    <p role="status" className={cn(chromeText.sm, 'text-warn')}>
                      Choose a valid date.
                    </p>
                  ) : neededBy && neededBy < today ? (
                    <p role="status" className={cn(chromeText.sm, 'text-warn')}>
                      This date has already passed.
                    </p>
                  ) : neededBy ? (
                    <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
                      {neededBy === today ? 'Needed today' : `Needed by ${dayLongLabel(neededBy)}`}
                    </p>
                  ) : null}
                </div>
              </div>
              <Field label="Notes for the buyer" className="mt-3">
                <TextArea
                  name="notes"
                  rows={3}
                  placeholder="We run out by Friday. The brand does not matter."
                  value={notes}
                  onChange={(event) => setNotes(event.target.value)}
                />
              </Field>
            </ErpSection>
            {error && <ErpFormError>{error}</ErpFormError>}
            <div className="flex flex-wrap items-center gap-3">
              <Btn type="submit" variant="primary" disabled={busy || !ready}>
                {busy ? 'Sending…' : 'Send request'}
              </Btn>
              <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
                {tooMany
                  ? `A request has at most ${MAX_REQUEST_LINES} lines. Remove or combine ${countOf(lines.length - MAX_REQUEST_LINES, 'line')}.`
                  : invalidQuantity
                    ? 'Enter quantities from 0.0001 to 9,999,999,999.9999 with up to four decimal places.'
                    : `${draft.ready} of ${countOf(lines.length, 'line')} ready${lines.length >= MAX_REQUEST_LINES - 10 ? ` · ${MAX_REQUEST_LINES} maximum` : ''}`}
              </span>
            </div>
          </ErpStack>
        </fieldset>
      </form>
    </ErpPage>
  );
}
