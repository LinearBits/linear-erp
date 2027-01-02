import { useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardListIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { CustomFieldInputs } from '@erp/components/CustomFields';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { useCustomFieldDraft } from '@erp/hooks/useCustomFieldDraft';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { COMPANY_ADDRESS, DeliveryAddress, deliverToValues } from '../components/DeliveryAddress';
import { DraftLines } from '../components/DraftLines';
import { DraftReview } from '../components/DraftReview';
import { PurchaseNoteTemplates } from '../components/PurchaseNoteTemplates';
import { PurchaseTemplateBar } from '../components/PurchaseTemplateBar';
import { orderedValues, useDraftLines } from '../components/useDraftLines';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { createPurchaseDraft } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { PAYMENT_TERMS } from '../lib/options';
import { expectedDateIn, PO_EXPECTED_CHIPS } from '../lib/poPresets';
import { ORDER_STARTS } from '../lib/purchaseTemplateList';
import { ORDER_FIELDS } from '../lib/purchaseTemplates';
import { refreshPurchasing } from '../lib/refresh';

export default function NewPurchaseOrderPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const base = useErpCurrency();
  const [id] = useState(() => crypto.randomUUID());
  const [supplier, setSupplier] = useState('');
  const [expected, setExpected] = useState('');
  /** null follows the supplier's own terms. */
  const [terms, setTerms] = useState<string | null>(null);
  const [deliverTo, setDeliverTo] = useState(COMPANY_ADDRESS);
  const [notes, setNotes] = useState('');
  const custom = useCustomFieldDraft('PurchaseOrder');
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const form = useRef<HTMLFormElement>(null);
  const [error, setError] = useState('');
  const vendor = useErpResource(supplier ? `entity:Vendor:purchase:${supplier}` : null, (signal) =>
    getEntity('Vendor', supplier, signal),
  );
  const currency = String(vendor.data?.['currency'] || base || '');
  const draft = useDraftLines('purchase', { supplier: vendor.data ? supplier : '', currency });
  const { lines } = draft;
  const supplierTerms = String(vendor.data?.['payment_terms'] ?? '');
  const termsValue =
    terms ?? (PAYMENT_TERMS.some((t) => t.value === supplierTerms) ? supplierTerms : '');
  const vendorError = vendor.error ?? vendor.lastError;
  const customProblems = custom.problems();
  const ready = Boolean(
    vendor.data &&
    !vendor.loading &&
    !vendorError &&
    currency &&
    draft.ready === lines.length &&
    !draft.variants.loading &&
    !draft.variants.lastError &&
    !draft.variants.data?.truncated &&
    !customProblems.length,
  );
  const reviewLine = () => {
    const target = form.current?.querySelector<HTMLElement>(
      '.erp-draft-missing :is(input:not([type="hidden"]),button[aria-haspopup]), [data-incomplete]',
    );
    target?.scrollIntoView?.({ block: 'center' });
    target?.focus({ preventScroll: true });
  };
  useUnsavedChanges(
    Boolean(
      supplier ||
      expected ||
      terms !== null ||
      deliverTo.warehouse ||
      deliverTo.address.trim() ||
      notes.trim() ||
      custom.dirty ||
      lines.some((line) => line.product || line.typed || line.quantity !== '1'),
    ),
  );
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || submitting.current || !ready) return;
    submitting.current = true;
    setBusy(true);
    setError('');
    try {
      const order = await createPurchaseDraft(id, {
        supplier_id: supplier,
        currency,
        ...(expected ? { expected_at: expected } : {}),
        ...(termsValue ? { payment_terms: termsValue } : {}),
        ...deliverToValues(deliverTo),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
        ...custom.values(),
        items: lines.map((line) => ({
          product_id: line.product,
          ...(line.variant ? { product_variant_id: line.variant } : {}),
          ...orderedValues(line),
        })),
      });
      refreshPurchasing();
      toast.push(`Draft ${String(order['order_number'])} created`, 'success');
      navigate(
        `${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(String(order.id))}`,
      );
    } catch (cause) {
      setError(errorText(cause, 'The purchase order could not be saved.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }
  return (
    <ErpPage
      size="default"
      icon={ClipboardListIcon}
      eyebrow="Purchasing"
      title="New purchase order"
      actions={
        <LogicFlowButton
          target={{ kind: 'rule', id: 'purchasing.po_policy', title: 'Purchase order policy' }}
        >
          PO policy flow
        </LogicFlowButton>
      }
    >
      <form ref={form} onSubmit={(event) => void submit(event)}>
        <fieldset disabled={busy} className="erp-draft-form min-w-0">
          <div className="erp-draft-frame">
            <ErpStack>
              <PurchaseTemplateBar
                surface="purchase-order"
                noun="purchase order"
                builtIn={ORDER_STARTS}
                fields={ORDER_FIELDS}
                form={{
                  supplier,
                  expected,
                  terms: terms ?? '',
                  warehouse: deliverTo.warehouse,
                  address: deliverTo.own ? '' : deliverTo.address,
                  notes,
                }}
                draft={draft}
                onForm={(next) => {
                  const at = (key: string) => String(next[key] ?? '');
                  if (at('supplier') !== supplier) {
                    setSupplier(at('supplier'));
                    draft.resetPrices();
                  }
                  setExpected(at('expected'));
                  if (at('terms') !== (terms ?? '')) setTerms(at('terms') || null);
                  if (at('warehouse') !== deliverTo.warehouse || !deliverTo.own)
                    setDeliverTo({
                      warehouse: at('warehouse'),
                      address: at('address'),
                      own: false,
                    });
                  setNotes(at('notes'));
                }}
              />
              <ErpSection title="Supplier" padded>
                <Field label="Supplier" required>
                  <RefPicker
                    name="supplier"
                    label="Supplier"
                    entity="Vendor"
                    required
                    value={supplier}
                    onChange={(next) => {
                      setSupplier(next);
                      draft.resetPrices();
                    }}
                  />
                </Field>
                {vendorError && (
                  <div role="alert">
                    {vendorError}{' '}
                    <Btn type="button" size="xs" onClick={vendor.reload}>
                      Retry supplier
                    </Btn>
                  </div>
                )}
              </ErpSection>
              <DraftLines draft={draft} currency={currency} />
              <ErpSection title="Order details" padded>
                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="flex flex-col gap-1.5">
                    <Field label="Expected delivery">
                      <TextInput
                        name="expected_at"
                        type="date"
                        value={expected}
                        onChange={(event) => setExpected(event.target.value)}
                      />
                    </Field>
                    <div
                      className="flex flex-wrap items-center gap-1"
                      aria-label="Expected date shortcuts"
                    >
                      {PO_EXPECTED_CHIPS.map((chip) => {
                        const targetDate = expectedDateIn(chip.days);
                        const active = expected === targetDate;
                        return (
                          <button
                            tabIndex={0}
                            key={chip.days}
                            type="button"
                            aria-pressed={active}
                            onClick={() => setExpected(targetDate)}
                            className={cn(
                              chromeText.xs,
                              RADIUS_CTRL,
                              focusRing,
                              'border px-2 py-0.5 font-medium transition-colors',
                              active
                                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                                : 'border-edge bg-panel2 text-ink2 hover:border-edge2 hover:text-ink',
                            )}
                          >
                            {chip.label}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                  <Field label="Payment terms">
                    <select
                      name="payment_terms"
                      className={INPUT_CLS}
                      value={termsValue}
                      onChange={(event) => setTerms(event.target.value)}
                    >
                      <option value="">The supplier’s terms</option>
                      {PAYMENT_TERMS.map((option) => (
                        <option key={option.value} value={option.value}>
                          {option.label}
                        </option>
                      ))}
                    </select>
                  </Field>
                </div>
                <DeliveryAddress value={deliverTo} onChange={setDeliverTo} />
                <div className="flex flex-col gap-1.5">
                  <Field label="Notes for the supplier">
                    <TextArea
                      name="notes"
                      rows={3}
                      placeholder="Use the rear entrance and ask for the receiving desk."
                      value={notes}
                      onChange={(event) => setNotes(event.target.value)}
                    />
                  </Field>
                  <PurchaseNoteTemplates value={notes} onChange={setNotes} />
                </div>
              </ErpSection>
              <CustomFieldInputs custom={custom} />
            </ErpStack>
            <DraftReview
              draft={draft}
              currency={currency}
              due={expected}
              suppliers={supplier ? 1 : 0}
              terms={PAYMENT_TERMS.find((term) => term.value === termsValue)?.label}
              ready={ready}
            >
              {customProblems.length > 0 && (
                <p className="text-sm text-ink2">{customProblems.join(' ')}</p>
              )}
              {draft.ready < lines.length && !draft.variants.loading && (
                <Btn type="button" variant="quiet" onClick={reviewLine}>
                  Review first unfinished line
                </Btn>
              )}
              {error && (
                <p role="alert" className="text-sm text-bad">
                  {error}
                </p>
              )}
              <div>
                <Btn type="submit" variant="primary" disabled={busy || !ready}>
                  {busy ? 'Saving…' : 'Save draft purchase order'}
                </Btn>
              </div>
            </DraftReview>
          </div>
        </fieldset>
      </form>
    </ErpPage>
  );
}
