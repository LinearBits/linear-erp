import { useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileQuestionIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isIsoDay, localIsoDay, monthEnd } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DraftLines } from '../components/DraftLines';
import { DraftReview } from '../components/DraftReview';
import { PurchaseTemplateBar } from '../components/PurchaseTemplateBar';
import { useDraftLines, validDraftQuantity } from '../components/useDraftLines';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { RFQ_STARTS } from '../lib/purchaseTemplateList';
import { RFQ_FIELDS, supplierIds } from '../lib/purchaseTemplates';
import { refreshPurchasing } from '../lib/refresh';

const newSupplier = (id = '') => ({ key: crypto.randomUUID(), id });
const MAX_SUPPLIERS = 50;
const MAX_LINES = 200;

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
  const invited = [...new Set(suppliers.map((supplier) => supplier.id.trim()).filter(Boolean))];
  const asked = invited.join(',');
  const suggested = useErpResource(
    draft.productIds.length
      ? `entity:Product:rfq-suppliers:${JSON.stringify(draft.productIds)}`
      : null,
    async (signal) => {
      const products = await fetchEntitiesById('Product', draft.productIds, signal, [
        'id',
        'supplier_id',
      ]);
      const ids = products.map((row) => String(row['supplier_id'] ?? '').trim()).filter(Boolean);
      if (!ids.length) return [];
      const vendors = await fetchEntitiesById('Vendor', ids, signal, ['id', 'status']);
      return vendors.filter((row) => row['status'] === 'active').map((row) => String(row.id));
    },
  );
  const additional = (suggested.data ?? []).filter((id) => !invited.includes(id));
  const addSuggested = () => setSuppliers([...invited, ...additional].map((id) => newSupplier(id)));
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const [error, setError] = useState('');
  const today = localIsoDay();
  const invalidDue = Boolean(due && !isIsoDay(due));
  const problem =
    invited.length > MAX_SUPPLIERS
      ? `Choose at most ${MAX_SUPPLIERS} suppliers.`
      : lines.length > MAX_LINES
        ? `An RFQ has at most ${MAX_LINES} lines. Remove or combine the excess lines.`
        : draft.repeated
          ? 'Combine repeated products with the same variant before saving.'
          : lines.some((line) => !validDraftQuantity(line.quantity))
            ? 'Enter quantities from 0.0001 to 9,999,999,999.9999 with up to four decimal places.'
            : '';
  const ready = Boolean(title.trim() && draft.ready === lines.length && !invalidDue && !problem);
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
    if (busy || submitting.current || !ready) return;
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      const rfq = await createRecordOnce('RFQ', id, {
        title: title.trim(),
        status: send ? 'sent' : 'draft',
        ...(due ? { due_date: due } : {}),
        ...(description.trim() ? { description: description.trim() } : {}),
        supplier_ids: invited,
        items: lines.map((line) => ({
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          quantity: Number(line.quantity),
        })),
      });
      refreshPurchasing();
      const number = String(rfq['rfq_number'] ?? '');
      const status = rfq['status'];
      if (status && status !== (send ? 'sent' : 'draft')) {
        toast.push(
          `RFQ ${number} already exists with status “${String(status)}”. Review the saved record.`,
          'info',
        );
      } else {
        toast.push(`RFQ ${number} ${send ? 'marked sent' : 'saved'}`, 'success');
      }
      navigate(erpModulePath('purchasing', `rfqs/${encodeURIComponent(String(rfq.id))}`));
    } catch (cause) {
      setError(errorText(cause, 'The RFQ could not be saved.'));
    } finally {
      submitting.current = false;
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
                  <div>
                    <Field
                      label="Responses due"
                      error={invalidDue ? 'Choose a valid date.' : undefined}
                    >
                      <TextInput
                        name="due_date"
                        type="date"
                        value={due}
                        onChange={(event) => setDue(event.target.value)}
                      />
                    </Field>
                    <div
                      role="group"
                      aria-label="Response deadline shortcuts"
                      className="mt-1 flex flex-wrap gap-1"
                    >
                      {[
                        { label: 'Tomorrow', value: addDays(today, 1) },
                        { label: 'In 7 days', value: addDays(today, 7) },
                        { label: 'Month end', value: monthEnd(today) },
                        { label: 'Clear date', value: '' },
                      ].map(({ label, value }) => (
                        <Btn
                          type="button"
                          size="xs"
                          variant="quiet"
                          key={label}
                          disabled={due === value}
                          onClick={() => setDue(value)}
                        >
                          {label}
                        </Btn>
                      ))}
                    </div>
                    {due && !invalidDue && due < today && (
                      <p role="status" className={cn(chromeText.sm, 'text-warn')}>
                        This response deadline has already passed.
                      </p>
                    )}
                  </div>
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
                    disabled={suppliers.length >= MAX_SUPPLIERS}
                    onClick={() => setSuppliers((current) => [...current, newSupplier()])}
                  >
                    Add supplier
                  </Btn>
                }
              >
                {additional.length > 0 && (
                  <Btn
                    type="button"
                    variant="quiet"
                    size="sm"
                    disabled={invited.length + additional.length > MAX_SUPPLIERS}
                    onClick={addSuggested}
                  >
                    Add {countOf(additional.length, 'product supplier')}
                  </Btn>
                )}
                {suggested.error && (
                  <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
                    Could not look up product suppliers. Choose suppliers manually or{' '}
                    <Btn type="button" size="xs" variant="quiet" onClick={suggested.reload}>
                      Retry lookup
                    </Btn>
                  </p>
                )}
                {invited.length < suppliers.filter((supplier) => supplier.id.trim()).length && (
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={cn(chromeText.sm, 'text-ink2')}>
                      Repeated suppliers are included once.
                    </span>
                    <Btn
                      type="button"
                      size="xs"
                      variant="quiet"
                      onClick={() => setSuppliers(invited.map((id) => newSupplier(id)))}
                    >
                      Remove duplicates
                    </Btn>
                  </div>
                )}
                {suppliers.map((supplier) => (
                  <div key={supplier.key} className="flex items-end gap-2 py-1">
                    <div className="min-w-0 flex-1">
                      <Field label="Supplier">
                        <RefPicker
                          name="supplier"
                          label="Supplier"
                          entity="Vendor"
                          filter={{ status: 'active' }}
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
              {draft.repeated && (
                <Btn
                  type="button"
                  size="sm"
                  variant="quiet"
                  className="self-start"
                  onClick={draft.mergeRepeatedItems}
                >
                  Combine quantities
                </Btn>
              )}
              {draft.canUndoMerge && (
                <Btn
                  type="button"
                  size="sm"
                  variant="quiet"
                  className="self-start"
                  onClick={draft.undoMerge}
                >
                  Undo combine
                </Btn>
              )}
            </ErpStack>
            <DraftReview draft={draft} due={due} suppliers={invited.length} ready={ready}>
              {problem && (
                <p role="status" className={cn(chromeText.sm, 'text-warn')}>
                  {problem}
                </p>
              )}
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
