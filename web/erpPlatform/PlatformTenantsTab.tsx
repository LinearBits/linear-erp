import { useMemo, useState, type FormEvent } from 'react';
import { ExternalLink, PauseCircle, PlayCircle, Plus, ShieldPlus, Trash2 } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  INPUT_CLS,
  Notice,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import {
  assignPlatformTenantAdmin,
  checkTenantHostAvailability,
  deletePlatformTenant,
  fetchPlatformTenantSummaries,
  provisionNewTenant,
  setPlatformTenantActive,
  type PlatformTenantSummary,
} from './api/platformApi';
import { invalidateErpResources, useErpResource } from './api/useErpResource';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';
import { StatTile } from './ui';

type StatusFilter = 'all' | 'active' | 'suspended';
type TypeFilter = 'all' | 'organization' | 'personal' | 'system';

const DATE_FMT = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

function formatDay(value?: string | null): string {
  if (!value) return '—';
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? '—' : DATE_FMT.format(d);
}

function isTenantActive(t: PlatformTenantSummary): boolean {
  if (typeof t.is_active === 'boolean') return t.is_active;
  return (t.status ?? 'active') === 'active';
}

export function PlatformTenantsTab() {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const [filter, setFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [typeFilter, setTypeFilter] = useState<TypeFilter>('all');
  const [selected, setSelected] = useState<PlatformTenantSummary | null>(null);
  const [adminEmail, setAdminEmail] = useState('');
  const [deleteConfirm, setDeleteConfirm] = useState('');
  const [busy, setBusy] = useState(false);
  const [provisionOpen, setProvisionOpen] = useState(false);
  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState('');
  const [industry, setIndustry] = useState('retail');
  const [country, setCountry] = useState('Egypt');
  const [currency, setCurrency] = useState('EGP');
  const [phone, setPhone] = useState('');
  const [hostCheck, setHostCheck] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checkingHost, setCheckingHost] = useState(false);

  const handleCheckHost = async () => {
    const clean = host
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9-]/g, '');
    if (!clean) return;
    setHost(clean);
    setCheckingHost(true);
    try {
      const res = await checkTenantHostAvailability(clean);
      setHostCheck({ checked: clean, available: Boolean(res.available), reason: res.reason });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      setCheckingHost(false);
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (!storeName.trim() || !host.trim()) return;
    setBusy(true);
    try {
      await provisionNewTenant({
        store_name: storeName.trim(),
        host: host.trim().toLowerCase(),
        industry,
        country: country.trim() || undefined,
        currency: currency.trim().toUpperCase() || undefined,
        phone: phone.trim() || undefined,
      });
      toast.push(`Provisioned workspace "${storeName.trim()}".`, 'success');
      setProvisionOpen(false);
      setStoreName('');
      setHost('');
      setPhone('');
      setHostCheck(null);
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Tenant provisioning failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const tenants = useErpResource('platform:tenants', fetchPlatformTenantSummaries, {
    unscoped: true,
  });

  const stats = useMemo(() => {
    const list = tenants.data ?? [];
    const active = list.filter(isTenantActive).length;
    return {
      total: list.length,
      active,
      suspended: list.length - active,
      users: list.reduce((sum, t) => sum + (t.user_count ?? 0), 0),
      companies: list.reduce((sum, t) => sum + (t.company_count ?? 0), 0),
    };
  }, [tenants.data]);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return (tenants.data ?? []).filter((t) => {
      const active = isTenantActive(t);
      if (statusFilter === 'active' && !active) return false;
      if (statusFilter === 'suspended' && active) return false;
      const tenantType = (t.tenant_type ?? 'organization').toLowerCase();
      if (typeFilter !== 'all' && tenantType !== typeFilter) return false;
      if (!q) return true;
      return [
        t.name,
        t.slug,
        t.host,
        t.code,
        t.tenant_type,
        t.id,
        t.owner_email,
        t.owner_name,
        t.industry,
        t.subscription_plan,
      ].some((v) =>
        String(v ?? '')
          .toLowerCase()
          .includes(q),
      );
    });
  }, [tenants.data, filter, statusFilter, typeFilter]);

  const handleToggleActive = async (tenant: PlatformTenantSummary) => {
    const nextActive = !isTenantActive(tenant);
    setBusy(true);
    try {
      await setPlatformTenantActive(tenant.id, nextActive);
      toast.push(nextActive ? `${tenant.name} reactivated` : `${tenant.name} suspended`, 'success');
      invalidateErpResources('platform:tenants');
      setSelected((prev) =>
        prev && prev.id === tenant.id
          ? { ...prev, is_active: nextActive, status: nextActive ? 'active' : 'suspended' }
          : prev,
      );
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Status update failed', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleAssignAdmin = async (e: FormEvent) => {
    e.preventDefault();
    if (!selected || !adminEmail.trim()) return;
    setBusy(true);
    try {
      await assignPlatformTenantAdmin(selected.id, adminEmail.trim());
      toast.push(`Assigned tenant admin to ${adminEmail.trim()}`, 'success');
      setAdminEmail('');
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not assign tenant admin', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (e: FormEvent) => {
    e.preventDefault();
    if (!selected || deleteConfirm.trim() !== selected.name.trim()) return;
    setBusy(true);
    try {
      await deletePlatformTenant(selected.id, deleteConfirm.trim());
      toast.push(`Workspace "${selected.name}" archived`, 'success');
      setDeleteConfirm('');
      setSelected(null);
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not delete tenant', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatTile label="Total Workspaces" value={String(stats.total)} />
        <StatTile label="Active" value={String(stats.active)} tone="good" />
        <StatTile
          label="Suspended"
          value={String(stats.suspended)}
          tone={stats.suspended ? 'warn' : 'neutral'}
        />
        <StatTile label="Users / Companies" value={`${stats.users} / ${stats.companies}`} />
      </div>

      <ErpPanel
        title="Tenants Directory"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments
              value={statusFilter}
              onChange={setStatusFilter}
              options={[
                { value: 'all', label: 'All' },
                { value: 'active', label: 'Active' },
                { value: 'suspended', label: 'Suspended' },
              ]}
              label="Filter tenant status"
            />
            <Segments
              value={typeFilter}
              onChange={setTypeFilter}
              options={[
                { value: 'all', label: 'All types' },
                { value: 'organization', label: 'Org' },
                { value: 'personal', label: 'Personal' },
                { value: 'system', label: 'System' },
              ]}
              label="Filter tenant type"
            />
            <TextInput
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Search name, host, owner…"
              className="h-8 w-56"
            />
            <Btn
              size="xs"
              variant="primary"
              icon={<Plus className="size-3.5" />}
              {...manageControl(canManage)}
              onClick={() => {
                setHostCheck(null);
                setProvisionOpen(true);
              }}
            >
              Provision tenant
            </Btn>
          </div>
        }
      >
        {tenants.error && (
          <Notice
            className="m-3"
            badge="Error"
            badgeTone="warning"
            title="Could not load tenants"
            description={tenants.error}
          />
        )}
        {tenants.loading && !tenants.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState title="No tenants match this filter" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-edge bg-panel2 text-xs text-ink3 uppercase">
                <tr>
                  <th className="px-3 py-2">Workspace</th>
                  <th className="px-3 py-2">Owner</th>
                  <th className="px-3 py-2">Status</th>
                  <th className="px-3 py-2">Plan</th>
                  <th className="px-3 py-2 text-right">Companies</th>
                  <th className="px-3 py-2 text-right">Users</th>
                  <th className="px-3 py-2 text-right">Modules</th>
                  <th className="px-3 py-2">Created</th>
                  <th className="px-3 py-2 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {filtered.map((tenant) => {
                  const active = isTenantActive(tenant);
                  return (
                    <tr
                      key={tenant.id}
                      onClick={() => {
                        setSelected(tenant);
                        setDeleteConfirm('');
                        setAdminEmail('');
                      }}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-2">
                        <div className="flex items-center gap-1.5 font-medium text-ink">
                          <span>{tenant.name}</span>
                          {tenant.tenant_type ? (
                            <Chip
                              tone={
                                tenant.tenant_type === 'personal'
                                  ? 'accent'
                                  : tenant.tenant_type === 'system'
                                    ? 'muted'
                                    : 'good'
                              }
                            >
                              {tenant.tenant_type}
                            </Chip>
                          ) : null}
                        </div>
                        <div className="font-mono text-xs text-ink3">
                          {tenant.host || tenant.slug || tenant.code || tenant.id}
                        </div>
                      </td>
                      <td className="px-3 py-2 text-xs text-ink2">
                        <div>{tenant.owner_name || '—'}</div>
                        <div className="text-ink3">{tenant.owner_email || ''}</div>
                      </td>
                      <td className="px-3 py-2">
                        <Chip tone={active ? 'good' : 'warn'}>
                          {active ? 'Active' : 'Suspended'}
                        </Chip>
                      </td>
                      <td className="px-3 py-2 text-ink2">{tenant.subscription_plan || '—'}</td>
                      <td className="px-3 py-2 text-right tabular-nums text-ink2">
                        {tenant.company_count ?? '—'}
                      </td>
                      <td className="px-3 py-2 text-right tabular-nums text-ink2">
                        {tenant.user_count ?? '—'}
                      </td>
                      <td className="px-3 py-2 text-right tabular-nums text-ink2">
                        {tenant.module_count ?? '—'}
                      </td>
                      <td className="px-3 py-2 text-xs text-ink3">
                        {formatDay(tenant.created_at)}
                      </td>
                      <td className="px-3 py-2 text-right" onClick={(e) => e.stopPropagation()}>
                        <a
                          href={`/erp?tenant=${encodeURIComponent(tenant.id)}`}
                          onClick={(e) => {
                            if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                            e.preventDefault();
                            navigateToAppUrl(`/erp?tenant=${encodeURIComponent(tenant.id)}`);
                          }}
                          className={cn(
                            chromeText.xs,
                            focusRing,
                            'inline-flex items-center gap-1 rounded px-2 py-1 font-medium text-accent hover:bg-panel2',
                          )}
                        >
                          Open <ExternalLink className="size-3" />
                        </a>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>

      <Sheet
        open={selected !== null}
        onClose={() => setSelected(null)}
        title={selected?.name ?? 'Tenant details'}
        subtitle={
          selected ? `${selected.host || selected.id} · ${selected.industry || 'General'}` : ''
        }
      >
        {selected && (
          <div className="space-y-5">
            <div className="grid grid-cols-2 gap-3 rounded-[var(--radius)] border border-edge bg-panel2/50 p-3 text-xs">
              <div>
                <div className="text-ink3">Status</div>
                <div className="mt-1">
                  <Chip tone={isTenantActive(selected) ? 'good' : 'warn'}>
                    {isTenantActive(selected) ? 'Active' : 'Suspended'}
                  </Chip>
                </div>
              </div>
              <div>
                <div className="text-ink3">Plan</div>
                <div className="mt-1 font-medium text-ink">
                  {selected.subscription_plan || 'Standard'}
                </div>
              </div>
              <div>
                <div className="text-ink3">Owner</div>
                <div className="mt-1 font-medium text-ink">
                  {selected.owner_email || selected.owner_name || '—'}
                </div>
              </div>
              <div>
                <div className="text-ink3">Last sign-in</div>
                <div className="mt-1 text-ink">{formatDay(selected.last_login_at)}</div>
              </div>
              <div>
                <div className="text-ink3">Countries / Currencies</div>
                <div className="mt-1 text-ink">
                  {[...(selected.countries ?? []), ...(selected.currencies ?? [])].join(', ') ||
                    '—'}
                </div>
              </div>
              <div>
                <div className="text-ink3">Scale</div>
                <div className="mt-1 text-ink">
                  {selected.company_count ?? 0} companies · {selected.user_count ?? 0} users ·{' '}
                  {selected.module_count ?? 0} modules
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <a
                href={`/erp?tenant=${encodeURIComponent(selected.id)}`}
                onClick={(e) => {
                  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                  e.preventDefault();
                  navigateToAppUrl(`/erp?tenant=${encodeURIComponent(selected.id)}`);
                }}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'inline-flex items-center gap-1.5 rounded-[var(--radius)] bg-accent px-3 py-1.5 font-medium text-white',
                )}
              >
                <ExternalLink className="size-3.5" /> Open workspace
              </a>
              <Btn
                size="sm"
                variant={isTenantActive(selected) ? 'ghost' : 'primary'}
                {...manageControl(canManage, busy)}
                icon={
                  isTenantActive(selected) ? (
                    <PauseCircle className="size-3.5" />
                  ) : (
                    <PlayCircle className="size-3.5" />
                  )
                }
                onClick={() => void handleToggleActive(selected)}
              >
                {isTenantActive(selected) ? 'Suspend tenant' : 'Reactivate tenant'}
              </Btn>
            </div>

            <form
              onSubmit={(e) => void handleAssignAdmin(e)}
              className="space-y-2 rounded-[var(--radius)] border border-edge p-3"
            >
              <div className="text-xs font-semibold text-ink uppercase">Grant Tenant Admin</div>
              <div className="flex gap-2">
                <TextInput
                  type="email"
                  value={adminEmail}
                  onChange={(e) => setAdminEmail(e.target.value)}
                  placeholder="member@company.com"
                  className="flex-1"
                  disabled={!canManage}
                  required
                />
                <Btn
                  type="submit"
                  size="sm"
                  variant="primary"
                  {...manageControl(canManage, busy)}
                  icon={<ShieldPlus className="size-3.5" />}
                >
                  Grant
                </Btn>
              </div>
            </form>

            <form
              onSubmit={(e) => void handleDelete(e)}
              className="space-y-2 rounded-[var(--radius)] border border-bad/30 bg-bad/5 p-3"
            >
              <div className="text-xs font-semibold text-bad uppercase">Archive Tenant</div>
              <p className="text-xs text-ink2">
                Type <span className="font-mono font-semibold">{selected.name}</span> to soft-delete
                this workspace and revoke member access.
              </p>
              <Field label="Confirmation name" dense>
                <TextInput
                  value={deleteConfirm}
                  onChange={(e) => setDeleteConfirm(e.target.value)}
                  placeholder={selected.name}
                  disabled={!canManage || !isOwner}
                />
              </Field>
              <Btn
                type="submit"
                size="sm"
                variant="ghost"
                {...(canManage
                  ? ownerControl(isOwner, busy || deleteConfirm.trim() !== selected.name.trim())
                  : manageControl(canManage))}
                icon={<Trash2 className="size-3.5 text-bad" />}
              >
                Confirm archive
              </Btn>
            </form>
          </div>
        )}
      </Sheet>

      <Sheet
        open={provisionOpen}
        onClose={() => setProvisionOpen(false)}
        title="Provision new tenant workspace"
        subtitle="Creates a tenant, initial company, chart of accounts, and default tax/industry setup."
      >
        <form onSubmit={(e) => void handleProvision(e)} className="flex flex-col gap-3">
          <Field label="Store / workspace name">
            <TextInput
              value={storeName}
              onChange={(e) => setStoreName(e.target.value)}
              placeholder="e.g. Spice House Market"
              required
            />
          </Field>
          <Field label="Subdomain host" hint="Lowercase letters, numbers, and hyphens.">
            <div className="flex gap-2">
              <TextInput
                value={host}
                onChange={(e) => {
                  setHost(e.target.value);
                  setHostCheck(null);
                }}
                placeholder="spicehouse"
                className="flex-1 font-mono"
                required
              />
              <Btn
                type="button"
                size="sm"
                variant="quiet"
                disabled={checkingHost || !host.trim()}
                onClick={() => void handleCheckHost()}
              >
                {checkingHost ? 'Checking…' : 'Check host'}
              </Btn>
            </div>
            {hostCheck && (
              <div className="mt-1.5">
                <Chip tone={hostCheck.available ? 'good' : 'bad'}>
                  {hostCheck.available
                    ? `${hostCheck.checked} is available`
                    : hostCheck.reason || `${hostCheck.checked} is taken`}
                </Chip>
              </div>
            )}
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Industry">
              <select
                className={INPUT_CLS}
                value={industry}
                onChange={(e) => setIndustry(e.target.value)}
              >
                <option value="retail">Retail</option>
                <option value="restaurant">Restaurant / Cafe</option>
                <option value="clothing">Clothing / Apparel</option>
                <option value="wholesale">B2B Wholesale</option>
                <option value="services">Professional Services</option>
              </select>
            </Field>
            <Field label="Currency">
              <TextInput
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
                placeholder="EGP / USD"
              />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Country">
              <TextInput value={country} onChange={(e) => setCountry(e.target.value)} />
            </Field>
            <Field label="Phone">
              <TextInput value={phone} onChange={(e) => setPhone(e.target.value)} />
            </Field>
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Btn
              type="button"
              variant="ghost"
              onClick={() => setProvisionOpen(false)}
              disabled={busy}
            >
              Cancel
            </Btn>
            <Btn
              type="submit"
              variant="primary"
              disabled={busy || !storeName.trim() || !host.trim()}
            >
              {busy ? 'Provisioning…' : 'Provision workspace'}
            </Btn>
          </div>
        </form>
      </Sheet>
    </div>
  );
}
