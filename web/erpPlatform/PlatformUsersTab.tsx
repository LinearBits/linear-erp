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
  Sheet,
  TextConfirmDialog,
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
import { invalidateErpResources } from './api/useErpResource';
import { usePlatformRead } from './usePlatformRead';
import { PlatformResults } from './PlatformResults';
import { manageControl, useErpPlatformCanManage } from './access';
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { StatTile } from './ui';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';

const personName = (user: PlatformUserRow) => user.full_name || user.email || 'this user';
const userKey = (user: PlatformUserRow) => JSON.stringify([user.id, user.tenant_id ?? null]);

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
          <ShieldCheckIcon aria-hidden="true" className="size-3.5" />
          Open Access permissions
        </a>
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
  const granting =
    selected !== null &&
    grantTenantId.trim() !== '' &&
    grantTenantId !== (selected.tenant_id ?? '');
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
    if (!canManage || busy || users.loading) return;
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
    if (!canManage || busy || users.loading) return;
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
    if (!canManage || busy || users.loading || !selected?.email || !grantTenantId.trim()) return;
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
    if (!canManage || busy || users.loading) return;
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
          <StatTile label="Total Users" value={String(stats.total)} icon={UsersIcon} />
          <StatTile label="Active" value={String(stats.active)} tone="good" />
          <StatTile label="Linked platform admins" value={String(stats.admins)} tone="good" />
          <StatTile label="MFA Enrolled" value={String(stats.mfa)} />
        </dl>
      )}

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
          key={JSON.stringify([query, roleFilter, tenantId])}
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
            <div
              className="overflow-x-auto"
              tabIndex={0}
              role="region"
              aria-label="Platform users table"
            >
              <table
                aria-label="Platform users"
                className="erp-directory erp-directory--users w-full text-left text-sm"
              >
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
                  {visible.map((u) => (
                    <tr
                      key={userKey(u)}
                      onClick={() => {
                        setSelectedKey(userKey(u));
                        setGrantTenantId(u.tenant_id ?? '');
                      }}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-2">
                        <button
                          tabIndex={0}
                          type="button"
                          aria-haspopup="dialog"
                          aria-label={`Inspect ${u.full_name || u.email || u.id}`}
                          className={cn(focusRing, 'erp-directory-trigger')}
                        >
                          {u.full_name || u.email || u.id}
                        </button>
                        <div className="text-xs text-ink3">
                          {u.full_name && u.email ? u.email : u.id}
                        </div>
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
        </PlatformResults>
      </ErpPanel>

      <Sheet
        open={selected !== null}
        onClose={() => setSelectedKey(null)}
        dirty={granting}
        discardBody={GRANT_DISCARD_BODY}
        busy={busy}
        title={selected?.full_name || selected?.email || 'Platform user'}
        subtitle={
          selected
            ? `${selected.email ?? selected.id} · ${selected.role_type ?? selected.role ?? 'member'}`
            : ''
        }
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
                <dd>
                  {selected.created_at ? new Date(selected.created_at).toLocaleDateString() : '—'}
                </dd>
              </div>
              <div>
                <dt>Last login</dt>
                <dd>
                  {selected.last_login_at ? new Date(selected.last_login_at).toLocaleString() : '—'}
                </dd>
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
                {...manageControl(canManage, busy || users.loading)}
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
                {...manageControl(canManage, busy || users.loading)}
                icon={<KeyRoundIcon className="size-3.5" />}
                onClick={() => setQuestion('mfa')}
              >
                Reset MFA
              </Btn>
              <Btn
                size="sm"
                variant="danger"
                {...manageControl(canManage, busy || users.loading)}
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
                <div className="text-xs font-semibold text-ink uppercase">Grant Tenant Admin</div>
                <div className="flex gap-2">
                  <TextInput
                    aria-label="Target tenant ID"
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
                    {...manageControl(canManage, busy || users.loading)}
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
