import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ShieldCheckIcon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useArchivedOnly } from '@erp/components/useArchivedOnly';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { COMPANY_ROLES, roleLabel } from '../lib/roles';
import { isSystemRole, roleName, text } from '../lib/roleRecords';
import { usePageParam } from '../lib/urlParams';
import { ListPager } from '../components/ListPager';
import { RoleDetail } from './RoleDetail';

const PAGE_SIZE = 25;
const LIST_FIELDS = [
  'id',
  'name',
  'role_name',
  'role_code',
  'base_role_type',
  'description',
  'is_system_role',
  'is_active',
];

const COLUMNS: readonly DataTableColumn<ErpRecord>[] = [
  {
    key: 'name',
    header: 'Role',
    render: (role) => <span className="font-medium text-ink">{roleName(role)}</span>,
  },
  {
    key: 'base_role_type',
    header: 'Based on',
    render: (role) => {
      const base = text(role['base_role_type']);
      return base ? roleLabel(base) : <span className="text-ink3">—</span>;
    },
  },
  {
    key: 'type',
    header: 'Type',
    render: (role) => (
      <Chip tone={isSystemRole(role) ? 'muted' : 'accent'} icon={null}>
        {isSystemRole(role) ? 'Built in' : 'Custom'}
      </Chip>
    ),
  },
  {
    key: 'status',
    header: 'Status',
    render: (role) => (
      <Chip tone={role['is_active'] === false ? 'muted' : 'good'} icon={null}>
        {role['is_active'] === false ? 'Inactive' : 'Active'}
      </Chip>
    ),
  },
];

const roleKey = (role: ErpRecord, i = 0) => String(role.id ?? i);

/**
 * Access → Roles: the workspace's custom roles, with permission editing and
 * deletion, and below them the built-in roles every company can give. The
 * search and page live in the URL; `j`/`k` and Enter open a role.
 */
export default function RolesPage() {
  const canCreate = useErpCan()('roles:create');
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const q = applied.trim();
  const [page, setPage] = usePageParam();
  const [open, setOpen] = useState<ErpRecord | null>(null);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () =>
    guard(() => {
      setDirty(false);
      setOpen(null);
    });

  const roles = useErpResource(`entity:Role:access:${q}:${page - 1}`, (signal) =>
    listEntities('Role', {
      page,
      size: PAGE_SIZE,
      q,
      sort: 'name',
      searchFields: ['name'],
      fields: LIST_FIELDS,
      signal,
    }),
  );
  const rows = roles.data?.items ?? [];
  const total = roles.data?.total ?? 0;
  const cursor = useListCursor(rows, roleKey, { onOpen: setOpen });
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);
  const clearSearch = () => setDraft('');
  const firstVisit =
    roles.data !== undefined &&
    !roles.error &&
    !q &&
    page === 1 &&
    rows.length === 0 &&
    total === 0;
  // Deleting a custom role archives it, so "your first" would be wrong after one was deleted.
  const past = useArchivedOnly('Role', firstVisit, { scope: 'access' });
  const hadRoles = past.allArchived;

  return (
    <ErpPage
      size="default"
      icon={ShieldCheckIcon}
      eyebrow="People and access"
      title="Roles"
      description="What each role lets a person see and do. Give people a role from People."
      actions={
        <RefreshButton loading={roles.loading} onClick={roles.reload} updatedAt={roles.updatedAt} />
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Find roles"
          sticky
          start={
            <SearchField
              value={draft}
              onChange={setDraft}
              label="Search roles"
              className="max-w-sm min-w-[12rem] flex-1"
              slashFocus
            />
          }
          end={
            <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
              {roles.data ? showingOf(rows.length, total, 'role') : ''}
            </p>
          }
        />
        {roles.error && (
          <LoadFailed title="Roles could not load" error={roles.error} onRetry={roles.reload} />
        )}
        {(roles.data || !roles.error) && (
          <div ref={listRef} className="erp-stacked-records">
            {firstVisit && past.checking ? (
              <Skeleton className="h-40" />
            ) : firstVisit ? (
              <EmptyStatePresentational
                icon={ShieldCheckIcon}
                title={
                  hadRoles
                    ? 'No custom roles now'
                    : canCreate
                      ? 'Create your first custom role'
                      : 'No custom roles yet'
                }
                description={
                  hadRoles
                    ? 'The custom roles made here were deleted. The built-in roles below suit most shops.'
                    : canCreate
                      ? 'The built-in roles below suit most shops. Make your own when none of them fits.'
                      : 'The built-in roles below suit most shops. Roles made for this workspace show here.'
                }
              >
                {canCreate && (
                  <ButtonLink to={erpModulePath('access', 'role-templates')} variant="primary">
                    Start from a template
                  </ButtonLink>
                )}
              </EmptyStatePresentational>
            ) : (
              <DataTable
                label="Roles"
                columns={COLUMNS}
                rows={rows}
                rowKey={roleKey}
                loading={roles.loading}
                failed={Boolean(roles.error)}
                onRowActivate={setOpen}
                activeKey={cursor.activeKey}
                empty={
                  q
                    ? noMatchesEmpty({
                        query: q,
                        onClear: clearSearch,
                        clearLabel: 'Clear the search',
                        title: 'No role matches that search',
                        hint: 'Try another role name.',
                      })
                    : { icon: <ShieldCheckIcon />, title: 'No roles to show here' }
                }
              />
            )}
          </div>
        )}
        <ListPager
          page={page}
          total={total}
          size={PAGE_SIZE}
          label="Role pages"
          onPageChange={setPage}
        />
        {!q && page === 1 && roles.data && !rows.some(isSystemRole) && (
          <ErpPanel title="Built-in roles" count={COMPANY_ROLES.length} padded landmark>
            <dl className="m-0 grid gap-x-4 gap-y-3 sm:grid-cols-2">
              {COMPANY_ROLES.map((role) => (
                <div key={role.value} className="min-w-0">
                  <dt className={cn(chromeText.sm, 'font-medium text-ink')}>{role.label}</dt>
                  <dd className={cn(chromeText.xs, 'm-0 text-ink3')}>{role.hint}</dd>
                </div>
              ))}
            </dl>
            <p className={cn(chromeText.xs, 'mt-3 mb-0 text-ink3')}>
              These cannot be changed.{' '}
              <Link
                to={erpModulePath('access', 'matrix')}
                className={cn(focusRing, 'text-[var(--eh-ink)] underline')}
              >
                See everything each one allows
              </Link>
            </p>
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
        open={open !== null}
        onClose={close}
        title={open ? roleName(open) : ''}
        subtitle="Role"
      >
        {open && (
          <RoleDetail
            key={roleKey(open)}
            role={open}
            onDirtyChange={setDirty}
            guard={guard}
            onDeleted={() => {
              rescue();
              setDirty(false);
              setOpen(null);
              roles.reload();
            }}
            onUpdated={roles.reload}
          />
        )}
      </Sheet>
      {prompt}
    </ErpPage>
  );
}
