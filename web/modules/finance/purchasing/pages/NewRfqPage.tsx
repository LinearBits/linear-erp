import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileQuestionIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { DraftLines } from '../components/DraftLines';
import { DraftReview } from '../components/DraftReview';
import { PurchaseTemplateBar } from '../components/PurchaseTemplateBar';
import { useDraftLines } from '../components/useDraftLines';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { RFQ_STARTS } from '../lib/purchaseTemplateList';
import { RFQ_FIELDS, supplierIds } from '../lib/purchaseTemplates';
import { refreshPurchasing } from '../lib/refresh';

const newSupplier = (id = '') => ({ key: crypto.randomUUID(), id });

/**
 * A new request for quotation: what is wanted, from which suppliers, by when.
 * Suppliers' quotes are then logged and compared on the RFQ's page.
 */
export default function NewRfqPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const [id] = useState(() => crypto.randomUUID());
  const [title, setTitle] = useState('');
  const [due, setDue] = useState('');
  const [description, setDescription] = useState('');
  const [suppliers, setSuppliers] = useState(() => [newSupplier()]);
  const draft = useDraftLines('rfq');
  const { lines } = draft;
  const asked = suppliers
    .map((supplier) => supplier.id)
    .filter(Boolean)
    .join(',');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const ready = Boolean(title.trim() && draft.ready === lines.length);
  useUnsavedChanges(
    Boolean(
      title.trim() ||
      due ||
      description.trim() ||
      suppliers.some((s) => s.id) ||
      lines.some((line) => line.product || line.quantity !== '1'),
    ),
  );

  async function submit(event: FormEvent, send: boolean) {
    event.preventDefault();
    if (busy || !ready) return;
    setBusy(true);
    setError('');
    try {
      const rfq = await createRecordOnce('RFQ', id, {
        title: title.trim(),
        status: send ? 'sent' : 'draft',
        ...(due ? { due_date: due } : {}),
        ...(description.trim() ? { description: description.trim() } : {}),
        supplier_ids: [...new Set(suppliers.map((s) => s.id).filter(Boolean))],
        items: lines.map((line) => ({
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          quantity: Number(line.quantity),
        })),
      });
      refreshPurchasing();
      toast.push(`RFQ ${String(rfq['rfq_number'] ?? '')} ${send ? 'sent' : 'saved'}`, 'success');
      navigate(erpModulePath('purchasing', `rfqs/${encodeURIComponent(String(rfq.id))}`));
    } catch (cause) {
      setError(errorText(cause, 'The RFQ could not be saved.'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <ErpPage
      size="default"
      icon={FileQuestionIcon}
      eyebrow="Purchasing"
      title="New request for quotation"
    >
      <form onSubmit={(event) => void submit(event, false)}>
        <fieldset disabled={busy} className="erp-draft-form min-w-0">
          <div className="erp-draft-frame">
            <ErpStack>
              <PurchaseTemplateBar
                surface="purchase-rfq"
                noun="request for quotation"
                builtIn={RFQ_STARTS}
                fields={RFQ_FIELDS}
                form={{
                  title,
                  due,
                  description,
                  suppliers: asked,
                }}
                draft={draft}
                onForm={(next) => {
                  setTitle(String(next['title'] ?? ''));
                  setDue(String(next['due'] ?? ''));
                  setDescription(String(next['description'] ?? ''));
                  if (next['suppliers'] !== asked) {
                    const ids = supplierIds(next['suppliers']);
                    setSuppliers(ids.length ? ids.map((id) => newSupplier(id)) : [newSupplier()]);
                  }
                }}
              />
              <ErpSection title="Request" padded>
                <div className="grid gap-3 sm:grid-cols-2">
                  <Field label="Title" required>
                    <TextInput
                      name="title"
                      required
                      placeholder="Paper and ink for the spring"
                      value={title}
                      onChange={(event) => setTitle(event.target.value)}
                    />
                  </Field>
                  <Field label="Responses due">
                    <TextInput
                      name="due_date"
                      type="date"
                      value={due}
                      onChange={(event) => setDue(event.target.value)}
                    />
                  </Field>
                </div>
                <Field label="Description">
                  <TextArea
                    name="description"
                    rows={3}
                    placeholder="Please include delivery, and say how long the price is valid."
                    value={description}
                    onChange={(event) => setDescription(event.target.value)}
                  />
                </Field>
              </ErpSection>
              <ErpSection
                title="Suppliers to ask"
                padded
                actions={
                  <Btn
                    type="button"
                    size="sm"
                    icon={<PlusIcon className="size-4" />}
                    onClick={() => setSuppliers((current) => [...current, newSupplier()])}
                  >
                    Add supplier
                  </Btn>
                }
              >
                {suppliers.map((supplier) => (
                  <div key={supplier.key} className="flex items-end gap-2 py-1">
                    <div className="min-w-0 flex-1">
                      <Field label="Supplier">
                        <RefPicker
                          name="supplier"
                          label="Supplier"
                          entity="Vendor"
                          value={supplier.id}
                          onChange={(next) =>
                            setSuppliers((current) =>
                              current.map((s) => (s.key === supplier.key ? { ...s, id: next } : s)),
                            )
                          }
                        />
                      </Field>
                    </div>
                    <Btn
                      type="button"
                      size="sm"
                      variant="quiet"
                      aria-label="Remove supplier"
                      disabled={suppliers.length < 2}
                      onClick={() =>
                        setSuppliers((current) => current.filter((s) => s.key !== supplier.key))
                      }
                      icon={<Trash2Icon className="size-4" />}
                    />
                  </div>
                ))}
              </ErpSection>
              <DraftLines draft={draft} />
            </ErpStack>
            <DraftReview
              draft={draft}
              due={due}
              suppliers={new Set(suppliers.map((s) => s.id).filter(Boolean)).size}
              ready={ready}
            >
              {error && (
                <p role="alert" className="text-sm text-bad">
                  {error}
                </p>
              )}
              <div className="flex flex-wrap gap-2">
                <Btn type="submit" variant="primary" disabled={busy || !ready}>
                  {busy ? 'Saving…' : 'Save draft RFQ'}
                </Btn>
                <Btn
                  type="button"
                  disabled={busy || !ready}
                  onClick={(event) => void submit(event, true)}
                >
                  Save and mark sent
                </Btn>
              </div>
            </DraftReview>
          </div>
        </fieldset>
      </form>
    </ErpPage>
  );
}
