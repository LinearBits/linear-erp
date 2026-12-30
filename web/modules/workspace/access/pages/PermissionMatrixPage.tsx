import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Columns3Icon,
  Grid3x3Icon,
  HistoryIcon,
  LayoutTemplateIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpMenu } from '@erp/components/ErpMenu';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { roleLabel } from '../lib/roles';
import {
  buildMatrix,
  customRoleGrants,
  grants,
  grantSummary,
  indexGrants,
  MATRIX_ACTIONS,
  MATRIX_ACTION_LABELS,
  roleReach,
  type GrantIndex,
  type MatrixAction,
} from '../lib/permissionMatrix';
import { loadBuiltInRoles } from '../lib/builtInRoles';
import { isSystemRole, roleName, text } from '../lib/roleRecords';
import { parseRoleSettings } from '../lib/roleRules';
import { MatrixLegend, PermissionMatrixTable, type MatrixColumn } from './PermissionMatrixTable';

interface LoadedRole extends MatrixColumn {
  readonly active: boolean;
  readonly code: string;
}

const ROLE_FIELDS = ['id', 'name', 'role_name', 'base_role_type', 'is_system_role', 'is_active'];

/** The most roles compared when the URL names none. */
const MAX_DEFAULT = 10;

async function loadRoles(signal: AbortSignal): Promise<LoadedRole[]> {
  const [builtIn, page] = await Promise.all([
    loadBuiltInRoles(signal),
    collectPages(
      (page, size) =>
        listEntities('Role', { page, size, sort: 'name', fields: ROLE_FIELDS, signal }),
      { size: 100, maxPages: 10 },
    ),
  ]);
  if (page.truncated) throw new Error('The role list is incomplete. Refresh to compare all roles.');
  const candidates = page.items.filter((role) => !isSystemRole(role));
  const custom: LoadedRole[] = [];
  for (let start = 0; start < candidates.length; start += 6) {
    signal.throwIfAborted();
    const batch = await Promise.all(
      candidates.slice(start, start + 6).map(async (role): Promise<LoadedRole> => {
        const id = text(role.id);
        let index: GrantIndex = new Map();
        let unreadable = false;
        try {
          index = customRoleGrants(
            parseRoleSettings(
              await callErpFunction<Record<string, unknown> | null>(
                'getCustomRolePermissions',
                { role_id: id },
                signal,
              ),
            ),
          );
        } catch {
          unreadable = true;
        }
        return {
          id,
          name: roleName(role),
          code: '',
          system: false,
          active: role['is_active'] !== false,
          unreadable,
          index,
        };
      }),
    );
    custom.push(...batch);
  }
  return [
    ...builtIn.map(({ code, lines }): LoadedRole => ({
      id: code,
      name: roleLabel(code),
      code,
      system: true,
      active: true,
      unreadable: false,
      index: indexGrants(lines),
    })),
    ...custom,
  ];
}

function defaultSelection(roles: readonly LoadedRole[]): string[] {
  return roles
    .filter((r) => r.active)
    .map((r) => r.id)
    .slice(0, MAX_DEFAULT);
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
  const [action, setAction] = useQueryParam<MatrixAction | ''>('grant', '', {
    allowed: MATRIX_ACTIONS,
  });
  const [roleSearch, setRoleSearch] = useState('');
  const filter: RowFilter = only === 'diff' ? 'diff' : 'all';
  const roles = useReviewResource('access:matrix:roles', loadRoles);
  const all = useMemo(() => roles.data ?? [], [roles.data]);

  const chosenIds = useMemo(() => {
    const ids = rolesParam ? rolesParam.split(',').filter(Boolean) : defaultSelection(all);
    const available = new Set(all.map((r) => r.id));
    return [...new Set(ids)].filter((id) => available.has(id));
  }, [rolesParam, all]);
  const shown = useMemo(() => {
    const byId = new Map(all.map((r) => [r.id, r]));
    return chosenIds.flatMap((id) => byId.get(id) ?? []);
  }, [chosenIds, all]);
  const incomplete = shown.some((role) => role.unreadable);
  const readable = useMemo(() => shown.filter((role) => !role.unreadable), [shown]);
  const rows = useMemo(() => {
    const matches = buildMatrix(readable, { query, differencesOnly: filter === 'diff' });
    return action
      ? matches.filter((row) => row.cells.some((cell) => grants(cell, action)))
      : matches;
  }, [readable, query, filter, action]);
  const allRows = useMemo(() => buildMatrix(readable), [readable]);
  const differing = allRows.filter((r) => r.differs).length;
  const everything = shown.filter((r) => roleReach(r).everything).length;
  const customCount = all.filter((r) => !r.system).length;
  const matchingRoles = all.filter((role) =>
    role.name.toLowerCase().includes(roleSearch.trim().toLowerCase()),
  );
  const toggleRole = (id: string) => {
    const set = chosenIds.includes(id) ? chosenIds.filter((x) => x !== id) : [...chosenIds, id];
    setRolesParam(set.join(',') || '-');
  };

  const csvHeader = ['Area', ...shown.map((r) => r.name)];
  const csvRows = () =>
    rows.map((row) => [row.label, ...row.cells.map((cell) => grantSummary(cell))]);

  return (
    <ErpPage
      size="full"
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
            disabled={rows.length === 0 || incomplete || roles.loading || Boolean(roles.lastError)}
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
        {roles.data && roles.lastError && (
          <RefreshFailed quiet what="the roles" error={roles.lastError} onRetry={roles.reload} />
        )}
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
              value={incomplete ? '—' : formatCount(differing)}
              hint="Not every role shown grants the same"
              tone={differing > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="Full access"
              value={incomplete ? '—' : formatCount(everything)}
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
                <select
                  aria-label="Granted action"
                  className={cn(INPUT_CLS, 'erp-select max-w-full')}
                  value={action}
                  onChange={(event) =>
                    setAction((event.target.value as MatrixAction) || null, { push: true })
                  }
                >
                  <option value="">Any action</option>
                  {MATRIX_ACTIONS.map((key) => (
                    <option key={key} value={key}>
                      Allows {MATRIX_ACTION_LABELS[key].toLowerCase()}
                    </option>
                  ))}
                </select>
                <ErpMenu
                  label="Choose the roles shown"
                  icon={<Columns3Icon className="size-3.5" />}
                  text={`Roles (${formatCount(shown.length)})`}
                >
                  {() => (
                    <div className="flex max-h-80 w-64 flex-col gap-0.5 overflow-y-auto p-1">
                      <SearchField
                        label="Find a role"
                        placeholder="Find a role"
                        value={roleSearch}
                        onChange={setRoleSearch}
                      />
                      {matchingRoles.length === 0 && (
                        <p className={cn(chromeText.sm, 'p-2 text-ink3')}>No matching roles</p>
                      )}
                      {matchingRoles.map((role) => (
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
                            {role.system ? 'Built in' : role.active ? 'Custom' : 'Inactive'}
                          </span>
                        </label>
                      ))}
                      {shown.length > 0 && (
                        <Btn variant="quiet" onClick={() => setRolesParam('-')}>
                          Clear selection
                        </Btn>
                      )}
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
                          Restore default selection
                        </button>
                      )}
                    </div>
                  )}
                </ErpMenu>
              </>
            }
            end={<MatrixLegend />}
          />

          {incomplete && (
            <div className="flex flex-wrap items-center gap-2 text-warn" role="status">
              <span>
                Some permissions could not be read. Comparisons cover the readable roles only.
              </span>
              <RefreshButton
                label="Retry permissions"
                loading={roles.loading}
                onClick={roles.reload}
              />
            </div>
          )}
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
          ) : rows.length === 0 && (query.trim() || action) ? (
            <NoMatches
              query={query}
              onClear={() => {
                setQuery('');
                setAction(null);
                setOnly(null);
              }}
              title={
                query.trim() ? `No area matches “${query.trim()}”` : 'No areas match this action'
              }
              hint="Change the action or clear the area filters."
            />
          ) : rows.length === 0 ? (
            <EmptyState
              icon={<Grid3x3Icon />}
              title={
                incomplete
                  ? 'No differences in readable permissions'
                  : 'The roles shown agree everywhere'
              }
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
              resetKeys={[chosenIds.join(','), query, filter, action]}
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
