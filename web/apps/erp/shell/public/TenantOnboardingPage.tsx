import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, Building2Icon, CheckCircle2Icon } from 'lucide-react';
import { Btn, Field, INPUT_CLS, Notice, TextInput, useToast } from '@linearbits/sdk/ui';
import {
  CountryFields,
  countryReady,
  countryRequest,
  type CountryChoice,
} from '@erp-platform/CountryFields';
import { countryHere } from '@erp-platform/businessCountries';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { useErpWorkspaces, usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { erpEmailGate, provisionErpWorkspace } from '@erp/platform/bridgeApi';
import { checkTenantHostAvailability } from '@erp/platform/publicApi';
import { buildWorkspaceSubdomainUrl, isIPAddress } from '@erp/platform/workspaceSubdomain';
import { useWorkspaceCreation } from '../erpRuntime';
import { ErpEmailGateNotice } from '../ErpEmailGateNotice';
import { GuestAccessPanel } from './GuestAccessPanel';

const hostRefusal = (host: string, reason?: string | undefined): string =>
  reason === 'taken'
    ? `${host} is already taken. Try another name.`
    : reason === 'reserved'
      ? `${host} is reserved. Try another name.`
      : reason === 'invalid'
        ? 'Use 3 to 63 letters, numbers and hyphens.'
        : reason || `${host} is unavailable`;

export function TenantOnboardingPage() {
  const toast = useToast();
  const account = usePadAccountId();
  const directory = useErpWorkspaces();
  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState('');
  const [industry, setIndustry] = useState('retail');
  const [place, setPlace] = useState<CountryChoice>(() => ({
    country: countryHere(),
    other: false,
    currency: '',
  }));
  const [ownerPin, setOwnerPin] = useState('');
  const pinError = ownerPin && !/^\d{4,8}$/.test(ownerPin) ? 'Use 4 to 8 digits.' : undefined;
  const incomplete = !storeName.trim() || !countryReady(place) || Boolean(pinError);
  const [phone, setPhone] = useState('');
  const [taxRate, setTaxRate] = useState('');
  const [hostStatus, setHostStatus] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  const hostCheck = useRef<AbortController | null>(null);
  useEffect(() => () => hostCheck.current?.abort(), []);
  const cleanHost = host.trim().toLowerCase();
  const invalidHost = Boolean(cleanHost) && !/^[a-z0-9-]+$/.test(cleanHost);
  const hostError = invalidHost
    ? 'Use letters, numbers and hyphens only.'
    : hostStatus && !hostStatus.available
      ? hostRefusal(hostStatus.checked, hostStatus.reason)
      : undefined;
  const [busy, setBusy] = useState(false);
  const [createdTenantId, setCreatedTenantId] = useState<string | null>(null);

  const handleCheckHost = async () => {
    if (!cleanHost || invalidHost || checking) return;
    const check = new AbortController();
    hostCheck.current = check;
    setHost(cleanHost);
    setHostStatus(null);
    setChecking(true);
    try {
      const res = await checkTenantHostAvailability(cleanHost, check.signal);
      if (!check.signal.aborted)
        setHostStatus({
          checked: cleanHost,
          available: Boolean(res.available),
          reason: res.reason,
        });
    } catch (err) {
      if (!check.signal.aborted)
        toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      if (!check.signal.aborted) {
        hostCheck.current = null;
        setChecking(false);
      }
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || checking || incomplete || !cleanHost || hostError) return;
    setBusy(true);
    try {
      const parsedTax = taxRate.trim() !== '' ? Number(taxRate) : undefined;
      const res = await provisionErpWorkspace({
        storeName: storeName.trim(),
        host: cleanHost,
        industry,
        ...countryRequest(place),
        ownerPosPin: ownerPin || undefined,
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
  const gate = erpEmailGate(directory.error);
  const selfServeBlocked = account.id ? !canCreate : !selfServe;

  return (
    <GuestAccessPanel
      icon={Building2Icon}
      label="Workspace setup"
      wide
      title={selfServeBlocked ? 'Access Linear ERP' : 'Launch your Linear ERP workspace'}
    >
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
      ) : account.id && !createdTenantId && gate ? (
        <div className="mt-6">
          <ErpEmailGateNotice gate={gate} onRetry={directory.reload} />
        </div>
      ) : account.id && !createdTenantId && directory.error ? (
        <Notice
          className="mt-6"
          badge="Unavailable"
          badgeTone="warning"
          title="Could not list your ERP workspaces"
          description={directory.error}
          actions={<Btn onClick={directory.reload}>Try again</Btn>}
        />
      ) : selfServeBlocked && !createdTenantId ? (
        <div className="mt-6 space-y-4">
          <Notice
            badge="Restricted"
            badgeTone="warning"
            title={
              directory.data?.ownedWorkspaceCount === directory.data?.maxOwnedWorkspaces &&
              directory.data?.maxOwnedWorkspaces
                ? 'You’ve reached your workspace limit'
                : 'Self-service workspace provisioning is currently disabled'
            }
            description="Ask a workspace owner for an invitation, open an existing workspace, or request a demo."
          />
          <div className="flex flex-wrap gap-2">
            <Link
              to={ERP_PATHS.workspaces}
              className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-4 py-2 text-sm font-semibold text-accent-ink"
            >
              Open workspaces <ArrowRightIcon className="size-4" />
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
          <div
            role="status"
            className="flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-sm text-good"
          >
            <CheckCircle2Icon className="size-4 shrink-0" />
            Workspace "{storeName}" is live!
          </div>
          {(() => {
            const baseDomain = directory.data?.baseDomain;
            // An install on one machine or a bare IP address has no address per workspace.
            const ownAddress = (path: string) =>
              baseDomain === undefined || !baseDomain.includes('.') || isIPAddress(baseDomain)
                ? null
                : buildWorkspaceSubdomainUrl(cleanHost, path, { baseDomain });
            const liveUrl = ownAddress('/erp');
            const posUrl = ownAddress(ERP_PATHS.posTerminal) ?? ERP_PATHS.posTerminal;
            return (
              <div className="space-y-1 rounded-[var(--radius)] border border-edge bg-panel2 px-4 py-3 text-xs text-ink2">
                {liveUrl && (
                  <p>
                    Subdomain:{' '}
                    <a href={liveUrl} className="font-mono text-accent underline">
                      {liveUrl}
                    </a>
                  </p>
                )}
                <p>
                  Shop POS terminal:{' '}
                  <a href={posUrl} className="font-mono text-accent underline">
                    {posUrl}
                  </a>
                </p>
              </div>
            );
          })()}
          <div className="flex flex-wrap gap-2">
            <Link
              to={
                createdTenantId !== 'ready'
                  ? `${ERP_PATHS.workspace}?tenant=${encodeURIComponent(createdTenantId)}`
                  : ERP_PATHS.workspace
              }
              className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-5 py-2.5 text-sm font-semibold text-accent-ink"
            >
              Enter workspace <ArrowRightIcon className="size-4" />
            </Link>
            {canCreate && (
              <Btn
                type="button"
                variant="quiet"
                onClick={() => {
                  setCreatedTenantId(null);
                  setStoreName('');
                  setHost('');
                  setHostStatus(null);
                }}
              >
                Create another workspace
              </Btn>
            )}
          </div>
        </div>
      ) : (
        <form onSubmit={(e) => void handleProvision(e)} className="mt-4 space-y-5" aria-busy={busy}>
          <fieldset disabled={busy} className="min-w-0 space-y-3">
            <legend className="mb-2 text-sm font-semibold text-ink">Workspace identity</legend>
            <Field label="Business / store name" required>
              <TextInput
                autoComplete="organization"
                value={storeName}
                onChange={(e) => setStoreName(e.target.value)}
                placeholder="e.g. Noor Retail Market"
                required
              />
            </Field>
            <div className="flex flex-col gap-2 sm:flex-row sm:items-start">
              <Field
                label="Workspace subdomain"
                required
                hint="Lowercase letters, digits, and hyphens."
                error={hostError}
                className="flex-1"
              >
                <TextInput
                  value={host}
                  onChange={(e) => {
                    hostCheck.current?.abort();
                    hostCheck.current = null;
                    setChecking(false);
                    setHost(e.target.value);
                    setHostStatus(null);
                  }}
                  placeholder="noor-market"
                  className="font-mono"
                  autoComplete="off"
                  autoCapitalize="off"
                  spellCheck={false}
                  required
                />
              </Field>
              <Btn
                type="button"
                variant="ghost"
                className="shrink-0 sm:mt-5"
                disabled={checking || !cleanHost || invalidHost}
                loading={checking}
                onClick={() => void handleCheckHost()}
              >
                {checking ? 'Checking…' : 'Check availability'}
              </Btn>
            </div>
            {hostStatus?.available && (
              <p role="status" className="flex items-center gap-1.5 text-sm text-good">
                <CheckCircle2Icon aria-hidden="true" className="size-4 shrink-0" />
                {hostStatus.checked} is available
              </p>
            )}
          </fieldset>
          <fieldset disabled={busy} className="min-w-0 space-y-3 border-t border-edge pt-3">
            <legend className="pe-2 text-sm font-semibold text-ink">Business settings</legend>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label="Industry">
                <select
                  className={INPUT_CLS}
                  value={industry}
                  onChange={(e) => setIndustry(e.target.value)}
                >
                  <option value="retail">Retail</option>
                  <option value="fnb">Café / Restaurant</option>
                  <option value="wholesale">Wholesale & B2B</option>
                  <option value="ecommerce">E-commerce / Online</option>
                  <option value="services">Services & Bookings</option>
                </select>
              </Field>
              <CountryFields value={place} onChange={setPlace} />
              <Field label="Sales tax (%)" hint="Optional override.">
                <TextInput
                  type="number"
                  min="0"
                  max="100"
                  step="0.5"
                  value={taxRate}
                  onChange={(e) => setTaxRate(e.target.value)}
                  placeholder="Auto"
                />
              </Field>
              <Field label="Phone">
                <TextInput
                  type="tel"
                  autoComplete="tel"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                />
              </Field>
              <Field
                label="Your till PIN"
                hint="Optional. 4 to 8 digits, to unlock the till yourself."
                error={pinError}
              >
                <TextInput
                  type="password"
                  inputMode="numeric"
                  autoComplete="new-password"
                  maxLength={8}
                  value={ownerPin}
                  onChange={(e) => setOwnerPin(e.target.value)}
                />
              </Field>
            </div>
          </fieldset>
          <div className="flex flex-wrap justify-end border-t border-edge pt-4">
            <Btn
              type="submit"
              variant="primary"
              className="w-full sm:w-auto"
              disabled={busy || checking || incomplete || !cleanHost || Boolean(hostError)}
              loading={busy}
            >
              {busy ? 'Creating workspace…' : 'Create workspace'}
            </Btn>
          </div>
        </form>
      )}
    </GuestAccessPanel>
  );
}
