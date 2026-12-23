import { useMemo, useRef, useState, type FormEvent } from 'react';
import { chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import {
  BILL_TERMS,
  BUDGET_MODES,
  FISCAL_MONTHS,
  agingLabels,
  buildFinanceUpdate,
  parseAgingText,
  readFinanceForm,
  type BillTerms,
  type BudgetMode,
  type FinanceForm,
} from '../lib/financeSettings';
import { errorText } from '../lib/common';
import { SaveBar } from '../components/SettingsParts';
import { useSettingsDraftGuard } from '../components/useSettingsDraftGuard';
import { CurrencyChips } from './CurrencyChips';
import {
  useFocusKeeper,
  useInvalidFocus,
  useSaveError,
  useSettingsDraft,
} from '../components/settingsForm';

interface FinanceDraft {
  readonly form: FinanceForm;
  readonly agingText: string;
  readonly fxText: string;
  readonly graceText: string;
}

function wholeDays(text: string, min: number, max: number): number | null {
  if (text.trim() === '') return null;
  const n = Number(text);
  return Number.isInteger(n) && n >= min && n <= max ? n : null;
}

const FX_DAYS = { min: 1, max: 366 } as const;
const GRACE_DAYS = { min: 0, max: 3650 } as const;

/**
 * The company's fiscal defaults (Company columns and its `settings` jsonb):
 * fiscal year, currencies, bill terms, aging, budgets and subscriptions. A
 * value out of range is marked on its own field, which takes focus.
 */
export function CompanyDefaultsForm({
  company,
  companyId,
  canEdit,
  showBudgets,
  showSubscriptions,
}: {
  readonly company: ErpRecord;
  readonly companyId: string;
  readonly canEdit: boolean;
  readonly showBudgets: boolean;
  readonly showSubscriptions: boolean;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const base = typeof company['currency'] === 'string' ? company['currency'].toUpperCase() : '';
  const initial = useMemo<FinanceDraft>(() => {
    const saved = readFinanceForm(company);
    return {
      form: { ...saved, documentCurrencies: saved.documentCurrencies.filter((c) => c !== base) },
      agingText: saved.agingBuckets.join(', '),
      fxText: String(saved.fxRateMaxAgeDays),
      graceText: String(saved.subscriptionGraceDays),
    };
  }, [company, base]);
  const { draft, saved: baseline, dirty, setDraft, discard, markSaved } = useSettingsDraft(initial);
  const { form, agingText, fxText, graceText } = draft;
  const setForm = (next: FinanceForm) => setDraft((d) => ({ ...d, form: next }));
  const [error, setError] = useSaveError(baseline);
  const [checked, setChecked] = useState(false);
  const [saving, setSaving] = useState(false);
  const holdFocus = useFocusKeeper(formRef, saving);
  const reportInvalid = useInvalidFocus(formRef);
  const prompt = useSettingsDraftGuard(dirty);
  const aging = parseAgingText(agingText);
  const fx = wholeDays(fxText, FX_DAYS.min, FX_DAYS.max);
  const grace = wholeDays(graceText, GRACE_DAYS.min, GRACE_DAYS.max);
  const fxError =
    checked && fx === null ? `Enter ${FX_DAYS.min} to ${FX_DAYS.max} days.` : undefined;
  const graceError =
    checked && grace === null ? `Enter ${GRACE_DAYS.min} to ${GRACE_DAYS.max} days.` : undefined;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canEdit || saving) return;
    if (!aging || fx === null || (showSubscriptions && grace === null)) {
      setChecked(true);
      setError(null);
      reportInvalid();
      return;
    }
    holdFocus();
    setSaving(true);
    setError(null);
    try {
      // Re-read the row: the settings jsonb merge must not drop keys saved elsewhere.
      const fresh = await getEntity('Company', companyId);
      const update = buildFinanceUpdate(
        fresh,
        {
          ...form,
          agingBuckets: aging,
          fxRateMaxAgeDays: fx,
          subscriptionGraceDays: grace ?? initial.form.subscriptionGraceDays,
        },
        base,
      );
      await updateEntity(
        'Company',
        companyId,
        update,
        typeof fresh['updated_at'] === 'string' ? fresh['updated_at'] : undefined,
      );
      markSaved(draft);
      invalidateErpResources(`settings:company:${companyId}`);
      invalidateErpResources('bootstrap');
      toast.push('Finance settings saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save the finance settings.'));
    } finally {
      setSaving(false);
    }
  };

  const reset = () => {
    holdFocus();
    discard();
    setChecked(false);
    setError(null);
  };

  return (
    <ErpStack
      as="form"
      tight
      ref={formRef}
      tabIndex={-1}
      onSubmit={(e) => void submit(e)}
      aria-label="Fiscal defaults"
      className="outline-none"
    >
      <ErpGrid min="24rem" align="start">
        <ErpSection title="Fiscal year and currency" level={3} padded>
          <fieldset
            disabled={!canEdit || saving}
            className="m-0 grid min-w-0 gap-3 border-0 p-0 sm:grid-cols-2"
          >
            <Field
              label="Base currency"
              hint="Change it on the company profile, before anything is posted."
            >
              <span className={cn(INPUT_CLS, 'font-medium tabular-nums')}>{base || '—'}</span>
            </Field>
            <Field
              label="Fiscal year starts in"
              hint="New fiscal periods follow it; existing ones stay."
            >
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={String(form.fiscalYearStart)}
                onChange={(e) => setForm({ ...form, fiscalYearStart: Number(e.target.value) })}
              >
                {FISCAL_MONTHS.map((m, i) => (
                  <option key={m} value={String(i + 1)}>
                    {m}
                  </option>
                ))}
              </select>
            </Field>
            <Field
              label="Exchange rates stay valid for (days)"
              hint="A document needs a rate dated at most this long before it."
              error={fxError}
            >
              <TextInput
                type="number"
                inputMode="numeric"
                min={FX_DAYS.min}
                max={FX_DAYS.max}
                step={1}
                value={fxText}
                onChange={(e) => setDraft((d) => ({ ...d, fxText: e.target.value }))}
              />
            </Field>
            <ErpSwitch
              label="Prices include tax"
              hint="Sale prices already contain the tax."
              checked={form.pricesIncludeTax}
              disabled={!canEdit || saving}
              onChange={(pricesIncludeTax) => setForm({ ...form, pricesIncludeTax })}
              className="settings-row self-end py-1"
            />
            <div className="flex flex-col gap-1 sm:col-span-2">
              <span className={cn(chromeText.xs, 'font-medium text-ink2')}>
                Other currencies on documents
              </span>
              <CurrencyChips
                base={base}
                selected={form.documentCurrencies}
                disabled={!canEdit || saving}
                onChange={(next) => setForm({ ...form, documentCurrencies: next })}
              />
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {form.documentCurrencies.length
                  ? 'Invoices, bills, quotations and orders may be in these; each needs a current exchange rate.'
                  : 'Documents are in the base currency only.'}
              </span>
            </div>
          </fieldset>
        </ErpSection>
        <ErpSection title="Bills, aging and budgets" level={3} padded>
          <fieldset
            disabled={!canEdit || saving}
            className="m-0 grid min-w-0 gap-3 border-0 p-0 sm:grid-cols-2"
          >
            <Field
              label="Supplier bill terms"
              hint="When neither the bill nor its supplier names terms."
            >
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={form.billTerms}
                onChange={(e) => setForm({ ...form, billTerms: e.target.value as BillTerms })}
              >
                {BILL_TERMS.map((t) => (
                  <option key={t.value} value={t.value}>
                    {t.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field
              label="Aging columns (days)"
              error={aging ? undefined : 'Enter 1 to 6 rising day counts, e.g. 30, 60, 90.'}
              {...(aging ? { hint: agingLabels(aging).join(' · ') } : {})}
            >
              <TextInput
                inputMode="numeric"
                autoComplete="off"
                placeholder="30, 60, 90"
                value={agingText}
                onChange={(e) => setDraft((d) => ({ ...d, agingText: e.target.value }))}
              />
            </Field>
            {showBudgets && (
              <Field label="Budgets">
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={form.budgetEnforcement}
                  onChange={(e) =>
                    setForm({ ...form, budgetEnforcement: e.target.value as BudgetMode })
                  }
                >
                  {BUDGET_MODES.map((m) => (
                    <option key={m.value} value={m.value}>
                      {m.label}
                    </option>
                  ))}
                </select>
              </Field>
            )}
            {showSubscriptions && (
              <Field
                label="Subscription grace period (days)"
                hint="An unpaid renewal this late makes a subscription overdue."
                error={graceError}
              >
                <TextInput
                  type="number"
                  inputMode="numeric"
                  min={GRACE_DAYS.min}
                  max={GRACE_DAYS.max}
                  step={1}
                  value={graceText}
                  onChange={(e) => setDraft((d) => ({ ...d, graceText: e.target.value }))}
                />
              </Field>
            )}
            {showSubscriptions && (
              <ErpSwitch
                label="Email subscription invoices"
                hint="Each new one goes to the customer with its PDF. A subscription can say otherwise."
                checked={form.subscriptionEmailInvoices}
                disabled={!canEdit || saving}
                onChange={(subscriptionEmailInvoices) =>
                  setForm({ ...form, subscriptionEmailInvoices })
                }
                className="settings-row self-end py-1"
              />
            )}
          </fieldset>
        </ErpSection>
      </ErpGrid>
      {error && <ErpFormError>{error}</ErpFormError>}
      {canEdit && (dirty || error) && (
        <SaveBar
          dirty={dirty}
          saving={saving}
          saveLabel="Save finance settings"
          onDiscard={reset}
        />
      )}
      {prompt}
    </ErpStack>
  );
}
