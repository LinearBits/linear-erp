import { useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { KeyRoundIcon, ShieldCheckIcon, UsersIcon, WebhookIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyStatePresentational } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCompanyId, useErpRole } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { CopyButton } from '@erp/components/CopyButton';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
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

interface Person {
  readonly id: string;
  readonly email: string;
  readonly full_name?: string;
  readonly status?: string;
}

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

const peopleColumns = (
  rolesById: ReadonlyMap<string, readonly string[]>,
): DataTableColumn<Person>[] => [
  {
    key: 'full_name',
    header: 'Name',
    render: (p) => (
      <span className="font-medium text-ink">{p.full_name?.trim() || p.email.split('@')[0]}</span>
    ),
  },
  {
    key: 'email',
    header: 'Email',
    // A till-only person has no mailbox: the stored address is a placeholder.
    render: (p) =>
      p.email.endsWith('@pos.local') ? (
        'Till only'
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
        <span className="flex flex-wrap gap-1">
          {names.map((name) => (
            <Chip key={name} tone="accent" icon={null}>
              {name}
            </Chip>
          ))}
        </span>
      );
    },
  },
  {
    key: 'status',
    header: 'Status',
    render: (p) => {
      const status = (p.status ?? 'active').toLowerCase();
      return (
        <Chip tone={status === 'active' ? 'good' : 'muted'} icon={null}>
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
  const rows = people.data?.items ?? [];
  const total = people.data?.total ?? rows.length;
  const ids = rows.map((p) => p.id).filter(Boolean);
  const summaries = useErpResource(
    ids.length && can('user_roles:view') ? `access:people:roles:${ids.join(',')}` : null,
    (signal) =>
      callErpFunction<{ readonly items?: readonly AccessSummary[] | null } | null>(
        'listUserAccessSummaries',
        { user_ids: ids },
        signal,
      ),
  );
  const rolesById = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const item of summaries.data?.items ?? []) {
      const names = (item.roles ?? [])
        .map((r) => heldRoleLabel(r.type ?? '', r.name ?? '', r.branches))
        .filter(Boolean);
      map.set(item.user_id, [...new Set(names)]);
    }
    return map;
  }, [summaries.data]);
  const tableColumns = useMemo(() => peopleColumns(rolesById), [rolesById]);
  const firstVisit =
    people.data !== undefined &&
    !people.error &&
    !q &&
    page === 1 &&
    rows.length === 0 &&
    total === 0;
  const canAdd = can('users:create') && Boolean(companyId);
  const openInvite = () => setInvite({ kind: 'form' });
  const clearSearch = () => setDraft('');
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
        <>
          <RefreshButton
            loading={people.loading || summaries.loading}
            onClick={() => {
              people.reload();
              summaries.reload();
            }}
            updatedAt={people.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Access shortcuts"
          actions={
            [
              {
                id: 'roles',
                label: 'Roles',
                icon: ShieldCheckIcon,
                to: erpModulePath('access', 'roles'),
              },
              {
                id: 'matrix',
                label: 'Permission matrix',
                icon: ShieldCheckIcon,
                to: erpModulePath('access', 'matrix'),
              },
              {
                id: 'sessions',
                label: 'Sessions',
                icon: UsersIcon,
                to: erpModulePath('access', 'sessions'),
              },
              {
                id: 'keys',
                label: 'API keys',
                icon: KeyRoundIcon,
                to: erpModulePath('access', 'api-keys'),
              },
              {
                id: 'webhooks',
                label: 'Webhooks',
                icon: WebhookIcon,
                to: erpModulePath('access', 'webhooks'),
              },
              ...(can('pos:manage')
                ? [
                    {
                      id: 'till-staff',
                      label: 'Till staff',
                      icon: UsersIcon,
                      to: erpModulePath('pos', 'staff'),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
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
                  {people.data ? showingOf(rows.length, total, 'person', 'people') : ''}
                </p>
                {canAdd && !firstVisit && (
                  <NewButton label="Invite a person" onClick={openInvite} />
                )}
              </>
            }
          />
          {people.error && (
            <LoadFailed
              title="People could not load"
              error={people.error}
              onRetry={people.reload}
            />
          )}
          {summaries.error && !people.error && (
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
                columns={tableColumns}
                rows={rows}
                rowKey={(p) => p.id}
                loading={people.loading}
                failed={Boolean(people.error)}
                onRowActivate={(p) => void navigate(personPath(p.id))}
                activeKey={cursor.activeKey}
                empty={
                  q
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
            onPageChange={setPage}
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
