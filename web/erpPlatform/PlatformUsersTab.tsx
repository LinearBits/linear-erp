import { useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  ExternalLink,
  KeyRound,
  ShieldCheck,
  ShieldPlus,
  Trash2,
  UserCheck,
  UserX,
  Users,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Notice,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { getAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import {
  assignPlatformTenantAdmin,
  deletePlatformUser,
  fetchPlatformUsers,
  resetPlatformUserMfa,
  updatePlatformUser,
  type PlatformUserRow,
} from './api/platformApi';
import { invalidateErpResources, useErpResource } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';
import { StatTile } from './ui';

type RoleFilter = 'all' | 'platform_admin' | 'tenant_admin' | 'inactive';

/**
 * Platform authority is one grant on the LinearBits account (`erp-platform` in
 * Access), not an ERP role, so this tab points there instead of assigning one.
 */
function PlatformAdminGrantNotice({
  onOpenAccessGrants,
}: {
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
          <ShieldCheck aria-hidden="true" className="size-3.5" />
          Open Access permissions
        </a>
      }
    />
  );
}

export function PlatformUsersTab({
  initialQuery = '',
  tenantId,
  onInspectPadAccount,
  onOpenAccessGrants,
}: {
  readonly initialQuery?: string | undefined;
  readonly tenantId?: string | undefined;
  readonly onInspectPadAccount?: ((identifier: string) => void) | undefined;
  readonly onOpenAccessGrants?: (() => void) | undefined;
} = {}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [query, setQuery] = useState(initialQuery);
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');

  useEffect(() => {
    if (initialQuery) setQuery(initialQuery);
  }, [initialQuery]);
  const [grantTenantId, setGrantTenantId] = useState('');
  const [selected, setSelected] = useState<PlatformUserRow | null>(null);
  const [busy, setBusy] = useState(false);

  const users = useErpResource('platform:users', fetchPlatformUsers, { unscoped: true });
  const rows = useMemo(
    () => (users.data ?? []).filter((user) => !tenantId || user.tenant_id === tenantId),
    [users.data, tenantId],
  );

  const stats = useMemo(() => {
    const admins = rows.filter((u) => (u.role_type ?? u.role) === 'platform_admin').length;
    const active = rows.filter((u) => u.is_active !== false).length;
    const mfa = rows.filter((u) => u.mfa_enabled === true).length;
    return { total: rows.length, admins, active, mfa };
  }, [rows]);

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
    setBusy(true);
    try {
      await resetPlatformUserMfa(u.id, u.tenant_id ?? undefined);
      toast.push(`MFA reset for ${u.email ?? u.id}.`, 'success');
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not reset MFA.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleToggleActive = async (u: PlatformUserRow) => {
    const next = u.is_active === false;
    setBusy(true);
    try {
      await updatePlatformUser({ user_id: u.id, is_active: next }, u.tenant_id ?? undefined);
      toast.push(next ? 'User reactivated.' : 'User deactivated.', 'success');
      setSelected((prev) => (prev && prev.id === u.id ? { ...prev, is_active: next } : prev));
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not update user status.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleGrantTenantAdmin = async (e: FormEvent) => {
    e.preventDefault();
    if (!selected?.email || !grantTenantId.trim()) return;
    setBusy(true);
    try {
      await assignPlatformTenantAdmin(grantTenantId.trim(), selected.email);
      toast.push(`Granted Tenant Admin on ${grantTenantId.trim()}.`, 'success');
      setGrantTenantId('');
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not assign tenant admin.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (u: PlatformUserRow) => {
    setBusy(true);
    try {
      await deletePlatformUser(u.id, u.tenant_id ?? undefined);
      toast.push(`User ${u.email ?? u.id} removed.`, 'success');
      setSelected(null);
      invalidateErpResources('platform:users');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not delete user.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatTile label="Total Users" value={String(stats.total)} icon={Users} />
        <StatTile label="Active" value={String(stats.active)} tone="good" />
        <StatTile label="Linked platform admins" value={String(stats.admins)} tone="good" />
        <StatTile label="MFA Enrolled" value={String(stats.mfa)} />
      </div>

      <PlatformAdminGrantNotice onOpenAccessGrants={onOpenAccessGrants} />

      <ErpPanel
        title="Platform Users Directory"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segments
              label="Filter user role"
              value={roleFilter}
              onChange={setRoleFilter}
              options={[
                { value: 'all', label: 'All' },
                { value: 'platform_admin', label: 'LinearBits platform admin (linked)' },
                { value: 'tenant_admin', label: 'Tenant Admin' },
                { value: 'inactive', label: 'Inactive' },
              ]}
            />
            <TextInput
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search name, email, tenant…"
              className="h-8 w-56"
            />
          </div>
        }
      >
        {users.error && (
          <Notice
            className="m-3"
            badge="Error"
            badgeTone="warning"
            title="Could not load platform users"
            description={users.error}
          />
        )}
        {users.loading && !users.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState icon={<Users />} title="No users match this filter" />
        ) : (
          <div
            className="overflow-x-auto"
            tabIndex={0}
            role="region"
            aria-label="Platform users table"
          >
            <table className="w-full text-left text-sm">
              <thead className="border-b border-edge bg-panel2 text-xs text-ink3 uppercase">
                <tr>
                  <th scope="col" className="px-3 py-2">
                    User
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Role
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Tenant
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Status
                  </th>
                  <th scope="col" className="px-3 py-2">
                    MFA
                  </th>
                  <th scope="col" className="px-3 py-2">
                    Last login
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {filtered.slice(0, 200).map((u) => (
                  <tr
                    key={u.id}
                    onClick={() => {
                      setSelected(u);
                      setGrantTenantId(u.tenant_id ?? '');
                    }}
                    className="cursor-pointer hover:bg-panel2/60"
                  >
                    <td className="px-3 py-2">
                      <div className="font-medium text-ink">{u.full_name || '—'}</div>
                      <div className="text-xs text-ink3">{u.email || u.id}</div>
                    </td>
                    <td className="px-3 py-2">
                      <Chip
                        tone={(u.role_type ?? u.role) === 'platform_admin' ? 'accent' : 'default'}
                      >
                        {u.role_type || u.role || 'member'}
                      </Chip>
                    </td>
                    <td className="px-3 py-2 text-xs text-ink2">
                      {u.tenant_name || u.tenant_id || 'Platform'}
                    </td>
                    <td className="px-3 py-2">
                      <Chip tone={u.is_active === false ? 'bad' : 'good'}>
                        {u.is_active === false ? 'Inactive' : 'Active'}
                      </Chip>
                    </td>
                    <td className="px-3 py-2 text-xs text-ink2">
                      {u.mfa_enabled ? 'Enabled' : 'Off'}
                    </td>
                    <td className="px-3 py-2 text-xs text-ink3">
                      {u.last_login_at ? new Date(u.last_login_at).toLocaleDateString() : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>

      <Sheet
        open={selected !== null}
        onClose={() => setSelected(null)}
        title={selected?.full_name || selected?.email || 'Platform user'}
        subtitle={
          selected
            ? `${selected.email ?? selected.id} · ${selected.role_type ?? selected.role ?? 'member'}`
            : ''
        }
      >
        {selected && (
          <div className="space-y-4">
            <div className="flex flex-wrap gap-2">
              {onInspectPadAccount && (selected.email || selected.id) && (
                <Btn
                  size="sm"
                  variant="quiet"
                  icon={<ExternalLink className="size-3.5" />}
                  onClick={() => onInspectPadAccount(selected.email ?? selected.id)}
                >
                  Open in Pad Accounts
                </Btn>
              )}
              <Btn
                size="sm"
                variant="quiet"
                {...manageControl(canManage, busy)}
                icon={
                  selected.is_active === false ? (
                    <UserCheck className="size-3.5" />
                  ) : (
                    <UserX className="size-3.5" />
                  )
                }
                onClick={() => void handleToggleActive(selected)}
              >
                {selected.is_active === false ? 'Activate user' : 'Deactivate user'}
              </Btn>
              <Btn
                size="sm"
                variant="quiet"
                {...manageControl(canManage, busy)}
                icon={<KeyRound className="size-3.5" />}
                onClick={() => void handleResetMfa(selected)}
              >
                Reset MFA
              </Btn>
              <Btn
                size="sm"
                variant="danger"
                {...manageControl(canManage, busy)}
                icon={<Trash2 className="size-3.5" />}
                onClick={() => void handleDelete(selected)}
              >
                Delete user
              </Btn>
            </div>

            {selected.email && (
              <form
                onSubmit={(e) => void handleGrantTenantAdmin(e)}
                className="space-y-2 rounded-[var(--radius)] border border-edge p-3"
              >
                <div className="text-xs font-semibold text-ink uppercase">Grant Tenant Admin</div>
                <div className="flex gap-2">
                  <TextInput
                    value={grantTenantId}
                    onChange={(e) => setGrantTenantId(e.target.value)}
                    placeholder="Target tenant ID"
                    className="flex-1 font-mono text-xs"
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
            )}
          </div>
        )}
      </Sheet>
    </div>
  );
}
