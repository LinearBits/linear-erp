import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  chromeText,
  cn,
  DialogShortcutHint,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  Hint,
  INPUT_CLS,
  Label,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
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
  const tabIds = useMemo(() => ['targets', 'status', 'tax'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: products.length });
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
      tabs.setActiveTab('tax');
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

  const statusChanges = (category ? 1 : 0) + (active ? 1 : 0) + (pos ? 1 : 0) + (age ? 1 : 0);
  const taxChanges = (taxCategory.trim() ? 1 : 0) + (tax.trim() ? 1 : 0) + (custom.dirty ? 1 : 0);
  const taxErr = attempt > 0 && Boolean(taxRate.error);
  const stepTabItems: readonly DialogStepTabItem<'targets' | 'status' | 'tax'>[] = [
    {
      id: 'targets',
      label: 'Selection',
      description: count === 0 ? 'None selected' : `${count} of ${products.length} selected`,
      status: count === 0 ? 'error' : 'complete',
    },
    {
      id: 'status',
      label: 'Catalog & POS',
      description: statusChanges > 0 ? `${statusChanges} changes` : 'No changes',
      status: statusChanges > 0 ? 'complete' : 'optional',
    },
    {
      id: 'tax',
      label: 'Tax & Fields',
      description: taxErr ? '1 error' : taxChanges > 0 ? `${taxChanges} changes` : 'No changes',
      status: taxErr ? 'error' : taxChanges > 0 ? 'complete' : 'optional',
    },
  ];
  const nextTabLabel =
    tabs.nextTabId === 'status'
      ? 'Catalog & POS'
      : tabs.nextTabId === 'tax'
        ? 'Tax & Fields'
        : undefined;

  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={close}
        title="Bulk update products"
        subtitle={`Apply changes across ${countOf(count, 'product')} shown on this page.`}
        scrollResetKey={tabs.activeTab}
        tabs={
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Bulk update sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        }
        shortcutHint={null}
        footer={
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={nextTabLabel}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={close}
            leading={<DialogShortcutHint label="to update" />}
            formId={formId}
            submitLabel={`Update ${countOf(count, 'product')}`}
            submittingLabel="Updating…"
            submitDisabled={count === 0}
            submitting={busy}
            allowEarlySubmit={count > 0}
          />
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
          {tabs.activeTab === 'targets' ? (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'targets')}>
              <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
                <legend className="mb-1 p-0">
                  <Label>Target products</Label>
                </legend>
                <div className="max-h-64 overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 px-2 py-1">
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
            </div>
          ) : null}

          {tabs.activeTab === 'status' ? (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'status')}>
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
                <div className="flex flex-col gap-1">
                  <span
                    id="bulk-active-label"
                    className={cn(chromeText.xs, 'font-medium text-ink2')}
                  >
                    Active status
                  </span>
                  <PillChoiceGroup<Flag>
                    aria-labelledby="bulk-active-label"
                    value={active}
                    onChange={setActive}
                    showIndicator={false}
                    options={[
                      { value: '', label: 'Keep' },
                      { value: 'true', label: 'Active' },
                      { value: 'false', label: 'Inactive' },
                    ]}
                  />
                </div>
                <div className="flex flex-col gap-1">
                  <span id="bulk-pos-label" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                    Available in POS
                  </span>
                  <PillChoiceGroup<Flag>
                    aria-labelledby="bulk-pos-label"
                    value={pos}
                    onChange={setPos}
                    showIndicator={false}
                    options={[
                      { value: '', label: 'Keep' },
                      { value: 'true', label: 'Enable' },
                      { value: 'false', label: 'Hide' },
                    ]}
                  />
                </div>
              </div>
              <div className="flex flex-col gap-1">
                <span id="bulk-age-label" className={cn(chromeText.xs, 'font-medium text-ink2')}>
                  Buyer’s age
                </span>
                <PillChoiceGroup
                  aria-labelledby="bulk-age-label"
                  value={age}
                  onChange={setAge}
                  showIndicator={false}
                  options={[
                    { value: '', label: 'Keep' },
                    { value: 'none', label: 'No check' },
                    { value: '16', label: '16+' },
                    { value: '18', label: '18+' },
                    { value: '21', label: '21+' },
                  ]}
                />
                <Hint>The till asks the cashier to look at an ID before selling these.</Hint>
              </div>
            </div>
          ) : null}

          {tabs.activeTab === 'tax' ? (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'tax')}>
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
                  afterLabel={<SyntaxClauseChip>%</SyntaxClauseChip>}
                  hint="Leave blank to keep existing tax rates."
                  error={attempt > 0 && taxRate.error ? taxRate.error : undefined}
                  quickFill={
                    <QuickFillChips
                      label="Tax rate presets"
                      activeValue={tax}
                      onPick={setTax}
                      options={['0', '5', '10', '15', '20'].map((val) => ({
                        label: `${val}%`,
                        value: val,
                      }))}
                    />
                  }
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
            </div>
          ) : null}
        </ErpStack>
      </Sheet>
      {prompt}
    </>
  );
}
