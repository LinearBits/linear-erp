import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { FileQuestion, Plus, Trash2 } from 'lucide-react';
import type { EntityRecord } from '@linearbits/sdk';
import { Btn, cn, Field, INPUT_CLS, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { createRecordOnce } from '../lib/createPurchaseDraft';
import { errorText } from '../lib/format';
import { refreshPurchasing } from '../lib/refresh';

const newLine = () => ({ key: crypto.randomUUID(), product: '', variant: '', quantity: '1' });
type RfqDraftLine = ReturnType<typeof newLine>;
const newSupplier = () => ({ key: crypto.randomUUID(), id: '' });

function RfqLine({
  line,
  variants,
  update,
  remove,
}: {
  readonly line: RfqDraftLine;
  readonly variants: readonly EntityRecord[];
  readonly update: (patch: Partial<RfqDraftLine>) => void;
  readonly remove: (() => void) | undefined;
}) {
  const activeVariants = variants.filter((v) => v['is_active'] !== false && !v['archived']);
  return (
    <div className="grid items-end gap-2 border-b border-line py-3 last:border-0 sm:grid-cols-[minmax(10rem,2fr)_minmax(6rem,1fr)_auto]">
      <div className="grid gap-2">
        <Field label="Product" required>
          <RefPicker
            name="product"
            label="Product"
            entity="Product"
            required
            value={line.product}
            onChange={(product) => update({ product, variant: '' })}
          />
        </Field>
        {variants.length > 0 && (
          <Field label="Variant" required>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              required
              value={line.variant}
              onChange={(e) => update({ variant: e.target.value })}
            >
              <option value="" disabled>
                {activeVariants.length ? 'Choose a variant' : 'No active variants'}
              </option>
              {activeVariants.map((v) => (
                <option key={v.id} value={v.id}>
                  {String(v['name'] || v['sku'] || v.id)}
                </option>
              ))}
            </select>
          </Field>
        )}
      </div>
      <Field label="Quantity" required>
        <TextInput
          type="number"
          inputMode="decimal"
          required
          min="0.0001"
          step="0.0001"
          value={line.quantity}
          onChange={(e) => update({ quantity: e.target.value })}
        />
      </Field>
      <Btn
        type="button"
        size="sm"
        variant="quiet"
        aria-label="Remove line"
        disabled={!remove}
        onClick={remove}
        icon={<Trash2 className="size-4" />}
      />
    </div>
  );
}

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
  const [lines, setLines] = useState(() => [newLine()]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const productIds = [...new Set(lines.map((line) => line.product).filter(Boolean))].sort();
  const variants = useErpResource(
    productIds.length ? `entity:ProductVariant:rfq:${JSON.stringify(productIds)}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('ProductVariant', {
            page,
            size,
            sort: 'name',
            fields: ['id', 'product_id', 'name', 'sku', 'is_active', 'archived'],
            filter: { product_id: { $in: productIds } },
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const byProduct = (product: string) =>
    variants.data?.items.filter((v) => v['product_id'] === product) ?? [];
  const ready = Boolean(
    title.trim() &&
    variants.data &&
    lines.every((line) => line.product && (byProduct(line.product).length === 0 || line.variant)),
  );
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
    <ErpPage icon={FileQuestion} eyebrow="Purchasing" title="New request for quotation">
      <form onSubmit={(event) => void submit(event, false)}>
        <fieldset disabled={busy} className="min-w-0">
          <ErpStack>
            <ErpSection title="Request" padded>
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Title" required>
                  <TextInput
                    name="title"
                    required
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
                  icon={<Plus className="size-4" />}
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
                    icon={<Trash2 className="size-4" />}
                  />
                </div>
              ))}
            </ErpSection>
            <ErpSection
              title="Lines"
              padded
              actions={
                <Btn
                  type="button"
                  size="sm"
                  icon={<Plus className="size-4" />}
                  onClick={() => setLines((current) => [...current, newLine()])}
                >
                  Add line
                </Btn>
              }
            >
              {lines.map((line) => (
                <RfqLine
                  key={line.key}
                  line={line}
                  variants={byProduct(line.product)}
                  update={(patch) =>
                    setLines((current) =>
                      current.map((row) => (row.key === line.key ? { ...row, ...patch } : row)),
                    )
                  }
                  remove={
                    lines.length > 1
                      ? () => setLines((current) => current.filter((row) => row.key !== line.key))
                      : undefined
                  }
                />
              ))}
            </ErpSection>
            {productIds.length > 0 &&
              !variants.data &&
              (variants.error ? (
                <div role="alert">
                  {variants.error}{' '}
                  <Btn type="button" onClick={variants.reload}>
                    Retry variants
                  </Btn>
                </div>
              ) : (
                <p role="status">Checking product variants…</p>
              ))}
            {error && <p role="alert">{error}</p>}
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
          </ErpStack>
        </fieldset>
      </form>
    </ErpPage>
  );
}
