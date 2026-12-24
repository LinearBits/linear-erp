import { useEffect, useState, type FormEvent } from 'react';
import { EyeIcon, PencilIcon, PlusIcon } from 'lucide-react';
import { Btn, Chip, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import {
  fetchPlatformPlans,
  fetchPlatformTenantSummaries,
  savePlatformPlan,
  type PlatformPlan,
} from './api/platformApi';
import { formatMinorUnits } from '@erp/kit/format';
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
import { PlatformCollection } from './PlatformCollection';
import { PlatformReadNotice } from './PlatformResults';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';
import { Sheet } from '@linearbits/sdk/ui';

function money(cents: number, currency: string): string {
  if (currency && !/^[a-z]{3}$/i.test(currency)) return '—';
  return formatMinorUnits(cents, currency || 'USD');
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
}

const modulesOf = (plan: PlatformPlan) => (plan.included_modules ?? []).join(', ');

function planChanged({ plan, original }: PlanDraft): boolean {
  const keys = Object.keys({ ...original, ...plan }) as (keyof PlatformPlan)[];
  return keys.some((key) => (plan[key] ?? '') !== (original[key] ?? ''));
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
  const [modulesText, setModulesText] = useState('');
  const [saving, setSaving] = useState(false);

  const editing =
    draft && (draft.isNew ? canEdit : plans.data?.some((plan) => plan.code === draft.plan.code))
      ? draft
      : null;
  const dirty =
    canEdit &&
    editing !== null &&
    (planChanged(editing) || modulesText !== modulesOf(editing.original));
  const { guard, prompt } = usePlatformDraft(
    dirty,
    onDraftGuard,
    'Closing discards your changes to this plan.',
  );
  const closeEditor = () => {
    if (!saving) guard(() => setEditing(null));
  };
  useEffect(() => {
    if (draft && !editing) {
      setEditing(null);
      setModulesText('');
    }
  }, [draft, editing]);

  const tenantsByPlan = new Map<string, number>();
  for (const t of tenants.data ?? []) {
    const code = String(t.subscription_plan ?? '')
      .trim()
      .toLowerCase();
    if (code) tenantsByPlan.set(code, (tenantsByPlan.get(code) ?? 0) + 1);
  }

  const openEditor = (plan: PlatformPlan, isNew: boolean) => {
    setEditing({ plan, original: plan, isNew });
    setModulesText(modulesOf(plan));
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canEdit || !editing || saving) return;
    setSaving(true);
    try {
      const included_modules = modulesText
        .split(',')
        .map((m) => m.trim())
        .filter(Boolean);
      await savePlatformPlan({ ...editing.plan, included_modules }, editing.isNew);
      toast.push(editing.isNew ? 'Plan created' : 'Plan updated', 'success');
      setEditing(null);
      invalidateErpResources('platform:plans');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not save plan', 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      {tenants.error && <PlatformReadNotice read={tenants} label="tenant counts" />}
      <PlatformCollection
        title="Platform Billing Plans"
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
          <div className="overflow-x-auto">
            <table
              aria-label="Billing plans"
              className="erp-directory erp-directory--plans w-full text-left text-sm"
            >
              <thead className="border-b border-edge bg-panel2 text-xs text-ink3 uppercase">
                <tr>
                  <th scope="col" className="px-3 py-2">
                    Plan
                  </th>
                  <th scope="col" className="px-3 py-2 text-right">
                    Monthly
                  </th>
                  <th scope="col" className="px-3 py-2 text-right">
                    Yearly
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Stripe
                  </th>
                  <th scope="col" className="px-3 py-2 text-right">
                    Modules
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Covers
                  </th>
                  <th scope="col" className="px-3 py-2 text-right">
                    Tenants
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Status
                  </th>
                  <th scope="col" className="px-3 py-2 text-right">
                    {canEdit ? 'Edit' : 'View'}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {visible.map((plan) => (
                  <tr key={plan.code} className="hover:bg-panel2/60">
                    <td className="px-3 py-2">
                      <div className="font-medium text-ink">{plan.name}</div>
                      <div className="font-mono text-xs text-ink3">{plan.code}</div>
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums text-ink2">
                      {money(plan.price_monthly_cents, plan.currency)}
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums text-ink2">
                      {money(plan.price_yearly_cents, plan.currency)}
                    </td>
                    <td className="px-3 py-2 text-xs text-ink3">
                      {[
                        plan.stripe_price_monthly ? 'Monthly' : '',
                        plan.stripe_price_yearly ? 'Yearly' : '',
                      ]
                        .filter(Boolean)
                        .join(' · ') || '—'}
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums text-ink2">
                      {plan.included_modules?.length ?? 0}
                    </td>
                    <td className="px-3 py-2 text-xs text-ink3">
                      {planCovers({
                        people: plan.people_limit ?? null,
                        companies: plan.company_limit ?? null,
                        tills: plan.till_limit ?? null,
                      }) || 'No limits'}
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums text-ink2">
                      {tenants.data ? (tenantsByPlan.get(plan.code.toLowerCase()) ?? 0) : '—'}
                    </td>
                    <td className="px-3 py-2">
                      <Chip tone={plan.is_active ? 'good' : 'muted'}>
                        {plan.is_active ? 'Active' : 'Inactive'}
                      </Chip>
                    </td>
                    <td className="px-3 py-2 text-right">
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={
                          canEdit ? (
                            <PencilIcon className="size-3" />
                          ) : (
                            <EyeIcon className="size-3" />
                          )
                        }
                        aria-haspopup="dialog"
                        aria-label={`${canEdit ? 'Edit' : 'View'} ${plan.name}`}
                        onClick={() => openEditor(plan, false)}
                      >
                        {canEdit ? 'Edit' : 'View'}
                      </Btn>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </PlatformCollection>

      <Sheet
        open={editing !== null}
        onClose={closeEditor}
        title={
          editing?.isNew
            ? 'Create Billing Plan'
            : `${canEdit ? 'Edit' : 'View'} Plan · ${editing?.plan.code ?? ''}`
        }
      >
        {editing && (
          <form onSubmit={(e) => void handleSave(e)} className="erp-platform-details space-y-4">
            {!editing.isNew && (
              <dl className="erp-platform-fields" aria-label="Plan overview">
                <div>
                  <dt>Monthly</dt>
                  <dd>{money(editing.plan.price_monthly_cents, editing.plan.currency)}</dd>
                </div>
                <div>
                  <dt>Yearly</dt>
                  <dd>{money(editing.plan.price_yearly_cents, editing.plan.currency)}</dd>
                </div>
                <div>
                  <dt>Tenants</dt>
                  <dd>
                    {tenants.data ? (tenantsByPlan.get(editing.plan.code.toLowerCase()) ?? 0) : '—'}
                  </dd>
                </div>
                <div>
                  <dt>Included modules</dt>
                  <dd>{modulesText.split(',').filter((item) => item.trim()).length}</dd>
                </div>
              </dl>
            )}
            <fieldset disabled={!canEdit || saving} className="m-0 min-w-0 space-y-3 border-0 p-0">
              <Field label="Code" dense>
                <TextInput
                  value={editing.plan.code}
                  disabled={!editing.isNew}
                  onChange={(e) =>
                    setEditing({ ...editing, plan: { ...editing.plan, code: e.target.value } })
                  }
                  placeholder="growth"
                  required
                />
              </Field>
              <Field label="Name" dense>
                <TextInput
                  value={editing.plan.name}
                  onChange={(e) =>
                    setEditing({ ...editing, plan: { ...editing.plan, name: e.target.value } })
                  }
                  required
                />
              </Field>
              <Field label="Description" dense>
                <TextArea
                  rows={2}
                  value={editing.plan.description}
                  onChange={(e) =>
                    setEditing({
                      ...editing,
                      plan: { ...editing.plan, description: e.target.value },
                    })
                  }
                />
              </Field>
              <div className="erp-platform-plan-fields grid grid-cols-3 gap-2">
                <Field label="Currency" dense>
                  <TextInput
                    value={editing.plan.currency}
                    onChange={(e) =>
                      setEditing({
                        ...editing,
                        plan: { ...editing.plan, currency: e.target.value },
                      })
                    }
                    placeholder="usd"
                    required
                  />
                </Field>
                <Field label="Monthly (cents)" dense>
                  <TextInput
                    type="number"
                    value={String(editing.plan.price_monthly_cents)}
                    onChange={(e) =>
                      setEditing({
                        ...editing,
                        plan: { ...editing.plan, price_monthly_cents: Number(e.target.value) || 0 },
                      })
                    }
                  />
                </Field>
                <Field label="Yearly (cents)" dense>
                  <TextInput
                    type="number"
                    value={String(editing.plan.price_yearly_cents)}
                    onChange={(e) =>
                      setEditing({
                        ...editing,
                        plan: { ...editing.plan, price_yearly_cents: Number(e.target.value) || 0 },
                      })
                    }
                  />
                </Field>
              </div>
              <div className="erp-platform-plan-fields grid grid-cols-2 gap-2">
                <Field label="Stripe monthly price ID" dense>
                  <TextInput
                    value={editing.plan.stripe_price_monthly ?? ''}
                    onChange={(e) =>
                      setEditing({
                        ...editing,
                        plan: { ...editing.plan, stripe_price_monthly: e.target.value },
                      })
                    }
                    placeholder="price_..."
                  />
                </Field>
                <Field label="Stripe yearly price ID" dense>
                  <TextInput
                    value={editing.plan.stripe_price_yearly ?? ''}
                    onChange={(e) =>
                      setEditing({
                        ...editing,
                        plan: { ...editing.plan, stripe_price_yearly: e.target.value },
                      })
                    }
                    placeholder="price_..."
                  />
                </Field>
              </div>
              <Field label="Included modules (comma-separated)" dense>
                <TextArea
                  rows={2}
                  value={modulesText}
                  onChange={(e) => setModulesText(e.target.value)}
                  placeholder="accounting, inventory, pos, sales"
                />
              </Field>
              <PlanLimitFields
                plan={editing.plan}
                onChange={(limits) =>
                  setEditing({ ...editing, plan: { ...editing.plan, ...limits } })
                }
              />
              <Field label="Display order" hint="Lower numbers appear first." dense>
                <TextInput
                  type="number"
                  value={String(editing.plan.display_order ?? 0)}
                  onChange={(e) =>
                    setEditing({
                      ...editing,
                      plan: { ...editing.plan, display_order: Number(e.target.value) || 0 },
                    })
                  }
                />
              </Field>
              <label className="flex items-center gap-2 text-sm text-ink">
                <input
                  type="checkbox"
                  checked={editing.plan.is_active}
                  onChange={(e) =>
                    setEditing({
                      ...editing,
                      plan: { ...editing.plan, is_active: e.target.checked },
                    })
                  }
                />
                Active plan
              </label>
            </fieldset>
            <div className="flex justify-end gap-2 pt-2">
              <Btn type="button" variant="ghost" onClick={closeEditor} disabled={saving}>
                {canEdit ? 'Cancel' : 'Close plan'}
              </Btn>
              <Btn
                type="submit"
                variant="primary"
                {...(canManage ? ownerControl(isOwner, saving) : manageControl(canManage, saving))}
              >
                {saving ? 'Saving…' : 'Save plan'}
              </Btn>
            </div>
          </form>
        )}
      </Sheet>
      {prompt}
    </div>
  );
}
