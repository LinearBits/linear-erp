import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  Hint,
  INPUT_CLS,
  Label,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useCustomFieldDraft } from '@erp/hooks/useCustomFieldDraft';
import { CustomFieldInputs } from '@erp/components/CustomFields';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { bulkUpdateToast, taxRateOf, type BulkUpdateResult } from '../lib/product';
import { readTaxCategories } from '../lib/taxCategories';

type Flag = '' | 'true' | 'false';
const asFlag = (value: string): Flag => (value === 'true' || value === 'false' ? value : '');

/**
 * Category, status, till visibility and tax for the products on the
 * current catalog page at once (`bulkUpdateProducts`). Mounted while open, so
 * every opening starts with the whole page ticked and nothing changed.
 */
export function CatalogBulkEditSheet({
  products,
  categories,
  onClose,
  onUpdated,
}: {
  readonly products: readonly ErpRecord[];
  readonly categories: readonly ErpRecord[];
  readonly onClose: () => void;
  readonly onUpdated: () => void;
}) {
  const toast = useToast();
  const [selectedIds, setSelectedIds] = useState<string[]>(() => products.map((p) => String(p.id)));
  const [category, setCategory] = useState('');
  const [active, setActive] = useState<Flag>('');
  const [pos, setPos] = useState<Flag>('');
  const [age, setAge] = useState('');
  const [taxCategory, setTaxCategory] = useState('');
  const [tax, setTax] = useState('');
  const taxCategories = useErpResource('entity:Product:tax-categories', readTaxCategories);
  const custom = useCustomFieldDraft('Product', { change: true });
  const [busy, setBusy] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const formId = useId();
  const taxListId = useId();
  const formRef = useRef<HTMLElement>(null);
  const chosen = selectedIds.filter((id) => products.some((p) => String(p.id) === id));
  const count = chosen.length;
  const taxRate = taxRateOf(tax);
  const dirty =
    category !== '' ||
    active !== '' ||
    pos !== '' ||
    age !== '' ||
    taxCategory !== '' ||
    tax !== '' ||
    custom.dirty ||
    count !== products.length;
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);

  const apply = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (taxRate.error) {
      setAttempt((n) => n + 1);
      return;
    }
    const updates: Record<string, unknown> = {};
    if (category) updates['category_id'] = category;
    if (active) updates['is_active'] = active === 'true';
    if (pos) updates['available_in_pos'] = pos === 'true';
    if (age) updates['requires_age_verification'] = age !== 'none';
    if (age && age !== 'none') updates['min_age'] = Number(age);
    if (taxCategory.trim()) updates['tax_category'] = taxCategory.trim();
    if (taxRate.rate !== null) updates['tax_rate'] = taxRate.rate;
    Object.assign(updates, custom.values());
    if (Object.keys(updates).length === 0) {
      toast.push('Pick at least one field to update.', 'info');
      return;
    }
    setBusy(true);
    try {
      const result = await callErpFunction<BulkUpdateResult | null>('bulkUpdateProducts', {
        ids: chosen,
        updates,
      });
      const names = new Map(products.map((p) => [String(p.id), str(p['name']) || String(p.id)]));
      const outcome = bulkUpdateToast(result, count, names);
      if (outcome.updated > 0) {
        invalidateErpResources('entity:Product:');
        onUpdated();
      }
      toast.push(outcome.message, outcome.tone);
      if (outcome.tone === 'success') onClose();
      else setBusy(false);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Bulk update failed.', 'error');
      setBusy(false);
    }
  };

  return (
    <>
      <Sheet
        open
        onClose={close}
        title="Bulk update products"
        subtitle={`Apply changes across ${countOf(count, 'product')} shown on this page.`}
        footer={
          <>
            <Btn variant="ghost" onClick={close} disabled={busy}>
              Cancel
            </Btn>
            <Btn
              variant="primary"
              type="submit"
              form={formId}
              loading={busy}
              disabled={count === 0}
            >
              {busy ? 'Updating…' : `Update ${countOf(count, 'product')}`}
            </Btn>
          </>
        }
      >
        <ErpStack
          as="form"
          tight
          id={formId}
          ref={formRef}
          noValidate
          onSubmit={(e) => void apply(e)}
        >
          <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
            <legend className="mb-1 p-0">
              <Label>Target products</Label>
            </legend>
            <div className="max-h-44 overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 px-2 py-1">
              {products.map((p) => {
                const pid = String(p.id);
                return (
                  <label
                    key={pid}
                    className={cn(chromeText.xs, 'flex min-h-8 items-center gap-2 text-ink')}
                  >
                    <input
                      type="checkbox"
                      className="erp-check accent-[var(--eh,var(--accent))]"
                      checked={selectedIds.includes(pid)}
                      onChange={(e) =>
                        setSelectedIds((prev) =>
                          e.target.checked ? [...prev, pid] : prev.filter((x) => x !== pid),
                        )
                      }
                    />
                    <span className="truncate">{str(p['name']) || pid}</span>
                  </label>
                );
              })}
            </div>
            <Hint>Uncheck items to exclude them from this batch.</Hint>
          </fieldset>
          <Field label="Category" hint="“No change” keeps each product's own category.">
            <select
              className={INPUT_CLS}
              value={category}
              onChange={(e) => setCategory(e.target.value)}
            >
              <option value="">No change</option>
              {categories.map((c) => (
                <option key={String(c.id)} value={String(c.id)}>
                  {str(c['name']) || 'Category'}
                </option>
              ))}
            </select>
          </Field>
          <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2">
            <Field label="Active status">
              <select
                className={INPUT_CLS}
                value={active}
                onChange={(e) => setActive(asFlag(e.target.value))}
              >
                <option value="">No change</option>
                <option value="true">Set Active</option>
                <option value="false">Set Inactive</option>
              </select>
            </Field>
            <Field label="Available in POS">
              <select
                className={INPUT_CLS}
                value={pos}
                onChange={(e) => setPos(asFlag(e.target.value))}
              >
                <option value="">No change</option>
                <option value="true">Enable in POS</option>
                <option value="false">Hide from POS</option>
              </select>
            </Field>
          </div>
          <Field
            label="Buyer’s age"
            hint="The till asks the cashier to look at an ID before selling these."
          >
            <select className={INPUT_CLS} value={age} onChange={(e) => setAge(e.target.value)}>
              <option value="">No change</option>
              <option value="none">Do not check</option>
              {['16', '18', '21'].map((years) => (
                <option key={years} value={years}>
                  {`${years} or older`}
                </option>
              ))}
            </select>
          </Field>
          <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2">
            <Field
              label="Tax category"
              hint="Leave blank to keep each product's own. “exempt” sells without tax."
            >
              <TextInput
                list={taxListId}
                autoComplete="off"
                value={taxCategory}
                onChange={(e) => setTaxCategory(e.target.value)}
                placeholder="e.g. Food"
              />
              <datalist id={taxListId}>
                {(taxCategories.data ?? []).map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </datalist>
            </Field>
            <Field
              label="Tax rate (%)"
              hint="Leave blank to keep existing tax rates."
              error={attempt > 0 && taxRate.error ? taxRate.error : undefined}
            >
              <TextInput
                type="number"
                min="0"
                max="100"
                step="0.01"
                inputMode="decimal"
                value={tax}
                onChange={(e) => setTax(e.target.value)}
                placeholder="e.g. 15"
              />
            </Field>
          </div>
          {custom.fields.length > 0 && (
            <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
              <legend className="mb-1 p-0">
                <Label>Your own fields</Label>
              </legend>
              <CustomFieldInputs custom={custom} framed={false} />
              <Hint>Leave one blank to keep what each product has.</Hint>
            </fieldset>
          )}
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
