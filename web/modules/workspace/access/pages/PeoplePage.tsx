import { useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { KeyRoundIcon, ShieldCheckIcon, UsersIcon, WebhookIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  FilterPopover,
  HoverStack,
  INPUT_CLS,
  type UiTone,
} from '@linearbits/sdk/ui';
import { formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCompanyId, useErpRole } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { CopyButton } from '@erp/components/CopyButton';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { erpModulePath } from '@erp/erpPaths';
import { heldRoleLabel, roleLabel } from '../lib/roles';
import { personPath } from '../lib/assignments';
import { usePageParam } from '../lib/urlParams';
import { ListPager } from '../components/ListPager';
import { InvitationsPanel } from './InvitationsPanel';
import { InviteSheet, type InviteState } from './InviteSheet';

const PAGE_SIZE = 25;
const SHORTCUTS: readonly (StudioQuickAction & { readonly permission: string })[] = [
  {
    id: 'roles',
    label: 'Roles',
    icon: ShieldCheckIcon,
    to: erpModulePath('access', 'roles'),
    permission: 'roles:view',
  },
  {
    id: 'matrix',
    label: 'Permission matrix',
    icon: ShieldCheckIcon,
    to: erpModulePath('access', 'matrix'),
    permission: 'roles:view',
  },
  {
    id: 'assignments',
    label: 'Role assignments',
    icon: ShieldCheckIcon,
    to: erpModulePath('access', 'assignments'),
    permission: 'access_control:manage',
  },
  {
    id: 'sessions',
    label: 'Sessions',
    icon: UsersIcon,
    to: erpModulePath('access', 'sessions'),
    permission: 'user_sessions:view',
  },
  {
    id: 'keys',
    label: 'API keys',
    icon: KeyRoundIcon,
    to: erpModulePath('access', 'api-keys'),
    permission: 'apikey:view',
  },
  {
    id: 'webhooks',
    label: 'Webhooks',
    icon: WebhookIcon,
    to: erpModulePath('access', 'webhooks'),
    permission: 'settings:configure',
  },
  {
    id: 'till-staff',
    label: 'Till staff',
    icon: UsersIcon,
    to: erpModulePath('pos', 'staff'),
    permission: 'pos:manage',
  },
];

interface Person {
  readonly id: string;
  readonly email: string;
  readonly full_name?: string;
  readonly status?: string;
}

const isTillOnly = (person: Person) => person.email.toLowerCase().endsWith('@pos.local');
const personName = (person: Person) =>
  person.full_name?.trim() || person.email.split('@')[0] || '—';

interface PeopleResponse {
  readonly items?: readonly Person[] | null;
  readonly total?: number;
}

interface AccessSummary {
  readonly user_id: string;
  readonly roles?:
    | readonly { readonly type?: string; readonly name?: string; readonly branches?: number }[]
    | null;
}

function semanticRoleTone(label: string): UiTone {
  const lower = label.toLowerCase();
  if (lower.includes('admin') || lower.includes('owner')) return 'warn';
  if (lower.includes('cashier') || lower.includes('sales') || lower.includes('pos')) return 'good';
  if (
    lower.includes('manager') ||
    lower.includes('supervisor') ||
    lower.includes('accountant') ||
    lower.includes('inventory')
  ) {
    return 'accent';
  }
  return 'default';
}

function semanticStatusTone(status: string): UiTone {
  if (status === 'active') return 'good';
  if (status === 'invited' || status === 'pending') return 'warn';
  if (status === 'inactive' || status === 'suspended' || status === 'disabled') return 'bad';
  return 'muted';
}

const peopleColumns = (
  rolesById: ReadonlyMap<string, readonly string[]>,
): DataTableColumn<Person>[] => [
  {
    key: 'full_name',
    header: 'Name',
    render: (p) => <span className="font-medium text-ink">{personName(p)}</span>,
  },
  {
    key: 'email',
    header: 'Email',
    // A till-only person has no mailbox: the stored address is a placeholder.
    render: (p) =>
      isTillOnly(p) ? (
        <Chip tone="good" icon={null}>
          Till only
        </Chip>
      ) : (
        <span className="inline-flex min-w-0 items-center gap-1">
          <span className="truncate">{p.email}</span>
          <CopyButton value={p.email} label={`Copy email ${p.email}`} revealOnHover />
        </span>
      ),
  },
  {
    key: 'role',
    header: 'Roles',
    render: (p) => {
      const names = rolesById.get(p.id);
      if (!names?.length) return <span className="text-ink3">—</span>;
      return (
        <HoverStack
          label={`Roles for ${personName(p)}`}
          trayTitle="Assigned roles"
          maxCollapsed={2}
          items={names.map((name) => ({
            id: `${p.id}-${name}`,
            label: name,
            tone: semanticRoleTone(name),
          }))}
        />
      );
    },
  },
  {
    key: 'status',
    header: 'Status',
    render: (p) => {
      const status = (p.status ?? 'active').toLowerCase();
      return (
        <Chip tone={semanticStatusTone(status)} icon={null}>
          {status === 'active' ? 'Active' : roleLabel(status)}
        </Chip>
      );
    },
  },
];

/**
 * Access → People: who can open this company, with their roles. Inviting
 * creates the person's ERP account (`createUserWithDetails`) under the email
 * they use for LinearBits, so the workspace shows up in their account at once.
 * An email that already has an ERP account gets a company invitation instead,
 * which its owner accepts from the workspace picker (`/api/erp/invitations/accept`).
 * The search and page live in the URL (`?q=`, `?page=`); `n` invites, `j`/`k`
 * and Enter open a person.
 */
export default function PeoplePage() {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const companyId = useErpCompanyId();
  const callerRole = useErpRole();
  const navigate = useNavigate();
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const q = applied.trim();
  const [page, setPage] = usePageParam();
  const [accountType, setAccountType] = useState('all');
  const [role, setRole] = useState('');
  const [sort, setSort] = useState('default');
  const [invite, setInvite] = useState<InviteState>({ kind: 'closed' });
  const searchRef = useRef<HTMLInputElement>(null);
  const invitationsOn = !enabled || enabled.size === 0 || enabled.has('invitations');
  const canInvite = invitationsOn && can('invitation:create');

  const people = useErpResource(`access:people:${q}:${page - 1}`, (signal) =>
    callErpFunction<PeopleResponse | null>(
      'getUsers',
      { company_id: companyId ?? '', query: q, page, size: PAGE_SIZE },
      signal,
    ),
  );
  const source = people.data?.items ?? [];
  const total = people.data?.total ?? source.length;
  const ids = source.map((p) => p.id).filter(Boolean);
  const canSeeRoles = can('user_roles:view');
  const summaries = useErpResource(
    ids.length && canSeeRoles ? `access:people:roles:${ids.join(',')}` : null,
    (signal) =>
      callErpFunction<{ readonly items?: readonly AccessSummary[] | null } | null>(
        'listUserAccessSummaries',
        { user_ids: ids },
        signal,
      ),
  );
  const rolesById = useMemo(() => {
    const map = new Map<string, string[]>();
    if (!canSeeRoles) return map;
    for (const item of summaries.data?.items ?? []) {
      const names = (item.roles ?? [])
        .map((r) => heldRoleLabel(r.type ?? '', r.name ?? '', r.branches))
        .filter(Boolean);
      map.set(item.user_id, [...new Set(names)]);
    }
    return map;
  }, [canSeeRoles, summaries.data]);
  const roleOptions = [...new Set([...rolesById.values()].flat())].sort();
  const selectedRole = roleOptions.includes(role) ? role : '';
  const rows = useMemo(() => {
    const visible = source.filter((person) => {
      if (accountType !== 'all' && isTillOnly(person) !== (accountType === 'till')) return false;
      return !selectedRole || rolesById.get(person.id)?.includes(selectedRole);
    });
    if (sort === 'name') visible.sort((a, b) => personName(a).localeCompare(personName(b)));
    if (sort === 'email') visible.sort((a, b) => a.email.localeCompare(b.email));
    return visible;
  }, [accountType, rolesById, selectedRole, sort, source]);
  const tableColumns = useMemo(
    () => peopleColumns(rolesById).filter((column) => canSeeRoles || column.key !== 'role'),
    [canSeeRoles, rolesById],
  );
  const [hiddenColumns, setHiddenColumns] = useScreenPref<string>(
    `peopleHiddenColumns.${companyId ?? 'current'}`,
    '',
  );
  const optionalColumns = tableColumns.filter((column) => column.key !== 'full_name');
  const hidden = optionalColumns
    .filter((column) => hiddenColumns.split(',').includes(column.key))
    .map((column) => column.key);
  const firstVisit =
    people.data !== undefined &&
    !people.error &&
    !q &&
    page === 1 &&
    source.length === 0 &&
    total === 0;
  const canAdd = can('users:create') && Boolean(companyId);
  const openInvite = () => setInvite({ kind: 'form' });
  const clearSearch = () => setDraft('');
  const clearFilters = () => {
    setAccountType('all');
    setRole('');
  };
  const shortcuts = SHORTCUTS.filter((shortcut) => can(shortcut.permission));
  const cursor = useListCursor(rows, (p) => p.id, {
    onOpen: (p) => void navigate(personPath(p.id)),
  });

  return (
    <ErpPage
      size="default"
      icon={UsersIcon}
      eyebrow="People and access"
      title="People"
      description="Everyone who can open this company, and what they can do."
      actions={
        <RefreshButton
          loading={people.loading || summaries.loading}
          onClick={() => {
            people.reload();
            summaries.reload();
          }}
          updatedAt={people.updatedAt}
        />
      }
    >
      <ErpStack>
        {shortcuts.length > 0 && (
          <StudioQuickActions label="Access shortcuts" actions={shortcuts} />
        )}
        <ErpStack tight>
          <ErpToolbar
            label="Find people"
            sticky
            start={
              <SearchField
                value={draft}
                onChange={setDraft}
                inputRef={searchRef}
                label="Search people"
                placeholder="Search by name or email"
                className="max-w-sm min-w-[12rem] flex-1"
                slashFocus
              />
            }
            end={
              <>
                <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                  {people.data ? showingOf(source.length, total, 'person', 'people') : ''}
                </p>
                {people.data && !firstVisit && (
                  <FilterPopover
                    name="Hide columns"
                    title="Hide people columns"
                    options={optionalColumns}
                    activeOptions={hidden}
                    labelKey="header"
                    valueKey="key"
                    onSaveFilters={(keys) => setHiddenColumns(keys.join(','))}
                  />
                )}
                {canAdd && !firstVisit && (
                  <NewButton label="Invite a person" onClick={openInvite} />
                )}
              </>
            }
          />
          {source.length > 0 && (
            <ErpToolbar
              label="People on this page"
              start={
                <>
                  <select
                    aria-label="Account type on this page"
                    className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                    value={accountType}
                    onChange={(event) => setAccountType(event.target.value)}
                  >
                    <option value="all">All account types</option>
                    <option value="email">Email accounts</option>
                    <option value="till">Till only</option>
                  </select>
                  {roleOptions.length > 0 && (
                    <select
                      aria-label="Role on this page"
                      className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                      value={selectedRole}
                      onChange={(event) => setRole(event.target.value)}
                    >
                      <option value="">All roles</option>
                      {roleOptions.map((label) => (
                        <option key={label} value={label}>
                          {label}
                        </option>
                      ))}
                    </select>
                  )}
                  <select
                    aria-label="Sort people on this page"
                    className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                    value={sort}
                    onChange={(event) => setSort(event.target.value)}
                  >
                    <option value="default">Default order</option>
                    <option value="name">Name</option>
                    <option value="email">Email</option>
                  </select>
                </>
              }
              end={
                (selectedRole || accountType !== 'all') && (
                  <Btn size="xs" variant="quiet" onClick={clearFilters}>
                    Clear filters · {formatCount(rows.length)} of {formatCount(source.length)} on
                    this page
                  </Btn>
                )
              }
            />
          )}
          {people.data && people.lastError && (
            <RefreshFailed
              quiet
              what="the latest people"
              error={people.lastError}
              onRetry={people.reload}
            />
          )}
          {people.error && !people.data && (
            <LoadFailed
              title="People could not load"
              error={people.error}
              onRetry={people.reload}
            />
          )}
          {canSeeRoles && (summaries.error || summaries.lastError) && !people.error && (
            <div className="flex flex-wrap items-center gap-2 px-3 py-1.5" role="status">
              <span className={cn(chromeText.xs, 'text-ink3')}>
                Role summaries could not load; the Role column may be incomplete.
              </span>
              <RefreshButton
                label="Retry roles"
                loading={summaries.loading}
                onClick={summaries.reload}
              />
            </div>
          )}
          {firstVisit ? (
            <EmptyStatePresentational
              icon={UsersIcon}
              title={canAdd ? 'Invite your first person' : 'No people yet'}
              description="Everyone who can open this company shows here, with the roles they hold."
            >
              {canAdd && <NewButton label="Invite a person" onClick={openInvite} />}
            </EmptyStatePresentational>
          ) : (
            (people.data || !people.error) && (
              <DataTable
                label="People"
                columns={tableColumns.filter((column) => !hidden.includes(column.key))}
                rows={rows}
                rowKey={(p) => p.id}
                loading={people.loading}
                failed={Boolean(people.error && !people.data)}
                onRowActivate={(p) => void navigate(personPath(p.id))}
                activeKey={cursor.activeKey}
                empty={
                  source.length
                    ? { icon: <UsersIcon />, title: 'No people match these filters on this page' }
                    : q
                      ? noMatchesEmpty({
                          query: q,
                          onClear: clearSearch,
                          clearLabel: 'Clear the search',
                          title: 'No one matches that search',
                          hint: 'Try another name or email.',
                        })
                      : { icon: <UsersIcon />, title: 'No one to show here' }
                }
              />
            )
          )}
          <ListPager
            page={page}
            total={total}
            size={PAGE_SIZE}
            label="People pages"
            onPageChange={(next) => {
              clearFilters();
              setPage(next);
            }}
          />
        </ErpStack>
        {companyId && invitationsOn && can('invitation:view') && (
          <InvitationsPanel
            companyId={companyId}
            canRenew={canInvite}
            callerRole={callerRole}
            onRenewed={(invitation) => setInvite({ kind: 'renewed', invitation })}
            canRevoke={can('invitation:delete')}
            pageFailed={Boolean(people.error)}
            fallback={searchRef}
          />
        )}
      </ErpStack>
      {companyId && (
        <InviteSheet
          state={invite}
          callerRole={callerRole}
          companyId={companyId}
          canInvite={canInvite}
          onClose={() => setInvite({ kind: 'closed' })}
          onInvited={(invitation) => setInvite({ kind: 'invited', invitation })}
        />
      )}
    </ErpPage>
  );
}
