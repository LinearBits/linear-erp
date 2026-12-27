import { useMemo, useRef, useState, type FormEvent } from 'react';
import { CreditCardIcon, ShieldCheckIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  FormCard,
  FormCardContent,
  FormCardFooter,
  Notice,
  Skeleton,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import {
  fetchTenantIpAllowlist,
  openBillingPortal,
  startBillingCheckout,
  updateTenantIpAllowlist,
  type TenantIpAllowlistSettings,
} from '@erp-platform/api/platformApi';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpRole, useErpSession } from '@erp/hooks/useErpSession';
import { humanize } from '@erp/kit/entity';
import { formatMinorUnits } from '@erp/kit/format';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { SettingsSectionNav } from '../components/BusinessSettingsLayout';
import { loadBillingOverview } from '../lib/data';
import { errorText } from '../lib/common';
import { useFocusKeeper, useSettingsDraft } from '../components/settingsForm';
import { SettingRow, SETTINGS_COLUMN } from '../components/SettingRows';
import { useSettingsDraftGuard } from '../components/useSettingsDraftGuard';

const SECTIONS = [
  { id: 'ip-allowlist', label: 'IP allowlist' },
  { id: 'subscription-plans', label: 'Subscription & plans' },
] as const;

function asRecord(value: unknown): Readonly<Record<string, unknown>> | null {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : null;
}

interface AllowlistDraft {
  readonly cidrs: string;
  readonly web: boolean;
  readonly api: boolean;
}

function allowlistDraft(data: TenantIpAllowlistSettings | undefined): AllowlistDraft {
  return {
    cidrs: (data?.allowed_cidrs ?? []).join('\n'),
    web: data?.enforce_on_web === true,
    api: data?.enforce_on_api === true,
  };
}

/** Only a workspace owner changes the allowlist (`tenant.IsTenantAdminRole`); others read it. */
function isWorkspaceOwner(role: string | undefined): boolean {
  const r = (role ?? '').trim().toLowerCase();
  return r === 'tenant_admin' || r === 'owner' || r === 'admin' || r === 'platform_admin';
}

/**
 * The cycle a plan is bought on: monthly, or yearly for a plan sold only
 * yearly (the server answers a cycle without a Stripe price with no price).
 */
function planCycle(plan: Readonly<Record<string, unknown>>): 'monthly' | 'yearly' {
  const monthly = Number(plan['price_monthly_cents'] ?? 0);
  const yearly = Number(plan['price_yearly_cents'] ?? 0);
  return !(monthly > 0) && yearly > 0 ? 'yearly' : 'monthly';
}

/**
 * A tab for an address the server still has to give. It is opened while the
 * click is handled, since a browser blocks one opened after the answer; when it
 * is blocked anyway, this page goes there itself.
 */
function openPendingTab() {
  const tab = window.open('', '_blank');
  if (tab) tab.opener = null;
  return {
    go(url: string | undefined) {
      if (!url) throw new Error('The billing provider gave no address to open.');
      if (tab) tab.location.replace(url);
      else window.location.assign(url);
    },
    close: () => tab?.close(),
  };
}

function planPriceLabel(
  plan: Readonly<Record<string, unknown>>,
  cycle: 'monthly' | 'yearly',
): string {
  const cents = Number(
    cycle === 'yearly' ? (plan['price_yearly_cents'] ?? 0) : (plan['price_monthly_cents'] ?? 0),
  );
  if (!(cents > 0)) return '';
  const currency = String(plan['currency'] ?? 'usd').toUpperCase();
  if (!/^[A-Z]{3}$/.test(currency)) return '';
  return `${formatMinorUnits(cents, currency)} / ${cycle === 'yearly' ? 'yr' : 'mo'}`;
}

export default function SecurityBillingPage() {
  const toast = useToast();
  const session = useErpSession();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const owner = isWorkspaceOwner(useErpRole());
  const [selectedCycle, setSelectedCycle] = useState<'monthly' | 'yearly'>('monthly');

  const allowlist = useErpResource(
    tenantId ? `settings:ip-allowlist:${tenantId}` : null,
    (signal) => fetchTenantIpAllowlist(tenantId, signal),
  );
  const billing = useErpResource('settings:billing', loadBillingOverview);

  const ipForm = useRef<HTMLFormElement>(null);
  const savedIp = useMemo(
    () => allowlistDraft(unwrapData<TenantIpAllowlistSettings | undefined>(allowlist.data)),
    [allowlist.data],
  );
  const {
    draft: ip,
    dirty: ipDirty,
    setDraft: setIp,
    discard: discardIp,
    markSaved,
  } = useSettingsDraft(savedIp);
  const [savingIp, setSavingIp] = useState(false);
  const [billingBusy, setBillingBusy] = useState<string | null>(null);
  const holdFocus = useFocusKeeper(ipForm, savingIp);
  const prompt = useSettingsDraftGuard(ipDirty);
  const ipFailed = Boolean(allowlist.error) && allowlist.data === undefined;
  const loadingIp = allowlist.loading && !allowlist.data && !allowlist.error;
  const ipLocked = allowlist.data === undefined || savingIp || !owner;

  const handleSaveIp = async (e: FormEvent) => {
    e.preventDefault();
    if (!tenantId || ipLocked) return;
    holdFocus();
    setSavingIp(true);
    try {
      const allowed_cidrs = ip.cidrs
        .split(/\r?\n|,/)
        .map((c) => c.trim())
        .filter(Boolean);
      await updateTenantIpAllowlist(tenantId, {
        allowed_cidrs,
        enforce_on_web: ip.web,
        enforce_on_api: ip.api,
      });
      markSaved(ip);
      toast.push('Tenant IP allowlist updated', 'success');
      allowlist.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not update the IP allowlist.'), 'error');
    } finally {
      setSavingIp(false);
    }
  };

  const openPortal = async () => {
    if (billingBusy) return;
    setBillingBusy('portal');
    const tab = openPendingTab();
    try {
      tab.go(unwrapData<{ readonly url?: string }>(await openBillingPortal()).url);
    } catch (err) {
      tab.close();
      toast.push(errorText(err, 'Could not open the billing portal.'), 'error');
    } finally {
      setBillingBusy(null);
    }
  };

  const checkout = async (planCode: string, cycle: 'monthly' | 'yearly') => {
    if (billingBusy) return;
    setBillingBusy(planCode);
    const tab = openPendingTab();
    try {
      const url = window.location.href;
      const res = await startBillingCheckout({
        plan_code: planCode,
        cycle,
        success_url: url,
        cancel_url: url,
      });
      tab.go(unwrapData<{ readonly url?: string }>(res).url);
    } catch (err) {
      tab.close();
      toast.push(errorText(err, 'Could not start the checkout.'), 'error');
    } finally {
      setBillingBusy(null);
    }
  };

  const sub = asRecord(billing.data?.subscription);
  const plans = (billing.data?.plans ?? []).map((raw, idx) => {
    const plan = asRecord(raw) ?? {};
    const id = String(plan['code'] ?? plan['id'] ?? idx);
    const hasMonthly = Number(plan['price_monthly_cents'] ?? 0) > 0;
    const hasYearly = Number(plan['price_yearly_cents'] ?? 0) > 0;
    const cycle: 'monthly' | 'yearly' = hasMonthly && hasYearly ? selectedCycle : planCycle(plan);
    const included = Array.isArray(plan['included_modules']) ? plan['included_modules'].length : 0;
    return {
      id,
      name: String(plan['name'] ?? id),
      description: String(plan['description'] ?? ''),
      cycle,
      price: planPriceLabel(plan, cycle),
      included,
      dualCycle: hasMonthly && hasYearly,
    };
  });
  const hasDualCycle = plans.some((p) => p.dualCycle);

  return (
    <ErpPage
      size="small"
      icon={ShieldCheckIcon}
      eyebrow="Settings"
      title="Security & billing"
      description="Configure workspace IP allowlist restrictions, review ERP billing plans, and manage subscription invoices."
    >
      <ErpStack>
        <SettingsSectionNav sections={SECTIONS} />
        <ErpSection
          title="IP allowlist"
          domId="ip-allowlist"
          className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
          landmark
          padded={ipFailed}
        >
          {ipFailed ? (
            <LoadFailed
              bare
              title="Could not load the IP allowlist"
              error={allowlist.error}
              onRetry={allowlist.reload}
            />
          ) : (
            <FormCard className="rounded-none rounded-b-[var(--erp-section-radius)] border-0 bg-transparent">
              <form
                ref={ipForm}
                tabIndex={-1}
                onSubmit={(e) => void handleSaveIp(e)}
                aria-busy={loadingIp || undefined}
                className="outline-none"
              >
                {allowlist.error && (
                  <Notice
                    className="m-3"
                    badge="Notice"
                    badgeTone="default"
                    title="IP allowlist status"
                    description={allowlist.error}
                  />
                )}
                <FormCardContent>
                  <ErpSwitch
                    className="settings-row"
                    label="Enforce IP allowlist on web sessions"
                    checked={ip.web}
                    disabled={ipLocked}
                    onChange={(web) => setIp((d) => ({ ...d, web }))}
                  />
                  <ErpSwitch
                    className="settings-row"
                    label="Enforce IP allowlist on API & integration keys"
                    checked={ip.api}
                    disabled={ipLocked}
                    onChange={(api) => setIp((d) => ({ ...d, api }))}
                  />
                  <SettingRow
                    label="Allowed CIDRs (one per line)"
                    hint="An address range per line, like 203.0.113.0/24 or 198.51.100.42/32."
                  >
                    {(id) => (
                      <TextArea
                        id={id}
                        rows={5}
                        disabled={ipLocked}
                        value={ip.cidrs}
                        onChange={(e) => {
                          const cidrs = e.target.value;
                          setIp((d) => ({ ...d, cidrs }));
                        }}
                        placeholder={'203.0.113.0/24\n198.51.100.42/32'}
                        autoComplete="off"
                        spellCheck={false}
                        className="font-mono text-xs"
                      />
                    )}
                  </SettingRow>
                </FormCardContent>
                <FormCardFooter
                  dirty={ipDirty}
                  hint={owner ? undefined : 'Only the workspace owner changes the allowlist.'}
                >
                  {ipDirty && (
                    <Btn variant="quiet" disabled={savingIp} onClick={discardIp}>
                      Cancel
                    </Btn>
                  )}
                  <Btn
                    type="submit"
                    variant="primary"
                    disabled={!ipDirty || allowlist.data === undefined || !tenantId || !owner}
                    loading={savingIp}
                  >
                    Save allowlist
                  </Btn>
                </FormCardFooter>
              </form>
            </FormCard>
          )}
        </ErpSection>

        <ErpSection
          title="Subscription & plans"
          domId="subscription-plans"
          className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
          count={billing.data ? plans.length : undefined}
          landmark
          padded
          actions={
            <div className="flex items-center gap-1.5">
              {hasDualCycle && (
                <Segments
                  label="Billing cycle"
                  value={selectedCycle}
                  onChange={setSelectedCycle}
                  options={[
                    { value: 'monthly', label: 'Monthly' },
                    { value: 'yearly', label: 'Yearly' },
                  ]}
                />
              )}
              <Btn
                size="xs"
                variant="ghost"
                icon={<CreditCardIcon className="size-3.5" />}
                disabled={!owner || !sub || (billingBusy !== null && billingBusy !== 'portal')}
                title={
                  !owner
                    ? 'Only the workspace owner can open the billing portal.'
                    : !sub
                      ? 'No active Stripe subscription yet.'
                      : undefined
                }
                loading={billingBusy === 'portal'}
                onClick={() => void openPortal()}
              >
                Billing portal
              </Btn>
            </div>
          }
        >
          {billing.error && !billing.data ? (
            <LoadFailed
              bare
              title="Could not load the billing plans"
              error={billing.error}
              onRetry={billing.reload}
            />
          ) : !billing.data ? (
            <ErpStack tight role="status" aria-label="Loading billing">
              <Skeleton className="h-14" />
              <Skeleton className="h-10" />
              <Skeleton className="h-10" />
            </ErpStack>
          ) : (
            <ErpStack tight className={chromeText.sm}>
              {sub ? (
                <div className="rounded-[var(--radius)] border border-edge bg-panel2 p-3">
                  <div className="font-semibold text-ink">
                    Plan:{' '}
                    {String(sub['plan_name'] ?? sub['plan_code'] ?? sub['plan_id'] ?? 'Active')}
                  </div>
                  <div className={cn(chromeText.xs, 'text-ink3')}>
                    Status: {humanize(String(sub['status'] ?? 'active'))}
                  </div>
                </div>
              ) : (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  No paid subscription. The apps this workspace may use are set by LinearBits.
                </p>
              )}
              {plans.length === 0 ? (
                <EmptyState
                  icon={<CreditCardIcon />}
                  title="No self-serve plans available"
                  hint="Billing plans are managed by your platform operator until Stripe billing is configured."
                />
              ) : (
                <ul aria-label="Plans" className="m-0 list-none divide-y divide-edge p-0">
                  {plans.map((plan) => (
                    <li key={plan.id} className="flex items-center justify-between gap-3 py-2">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-baseline gap-2 font-medium text-ink">
                          <span>{plan.name}</span>
                          {plan.price && (
                            <span className={cn(chromeText.xs, 'tabular-nums text-ink2')}>
                              {plan.price}
                            </span>
                          )}
                        </div>
                        <div className={cn(chromeText.xs, 'text-ink3')}>
                          {[
                            plan.description,
                            plan.included > 0 ? `${plan.included} included modules` : '',
                            plan.cycle === 'yearly' ? 'Billed yearly' : 'Billed monthly',
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </div>
                      </div>
                      <Btn
                        size="xs"
                        variant="ghost"
                        aria-label={`Select ${plan.name}`}
                        disabled={!owner || (billingBusy !== null && billingBusy !== plan.id)}
                        loading={billingBusy === plan.id}
                        onClick={() => void checkout(plan.id, plan.cycle)}
                      >
                        Select
                      </Btn>
                    </li>
                  ))}
                </ul>
              )}
            </ErpStack>
          )}
        </ErpSection>
        {prompt}
      </ErpStack>
    </ErpPage>
  );
}
