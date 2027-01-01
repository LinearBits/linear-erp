import { useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  ExternalLinkIcon,
  KeyRoundIcon,
  ShieldCheckIcon,
  ShieldPlusIcon,
  Trash2Icon,
  UserCheckIcon,
  UserXIcon,
  UsersIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  ConfirmDialog,
  focusRing,
  Notice,
  Select,
  Sheet,
  TextConfirmDialog,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { humanize } from '@erp/kit/entity';
import { formatDate, formatDateTime } from '@erp/kit/format';
import { getAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import {
  assignPlatformTenantAdmin,
  deletePlatformUser,
  fetchPlatformTenantSummaries,
  fetchPlatformUsers,
  resetPlatformUserMfa,
  updatePlatformUser,
  type PlatformUserRow,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { usePlatformRead } from './usePlatformRead';
import { PlatformReadNotice, PlatformResults } from './PlatformResults';
import {
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { DirectoryTrigger, ErpPanel, Segments, StatTile } from './ui';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';

const personName = (user: PlatformUserRow) => user.full_name || user.email || 'this user';
const userKey = (user: PlatformUserRow) => JSON.stringify([user.id, user.tenant_id ?? null]);

const roleName = (user: PlatformUserRow) => humanize(user.role_type || user.role || 'member');

const userColumns = (
  open: (user: PlatformUserRow) => void,
): readonly DataTableColumn<PlatformUserRow>[] => [
  {
    key: 'user',
    header: 'User',
    wrap: true,
    render: (user) => (
      <>
        <DirectoryTrigger
          label={`Inspect ${user.full_name || user.email || user.id}`}
          onOpen={() => open(user)}
        >
          {user.full_name || user.email || user.id}
        </DirectoryTrigger>
        <div className="text-[12px] text-ink3">
          {user.full_name && user.email ? user.email : user.id}
        </div>
      </>
    ),
  },
  {
    key: 'role',
    header: 'Role',
    render: (user) => (
      <Chip tone={(user.role_type ?? user.role) === 'platform_admin' ? 'accent' : 'default'}>
        {roleName(user)}
      </Chip>
    ),
  },
  {
    key: 'tenant',
    header: 'Tenant',
    wrap: true,
    render: (user) => user.tenant_name || user.tenant_id || 'Platform',
  },
  {
    key: 'status',
    header: 'Status',
    render: (user) => (
      <Chip tone={user.is_active === false ? 'bad' : 'good'}>
        {user.is_active === false ? 'Inactive' : 'Active'}
      </Chip>
    ),
  },
  { key: 'mfa', header: 'MFA', render: (user) => (user.mfa_enabled ? 'Enabled' : 'Off') },
  {
    key: 'last_login',
    header: 'Last login',
    render: (user) => formatDate(user.last_login_at) || '—',
  },
];

type RoleFilter = 'all' | 'platform_admin' | 'tenant_admin' | 'inactive';

/**
 * Platform authority is one grant on the LinearBits account (`erp-platform` in
 * Access), not an ERP role, so this tab points there instead of assigning one.
 */
function PlatformAdminGrantNotice({
  isOwner,
  onOpenAccessGrants,
}: {
  readonly isOwner: boolean;
  readonly onOpenAccessGrants?: (() => void) | undefined;
}) {
  const href = getAdminUrl('access');
  return (
    <Notice
      badge="Access"
      badgeTone="default"
      title="Platform admins are granted in Access"
      description="LinearBits platform admins run ERP Platform Ops through the ERP Platform Ops grant (view or manage) on their LinearBits account. Grant or revoke it in the Access permissions module; ERP has no separate super-admin role to assign here."
      actions={
        isOwner ? (
          <a
            href={href}
            onClick={(e) => {
              if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
              e.preventDefault();
              if (onOpenAccessGrants) onOpenAccessGrants();
              else navigateToAppUrl(href);
            }}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex items-center gap-1.5 rounded-[var(--radius)] border border-edge px-3 py-1.5 font-medium text-ink hover:bg-panel2',
            )}
          >
            <ShieldCheckIcon aria-hidden="true" className="size-3.5" />
            Open Access permissions
          </a>
        ) : undefined
      }
    />
  );
}

const GRANT_DISCARD_BODY = 'The tenant you entered has not been granted.';

export function PlatformUsersTab({
  initialQuery = '',
  tenantId,
  onDraftGuard,
  onInspectPadAccount,
  onOpenAccessGrants,
}: {
  readonly initialQuery?: string | undefined;
  readonly tenantId?: string | undefined;
  readonly onDraftGuard?: RegisterPlatformDraft | undefined;
  /** Leaves this page, so the host asks about a draft itself. */
  readonly onInspectPadAccount?: ((identifier: string) => void) | undefined;
  readonly onOpenAccessGrants?: (() => void) | undefined;
} = {}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const [query, setQuery] = useState(initialQuery);
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');

  useEffect(() => {
    if (initialQuery) setQuery(initialQuery);
  }, [initialQuery]);
  const [grantTenantId, setGrantTenantId] = useState('');
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const [question, setQuestion] = useState<'deactivate' | 'mfa' | 'delete' | null>(null);
  const [busy, setBusy] = useState(false);

  const users = usePlatformRead('platform:users', fetchPlatformUsers);
  const rows = useMemo(
    () => (users.data ?? []).filter((user) => !tenantId || user.tenant_id === tenantId),
    [users.data, tenantId],
  );

  const selected = rows.find((row) => userKey(row) === selectedKey) ?? null;
  const selectedIsPlatformOperator = Boolean(
    selected &&
      (!selected.tenant_id ||
        String(selected.role_type ?? selected.role ?? '').toLowerCase() === 'platform_admin'),
  );
  const canMutateSelectedUser = canManage && (!selectedIsPlatformOperator || isOwner);
  const userActionControl = (extraDisabled?: boolean) =>
    !canManage
      ? manageControl(canManage, extraDisabled)
      : selectedIsPlatformOperator
        ? ownerControl(isOwner, extraDisabled)
        : manageControl(canManage, extraDisabled);
  const tenants = usePlatformRead(
    selected?.email ? 'platform:tenants' : null,
    fetchPlatformTenantSummaries,
  );
  const tenantOptions = [
    { value: '', label: tenants.data || !tenants.loading ? 'Choose a tenant' : 'Loading tenants…' },
    ...(tenants.data ?? []).map(({ id, name, host }) => ({
      value: id,
      label: host ? `${name} (${host})` : name,
    })),
  ];
  const openUser = (user: PlatformUserRow) => {
    setSelectedKey(userKey(user));
    setGrantTenantId(user.tenant_id ?? '');
  };
  const target = tenants.data?.find((tenant) => tenant.id === grantTenantId);
  const granting =
    selected !== null && grantTenantId !== '' && grantTenantId !== (selected.tenant_id ?? '');
  const { prompt } = usePlatformDraft(granting, onDraftGuard, GRANT_DISCARD_BODY);
  useEffect(() => {
    if (selectedKey && !selected && !users.loading) {
      setSelectedKey(null);
      setQuestion(null);
    }
  }, [selectedKey, selected, users.loading]);

  const stats = useMemo(() => {
    const admins = rows.filter((u) => (u.role_type ?? u.role) === 'platform_admin').length;
    const active = rows.filter((u) => u.is_active !== false).length;
    const mfa = rows.filter((u) => u.mfa_enabled === true).length;
    return { total: rows.length, admins, active, mfa };
  }, [rows]);

  const hasFilters = !!query.trim() || roleFilter !== 'all';
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return rows.filter((u) => {
      const role = String(u.role_type ?? u.role ?? '').toLowerCase();
      if (roleFilter === 'platform_admin' && role !== 'platform_admin') return false;
      if (roleFilter === 'tenant_admin' && role !== 'tenant_admin') return false;
      if (roleFilter === 'inactive' && u.is_active !== false) return false;
      if (!q) return true;
      return [u.full_name, u.email, u.id, u.tenant_name, u.tenant_id, role].some((v) =>
        String(v ?? '')
          .toLowerCase()
          .includes(q),
      );
    });
  }, [rows, query, roleFilter]);

  const handleResetMfa = async (u: PlatformUserRow) => {
    if (!canMutateSelectedUser || busy || users.loading) return;
    setBusy(true);
    try {
      await resetPlatformUserMfa(u.id, u.tenant_id ?? undefined);
      toast.push(`MFA reset for ${u.email ?? u.id}.`, 'success');
      setQuestion(null);
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not reset MFA.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleToggleActive = async (u: PlatformUserRow) => {
    if (!canMutateSelectedUser || busy || users.loading) return;
    const next = u.is_active === false;
    setBusy(true);
    try {
      await updatePlatformUser(
        { user_id: u.id, status: next ? 'active' : 'suspended' },
        u.tenant_id ?? undefined,
      );
      toast.push(next ? 'User reactivated.' : 'User deactivated.', 'success');
      setQuestion(null);
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not update user status.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleGrantTenantAdmin = async (e: FormEvent) => {
    e.preventDefault();
    if (!canManage || !isOwner || busy || users.loading || !selected?.email || !target) return;
    setBusy(true);
    try {
      await assignPlatformTenantAdmin(target.id, selected.email);
      toast.push(`${personName(selected)} is now a tenant admin of ${target.name}.`, 'success');
      setGrantTenantId('');
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not assign tenant admin.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (u: PlatformUserRow) => {
    if (!canMutateSelectedUser || busy || users.loading) return;
    setBusy(true);
    try {
      await deletePlatformUser(u.id, u.tenant_id ?? undefined);
      toast.push(`User ${u.email ?? u.id} removed.`, 'success');
      setQuestion(null);
      setSelectedKey(null);
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not delete user.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4">
      {users.data && (
        <dl aria-label="Users summary" className="erp-platform-figures" aria-busy={users.loading}>
          <StatTile label="Total users" value={String(stats.total)} icon={UsersIcon} />
          <StatTile label="Active" value={String(stats.active)} tone="good" />
          <StatTile label="Linked platform admins" value={String(stats.admins)} tone="good" />
          <StatTile label="MFA enrolled" value={String(stats.mfa)} />
        </dl>
      )}

      <PlatformAdminGrantNotice isOwner={isOwner} onOpenAccessGrants={onOpenAccessGrants} />

      <ErpPanel
        title="Platform users"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments
              label="Filter user role"
              value={roleFilter}
              onChange={setRoleFilter}
              options={[
                { value: 'all', label: 'All' },
                { value: 'platform_admin', label: 'LinearBits platform admin (linked)' },
                { value: 'tenant_admin', label: 'Tenant admin' },
                { value: 'inactive', label: 'Inactive' },
              ]}
            />
            <TextInput
              aria-label="Search platform users"
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search name, email, tenant…"
              className="h-8 w-56"
            />
          </div>
        }
      >
        <PlatformResults
          resetKey={JSON.stringify([query, roleFilter, tenantId])}
          rows={filtered}
          read={users}
          label="platform users"
          empty={hasFilters ? 'No users match this filter' : 'No users to display'}
          onClear={
            hasFilters
              ? () => {
                  setQuery('');
                  setRoleFilter('all');
                }
              : undefined
          }
        >
          {(visible) => (
            <div className="erp-directory erp-directory--users">
              <DataTable
                label="Platform users"
                columns={userColumns(openUser)}
                rows={visible}
                rowKey={userKey}
                empty={{ title: 'No users to display' }}
                onRowActivate={openUser}
              />
            </div>
          )}
        </PlatformResults>
      </ErpPanel>

      <Sheet
        open={selected !== null}
        onClose={() => setSelectedKey(null)}
        dirty={granting}
        discardBody={GRANT_DISCARD_BODY}
        busy={busy}
        title={selected?.full_name || selected?.email || 'Platform user'}
        subtitle={selected ? `${selected.email ?? selected.id} · ${roleName(selected)}` : ''}
      >
        {selected && (
          <div className="erp-platform-details space-y-4">
            <dl className="erp-platform-fields">
              <div>
                <dt>User ID</dt>
                <dd>{selected.id}</dd>
              </div>
              <div>
                <dt>Tenant</dt>
                <dd>{selected.tenant_name || selected.tenant_id || 'Platform'}</dd>
              </div>
              <div>
                <dt>Status</dt>
                <dd>{selected.is_active === false ? 'Inactive' : 'Active'}</dd>
              </div>
              <div>
                <dt>MFA</dt>
                <dd>{selected.mfa_enabled ? 'Enabled' : 'Off'}</dd>
              </div>
              <div>
                <dt>Created</dt>
                <dd>{formatDate(selected.created_at) || '—'}</dd>
              </div>
              <div>
                <dt>Last login</dt>
                <dd>{formatDateTime(selected.last_login_at) || '—'}</dd>
              </div>
            </dl>
            <div className="flex flex-wrap gap-2">
              {onInspectPadAccount && (selected.email || selected.id) && (
                <Btn
                  size="sm"
                  variant="quiet"
                  icon={<ExternalLinkIcon className="size-3.5" />}
                  onClick={() => onInspectPadAccount(selected.email ?? selected.id)}
                >
                  Open in Pad Accounts
                </Btn>
              )}
              <Btn
                size="sm"
                variant="quiet"
                {...userActionControl(busy || users.loading)}
                icon={
                  selected.is_active === false ? (
                    <UserCheckIcon className="size-3.5" />
                  ) : (
                    <UserXIcon className="size-3.5" />
                  )
                }
                onClick={() => {
                  if (selected.is_active === false) void handleToggleActive(selected);
                  else setQuestion('deactivate');
                }}
              >
                {selected.is_active === false ? 'Activate user' : 'Deactivate user'}
              </Btn>
              <Btn
                size="sm"
                variant="quiet"
                {...userActionControl(busy || users.loading)}
                icon={<KeyRoundIcon className="size-3.5" />}
                onClick={() => setQuestion('mfa')}
              >
                Reset MFA
              </Btn>
              <Btn
                size="sm"
                variant="danger"
                {...userActionControl(busy || users.loading)}
                icon={<Trash2Icon className="size-3.5" />}
                onClick={() => setQuestion('delete')}
              >
                Delete user
              </Btn>
            </div>

            {selected.email && (
              <form
                onSubmit={(e) => void handleGrantTenantAdmin(e)}
                className="space-y-2 rounded-[var(--radius)] border border-edge p-3"
              >
                <div className="text-sm font-medium text-ink">Grant tenant admin</div>
                {tenants.error && <PlatformReadNotice read={tenants} label="tenants" />}
                <div className="flex gap-2">
                  <Select
                    id="platform-grant-tenant-id"
                    name="grant-tenant-id"
                    aria-label="Tenant to grant"
                    className="flex-1"
                    value={grantTenantId}
                    onChange={(e) => setGrantTenantId(e.target.value)}
                    options={tenantOptions}
                    disabled={!canManage || !isOwner || !tenants.data}
                    required
                  />
                  <Btn
                    type="submit"
                    size="sm"
                    variant="primary"
                    {...(canManage
                      ? ownerControl(isOwner, busy || users.loading || !target)
                      : manageControl(canManage))}
                    icon={<ShieldPlusIcon className="size-3.5" />}
                  >
                    Grant
                  </Btn>
                </div>
              </form>
            )}
            <ConfirmDialog
              open={question === 'deactivate'}
              onClose={() => setQuestion(null)}
              onConfirm={() => void handleToggleActive(selected)}
              title={`Deactivate ${personName(selected)}?`}
              body={`They are signed out at once and cannot sign in to ${selected.tenant_name || 'this workspace'} until you activate them again.`}
              confirmLabel="Deactivate user"
              busy={busy}
            />
            <ConfirmDialog
              open={question === 'mfa'}
              onClose={() => setQuestion(null)}
              onConfirm={() => void handleResetMfa(selected)}
              title={`Reset MFA for ${personName(selected)}?`}
              body="Their authenticator and recovery codes stop working. They sign in without a second step until they set up MFA again."
              confirmLabel="Reset MFA"
              busy={busy}
            />
            <TextConfirmDialog
              open={question === 'delete'}
              onClose={() => setQuestion(null)}
              onConfirm={() => void handleDelete(selected)}
              title={`Delete ${personName(selected)}?`}
              description={`They lose every role in ${selected.tenant_name || 'this workspace'} and can no longer sign in to it. Their sales, documents and employee records stay. This cannot be undone.`}
              confirmString={selected.email || selected.full_name || selected.id}
              confirmLabel="Delete user"
              loading={busy}
            />
          </div>
        )}
      </Sheet>
      {prompt}
    </div>
  );
}
