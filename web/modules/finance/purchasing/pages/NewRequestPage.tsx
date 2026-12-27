import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { ShoppingBasketIcon } from 'lucide-react';
import { Btn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { DraftLines } from '../components/DraftLines';
import { PurchaseTemplateBar } from '../components/PurchaseTemplateBar';
import { useDraftLines } from '../components/useDraftLines';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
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
  const [error, setError] = useState('');
  const ready = draft.ready === lines.length;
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
    if (busy || !ready) return;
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
                <Field label="Needed by">
                  <TextInput
                    name="needed_by"
                    type="date"
                    value={neededBy}
                    onChange={(event) => setNeededBy(event.target.value)}
                  />
                </Field>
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
            <div>
              <Btn type="submit" variant="primary" disabled={busy || !ready}>
                {busy ? 'Sending…' : 'Send request'}
              </Btn>
            </div>
          </ErpStack>
        </fieldset>
      </form>
    </ErpPage>
  );
}
