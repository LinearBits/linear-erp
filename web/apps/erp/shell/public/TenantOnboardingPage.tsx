import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, Building2, CheckCircle2 } from 'lucide-react';
import { Btn, Chip, Field, INPUT_CLS, Notice, TextInput, useToast } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { useErpWorkspaces, usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { provisionErpWorkspace } from '@erp/platform/bridgeApi';
import { checkTenantHostAvailability } from '@erp/platform/publicApi';
import { useWorkspaceCreation } from '../erpRuntime';
import { PublicSiteFrame } from './PublicSiteFrame';

export function TenantOnboardingPage() {
  const toast = useToast();
  const account = usePadAccountId();
  const directory = useErpWorkspaces();
  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState('');
  const [industry, setIndustry] = useState('retail');
  const [country, setCountry] = useState('Egypt');
  const [currency, setCurrency] = useState('EGP');
  const [phone, setPhone] = useState('');
  const [taxRate, setTaxRate] = useState('14');
  const [hostStatus, setHostStatus] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [createdTenantId, setCreatedTenantId] = useState<string | null>(null);

  const handleCheckHost = async () => {
    const clean = host
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9-]/g, '');
    if (!clean) return;
    setHost(clean);
    setChecking(true);
    try {
      const res = await checkTenantHostAvailability(clean);
      setHostStatus({ checked: clean, available: Boolean(res.available), reason: res.reason });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      setChecking(false);
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (!storeName.trim() || !host.trim()) return;
    setBusy(true);
    try {
      const parsedTax = taxRate.trim() !== '' ? Number(taxRate) : undefined;
      const res = await provisionErpWorkspace({
        storeName: storeName.trim(),
        host: host.trim().toLowerCase(),
        industry,
        country: country.trim() || undefined,
        currency: currency.trim().toUpperCase() || undefined,
        phone: phone.trim() || undefined,
        salesTaxRate: parsedTax !== undefined && Number.isFinite(parsedTax) ? parsedTax : undefined,
      });
      directory.reload();
      setCreatedTenantId(res?.tenantId || 'ready');
      toast.push('Your workspace has been provisioned!', 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not provision workspace.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const { canCreate, selfServe } = useWorkspaceCreation(directory.data);
  const selfServeBlocked = account.id ? !canCreate : !selfServe;

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto max-w-2xl px-4 py-12 sm:px-6">
        <section className="rounded-[var(--radius)] border border-edge bg-panel p-6">
          <Chip tone="accent" icon={<Building2 className="size-3" />}>
            Workspace Setup
          </Chip>
          <h1 className="mt-3 text-2xl font-bold text-ink">
            {selfServeBlocked ? 'Access Linear ERP' : 'Launch your Linear ERP workspace'}
          </h1>

          {account.loading || (account.id && directory.loading && !directory.data) ? (
            <p role="status" className="mt-6 text-ink2">
              Checking workspace access…
            </p>
          ) : !account.id && selfServe ? (
            <div className="mt-6 space-y-4">
              <Notice
                badge="LinearBits Account"
                title="Sign in to create an ERP workspace"
                description="Your LinearBits account owns your ERP workspaces so you can switch across sales, finance, HR, and inventory with one session."
              />
              <div className="flex flex-wrap gap-2">
                <Btn
                  type="button"
                  variant="primary"
                  onClick={() => openAuthDialog({ tab: 'signup', source: 'erp-onboarding' })}
                >
                  Create LinearBits account
                </Btn>
                <Btn
                  type="button"
                  variant="quiet"
                  onClick={() => openAuthDialog({ tab: 'login', source: 'erp-onboarding' })}
                >
                  Sign in
                </Btn>
              </div>
            </div>
          ) : selfServeBlocked && !createdTenantId ? (
            <div className="mt-6 space-y-4">
              <Notice
                badge="Restricted"
                badgeTone="warning"
                title="Self-service workspace provisioning is currently disabled"
                description="Ask a workspace owner for an invitation, open an existing workspace, or request a demo."
              />
              <div className="flex flex-wrap gap-2">
                <Link
                  to={ERP_PATHS.workspaces}
                  className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-4 py-2 text-sm font-semibold text-accent-ink"
                >
                  Open workspaces <ArrowRight className="size-4" />
                </Link>
                <Link
                  to={`${ERP_PATHS.home}#demo`}
                  className="inline-flex items-center gap-2 rounded-[var(--radius)] border border-edge px-4 py-2 text-sm font-medium text-ink"
                >
                  Request a demo
                </Link>
              </div>
            </div>
          ) : createdTenantId ? (
            <div className="mt-6 space-y-4">
              <div className="flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-sm text-good">
                <CheckCircle2 className="size-4 shrink-0" />
                Workspace "{storeName}" is live!
              </div>
              <Link
                to={
                  createdTenantId !== 'ready'
                    ? `${ERP_PATHS.workspace}?tenant=${encodeURIComponent(createdTenantId)}`
                    : ERP_PATHS.workspace
                }
                className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-5 py-2.5 text-sm font-semibold text-accent-ink"
              >
                Enter workspace <ArrowRight className="size-4" />
              </Link>
            </div>
          ) : (
            <form onSubmit={(e) => void handleProvision(e)} className="mt-6 space-y-4">
              <Field label="Business / store name">
                <TextInput
                  value={storeName}
                  onChange={(e) => setStoreName(e.target.value)}
                  placeholder="e.g. Noor Retail Market"
                  required
                />
              </Field>
              <Field label="Workspace subdomain" hint="Lowercase letters, digits, and hyphens.">
                <div className="flex gap-2">
                  <TextInput
                    value={host}
                    onChange={(e) => {
                      setHost(e.target.value);
                      setHostStatus(null);
                    }}
                    placeholder="noor-market"
                    className="flex-1 font-mono"
                    required
                  />
                  <Btn
                    type="button"
                    variant="quiet"
                    disabled={checking || !host.trim()}
                    onClick={() => void handleCheckHost()}
                  >
                    {checking ? 'Checking…' : 'Check availability'}
                  </Btn>
                </div>
                {hostStatus && (
                  <div className="mt-1.5">
                    <Chip tone={hostStatus.available ? 'good' : 'bad'}>
                      {hostStatus.available
                        ? `${hostStatus.checked} is available`
                        : hostStatus.reason || `${hostStatus.checked} is unavailable`}
                    </Chip>
                  </div>
                )}
              </Field>
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Industry">
                  <select
                    className={INPUT_CLS}
                    value={industry}
                    onChange={(e) => setIndustry(e.target.value)}
                  >
                    <option value="retail">Retail</option>
                    <option value="restaurant">Restaurant / Cafe</option>
                    <option value="clothing">Apparel & Fashion</option>
                    <option value="wholesale">Wholesale & B2B</option>
                    <option value="services">Services & Operations</option>
                  </select>
                </Field>
                <Field label="Base currency">
                  <TextInput value={currency} onChange={(e) => setCurrency(e.target.value)} />
                </Field>
              </div>
              <div className="grid gap-3 sm:grid-cols-3">
                <Field label="Country">
                  <TextInput value={country} onChange={(e) => setCountry(e.target.value)} />
                </Field>
                <Field label="Sales tax (%)">
                  <TextInput
                    type="number"
                    min="0"
                    max="100"
                    step="0.5"
                    value={taxRate}
                    onChange={(e) => setTaxRate(e.target.value)}
                  />
                </Field>
                <Field label="Phone">
                  <TextInput value={phone} onChange={(e) => setPhone(e.target.value)} />
                </Field>
              </div>
              <div className="pt-2">
                <Btn
                  type="submit"
                  variant="primary"
                  disabled={busy || !storeName.trim() || !host.trim()}
                >
                  {busy ? 'Creating workspace…' : 'Create workspace'}
                </Btn>
              </div>
            </form>
          )}
        </section>
      </div>
    </PublicSiteFrame>
  );
}
