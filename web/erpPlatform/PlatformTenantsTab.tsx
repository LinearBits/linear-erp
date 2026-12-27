import { useEffect, useMemo, useState, type FormEvent, type MouseEvent } from 'react';
import {
  ExternalLinkIcon,
  PauseCircleIcon,
  PlayCircleIcon,
  PlusIcon,
  ShieldPlusIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Btn,
  Button,
  Chip,
  chromeText,
  cn,
  ConfirmDialog,
  focusRing,
  Sheet,
  TextConfirmDialog,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { humanize } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import {
  assignPlatformTenantAdmin,
  deletePlatformTenant,
  fetchPlatformTenantSummaries,
  setPlatformTenantActive,
  type PlatformTenantSummary,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { usePlatformRead } from './usePlatformRead';
import { PlatformResults } from './PlatformResults';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { DirectoryTrigger, ErpPanel, Segments, StatTile } from './ui';
import { PlatformDeletedWorkspaces } from './PlatformDeletedWorkspaces';
import { ProvisionTenantSheet } from './ProvisionTenantSheet';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';
import type { TenantFilter } from './PlatformTenantFilter';

type StatusFilter = 'all' | 'active' | 'suspended';
type TypeFilter = 'all' | 'organization' | 'personal' | 'system';

function isTenantActive(t: PlatformTenantSummary): boolean {
  if (typeof t.is_active === 'boolean') return t.is_active;
  return (t.status ?? 'active') === 'active';
}

const GRANT_DISCARD_BODY = 'The new tenant admin has not been granted.';

const workspaceUrl = (tenant: PlatformTenantSummary) =>
  `/erp?tenant=${encodeURIComponent(tenant.id)}`;

const plainClick = (e: MouseEvent) => !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey);

const tenantColumns = (
  open: (tenant: PlatformTenantSummary) => void,
): readonly DataTableColumn<PlatformTenantSummary>[] => [
  {
    key: 'workspace',
    header: 'Workspace',
    wrap: true,
    render: (tenant) => (
      <>
        <div className="flex items-center gap-1.5 font-medium text-ink">
          <DirectoryTrigger label={`Inspect ${tenant.name}`} onOpen={() => open(tenant)}>
            {tenant.name}
          </DirectoryTrigger>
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
              {humanize(tenant.tenant_type)}
            </Chip>
          ) : null}
        </div>
        <div className="font-mono text-[12px] text-ink3">
          {tenant.host || tenant.slug || tenant.code || tenant.id}
        </div>
      </>
    ),
  },
  {
    key: 'owner',
    header: 'Owner',
    wrap: true,
    render: (tenant) => (
      <>
        <div>{tenant.owner_name || '—'}</div>
        <div className="text-ink3">{tenant.owner_email || ''}</div>
      </>
    ),
  },
  {
    key: 'status',
    header: 'Status',
    render: (tenant) => (
      <Chip tone={isTenantActive(tenant) ? 'good' : 'warn'}>
        {isTenantActive(tenant) ? 'Active' : 'Suspended'}
      </Chip>
    ),
  },
  { key: 'plan', header: 'Plan', render: (tenant) => tenant.subscription_plan || '—' },
  {
    key: 'companies',
    header: 'Companies',
    align: 'right',
    render: (tenant) => tenant.company_count ?? '—',
  },
  { key: 'users', header: 'Users', align: 'right', render: (tenant) => tenant.user_count ?? '—' },
  {
    key: 'modules',
    header: 'Modules',
    align: 'right',
    render: (tenant) => tenant.module_count ?? '—',
  },
  { key: 'created', header: 'Created', render: (tenant) => formatDate(tenant.created_at) || '—' },
  {
    key: 'actions',
    header: 'Actions',
    headerHidden: true,
    align: 'right',
    render: (tenant) => (
      <a
        href={workspaceUrl(tenant)}
        aria-label={`Open ${tenant.name}`}
        onClick={(e) => {
          if (!plainClick(e)) return;
          e.preventDefault();
          navigateToAppUrl(workspaceUrl(tenant));
        }}
        className={cn(
          chromeText.xs,
          focusRing,
          'inline-flex items-center gap-1 rounded px-2 py-1 font-medium text-accent hover:bg-panel2',
        )}
      >
        Open <ExternalLinkIcon aria-hidden="true" className="size-3" />
      </a>
    ),
  },
];

export function PlatformTenantsTab({
  onInspect,
  onDraftGuard,
}: {
  onInspect?: (tenant: TenantFilter, tab: 'users' | 'logs' | 'plugins') => void;
  onDraftGuard?: RegisterPlatformDraft | undefined;
} = {}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const [filter, setFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [typeFilter, setTypeFilter] = useState<TypeFilter>('all');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [adminEmail, setAdminEmail] = useState('');
  const openTenant = (tenant: PlatformTenantSummary) => {
    setSelectedId(tenant.id);
    setArchivingId(null);
    setSuspendingId(null);
    setAdminEmail('');
  };
  const [archivingId, setArchivingId] = useState<string | null>(null);
  const [suspendingId, setSuspendingId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [provisionOpen, setProvisionOpen] = useState(false);

  const tenants = usePlatformRead('platform:tenants', fetchPlatformTenantSummaries);
  const selected = tenants.data?.find((row) => row.id === selectedId) ?? null;
  const granting = selected !== null && adminEmail.trim() !== '';
  const { guard, prompt } = usePlatformDraft(granting, onDraftGuard, GRANT_DISCARD_BODY);
  useEffect(() => {
    if (selectedId && !selected && !tenants.loading) setSelectedId(null);
  }, [selectedId, selected, tenants.loading]);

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

  const hasFilters = !!filter.trim() || statusFilter !== 'all' || typeFilter !== 'all';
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
    if (!canManage || busy || tenants.loading) return;
    const nextActive = !isTenantActive(tenant);
    setBusy(true);
    try {
      await setPlatformTenantActive(tenant.id, nextActive);
      toast.push(nextActive ? `${tenant.name} reactivated` : `${tenant.name} suspended`, 'success');
      setSuspendingId(null);
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Status update failed', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleAssignAdmin = async (e: FormEvent) => {
    e.preventDefault();
    if (!canManage || busy || tenants.loading || !selected || !adminEmail.trim()) return;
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

  const handleDelete = async () => {
    if (!canManage || !isOwner || busy || tenants.loading || !selected) return;
    setBusy(true);
    try {
      await deletePlatformTenant(selected.id, selected.name.trim());
      toast.push(`Workspace "${selected.name}" deleted`, 'success');
      setArchivingId(null);
      setSelectedId(null);
      invalidateErpResources('platform:tenants');
      invalidateErpResources('platform:deleted-workspaces');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not delete tenant', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4">
      {tenants.data && (
        <dl
          aria-label="Tenants summary"
          className="erp-platform-figures"
          aria-busy={tenants.loading}
        >
          <StatTile label="Total workspaces" value={String(stats.total)} />
          <StatTile label="Active" value={String(stats.active)} tone="good" />
          <StatTile
            label="Suspended"
            value={String(stats.suspended)}
            tone={stats.suspended ? 'warn' : 'neutral'}
          />
          <StatTile label="Users / companies" value={`${stats.users} / ${stats.companies}`} />
        </dl>
      )}

      <ErpPanel
        title="Tenants"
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
              aria-label="Search tenants"
              type="search"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Search name, host, owner…"
              className="h-8 w-56"
            />
            <Btn
              size="xs"
              variant="primary"
              icon={<PlusIcon className="size-3.5" />}
              {...manageControl(canManage)}
              onClick={() => setProvisionOpen(true)}
            >
              Provision tenant
            </Btn>
          </div>
        }
      >
        <PlatformResults
          key={JSON.stringify([filter, statusFilter, typeFilter])}
          rows={filtered}
          read={tenants}
          label="tenants"
          empty={hasFilters ? 'No tenants match this filter' : 'No tenants to display'}
          onClear={
            hasFilters
              ? () => {
                  setFilter('');
                  setStatusFilter('all');
                  setTypeFilter('all');
                }
              : undefined
          }
        >
          {(visible) => (
            <div className="erp-directory erp-directory--tenants">
              <DataTable
                label="Tenants"
                columns={tenantColumns(openTenant)}
                rows={visible}
                rowKey={(tenant) => tenant.id}
                empty={{ title: 'No tenants to display' }}
                onRowActivate={openTenant}
              />
            </div>
          )}
        </PlatformResults>
      </ErpPanel>

      <PlatformDeletedWorkspaces />

      <Sheet
        open={selected !== null}
        onClose={() => setSelectedId(null)}
        dirty={granting}
        discardBody={GRANT_DISCARD_BODY}
        busy={busy}
        title={selected?.name ?? 'Tenant details'}
        subtitle={
          selected ? `${selected.host || selected.id} · ${selected.industry || 'General'}` : ''
        }
      >
        {selected && (
          <div className="erp-platform-details space-y-5">
            {onInspect && (
              <div className="flex flex-wrap gap-2">
                {(['users', 'plugins', 'logs'] as const).map((tab) => (
                  <Btn
                    key={tab}
                    size="sm"
                    variant="quiet"
                    onClick={() => onInspect({ id: selected.id, name: selected.name }, tab)}
                  >
                    {tab === 'users' ? 'View users' : tab === 'logs' ? 'View logs' : 'View modules'}
                  </Btn>
                ))}
              </div>
            )}
            <div className="grid grid-cols-2 gap-3 rounded-[var(--radius)] border border-edge bg-panel2/50 p-3 text-xs">
              <div>
                <div className="text-ink3">Tenant ID</div>
                <div className="mt-1 font-mono text-ink">{selected.id}</div>
              </div>
              <div>
                <div className="text-ink3">Created</div>
                <div className="mt-1 text-ink">{formatDate(selected.created_at) || '—'}</div>
              </div>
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
                <div className="mt-1 font-medium text-ink">{selected.subscription_plan || '—'}</div>
              </div>
              <div>
                <div className="text-ink3">Owner</div>
                <div className="mt-1 font-medium text-ink">
                  {selected.owner_email || selected.owner_name || '—'}
                </div>
              </div>
              <div>
                <div className="text-ink3">Last sign-in</div>
                <div className="mt-1 text-ink">{formatDate(selected.last_login_at) || '—'}</div>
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
                  {selected.company_count ?? '—'} companies · {selected.user_count ?? '—'} users ·{' '}
                  {selected.module_count ?? '—'} modules
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Button
                asChild
                variant="primary"
                size="sm"
                className="shared-btn shared-btn--primary shared-btn--sm"
              >
                <a
                  href={workspaceUrl(selected)}
                  onClick={(e) => {
                    if (!plainClick(e)) return;
                    e.preventDefault();
                    guard(() => navigateToAppUrl(workspaceUrl(selected)));
                  }}
                >
                  <span className="shared-btn__icon">
                    <ExternalLinkIcon aria-hidden="true" className="size-3.5" />
                  </span>
                  Open workspace
                </a>
              </Button>
              <Btn
                size="sm"
                variant={isTenantActive(selected) ? 'ghost' : 'primary'}
                {...manageControl(canManage, busy || tenants.loading)}
                icon={
                  isTenantActive(selected) ? (
                    <PauseCircleIcon className="size-3.5" />
                  ) : (
                    <PlayCircleIcon className="size-3.5" />
                  )
                }
                onClick={() => {
                  if (isTenantActive(selected)) setSuspendingId(selected.id);
                  else void handleToggleActive(selected);
                }}
              >
                {isTenantActive(selected) ? 'Suspend tenant' : 'Reactivate tenant'}
              </Btn>
            </div>

            <form
              onSubmit={(e) => void handleAssignAdmin(e)}
              className="space-y-2 rounded-[var(--radius)] border border-edge p-3"
            >
              <div className="text-sm font-medium text-ink">Grant tenant admin</div>
              <div className="flex gap-2">
                <TextInput
                  aria-label="Tenant admin email"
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
                  {...manageControl(canManage, busy || tenants.loading)}
                  icon={<ShieldPlusIcon className="size-3.5" />}
                >
                  Grant
                </Btn>
              </div>
            </form>

            <div className="space-y-2 rounded-[var(--radius)] border border-bad/30 bg-bad/5 p-3">
              <div className="text-sm font-medium text-bad">Archive tenant</div>
              <p className="text-xs text-ink2">
                Every member loses access at once. The workspace moves to the deleted workspaces,
                where it can be restored for a while.
              </p>
              <Btn
                size="sm"
                variant="ghost"
                {...(canManage
                  ? ownerControl(isOwner, busy || tenants.loading)
                  : manageControl(canManage))}
                icon={<Trash2Icon className="size-3.5 text-bad" />}
                onClick={() => setArchivingId(selected.id)}
              >
                Archive tenant
              </Btn>
            </div>
            <ConfirmDialog
              open={suspendingId === selected.id}
              onClose={() => setSuspendingId(null)}
              onConfirm={() => void handleToggleActive(selected)}
              title={`Suspend ${selected.name.trim() || 'this workspace'}?`}
              body="Every member loses access at once, until you reactivate it. Nothing is deleted."
              confirmLabel="Suspend tenant"
              busy={busy}
            />
            <TextConfirmDialog
              key={selected.id}
              open={archivingId === selected.id}
              onClose={() => setArchivingId(null)}
              onConfirm={() => void handleDelete()}
              title={`Archive ${selected.name.trim() || 'this workspace'}?`}
              description="Every member loses access to this workspace at once."
              confirmString={selected.name}
              confirmLabel="Archive tenant"
              loading={busy}
            />
          </div>
        )}
      </Sheet>

      <ProvisionTenantSheet
        open={provisionOpen}
        onClose={() => setProvisionOpen(false)}
        onDraftGuard={onDraftGuard}
      />
      {prompt}
    </div>
  );
}
