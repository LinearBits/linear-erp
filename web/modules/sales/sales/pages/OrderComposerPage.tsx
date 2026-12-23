import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type InputHTMLAttributes,
} from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { FilePlus2, Plus, Trash2 } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, createEntity, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { unitsIn, useItemUnits } from '@erp/kit/itemUnits';
import { UnitSelect, UnitsNote } from '@erp/components/UnitSelect';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { PendingChangesBar } from '@erp/components/PendingChangesBar';
import { DocumentTextTemplates } from '../ui/DocumentTextTemplates';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { documentPath, type DocumentKind } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  draftSignature,
  lineAmount,
  newLine,
  type LineDraft,
  linePricing,
  lineUnits,
} from '../lib/orderComposer';
import { ComposerVariantSelect } from '../ui/ComposerVariantSelect';

type DocKind = 'Quotation' | 'SalesOrder' | 'Invoice';

const DOC_KINDS: Readonly<
  Record<
    DocKind,
    { readonly page: DocumentKind; readonly label: string; readonly permission: string }
  >
> = {
  Quotation: { page: 'quotation', label: 'Quotation', permission: 'quotations:create' },
  SalesOrder: { page: 'order', label: 'Sales order', permission: 'sales_orders:create' },
  Invoice: { page: 'invoice', label: 'Invoice', permission: 'invoices:create' },
};
const KIND_OPTIONS = Object.keys(DOC_KINDS) as DocKind[];

const PRISTINE = draftSignature('', '0', '', [newLine()]);

function TotalRow({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-ink3">{label}</dt>
      <dd className="erp-num m-0">{value}</dd>
    </div>
  );
}

/**
 * Keeps the text as typed: handing a number input `String(number)` back
 * rewrites "10.0" to "10" mid-entry, so 10.05 lands as 105.
 */
function NumberBox({
  value,
  onValue,
  ...rest
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'> & {
  readonly value: number;
  readonly onValue: (value: number) => void;
}) {
  const [text, setText] = useState(() => String(value));
  return (
    <TextInput
      {...rest}
      type="number"
      inputMode="decimal"
      step="any"
      value={(Number(text) || 0) === value ? text : String(value)}
      onChange={(e) => {
        setText(e.target.value);
        onValue(Number(e.target.value) || 0);
      }}
    />
  );
}

export default function OrderComposerPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const [search] = useSearchParams();
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const allowedKinds = useMemo(
    () => KIND_OPTIONS.filter((k) => can(DOC_KINDS[k].permission)),
    [can],
  );
  const [kind, setKind] = useState<DocKind>(() => {
    const requested = search.get('type');
    const initial: DocKind =
      requested === 'invoice' ? 'Invoice' : requested === 'order' ? 'SalesOrder' : 'Quotation';
    return can(DOC_KINDS[initial].permission)
      ? initial
      : (KIND_OPTIONS.find((k) => can(DOC_KINDS[k].permission)) ?? initial);
  });
  const [customerId, setCustomerId] = useState('');
  const [notes, setNotes] = useState('');
  const [discount, setDiscount] = useState('0');
  const [lines, setLines] = useState<readonly LineDraft[]>(() => [newLine()]);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(PRISTINE);
  const focusLine = useRef<string | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const productInputs = useRef(new Map<string, HTMLInputElement>());
  const quoteSeq = useRef(new Map<string, number>());
  const reasonId = useId();
  const requiresCatalogProduct = kind !== 'Invoice';
  const units = useItemUnits(lines.map((l) => ({ product: l.productId, variant: l.variantId })));
  const hasValidLines = lines.every(
    (line) => line.productId || (!requiresCatalogProduct && line.description.trim()),
  );

  const subtotal = useMemo(() => lines.reduce((sum, l) => sum + lineAmount(l), 0), [lines]);
  const discountAmount = Math.max(0, Number(discount) || 0);

  const label = DOC_KINDS[kind].label;
  const dirty = draftSignature(customerId, discount, notes, lines) !== saved;
  useUnsavedChanges(dirty);
  const missing = !customerId
    ? 'Pick a customer to create it.'
    : hasValidLines
      ? null
      : requiresCatalogProduct
        ? 'Pick a product on every line to create it.'
        : 'Give every line a product or a description to create it.';

  useEffect(() => {
    const id = focusLine.current;
    if (!id) return;
    focusLine.current = null;
    productInputs.current.get(id)?.focus();
  }, [lines]);

  const updateLine = (id: string, patch: Partial<LineDraft>) => {
    setLines((prev) => prev.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  };

  /**
   * Prices a line as the server would for this customer (price lists,
   * quantity breaks, customer tiers, the variant's own price) and names its
   * product. A price typed by hand is kept; a newer quote wins over an older.
   */
  const quote = (line: LineDraft, customer: string) => {
    if (!line.productId) return;
    const seq = (quoteSeq.current.get(line.id) ?? 0) + 1;
    quoteSeq.current.set(line.id, seq);
    void Promise.all([
      callErpFunction<Record<string, unknown> | null>('resolvePrice', {
        product_id: line.productId,
        ...(line.variantId ? { variant_id: line.variantId } : {}),
        ...(customer ? { customer_id: customer } : {}),
        quantity: line.quantity > 0 ? lineUnits(line) : 1,
        channel: 'sales_order',
      }).catch(() => null),
      line.productName
        ? Promise.resolve(null)
        : getEntity('Product', line.productId).catch(() => null),
    ]).then(([price, product]) => {
      if (quoteSeq.current.get(line.id) !== seq) return;
      const unit = Number(price?.['final_price'] ?? product?.['price']);
      setLines((prev) =>
        prev.map((l) =>
          l.id !== line.id || l.productId !== line.productId
            ? l
            : {
                ...l,
                ...(product ? { productName: String(product['name'] ?? '') } : {}),
                ...(!l.manualPrice && Number.isFinite(unit)
                  ? { unitPrice: line.unit ? unitsIn(unit, line.unit.units) : unit }
                  : {}),
              },
        ),
      );
    });
  };

  const changeLine = (line: LineDraft, patch: Partial<LineDraft>) => {
    const next = { ...line, ...patch };
    updateLine(line.id, patch);
    quote(next, customerId);
  };

  const changeCustomer = (id: string) => {
    setCustomerId(id);
    for (const line of lines) quote(line, id);
  };

  const addLine = () => {
    const line = newLine();
    focusLine.current = line.id;
    setLines((prev) => [...prev, line]);
  };

  const removeLine = (index: number) => {
    const next = lines[index + 1] ?? lines[index - 1];
    focusLine.current = next?.id ?? null;
    setLines((prev) => prev.filter((_, i) => i !== index));
    announce(`Line ${index + 1} removed`);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (saving || !customerId || !hasValidLines) return;
    setSaving(true);
    try {
      const cleanItems = lines.map((line) => {
        const productName = requiresCatalogProduct ? '' : line.productName;
        const description = line.description.trim() || productName;
        return {
          product_id: line.productId || undefined,
          product_variant_id: line.variantId || undefined,
          [requiresCatalogProduct ? 'product_name' : 'description']: description || undefined,
          ...linePricing(line),
        };
      });
      const created = await createEntity(kind, {
        customer_id: customerId,
        items: cleanItems,
        [requiresCatalogProduct ? 'discount_amount' : 'discount']: discountAmount,
        ...(kind === 'SalesOrder' ? {} : { currency }),
        notes: notes.trim() || undefined,
      });
      invalidateErpResources(`entity:${kind}`);
      toast.push(`${DOC_KINDS[kind].label} created`, 'success');
      if (typeof created.id === 'string' && created.id) {
        void navigate(documentPath(DOC_KINDS[kind].page, created.id));
        return;
      }
      const fresh = newLine();
      setLines([fresh]);
      setNotes('');
      setSaved(draftSignature(customerId, discount, '', [fresh]));
    } catch (err) {
      toast.push(errorText(err, `Could not create the ${label.toLowerCase()}`), 'error');
    } finally {
      setSaving(false);
    }
  };

  if (allowedKinds.length === 0) {
    return (
      <ErpPage icon={FilePlus2} eyebrow="Sales" title="New sales document">
        <p className={cn(chromeText.sm, 'text-ink3')}>
          Your role cannot create quotations, sales orders, or invoices. Ask an administrator for
          access.
        </p>
      </ErpPage>
    );
  }

  return (
    <ErpPage
      icon={FilePlus2}
      eyebrow="Sales"
      title="New sales document"
      description="Compose multi-line quotations, sales orders, or invoices with automatic totals."
    >
      <form ref={formRef} onSubmit={(e) => void handleSubmit(e)}>
        <ErpColumns template="minmax(0, 1fr) 20rem">
          <ErpStack className="min-w-0">
            <ErpSection
              id="header-customer"
              title="Header and customer"
              padded
              landmark
              bodyClassName="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2"
            >
              <Field label="Document type" dense>
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={kind}
                  onChange={(e) =>
                    setKind(KIND_OPTIONS.find((option) => option === e.target.value) ?? 'Quotation')
                  }
                >
                  {allowedKinds.map((option) => (
                    <option key={option} value={option}>
                      {DOC_KINDS[option].label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Customer" dense required>
                <RefPicker
                  entity="Customer"
                  value={customerId}
                  onChange={changeCustomer}
                  name="customer_id"
                  label="Customer"
                  required
                />
              </Field>
            </ErpSection>

            <ErpSection
              title="Line items"
              count={lines.length}
              actions={
                <Btn size="xs" variant="ghost" icon={<Plus className="size-3" />} onClick={addLine}>
                  Add line
                </Btn>
              }
              bodyClassName="divide-y divide-edge"
              landmark
            >
              {lines.map((line, index) => (
                <div
                  key={line.id}
                  role="group"
                  aria-label={`Line ${index + 1}`}
                  className="grid items-end gap-2 p-[var(--erp-panel-pad,0.75rem)] sm:grid-cols-[1.2fr_1.2fr_7rem_6.5rem_6.5rem_auto]"
                >
                  <div className="flex min-w-0 flex-col gap-2">
                    <Field
                      label="Product"
                      dense
                      required={requiresCatalogProduct}
                      hint={requiresCatalogProduct ? undefined : 'Leave empty for a custom item.'}
                    >
                      <RefPicker
                        entity="Product"
                        name={`product-${line.id}`}
                        label="Product"
                        required={requiresCatalogProduct}
                        placeholder="Search products"
                        value={line.productId}
                        inputRef={(input) => {
                          if (input) productInputs.current.set(line.id, input);
                          else productInputs.current.delete(line.id);
                        }}
                        onChange={(productId) =>
                          changeLine(line, {
                            productId,
                            variantId: '',
                            unit: null,
                            productName: '',
                            manualPrice: false,
                            ...(productId ? { description: '' } : {}),
                          })
                        }
                      />
                    </Field>
                    {requiresCatalogProduct && line.productId && (
                      <ComposerVariantSelect
                        productId={line.productId}
                        value={line.variantId}
                        onChange={(variantId) =>
                          changeLine(line, {
                            variantId,
                            ...(line.unit ? { unit: null, manualPrice: false } : {}),
                          })
                        }
                      />
                    )}
                  </div>
                  <Field
                    label="Description"
                    dense
                    required={!requiresCatalogProduct && !line.productId}
                  >
                    <TextInput
                      value={line.description}
                      onChange={(e) => updateLine(line.id, { description: e.target.value })}
                      placeholder="Item description"
                      required={!requiresCatalogProduct && !line.productId}
                    />
                  </Field>
                  <Field label="Qty" dense required>
                    <NumberBox
                      min="1"
                      required
                      className="text-end tabular-nums"
                      value={line.quantity}
                      onValue={(quantity) => changeLine(line, { quantity })}
                    />
                    <UnitSelect
                      className="mt-1"
                      label={`Unit of line ${index + 1}`}
                      value={line.unit?.name ?? ''}
                      units={units.unitsOf(line.productId, line.variantId)}
                      own={units.ownUnitOf(line.productId, line.variantId)}
                      onChange={(name) =>
                        changeLine(line, {
                          unit: units.unitOf(line.productId, line.variantId, name),
                          manualPrice: false,
                        })
                      }
                    />
                    <UnitsNote
                      count={line.quantity}
                      unit={line.unit}
                      own={units.ownUnitOf(line.productId, line.variantId)}
                    />
                  </Field>
                  <Field label={line.unit ? `Price of one ${line.unit.name}` : 'Unit price'} dense>
                    <NumberBox
                      min="0"
                      className="text-end tabular-nums"
                      value={line.unitPrice}
                      onValue={(unitPrice) => updateLine(line.id, { unitPrice, manualPrice: true })}
                    />
                  </Field>
                  <div className="flex flex-col gap-0.5">
                    <label
                      htmlFor={`${line.id}-amount`}
                      className={cn(chromeText.xs, 'text-ink3 sm:text-end')}
                    >
                      Amount
                    </label>
                    <output
                      id={`${line.id}-amount`}
                      className={cn(chromeText.sm, 'erp-num py-1.5 font-medium text-ink')}
                    >
                      {money(lineAmount(line))}
                    </output>
                  </div>
                  <Btn
                    size="xs"
                    variant="quiet"
                    disabled={lines.length <= 1}
                    icon={<Trash2 className="size-3.5" />}
                    onClick={() => removeLine(index)}
                    aria-label={`Remove line ${index + 1}`}
                    title="Remove line"
                  />
                </div>
              ))}
            </ErpSection>
          </ErpStack>

          <ErpSection
            id="summary-totals"
            title="Summary and totals"
            collapsible={false}
            padded
            landmark
            className="lg:sticky lg:top-0"
            bodyClassName={cn(chromeText.sm, 'flex flex-col gap-3')}
          >
            <Field label="Discount amount" dense hint="Taken off the line subtotal.">
              <TextInput
                type="number"
                inputMode="decimal"
                min="0"
                max={subtotal}
                step="any"
                value={discount}
                onChange={(e) => setDiscount(e.target.value)}
              />
            </Field>
            <Field label="Notes" dense>
              <TextArea rows={3} value={notes} onChange={(e) => setNotes(e.target.value)} />
            </Field>
            <DocumentTextTemplates value={notes} onChange={setNotes} />
            <dl className={cn(chromeText.xs, 'm-0 flex flex-col gap-1 border-t border-edge pt-3')}>
              <TotalRow label="Line subtotal" value={money(subtotal)} />
              {discountAmount > 0 && (
                <TotalRow label="Discount" value={`−${money(discountAmount)}`} />
              )}
            </dl>
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Tax and the final total are calculated when you save.
            </p>
            <Btn
              type="submit"
              variant="primary"
              loading={saving}
              disabled={missing !== null}
              aria-describedby={missing ? reasonId : undefined}
            >
              {`Create ${label.toLowerCase()}`}
            </Btn>
            {missing && (
              <p id={reasonId} className={cn(chromeText.xs, 'text-ink3')}>
                {missing}
              </p>
            )}
          </ErpSection>
        </ErpColumns>
      </form>
      <PendingChangesBar
        count={dirty ? 1 : 0}
        message={missing === null ? `Draft ${label.toLowerCase()} ready` : 'Unsaved draft changes'}
        saveLabel="Submit"
        discardLabel="Reset"
        isSaving={saving}
        saveDisabled={missing !== null}
        onDiscard={() => {
          setCustomerId('');
          setDiscount('0');
          setNotes('');
          setLines([newLine()]);
          setSaved(PRISTINE);
        }}
        onSave={() => {
          formRef.current?.requestSubmit();
        }}
      />
    </ErpPage>
  );
}
