import { useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  BriefcaseIcon,
  Building2Icon,
  HistoryIcon,
  KeyRoundIcon,
  MailIcon,
  MonitorSmartphoneIcon,
  ShieldCheckIcon,
  ShieldPlusIcon,
  ShoppingBagIcon,
  UserCogIcon,
  UserRoundIcon,
} from 'lucide-react';
import { hueForCategory } from '@linearbits/sdk';
import { Btn, Chip, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpRole } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { ButtonLink } from '@erp/components/ButtonLink';
import { Monogram } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { KpiRow } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { SmartButtonsBar, type SmartButtonItem } from '@erp/components/SmartButtonsBar';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { assignmentState, type AssignmentRow } from '../lib/assignments';
import { administersCompany } from '../lib/roles';
import { deviceLabel, errorText, formatDateTime } from '../lib/format';
import { useErpAuthMode } from '../lib/authMode';
import { canMakeWorkspaceAdmin } from '../lib/workspaceAdmin';
import { When } from '../components/When';
import { AssignmentEditor } from './AssignmentEditor';
import { AssignRoleSheet } from './AssignRoleSheet';
import { PasswordResetSheet } from './PasswordResetSheet';
import { PersonAccountActions } from './PersonAccountActions';
import {
  CompanyAccessList,
  MAX_SESSION_REVOCATIONS,
  PersonRolesSection,
  PersonSessionsSection,
  type SessionRow,
} from './PersonPanels';
import { usePersonResources } from './usePersonResources';

/**
 * `/erp/access/person/:userId`: one member of the workspace: their account,
 * the companies they can open with which role, every role assignment, and
 * where they are signed in, with sign-out per device or everywhere and a link
 * to what they did in the audit trail. Each panel shows only what the
 * viewer's role may read.
 */
export default function PersonPage() {
  const { userId = '' } = useParams<{ userId: string }>();
  return <Member key={userId} userId={userId} />;
}

function Member({ userId }: { readonly userId: string }) {
  const toast = useToast();
  const can = useErpCan();
  const currentWorkspace = useErpCurrentWorkspace();
  const isSelf = Boolean(currentWorkspace?.erpUserId && currentWorkspace.erpUserId === userId);
  // LinearBits sign-in leaves no workspace password or session to manage here.
  const linearbits = useErpAuthMode() === 'linearbits';
  const canSessions = !linearbits && can('user_sessions:view');
  const canRoles = can('access_control:manage');
  const canAudit = can('audit_logs:view');
  const canSendReset = !linearbits && !isSelf && can('users:edit');
  const canSetPassword = !linearbits && !isSelf && can('users:admin');
  const callerRole = useErpRole();
  const canPromote = can('users:edit') && canMakeWorkspaceAdmin(callerRole, isSelf);
  const companyId = useErpCompanyId() ?? '';
  // Nobody below an administrator changes their own roles; the server refuses it.
  const canGiveRoles = canRoles && (!isSelf || administersCompany(callerRole));
  const accountRights = {
    canChangeStatus: !isSelf && can('users:edit'),
    canResetMfa: !linearbits && !isSelf && can('users:admin'),
    canDelete: !linearbits && !isSelf && can('users:delete'),
  };
  const [signingOut, setSigningOut] = useState<readonly SessionRow[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [sendingReset, setSendingReset] = useState(false);
  const [resetOpen, setResetOpen] = useState(false);
  const [promoteOpen, setPromoteOpen] = useState(false);
  const [promoting, setPromoting] = useState(false);
  const [editingRole, setEditingRole] = useState<AssignmentRow | null>(null);
  const [addingRole, setAddingRole] = useState(false);

  const canEmployees = can('employees:view');
  const { user, email, employee, companies, roles, sessions } = usePersonResources(userId, {
    canRoles,
    canSessions,
    canEmployees,
  });
  const name = user.data?.full_name?.trim() || email.split('@')[0] || 'Member';
  const assignmentsLink = `${erpModulePath('access', 'assignments')}?q=${encodeURIComponent(email)}`;

  const companyRows = (companies.data?.companies ?? []).filter((c) => !c.archived);
  // Only a workspace owner or admin may read another member's companies.
  const companiesHidden = Boolean(companies.error) && companies.errorStatus === 403;
  const roleRows = roles.data?.rows ?? [];
  const sessionRows = sessions.data?.rows ?? [];
  const activeSessions = sessionRows.filter((s) => s.active && s.id);
  const current = Boolean(user.data && !user.loading && !user.error && !user.lastError);
  const canChangeRoles =
    current &&
    canGiveRoles &&
    !roles.loading &&
    !roles.error &&
    !roles.lastError &&
    !roles.data?.truncated;
  const canRevoke =
    current &&
    canSessions &&
    canRoles &&
    !sessions.loading &&
    !sessions.error &&
    !sessions.lastError;
  const targets = signingOut?.map((s) => s.id).filter((id): id is string => !!id) ?? [];
  const canConfirm =
    canRevoke &&
    targets.length > 0 &&
    targets.length <= MAX_SESSION_REVOCATIONS &&
    (targets.length === 1 || !sessions.data?.truncated) &&
    targets.every((id) => activeSessions.some((s) => s.id === id));
  const everywhere = !sessions.data?.truncated && targets.length === activeSessions.length;
  const now = new Date();
  const activeRoles = roleRows.filter((r) => assignmentState(r, now) === 'active').length;
  const employeeId = user.data?.employee_id?.trim() || employee.data?.id || '';
  const jobTitle = user.data?.position || employee.data?.job_title || '';
  const positionLine = [jobTitle, user.data?.department_name].filter(Boolean).join(' · ');
  const relatedLinks: SmartButtonItem[] = user.data
    ? [
        ...(canEmployees
          ? [{
              key: 'hr-profile',
              icon: BriefcaseIcon,
              label: employeeId ? 'HR Profile' : 'HR Directory',
              value: jobTitle || (employeeId ? 'Linked' : 'Browse'),
              to: employeeId
                ? `${erpModulePath('hr', 'profile')}?id=${encodeURIComponent(employeeId)}`
                : `${erpModulePath('hr', 'employees')}?q=${encodeURIComponent(email)}`,
              hue: hueForCategory('People'),
            }]
          : []),
        ...(canRoles && email
          ? [
              {
                key: 'role-grants',
                icon: ShieldCheckIcon,
                label: 'Role grants',
                value: roles.data ? formatCount(activeRoles) : '…',
                to: assignmentsLink,
                hue: hueForCategory('Workspace'),
              },
            ]
          : []),
        ...(can('pos:view') || can('pos:manage')
          ? [
              {
                key: 'pos-tills',
                icon: ShoppingBagIcon,
                label: 'POS Tills',
                value: 'Cashiers',
                to: erpModulePath('pos', 'tills'),
                hue: hueForCategory('Sales'),
              },
            ]
          : []),
        ...(can('company:view')
          ? [
              {
                key: 'companies',
                icon: Building2Icon,
                label: 'Companies',
                value: companies.data ? formatCount(companyRows.length) : '…',
                to: erpModulePath('access', 'directory'),
                hue: hueForCategory('Workspace'),
              },
            ]
          : []),
        ...(canAudit && email
          ? [
              {
                key: 'audit-log',
                icon: HistoryIcon,
                label: 'Activity',
                value: '30d log',
                to: `${erpModulePath('reports', 'audit-log')}?q=${encodeURIComponent(email)}&period=30d`,
                hue: hueForCategory('Overview'),
              },
            ]
          : []),
      ]
    : [];
  const sessionsRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(sessionsRef);
  const lastActive = sessionRows
    .map((s) => s.last_activity ?? '')
    .filter(Boolean)
    .sort()
    .at(-1);

  const signOut = async () => {
    if (busy || !canConfirm) return;
    setBusy(true);
    try {
      await callErpFunction('revokeUserSessions', { session_ids: targets });
      rescue();
      invalidateErpResources(`access:person:${userId}:sessions`);
      invalidateErpResources('access:sessions');
      toast.push(
        targets.length === 1
          ? `${name} is signed out on that device`
          : everywhere
            ? `${name} is signed out everywhere`
            : `${countOf(targets.length, 'session')} ended`,
        'success',
      );
      setSigningOut(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not sign out.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const sendReset = async () => {
    if (!current || !canSendReset || sendingReset) return;
    setSendingReset(true);
    try {
      await callErpFunction('sendPasswordResetEmail', { user_id: userId });
      toast.push(`Password reset link sent to ${email || name}.`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not send password reset email.'), 'error');
    } finally {
      setSendingReset(false);
    }
  };

  const makeWorkspaceAdmin = async () => {
    if (!current || !canPromote || promoting) return;
    setPromoting(true);
    try {
      await callErpFunction('assignTenantAdmin', { user_id: userId });
      toast.push(`${name} is now a workspace admin.`, 'success');
      setPromoteOpen(false);
      invalidateErpResources('access:assignments');
      roles.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not make them a workspace admin.'), 'error');
    } finally {
      setPromoting(false);
    }
  };

  const reload = () => {
    user.reload();
    companies.reload();
    roles.reload();
    sessions.reload();
  };

  if (user.error && !user.data) {
    return (
      <ErpPage size="default" icon={UserRoundIcon} eyebrow="People and access" title="Member">
        <RecordLoadFailed
          noun="member"
          title="This member could not load"
          record={user}
          back={{ to: erpModulePath('access', 'people'), label: 'All members' }}
        />
      </ErpPage>
    );
  }

  const companyList = (
    <>
      {companies.data && companies.lastError && !companiesHidden && (
        <RefreshFailed
          quiet
          what="their latest companies"
          error={companies.lastError}
          onRetry={companies.reload}
        />
      )}
      <CompanyAccessList
        rows={companyRows}
        roles={roleRows}
        loading={!companies.data}
        error={companies.data ? null : companies.error}
        hidden={companiesHidden}
        onRetry={companies.reload}
      />
    </>
  );
  const detailPanels = (canRoles || canSessions) && (
    <ErpStack>
      {canRoles && (
        <PersonRolesSection
          onOpen={canChangeRoles ? setEditingRole : undefined}
          onAdd={canChangeRoles && companyId ? () => setAddingRole(true) : undefined}
          data={{
            rows: roleRows,
            truncated: roles.data?.truncated,
            loaded: Boolean(roles.data),
            loading: roles.loading || (!roles.data && !roles.error && !user.data),
            error: roles.data ? roles.lastError : roles.error,
            reload: roles.reload,
          }}
        />
      )}
      {canSessions && (
        <div ref={sessionsRef} className="min-w-0">
          <PersonSessionsSection
            onSignOut={canRevoke ? setSigningOut : undefined}
            data={{
              rows: sessionRows,
              truncated: sessions.data?.truncated,
              loaded: Boolean(sessions.data),
              loading: sessions.loading || (!sessions.data && !sessions.error && !user.data),
              error: sessions.data ? sessions.lastError : sessions.error,
              reload: sessions.reload,
            }}
          />
        </div>
      )}
    </ErpStack>
  );

  return (
    <ErpPage
      icon={UserRoundIcon}
      eyebrow="People and access"
      title={user.data ? name : 'Member'}
      description={email || undefined}
      actions={
        <>
          {canAudit && email && (
            <ButtonLink
              to={`${erpModulePath('reports', 'audit-log')}?q=${encodeURIComponent(email)}&period=30d`}
              variant="quiet"
              icon={<HistoryIcon className="size-3.5" />}
            >
              What they did
            </ButtonLink>
          )}
          {canRoles && email && (
            <ButtonLink
              to={assignmentsLink}
              variant="quiet"
              icon={<UserCogIcon className="size-3.5" />}
            >
              Manage roles
            </ButtonLink>
          )}
          {canSendReset && current && (
            <Btn
              variant="quiet"
              size="sm"
              loading={sendingReset}
              icon={<MailIcon className="size-3.5" />}
              onClick={() => void sendReset()}
            >
              Send reset email
            </Btn>
          )}
          {canSetPassword && current && (
            <Btn
              variant="quiet"
              size="sm"
              icon={<KeyRoundIcon className="size-3.5" />}
              onClick={() => setResetOpen(true)}
            >
              Reset password
            </Btn>
          )}
          {canPromote && current && (
            <Btn
              variant="quiet"
              size="sm"
              icon={<ShieldPlusIcon className="size-3.5" />}
              onClick={() => setPromoteOpen(true)}
            >
              Make workspace admin
            </Btn>
          )}
          {user.data && current && (
            <PersonAccountActions
              userId={userId}
              name={name}
              status={user.data.status ?? 'active'}
              rights={accountRights}
              onChanged={reload}
            />
          )}
          <RefreshButton
            loading={user.loading || companies.loading || roles.loading || sessions.loading}
            onClick={reload}
            updatedAt={[
              user.updatedAt,
              companies.updatedAt,
              ...(canRoles && email ? [roles.updatedAt] : []),
              ...(canSessions && email ? [sessions.updatedAt] : []),
            ]}
          />
        </>
      }
    >
      <ErpStack>
        {user.lastError && (
          <RefreshFailed quiet what="this member" error={user.lastError} onRetry={user.reload} />
        )}
        <div className="flex flex-wrap items-center gap-[var(--erp-gap,0.5rem)] rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]">
          {user.data ? (
            <>
              <Monogram name={name} />
              <div className="min-w-0 flex-1">
                <p className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>{name}</p>
                <p className={cn(chromeText.xs, 'truncate text-ink3')}>
                  {[email, positionLine].filter(Boolean).join(' · ')}
                </p>
              </div>
              <Chip
                tone={(user.data.status ?? 'active') === 'active' ? 'good' : 'muted'}
                icon={null}
              >
                {humanize(user.data.status || 'active')}
              </Chip>
            </>
          ) : (
            <Skeleton className="h-9 w-64 max-w-full" />
          )}
        </div>
        {relatedLinks.length > 0 && (
          <SmartButtonsBar items={relatedLinks} label="Related modules for this member" className="mb-0" />
        )}
        {linearbits && (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Sign-in is managed by {user.data ? `${name}'s` : 'their'} LinearBits account, so there
            is no workspace password to reset or session to sign out here.
          </p>
        )}

        <KpiRow
          label="Member at a glance"
          className="xl:grid-cols-4"
          busy={user.loading || companies.loading || roles.loading || sessions.loading}
        >
          {companies.data || companies.error ? (
            <StatTile
              label="Companies"
              value={companies.data ? formatCount(companyRows.length) : '—'}
              icon={Building2Icon}
              hint={
                companies.data
                  ? 'They can open'
                  : companiesHidden
                    ? 'Admins see companies'
                    : 'Could not load'
              }
            />
          ) : (
            <StatTileSkeleton />
          )}
          {!canRoles || roles.data || roles.error ? (
            <StatTile
              label="Active roles"
              value={
                roles.data ? `${roles.data.truncated ? '≥' : ''}${formatCount(activeRoles)}` : '—'
              }
              icon={ShieldCheckIcon}
              hint={
                roles.data
                  ? `${formatCount(roleRows.length)} in all`
                  : canRoles
                    ? 'Could not load'
                    : 'Managers see roles'
              }
            />
          ) : (
            <StatTileSkeleton />
          )}
          {linearbits ? (
            <StatTile
              label="Sign-in"
              value="LinearBits"
              icon={KeyRoundIcon}
              hint="Their own LinearBits account"
            />
          ) : !canSessions || sessions.data || sessions.error ? (
            <>
              <StatTile
                label="Signed in on"
                value={
                  sessions.data
                    ? `${sessions.data.truncated ? '≥' : ''}${formatCount(activeSessions.length)}`
                    : '—'
                }
                icon={MonitorSmartphoneIcon}
                hint={
                  sessions.data ? 'Devices right now' : canSessions ? 'Could not load' : 'No access'
                }
                tone={activeSessions.length > 2 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Last active"
                value={<When value={lastActive} show="relative" />}
                hint={
                  lastActive
                    ? formatDateTime(lastActive)
                    : sessions.data || !canSessions
                      ? 'No session seen'
                      : 'Could not load'
                }
              />
            </>
          ) : (
            <>
              <StatTileSkeleton />
              <StatTileSkeleton />
            </>
          )}
        </KpiRow>

        {detailPanels ? (
          <SplitView inspectorTitle="Companies they can open" inspector={companyList}>
            {detailPanels}
          </SplitView>
        ) : (
          <ErpSection
            title="Companies they can open"
            icon={Building2Icon}
            count={companies.data ? companyRows.length : undefined}
            landmark
          >
            {companyList}
          </ErpSection>
        )}
      </ErpStack>
      <ConfirmDialog
        open={canConfirm}
        title={
          targets.length > 1
            ? everywhere
              ? 'Sign out everywhere?'
              : 'Sign out selected sessions?'
            : 'Sign out this session?'
        }
        body={
          (signingOut?.length ?? 0) > 1
            ? `${name} is signed out on ${countOf(signingOut?.length ?? 0, 'device')} and has to open the workspace again.`
            : `${name} is signed out on ${signingOut?.[0] ? deviceLabel(signingOut[0]) : 'this device'}.`
        }
        confirmLabel="Sign out"
        busy={busy}
        onConfirm={() => void signOut()}
        onClose={() => setSigningOut(null)}
      />
      <ConfirmDialog
        open={promoteOpen && current && canPromote}
        title="Make them a workspace admin?"
        body={`${name} can then manage every company, member and role of the workspace. Only the workspace owner can take it away again.`}
        confirmLabel="Make workspace admin"
        busy={promoting}
        onConfirm={() => void makeWorkspaceAdmin()}
        onClose={() => setPromoteOpen(false)}
      />
      <AssignmentEditor
        row={canChangeRoles ? editingRole : null}
        onClose={() => setEditingRole(null)}
      />
      {companyId && canChangeRoles && (
        <AssignRoleSheet
          open={addingRole}
          onClose={() => setAddingRole(false)}
          companyId={companyId}
          forPerson={{ id: userId, email, full_name: name }}
        />
      )}
      <PasswordResetSheet
        open={resetOpen && current && canSetPassword}
        userId={userId}
        name={name}
        onClose={() => setResetOpen(false)}
      />
    </ErpPage>
  );
}
