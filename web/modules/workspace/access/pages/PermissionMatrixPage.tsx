import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  Columns3Icon,
  Grid3x3Icon,
  HistoryIcon,
  LayoutTemplateIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpMenu } from '@erp/components/ErpMenu';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { roleLabel, summarizePermissions } from '../roles';
import { buildMatrix, grantSummary, indexGrants, roleReach } from '../lib/permissionMatrix';
import { text } from '../lib/roleRecords';
import { MatrixLegend, PermissionMatrixTable, type MatrixColumn } from './PermissionMatrixTable';

interface LoadedRole extends MatrixColumn {
  readonly active: boolean;
  readonly code: string;
}

const ROLE_FIELDS = [
  'id',
  'name',
  'role_name',
  'role_code',
  'base_role_type',
  'is_system_role',
  'is_active',
  'permissions',
];

/** Built-in roles shown first when the URL names none: the ones a company hands out. */
const DEFAULT_CODES = [
  'company_admin',
  'manager',
  'supervisor',
  'accountant',
  'inventory_manager',
  'cashier',
  'sales_rep',
  'inventory_staff',
  'read_only',
];
const MAX_DEFAULT = 10;

async function loadRoles(signal: AbortSignal): Promise<LoadedRole[]> {
  const page = await listEntities('Role', {
    page: 1,
    size: 100,
    sort: 'name',
    fields: ROLE_FIELDS,
    signal,
  });
  return Promise.all(
    page.items.map(async (role: ErpRecord): Promise<LoadedRole> => {
      const id = text(role.id);
      const system = role['is_system_role'] === true;
      const code = text(role['role_code']).toLowerCase();
      const name =
        text(role['name']) || text(role['role_name']) || (code ? roleLabel(code) : 'Role');
      let lines = summarizePermissions(role['permissions']);
      let unreadable = false;
      // Custom roles keep their grants as RolePermission rows, not on the role.
      if (lines.length === 0 && !system && id) {
        try {
          const custom = await callErpFunction<{ readonly permissions?: unknown } | null>(
            'getCustomRolePermissions',
            { role_id: id },
            signal,
          );
          lines = summarizePermissions(custom?.permissions);
        } catch {
          unreadable = true;
        }
      }
      return {
        id,
        name,
        code,
        system,
        active: role['is_active'] !== false,
        unreadable,
        index: indexGrants(lines),
      };
    }),
  );
}

function defaultSelection(roles: readonly LoadedRole[]): string[] {
  const active = roles.filter((r) => r.active);
  const builtIn = DEFAULT_CODES.map((code) => active.find((r) => r.system && r.code === code))
    .filter((r): r is LoadedRole => !!r)
    .map((r) => r.id);
  const custom = active.filter((r) => !r.system).map((r) => r.id);
  return [...builtIn, ...custom].slice(0, MAX_DEFAULT);
}

type RowFilter = 'all' | 'diff';

/**
 * `/erp/access/matrix`: every role side by side, one row per area of the
 * ERP, with a dot per view / create / edit / delete. Read-only: roles change
 * in Roles, people's roles in Role assignments. The columns, the search and
 * the "only differences" filter live in the URL.
 */
export default function PermissionMatrixPage() {
  const [query, setQuery] = useQueryText('q');
  const [only, setOnly] = useQueryParam<'' | 'diff'>('only', '', { allowed: ['diff'] });
  const [rolesParam, setRolesParam] = useQueryParam('roles', '');
  const filter: RowFilter = only === 'diff' ? 'diff' : 'all';
  const roles = useErpResource('access:matrix:roles', loadRoles);
  const all = useMemo(() => roles.data ?? [], [roles.data]);

  const chosenIds = useMemo(() => {
    const ids = rolesParam ? rolesParam.split(',').filter(Boolean) : defaultSelection(all);
    return ids.filter((id) => all.some((r) => r.id === id));
  }, [rolesParam, all]);
  const shown = useMemo(() => {
    const byId = new Map(all.map((r) => [r.id, r]));
    return chosenIds.flatMap((id) => byId.get(id) ?? []);
  }, [chosenIds, all]);
  const rows = useMemo(
    () => buildMatrix(shown, { query, differencesOnly: filter === 'diff' }),
    [shown, query, filter],
  );
  const allRows = useMemo(() => buildMatrix(shown), [shown]);
  const differing = allRows.filter((r) => r.differs).length;
  const everything = shown.filter((r) => roleReach(r).everything).length;
  const customCount = all.filter((r) => !r.system).length;
  const toggleRole = (id: string) => {
    const set = chosenIds.includes(id) ? chosenIds.filter((x) => x !== id) : [...chosenIds, id];
    setRolesParam(set.join(',') || null);
  };

  const csvHeader = ['Area', ...shown.map((r) => r.name)];
  const csvRows = () =>
    rows.map((row) => [row.label, ...row.cells.map((cell) => grantSummary(cell))]);

  return (
    <ErpPage
      icon={Grid3x3Icon}
      eyebrow="People and access"
      title="Permission matrix"
      description="What each role can see and change, side by side. A dot each for view, create, edit and delete."
      actions={
        <>
          <ButtonLink
            to={`${erpModulePath('reports', 'audit-log')}?q=role&period=30d`}
            variant="quiet"
            icon={<HistoryIcon className="size-3.5" />}
          >
            Role changes
          </ButtonLink>
          <ButtonLink
            to={erpModulePath('access', 'role-templates')}
            variant="quiet"
            icon={<LayoutTemplateIcon className="size-3.5" />}
          >
            Role templates
          </ButtonLink>
          <ReportCsvButton
            title="Permission matrix"
            header={csvHeader}
            rows={csvRows}
            disabled={rows.length === 0}
          />
          <RefreshButton
            loading={roles.loading}
            onClick={roles.reload}
            updatedAt={roles.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {roles.data ? (
          <KpiRow label="Matrix at a glance" className="xl:grid-cols-4" busy={roles.loading}>
            <StatTile
              label="Roles shown"
              value={`${formatCount(shown.length)} of ${formatCount(all.length)}`}
              hint={`${formatCount(customCount)} custom`}
              icon={ShieldCheckIcon}
            />
            <StatTile
              label="Areas"
              value={formatCount(allRows.length)}
              hint="Granted by any role shown"
            />
            <StatTile
              label="Areas that differ"
              value={formatCount(differing)}
              hint="Not every role shown grants the same"
              tone={differing > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="Full access"
              value={formatCount(everything)}
              hint="Roles that hold every area"
              tone={everything > 0 ? 'warn' : 'good'}
            />
          </KpiRow>
        ) : (
          !roles.error && <KpiStripSkeleton count={4} />
        )}
        <ErpStack tight>
          <ErpToolbar
            label="Filter the matrix"
            sticky
            print="params"
            start={
              <>
                <SearchField
                  value={query}
                  onChange={setQuery}
                  label="Search areas"
                  printLabel="Areas"
                  placeholder="Search areas"
                  className="max-w-xs min-w-[12rem] flex-1"
                  slashFocus
                />
                <Segments
                  label="Rows"
                  value={filter}
                  onChange={(value) => setOnly(value === 'diff' ? 'diff' : null, { push: true })}
                  options={[
                    { value: 'all', label: 'Every area', count: allRows.length },
                    { value: 'diff', label: 'Only differences', count: differing, tone: 'warn' },
                  ]}
                />
                <ErpMenu
                  label="Choose the roles shown"
                  icon={<Columns3Icon className="size-3.5" />}
                  text={`Roles (${formatCount(shown.length)})`}
                >
                  {() => (
                    <div className="flex max-h-80 w-64 flex-col gap-0.5 overflow-y-auto p-1">
                      {all.map((role) => (
                        <label
                          key={role.id}
                          className={cn(
                            chromeText.sm,
                            'flex cursor-pointer items-center gap-2 rounded px-2 py-1 hover:bg-panel2',
                          )}
                        >
                          <input
                            type="checkbox"
                            className="erp-check accent-[var(--eh)]"
                            checked={chosenIds.includes(role.id)}
                            onChange={() => toggleRole(role.id)}
                          />
                          <span className="min-w-0 flex-1 truncate text-ink">{role.name}</span>
                          <span className={cn(chromeText.xs, 'text-ink3')}>
                            {role.system ? 'Built in' : 'Custom'}
                          </span>
                        </label>
                      ))}
                      {rolesParam && (
                        <button
                          tabIndex={0}
                          type="button"
                          className={cn(
                            chromeText.xs,
                            focusRing,
                            'rounded px-2 py-1 text-start text-[var(--eh-ink)] hover:underline',
                          )}
                          onClick={() => setRolesParam(null)}
                        >
                          Back to the usual roles
                        </button>
                      )}
                    </div>
                  )}
                </ErpMenu>
              </>
            }
            end={<MatrixLegend />}
          />

          {roles.error && !roles.data ? (
            <LoadFailed
              title="The roles could not load"
              error={roles.error}
              onRetry={roles.reload}
            />
          ) : !roles.data ? (
            <div role="status" className="flex flex-col gap-1.5" aria-label="Loading the matrix">
              {[0, 1, 2, 3, 4, 5].map((i) => (
                <Skeleton key={i} className="h-7 w-full" />
              ))}
            </div>
          ) : shown.length === 0 ? (
            <EmptyState
              icon={<Columns3Icon />}
              title="No roles chosen"
              hint="Pick the roles to compare from Roles above."
              action={
                rolesParam ? (
                  <Btn variant="quiet" onClick={() => setRolesParam(null)}>
                    Back to the usual roles
                  </Btn>
                ) : undefined
              }
            />
          ) : rows.length === 0 && query.trim() ? (
            <NoMatches
              query={query}
              onClear={() => {
                setQuery('');
                setOnly(null);
              }}
              title={`No area matches “${query.trim()}”`}
              hint="Try another word, like sale or invoice."
            />
          ) : rows.length === 0 ? (
            <EmptyState
              icon={<Grid3x3Icon />}
              title="The roles shown agree everywhere"
              hint="Show every area instead."
              action={
                <Btn variant="quiet" onClick={() => setOnly(null)}>
                  Show every area
                </Btn>
              }
            />
          ) : (
            <PanelBoundary
              what="the permission matrix"
              resetKeys={[chosenIds.join(','), query, filter]}
            >
              <PermissionMatrixTable roles={shown} rows={rows} />
            </PanelBoundary>
          )}
        </ErpStack>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          A role with access to everything shows “All” on every row. To change what a role can do,
          open it in{' '}
          <Link
            className={cn(focusRing, 'text-[var(--eh-ink)] underline')}
            to={erpModulePath('access', 'roles')}
          >
            Roles
          </Link>
          ; to change who holds it, use{' '}
          <Link
            className={cn(focusRing, 'text-[var(--eh-ink)] underline')}
            to={erpModulePath('access', 'assignments')}
          >
            Role assignments
          </Link>
          .
        </p>
      </ErpStack>
    </ErpPage>
  );
}
