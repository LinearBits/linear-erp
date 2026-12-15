import { useState, type FormEvent } from 'react';
import { CreditCard, Pencil, Plus } from 'lucide-react';
import {
  Btn,
  Chip,
  EmptyState,
  Field,
  Notice,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  fetchPlatformPlans,
  fetchPlatformTenantSummaries,
  savePlatformPlan,
  type PlatformPlan,
} from './api/platformApi';
import { formatMinorUnits } from '@erp/kit/format';
import { invalidateErpResources, useErpResource } from './api/useErpResource';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { ErpPanel } from './ui';
import { Sheet } from '@linearbits/sdk/ui';

function money(cents: number, currency: string): string {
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

export function PlatformBillingTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const plans = useErpResource('platform:plans', fetchPlatformPlans, { unscoped: true });
  const tenants = useErpResource('platform:tenants', fetchPlatformTenantSummaries, {
    unscoped: true,
  });

  const [editing, setEditing] = useState<{ plan: PlatformPlan; isNew: boolean } | null>(null);
  const [modulesText, setModulesText] = useState('');
  const [saving, setSaving] = useState(false);

  const tenantsByPlan = new Map<string, number>();
  for (const t of tenants.data ?? []) {
    const code = String(t.subscription_plan ?? '')
      .trim()
      .toLowerCase();
    if (code) tenantsByPlan.set(code, (tenantsByPlan.get(code) ?? 0) + 1);
  }

  const openEditor = (plan: PlatformPlan, isNew: boolean) => {
    setEditing({ plan: { ...plan }, isNew });
    setModulesText((plan.included_modules ?? []).join(', '));
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!editing) return;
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
      <ErpPanel
        title="Platform Billing Plans"
        actions={
          <Btn
            size="sm"
            variant="primary"
            icon={<Plus className="size-3.5" />}
            {...(canManage ? ownerControl(isOwner) : manageControl(canManage))}
            onClick={() => openEditor(EMPTY_PLAN, true)}
          >
            New plan
          </Btn>
        }
      >
        {plans.error && (
          <Notice
            className="m-3"
            badge="Error"
            badgeTone="warning"
            title="Could not load plans"
            description={plans.error}
          />
        )}
        {plans.loading && !plans.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : (plans.data ?? []).length === 0 ? (
          <EmptyState icon={<CreditCard />} title="No billing plans configured" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-edge bg-panel2 text-xs text-ink3 uppercase">
                <tr>
                  <th className="px-3 py-2">Plan</th>
                  <th className="px-3 py-2 text-right">Monthly</th>
                  <th className="px-3 py-2 text-right">Yearly</th>
                  <th className="px-3 py-2">Stripe</th>
                  <th className="px-3 py-2 text-right">Modules</th>
                  <th className="px-3 py-2 text-right">Tenants</th>
                  <th className="px-3 py-2">Status</th>
                  <th className="px-3 py-2 text-right">Edit</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {(plans.data ?? []).map((plan) => (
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
                    <td className="px-3 py-2 text-right tabular-nums text-ink2">
                      {tenantsByPlan.get(plan.code.toLowerCase()) ?? 0}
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
                        icon={<Pencil className="size-3" />}
                        onClick={() => openEditor(plan, false)}
                      >
                        {canManage ? 'Edit' : 'View'}
                      </Btn>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>

      <Sheet
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing?.isNew ? 'Create Billing Plan' : `Edit Plan · ${editing?.plan.code ?? ''}`}
      >
        {editing && (
          <form onSubmit={(e) => void handleSave(e)} className="space-y-3">
            <fieldset disabled={!canManage} className="m-0 min-w-0 space-y-3 border-0 p-0">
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
              <div className="grid grid-cols-3 gap-2">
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
              <div className="grid grid-cols-2 gap-2">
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
              <Btn type="button" variant="ghost" onClick={() => setEditing(null)}>
                Cancel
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
    </div>
  );
}
