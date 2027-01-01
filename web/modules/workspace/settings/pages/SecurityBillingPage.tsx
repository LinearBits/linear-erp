import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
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
import { currentAccountScope, currentSessionScope } from '@erp-platform/api/session';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import {
  useErpCan,
  useErpIsPlatformOwner,
  useErpIsSystemWorkspace,
  useErpRole,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { humanize } from '@erp/kit/entity';
import { countOf, formatList } from '@erp/kit/format';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { RefreshButton } from '@erp/components/RefreshButton';
import { SettingsSectionNav } from '../components/BusinessSettingsLayout';
import { loadBillingOverview } from '../lib/data';
import { errorText } from '../lib/common';
import { useFocusKeeper } from '../components/settingsForm';
import { ownsWorkspace } from '../lib/workspaceOwner';
import {
  allowlistDraft,
  asRecord,
  billingPlans,
  parseAllowlist,
  sameAllowlist,
  type AllowlistDraft,
} from '../lib/securityBilling';
import { SettingRow, SETTINGS_COLUMN } from '../components/SettingRows';
import { useSettingsDraftGuard } from '../components/useSettingsDraftGuard';

const SECTIONS = [
  { id: 'ip-allowlist', label: 'IP allowlist' },
  { id: 'subscription-plans', label: 'Subscription & plans' },
] as const;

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
      const target = new URL(url);
      if (target.protocol !== 'https:' || target.username || target.password) {
        throw new Error('The billing address is invalid.');
      }
      if (tab) tab.location.replace(url);
      else window.location.assign(url);
    },
    close: () => tab?.close(),
  };
}

export default function SecurityBillingPage() {
  const session = useErpSession();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const scope = JSON.stringify([
    currentAccountScope(),
    currentSessionScope(),
    tenantId,
    session.status === 'ready' ? session.epoch : 0,
  ]);
  return <SecurityBilling key={scope} tenantId={tenantId} />;
}

function SecurityBilling({ tenantId }: { readonly tenantId: string }) {
  const toast = useToast();
  const can = useErpCan();
  const isPlatformOwner = useErpIsPlatformOwner();
  const isSystemWorkspace = useErpIsSystemWorkspace();
  const isPlatformFullAccess = isPlatformOwner || isSystemWorkspace;
  const platformAccessTitle = isPlatformOwner
    ? 'Platform Owner · Full access'
    : 'LinearBits Platform · Full access';
  const owner = ownsWorkspace([useErpRole() ?? '']);
  const canEdit = owner && can('settings:update');
  const canManage = owner && can('billing:update') && !isPlatformFullAccess;
  const account = currentAccountScope();
  const session = currentSessionScope();
  const mounted = useRef(true);
  const pendingTab = useRef<ReturnType<typeof openPendingTab> | null>(null);
  const check = useRef<AbortController | null>(null);
  const current = () =>
    mounted.current && account === currentAccountScope() && session === currentSessionScope();
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      check.current?.abort();
      pendingTab.current?.close();
      pendingTab.current = null;
    };
  }, []);
  const [selectedCycle, setSelectedCycle] = useState<'monthly' | 'yearly'>('monthly');

  const allowlist = useReviewResource(
    tenantId ? `settings:ip-allowlist:${tenantId}` : null,
    (signal) => fetchTenantIpAllowlist(tenantId, signal),
  );
  const billing = useReviewResource(
    tenantId && !isPlatformFullAccess ? `settings:billing:${tenantId}` : null,
    loadBillingOverview,
  );

  const ipForm = useRef<HTMLFormElement>(null);
  const loadedIp = useMemo(
    () => allowlistDraft(unwrapData<TenantIpAllowlistSettings | undefined>(allowlist.data)),
    [allowlist.data],
  );
  const [saved, setSaved] = useState<{
    source: typeof allowlist.data;
    value: AllowlistDraft;
  } | null>(null);
  const savedIp = saved && saved.source === allowlist.data ? saved.value : loadedIp;
  const [draft, setDraft] = useState<{ base: AllowlistDraft; value: AllowlistDraft } | null>(null);
  const [conflict, setConflict] = useState(false);
  const ip = draft?.value ?? savedIp;
  const ipDirty = draft !== null;
  const changed = conflict || Boolean(draft && !sameAllowlist(draft.base, savedIp));
  const parsed = useMemo(() => parseAllowlist(ip.cidrs), [ip.cidrs]);
  const invalid = parsed.invalid.length > 0 || ((ip.web || ip.api) && parsed.ranges.length === 0);
  const setIp = (update: (value: AllowlistDraft) => AllowlistDraft) => {
    const value = update(ip);
    const base = draft?.base ?? savedIp;
    setDraft(sameAllowlist(base, value) ? null : { base, value });
    if (sameAllowlist(base, value)) setConflict(false);
  };
  const discardIp = () => {
    setDraft(null);
    setConflict(false);
  };
  const [savingIp, setSavingIp] = useState(false);
  const [billingBusy, setBillingBusy] = useState<string | null>(null);
  const holdFocus = useFocusKeeper(ipForm, savingIp);
  const prompt = useSettingsDraftGuard(ipDirty);
  const ipFailed = Boolean(allowlist.error) && allowlist.data === undefined;
  const loadingIp = allowlist.loading && !allowlist.data && !allowlist.error;
  const ipLocked = !tenantId || allowlist.data === undefined || savingIp || !canEdit;
  const billingReady = Boolean(
    tenantId && canManage && billing.data && !billing.error && !billing.loading && !billingBusy,
  );

  const handleSaveIp = async (e: FormEvent) => {
    e.preventDefault();
    if (
      ipLocked ||
      !draft ||
      invalid ||
      changed ||
      allowlist.error ||
      allowlist.loading ||
      check.current ||
      !current()
    )
      return;
    holdFocus();
    setSavingIp(true);
    const controller = new AbortController();
    check.current = controller;
    try {
      const latest = unwrapData<TenantIpAllowlistSettings>(
        await fetchTenantIpAllowlist(tenantId, controller.signal),
      );
      if (!current() || controller.signal.aborted) return;
      if (
        !latest ||
        (latest.tenant_id && latest.tenant_id !== tenantId) ||
        !sameAllowlist(allowlistDraft(latest), draft.base)
      ) {
        setConflict(true);
        allowlist.reload();
        return;
      }
      const result = await updateTenantIpAllowlist(tenantId, {
        allowed_cidrs: parsed.ranges,
        enforce_on_web: ip.web,
        enforce_on_api: ip.api,
      });
      if (!current()) return;
      setSaved({
        source: allowlist.data,
        value: result?.allowed_cidrs
          ? allowlistDraft(result)
          : { ...ip, cidrs: parsed.ranges.join('\n') },
      });
      discardIp();
      toast.push('Tenant IP allowlist updated', 'success');
      allowlist.reload();
      invalidateErpResources(`access:security:allowlist:${tenantId}`);
    } catch (err) {
      if (current()) toast.push(errorText(err, 'Could not update the IP allowlist.'), 'error');
    } finally {
      check.current = null;
      if (current()) setSavingIp(false);
    }
  };

  const openBilling = async (key: string, request: () => Promise<{ readonly url?: string }>) => {
    if (!billingReady || pendingTab.current || !current()) return;
    setBillingBusy(key);
    const tab = openPendingTab();
    pendingTab.current = tab;
    try {
      const result = unwrapData<{ readonly url?: string }>(await request());
      if (!current()) {
        if (pendingTab.current === tab) tab.close();
        return;
      }
      tab.go(result?.url);
    } catch (err) {
      if (pendingTab.current === tab) tab.close();
      if (current())
        toast.push(
          errorText(
            err,
            key === 'portal'
              ? 'Could not open the billing portal.'
              : 'Could not start the checkout.',
          ),
          'error',
        );
    } finally {
      pendingTab.current = null;
      if (current()) setBillingBusy(null);
    }
  };

  const checkout = (planCode: string, cycle: 'monthly' | 'yearly') => {
    const url = window.location.origin + window.location.pathname;
    return openBilling(planCode, () =>
      startBillingCheckout({
        plan_code: planCode,
        cycle,
        success_url: url,
        cancel_url: url,
      }),
    );
  };

  const sub = asRecord(billing.data?.subscription);
  const plans = billingPlans(billing.data?.plans ?? [], selectedCycle, sub);
  const hasDualCycle = plans.some((p) => p.dualCycle);

  return (
    <ErpPage
      size="small"
      icon={ShieldCheckIcon}
      eyebrow="Settings"
      title="Security & billing"
      actions={
        <RefreshButton
          loading={allowlist.loading || billing.loading || savingIp}
          onClick={() => {
            allowlist.reload();
            billing.reload();
          }}
          updatedAt={[allowlist.updatedAt, billing.updatedAt]}
        />
      }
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
                        aria-invalid={parsed.invalid.length > 0 || undefined}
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
                  <p role="status" className={cn(chromeText.sm, 'px-3 text-ink2')}>
                    {countOf(parsed.ranges.length, 'address range')}
                    {parsed.duplicates > 0 &&
                      ` · ${countOf(parsed.duplicates, 'duplicate')} ignored`}
                  </p>
                  {parsed.invalid.length > 0 && (
                    <p role="alert" className="px-3 text-bad">
                      Invalid ranges: {formatList(parsed.invalid)}
                    </p>
                  )}
                  {invalid && !parsed.invalid.length && (
                    <p role="alert" className="px-3 text-bad">
                      Add a range before enforcing the allowlist.
                    </p>
                  )}
                  {changed && (
                    <p role="alert" className="px-3 text-bad">
                      The allowlist changed. Cancel to review the latest rules before saving.
                    </p>
                  )}
                </FormCardContent>
                <FormCardFooter
                  dirty={ipDirty}
                  hint={
                    canEdit
                      ? undefined
                      : owner
                        ? 'Updating the allowlist requires settings edit access.'
                        : 'Only the workspace owner changes the allowlist.'
                  }
                >
                  {ipDirty && (
                    <Btn variant="quiet" disabled={savingIp} onClick={discardIp}>
                      Cancel
                    </Btn>
                  )}
                  <Btn
                    type="submit"
                    variant="primary"
                    disabled={
                      !ipDirty ||
                      ipLocked ||
                      changed ||
                      invalid ||
                      Boolean(allowlist.error) ||
                      allowlist.loading
                    }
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
          count={!isPlatformFullAccess && billing.data ? plans.length : undefined}
          landmark
          padded
          actions={
            !isPlatformFullAccess ? (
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
                  disabled={!billingReady || !sub}
                  title={
                    !owner
                      ? 'Only the workspace owner can open the billing portal.'
                      : !sub
                        ? 'No active Stripe subscription yet.'
                        : undefined
                  }
                  loading={billingBusy === 'portal'}
                  onClick={() =>
                    void openBilling('portal', () =>
                      openBillingPortal(window.location.origin + window.location.pathname),
                    )
                  }
                >
                  Billing portal
                </Btn>
              </div>
            ) : undefined
          }
        >
          {isPlatformFullAccess ? (
            <Notice
              badge="Full access"
              badgeTone="default"
              title={platformAccessTitle}
              description="All ERP modules and workspace limits are unlocked for your platform account. No subscription or trial plan is required."
            />
          ) : billing.error && !billing.data ? (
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
              {billing.error && (
                <LoadFailed
                  bare
                  quiet
                  title="Could not refresh billing"
                  error={billing.error}
                  onRetry={billing.reload}
                />
              )}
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
                            plan.current ? 'Current plan' : '',
                            plan.cycle === 'yearly' ? 'Billed yearly' : 'Billed monthly',
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </div>
                        {plan.cycle === 'yearly' && plan.saving && (
                          <p className={cn(chromeText.xs, 'text-good')}>
                            Save {plan.saving} per year compared with monthly billing
                          </p>
                        )}
                        {plan.included.length > 0 && (
                          <details className={cn(chromeText.xs, 'text-ink2')}>
                            <summary className="cursor-pointer">
                              {countOf(plan.included.length, 'included module')}
                            </summary>
                            {formatList(plan.included.map(humanize))}
                          </details>
                        )}
                      </div>
                      <Btn
                        size="xs"
                        variant="ghost"
                        aria-label={`Select ${plan.name}`}
                        disabled={!billingReady || !plan.code || !plan.price || plan.current}
                        loading={billingBusy === plan.id}
                        onClick={() => void checkout(plan.code, plan.cycle)}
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
