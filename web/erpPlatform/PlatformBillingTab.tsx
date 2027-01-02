import { useEffect, useId, useMemo, useState, type FormEvent } from 'react';
import { EyeIcon, PencilIcon, PlusIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  Sheet,
  SheetCancel,
  TextArea,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import {
  fetchPlatformPlans,
  fetchPlatformTenantSummaries,
  savePlatformPlan,
  type PlatformPlan,
} from './api/platformApi';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { currencyMinorUnits, formatMinorUnits } from '@erp/kit/format';
import { planCovers } from '@erp/kit/planLimits';
import { invalidateErpResources } from './api/useErpResource';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { usePlatformRead } from './usePlatformRead';
import { PlanLimitFields } from './PlanLimitFields';
import { PlanModulesField } from './PlanModulesField';
import { priceMinor, priceText } from './planPrice';
import { PlatformCollection } from './PlatformCollection';
import { PlatformReadNotice } from './PlatformResults';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';

const DISCARD_BODY = 'Closing discards your changes to this plan.';

function money(minor: number | null | undefined, currency: string): string {
  if (typeof minor !== 'number') return '—';
  if (currency && !/^[a-z]{3}$/i.test(currency)) return '—';
  return formatMinorUnits(minor, currency || 'USD');
}

const EMPTY_PLAN: PlatformPlan = {
  code: '',
  name: '',
  description: '',
  currency: 'usd',
  price_monthly_cents: 0,
  price_yearly_cents: 0,
  stripe_price_monthly: '',
  stripe_price_yearly: '',
  included_modules: [],
  is_active: true,
  display_order: 0,
};

interface PlanDraft {
  readonly plan: PlatformPlan;
  readonly original: PlatformPlan;
  readonly isNew: boolean;
  readonly monthly: string;
  readonly yearly: string;
  /** Last valid ISO currency code the typed prices were entered in. */
  readonly pricedCurrency: string;
}

const sorted = (codes: readonly string[] | undefined) => [...(codes ?? [])].sort().join();

/** The plan with its typed prices; a price is null while it is not an amount. */
function typedPrices({ plan, monthly, yearly }: PlanDraft) {
  return {
    price_monthly_cents: priceMinor(monthly, plan.currency),
    price_yearly_cents: priceMinor(yearly, plan.currency),
  };
}

function planChanged(draft: PlanDraft): boolean {
  const { original } = draft;
  const plan = { ...draft.plan, ...typedPrices(draft) };
  const keys = Object.keys({ ...original, ...plan }) as (keyof PlatformPlan)[];
  return keys.some((key) =>
    key === 'included_modules'
      ? sorted(plan.included_modules) !== sorted(original.included_modules)
      : (plan[key] ?? '') !== (original[key] ?? ''),
  );
}

function priceError(minor: number | null, currency: string): string | undefined {
  if (minor !== null) return undefined;
  return `Enter an amount like ${priceText(1200, currency)}`;
}

export function PlatformBillingTab({
  onDraftGuard,
}: {
  readonly onDraftGuard?: RegisterPlatformDraft | undefined;
} = {}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const canEdit = canManage && isOwner;
  const plans = usePlatformRead('platform:plans', fetchPlatformPlans);
  const tenants = usePlatformRead('platform:tenants', fetchPlatformTenantSummaries);

  const [draft, setEditing] = useState<PlanDraft | null>(null);
  const [saving, setSaving] = useState(false);

  const editing =
    draft && (draft.isNew ? canEdit : plans.data?.some((plan) => plan.code === draft.plan.code))
      ? draft
      : null;
  const prices = editing && typedPrices(editing);
  const patch = (change: Partial<PlatformPlan>) =>
    setEditing((current) => current && { ...current, plan: { ...current.plan, ...change } });
  const dirty = canEdit && editing !== null && planChanged(editing);
  const { prompt } = usePlatformDraft(dirty, onDraftGuard, DISCARD_BODY);
  useEffect(() => {
    if (draft && !editing) setEditing(null);
  }, [draft, editing]);

  const tenantsByPlan = new Map<string, number>();
  for (const t of tenants.data ?? []) {
    const code = String(t.subscription_plan ?? '')
      .trim()
      .toLowerCase();
    if (code) tenantsByPlan.set(code, (tenantsByPlan.get(code) ?? 0) + 1);
  }

  const openEditor = (plan: PlatformPlan, isNew: boolean) => {
    setEditing({
      plan,
      original: plan,
      isNew,
      monthly: priceText(plan.price_monthly_cents, plan.currency),
      yearly: priceText(plan.price_yearly_cents, plan.currency),
      pricedCurrency: plan.currency,
    });
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canEdit || !editing || !prices || saving) return;
    if (!editing.plan.code.trim() || !editing.plan.name.trim()) {
      planTabs.setActiveTab('plan');
      toast.push('Plan code and name are required', 'error');
      return;
    }
    const { price_monthly_cents, price_yearly_cents } = prices;
    const validCurrency = /^[a-z]{3}$/i.test(editing.plan.currency.trim());
    if (!validCurrency || price_monthly_cents === null || price_yearly_cents === null) {
      planTabs.setActiveTab('pricing');
      toast.push(
        validCurrency ? 'Enter valid monthly and yearly amounts' : 'Enter a 3-letter currency code',
        'error',
      );
      return;
    }
    const badLimit = [
      editing.plan.people_limit,
      editing.plan.company_limit,
      editing.plan.till_limit,
    ].some((v) => v !== null && v !== undefined && (!Number.isInteger(v) || v < 1));
    if (badLimit) {
      planTabs.setActiveTab('limits');
      toast.push('Plan limits must be whole numbers of at least 1', 'error');
      return;
    }
    setSaving(true);
    try {
      await savePlatformPlan(
        { ...editing.plan, price_monthly_cents, price_yearly_cents },
        editing.isNew,
      );
      toast.push(editing.isNew ? 'Plan created' : 'Plan updated', 'success');
      setEditing(null);
      invalidateErpResources('platform:plans');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not save the plan', 'error');
    } finally {
      setSaving(false);
    }
  };

  const columns: readonly DataTableColumn<PlatformPlan>[] = [
    {
      key: 'plan',
      header: 'Plan',
      wrap: true,
      render: (plan) => (
        <>
          <div className="font-medium text-ink">{plan.name}</div>
          <div className="font-mono text-[12px] text-ink3">{plan.code}</div>
        </>
      ),
    },
    {
      key: 'monthly',
      header: 'Monthly',
      align: 'right',
      render: (plan) => money(plan.price_monthly_cents, plan.currency),
    },
    {
      key: 'yearly',
      header: 'Yearly',
      align: 'right',
      render: (plan) => money(plan.price_yearly_cents, plan.currency),
    },
    {
      key: 'stripe',
      header: 'Stripe',
      render: (plan) =>
        [plan.stripe_price_monthly ? 'Monthly' : '', plan.stripe_price_yearly ? 'Yearly' : '']
          .filter(Boolean)
          .join(' · ') || '—',
    },
    {
      key: 'modules',
      header: 'Modules',
      align: 'right',
      render: (plan) => plan.included_modules?.length ?? 0,
    },
    {
      key: 'covers',
      header: 'Covers',
      wrap: true,
      render: (plan) =>
        planCovers({
          people: plan.people_limit ?? null,
          companies: plan.company_limit ?? null,
          tills: plan.till_limit ?? null,
        }) || 'No limits',
    },
    {
      key: 'tenants',
      header: 'Tenants',
      align: 'right',
      render: (plan) => (tenants.data ? (tenantsByPlan.get(plan.code.toLowerCase()) ?? 0) : '—'),
    },
    {
      key: 'status',
      header: 'Status',
      render: (plan) => (
        <Chip tone={plan.is_active ? 'good' : 'muted'}>
          {plan.is_active ? 'Active' : 'Inactive'}
        </Chip>
      ),
    },
    {
      key: 'open',
      header: canEdit ? 'Edit' : 'View',
      headerHidden: true,
      align: 'right',
      render: (plan) => (
        <Btn
          size="xs"
          variant="ghost"
          icon={canEdit ? <PencilIcon className="size-3" /> : <EyeIcon className="size-3" />}
          aria-haspopup="dialog"
          aria-label={`${canEdit ? 'Edit' : 'View'} ${plan.name}`}
          onClick={() => openEditor(plan, false)}
        >
          {canEdit ? 'Edit' : 'View'}
        </Btn>
      ),
    },
  ];

  const planFormId = useId();
  const planTabIds = useMemo(() => ['plan', 'pricing', 'limits'] as const, []);
  const planTabs = useDialogTabs(planTabIds, {
    resetKey: editing ? `${editing.isNew ? 'new' : editing.plan.code}` : 'closed',
  });
  const monthlyErr = editing
    ? priceError(prices?.price_monthly_cents ?? null, editing.plan.currency)
    : undefined;
  const yearlyErr = editing
    ? priceError(prices?.price_yearly_cents ?? null, editing.plan.currency)
    : undefined;
  const pricingErrCount = (monthlyErr ? 1 : 0) + (yearlyErr ? 1 : 0);
  const planTabItems: readonly DialogStepTabItem<'plan' | 'pricing' | 'limits'>[] = editing
    ? [
        {
          id: 'plan',
          label: 'Plan',
          description:
            editing.plan.code.trim() && editing.plan.name.trim()
              ? editing.plan.is_active
                ? 'Active · Ready'
                : 'Inactive · Ready'
              : 'Code & name required',
          status: editing.plan.code.trim() && editing.plan.name.trim() ? 'complete' : 'pending',
        },
        {
          id: 'pricing',
          label: 'Pricing',
          description:
            pricingErrCount > 0
              ? `${pricingErrCount} ${pricingErrCount === 1 ? 'error' : 'errors'}`
              : editing.plan.currency.trim()
                ? `${editing.plan.currency.toUpperCase()} · ${editing.monthly || '0'}/mo`
                : 'Currency required',
          status:
            pricingErrCount > 0 ? 'error' : editing.plan.currency.trim() ? 'complete' : 'pending',
        },
        {
          id: 'limits',
          label: 'Modules & Limits',
          description: `${editing.plan.included_modules?.length ?? 0} modules`,
          status: (editing.plan.included_modules?.length ?? 0) > 0 ? 'complete' : 'optional',
        },
      ]
    : [];
  const nextPlanTabLabel =
    planTabs.nextTabId === 'pricing'
      ? 'Pricing'
      : planTabs.nextTabId === 'limits'
        ? 'Modules & Limits'
        : undefined;

  return (
    <div className="space-y-4">
      {tenants.error && <PlatformReadNotice read={tenants} label="tenant counts" />}
      <PlatformCollection
        title="Billing plans"
        label="billing plans"
        read={plans}
        empty="No billing plans configured"
        terms={(plan) => [plan.name, plan.code, plan.description, ...(plan.included_modules ?? [])]}
        filters={[
          { label: 'Active', matches: (plan) => plan.is_active },
          { label: 'Inactive', matches: (plan) => !plan.is_active },
        ]}
        actions={
          <Btn
            size="sm"
            variant="primary"
            icon={<PlusIcon className="size-3.5" />}
            {...(canManage ? ownerControl(isOwner) : manageControl(canManage))}
            onClick={() => openEditor(EMPTY_PLAN, true)}
          >
            New plan
          </Btn>
        }
      >
        {(visible) => (
          <div className="erp-directory erp-directory--plans">
            <DataTable
              label="Billing plans"
              columns={columns}
              rows={visible}
              rowKey={(plan) => plan.code}
              empty={{ title: 'No billing plans configured' }}
            />
          </div>
        )}
      </PlatformCollection>

      <Sheet
        open={editing !== null}
        onClose={() => setEditing(null)}
        dirty={dirty}
        discardBody={DISCARD_BODY}
        busy={saving}
        scrollResetKey={planTabs.activeTab}
        title={
          editing?.isNew
            ? 'New billing plan'
            : `${canEdit ? 'Edit' : 'View'} plan · ${editing?.plan.code ?? ''}`
        }
        tabs={
          editing ? (
            <DialogStepTabs
              idPrefix={planFormId}
              surface="overlay"
              aria-label="Billing plan sections"
              items={planTabItems}
              value={planTabs.activeTab}
              onChange={planTabs.setActiveTab}
            />
          ) : undefined
        }
        shortcutHint={null}
        footer={
          editing ? (
            <DialogStepFooter
              stepIndex={planTabs.stepIndex}
              stepCount={planTabs.stepCount}
              nextStepLabel={nextPlanTabLabel}
              onBack={planTabs.goBack}
              onNext={planTabs.goNext}
              cancel={<SheetCancel>{canEdit ? 'Cancel' : 'Close plan'}</SheetCancel>}
              formId={planFormId}
              submitLabel="Save plan"
              submittingLabel="Saving…"
              submitDisabled={!canEdit}
              submitting={saving}
              submitAction={
                <Btn
                  type="submit"
                  form={planFormId}
                  variant="primary"
                  size="sm"
                  {...(canManage
                    ? ownerControl(isOwner, saving)
                    : manageControl(canManage, saving))}
                >
                  {saving ? 'Saving…' : 'Save plan'}
                </Btn>
              }
              allowEarlySubmit
            />
          ) : undefined
        }
      >
        {editing && (
          <form
            id={planFormId}
            onSubmit={(e) => void handleSave(e)}
            className="erp-platform-details space-y-4"
          >
            {!editing.isNew && (
              <dl className="erp-platform-fields" aria-label="Plan overview">
                <div>
                  <dt>Monthly</dt>
                  <dd>{money(prices?.price_monthly_cents, editing.plan.currency)}</dd>
                </div>
                <div>
                  <dt>Yearly</dt>
                  <dd>{money(prices?.price_yearly_cents, editing.plan.currency)}</dd>
                </div>
                <div>
                  <dt>Tenants</dt>
                  <dd>
                    {tenants.data ? (tenantsByPlan.get(editing.plan.code.toLowerCase()) ?? 0) : '—'}
                  </dd>
                </div>
                <div>
                  <dt>Included modules</dt>
                  <dd>{editing.plan.included_modules?.length ?? 0}</dd>
                </div>
              </dl>
            )}
            <fieldset disabled={!canEdit || saving} className="m-0 min-w-0 space-y-3 border-0 p-0">
              {planTabs.activeTab === 'plan' ? (
                <div className="space-y-3" {...dialogTabPanelProps(planFormId, 'plan')}>
                  <Field label="Code" dense>
                    <TextInput
                      value={editing.plan.code}
                      disabled={!editing.isNew}
                      onChange={(e) => patch({ code: e.target.value })}
                      placeholder="growth"
                      required
                    />
                  </Field>
                  <Field label="Name" dense>
                    <TextInput
                      value={editing.plan.name}
                      onChange={(e) => patch({ name: e.target.value })}
                      required
                    />
                  </Field>
                  <Field label="Description" dense>
                    <TextArea
                      rows={2}
                      value={editing.plan.description}
                      onChange={(e) => patch({ description: e.target.value })}
                    />
                  </Field>
                  <Field label="Display order" hint="Lower numbers appear first." dense>
                    <TextInput
                      type="number"
                      value={String(editing.plan.display_order ?? 0)}
                      onChange={(e) => patch({ display_order: Number(e.target.value) || 0 })}
                    />
                  </Field>
                  <label className="flex items-center gap-2 text-sm text-ink">
                    <input
                      type="checkbox"
                      checked={editing.plan.is_active}
                      onChange={(e) => patch({ is_active: e.target.checked })}
                    />
                    Active plan
                  </label>
                </div>
              ) : null}

              {planTabs.activeTab === 'pricing' ? (
                <div className="space-y-3" {...dialogTabPanelProps(planFormId, 'pricing')}>
                  <div className="erp-platform-plan-fields grid grid-cols-3 gap-2">
                    <Field
                      label="Currency"
                      hint={
                        editing.isNew ? undefined : 'Fixed so existing prices are not rescaled.'
                      }
                      dense
                    >
                      <TextInput
                        value={editing.plan.currency}
                        disabled={!editing.isNew}
                        onChange={(e) => {
                          const nextCurrency = e.target.value;
                          setEditing((current) => {
                            if (!current) return current;
                            const isIso = /^[a-z]{3}$/i.test(nextCurrency.trim());
                            const scaleChanged =
                              isIso &&
                              currencyMinorUnits(nextCurrency) !==
                                currencyMinorUnits(current.pricedCurrency);
                            return {
                              ...current,
                              plan: { ...current.plan, currency: nextCurrency },
                              ...(scaleChanged
                                ? { monthly: '', yearly: '', pricedCurrency: nextCurrency }
                                : isIso
                                  ? { pricedCurrency: nextCurrency }
                                  : {}),
                            };
                          });
                        }}
                        placeholder="usd"
                        required
                      />
                    </Field>
                    <Field label="Monthly price" error={monthlyErr} dense>
                      <TextInput
                        inputMode="decimal"
                        value={editing.monthly}
                        onChange={(e) => setEditing({ ...editing, monthly: e.target.value })}
                      />
                    </Field>
                    <Field label="Yearly price" error={yearlyErr} dense>
                      <TextInput
                        inputMode="decimal"
                        value={editing.yearly}
                        onChange={(e) => setEditing({ ...editing, yearly: e.target.value })}
                      />
                    </Field>
                  </div>
                  <div className="erp-platform-plan-fields grid grid-cols-2 gap-2">
                    <Field label="Stripe monthly price ID" dense>
                      <TextInput
                        value={editing.plan.stripe_price_monthly ?? ''}
                        onChange={(e) => patch({ stripe_price_monthly: e.target.value })}
                        placeholder="price_..."
                      />
                    </Field>
                    <Field label="Stripe yearly price ID" dense>
                      <TextInput
                        value={editing.plan.stripe_price_yearly ?? ''}
                        onChange={(e) => patch({ stripe_price_yearly: e.target.value })}
                        placeholder="price_..."
                      />
                    </Field>
                  </div>
                </div>
              ) : null}

              {planTabs.activeTab === 'limits' ? (
                <div className="space-y-3" {...dialogTabPanelProps(planFormId, 'limits')}>
                  <PlanModulesField
                    tenantId={tenants.data?.[0]?.id}
                    knownCodes={(plans.data ?? [])
                      .flatMap((plan) => plan.included_modules ?? [])
                      .concat(editing.original.included_modules ?? [])}
                    value={editing.plan.included_modules ?? []}
                    onChange={(included_modules) => patch({ included_modules })}
                  />
                  <PlanLimitFields plan={editing.plan} onChange={(limits) => patch(limits)} />
                </div>
              ) : null}
            </fieldset>
          </form>
        )}
      </Sheet>
      {prompt}
    </div>
  );
}
