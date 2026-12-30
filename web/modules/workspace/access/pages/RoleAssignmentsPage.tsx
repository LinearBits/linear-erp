import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Grid3x3Icon, HistoryIcon, ListIcon, UserCogIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  assignmentRoleLabel,
  assignmentState,
  gridRoleKey,
  personLabel,
  personPath,
  readAssignmentDirectory,
  type AssignmentRow,
} from '../lib/assignments';
import { usePageParam } from '../lib/urlParams';
import { useListCursor } from '@erp/components/pageKeys';
import { assignmentColumns } from '../components/assignmentColumns';
import { ListPager } from '../components/ListPager';
import { AssignRoleSheet } from './AssignRoleSheet';
import { AssignmentEditor } from './AssignmentEditor';
import { PeopleRoleGrid } from './PeopleRoleGrid';

const PAGE_SIZE = 50;
const LIST_LABEL = 'Role assignments';
const SOON_MS = 14 * 86_400_000;
const STATUSES = ['all', 'active', 'pending', 'inactive'] as const;
type StatusFilter = (typeof STATUSES)[number];
const STATUS_LABELS: Record<StatusFilter, string> = {
  all: 'All',
  active: 'Active',
  pending: 'Waiting',
  inactive: 'Turned off',
};
const VIEW_OPTIONS = [
  { value: 'list', label: 'List', icon: ListIcon },
  { value: 'grid', label: 'People × roles', icon: Grid3x3Icon },
] as const;
type AssignmentView = (typeof VIEW_OPTIONS)[number]['value'];
const VIEWS = VIEW_OPTIONS.map((o) => o.value);

function assignmentListColumns(now: Date, canPeople: boolean): DataTableColumn<AssignmentRow>[] {
  return [
    {
      key: 'person',
      header: 'Person',
      render: (row) => (
        <span className="flex min-w-0 flex-col">
          {canPeople && row.userId ? (
            <Link
              to={personPath(row.userId)}
              onClick={(e) => e.stopPropagation()}
              className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
            >
              {personLabel(row)}
            </Link>
          ) : (
            <span className="truncate font-medium text-ink">{personLabel(row)}</span>
          )}
          {row.email && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>{row.email}</span>
          )}
        </span>
      ),
    },
    ...assignmentColumns(now),
  ];
}

/**
 * `/erp/access/assignments`: who holds which role, in which company, and
 * until when (`listRoleAssignments`). A list or a people × roles grid
 * (`?view=grid`); status, search and page live in the URL. Managers give a
 * role (`assignUserRole`), change or end one (`updateUserRoleAssignment`),
 * approve a waiting one, and remove one (`revokeUserRoles`, kept for audit).
 */
export default function RoleAssignmentsPage() {
  const can = useErpCan();
  const companyId = useErpCompanyId() ?? '';
  const [status, setStatus] = useQueryParam<StatusFilter>('status', 'all', { allowed: STATUSES });
  const [view, setView] = useQueryParam<AssignmentView>('view', 'list', { allowed: VIEWS });
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const urlQuery = applied.trim();
  const [page, setPage] = usePageParam();
  const [timing, setTiming] = useState('');
  const [scope, setScope] = useState('');
  const [role, setRole] = useState('');
  const [assigning, setAssigning] = useState(false);
  const [editing, setEditing] = useState<AssignmentRow | null>(null);
  const canManage = can('access_control:manage');
  const canPeople = can('users:view');

  const canAssign = canManage && Boolean(companyId);

  const directory = useErpResource(
    `access:assignments:${status}:${urlQuery}:${page}`,
    async (signal) =>
      readAssignmentDirectory(
        await callErpFunction(
          'listRoleAssignments',
          { status, search: urlQuery, page, size: PAGE_SIZE },
          signal,
        ),
      ),
  );
  const dir = directory.data;
  const source = useMemo(() => dir?.rows ?? [], [dir]);
  const counts: Record<StatusFilter, number | undefined> = {
    all: dir?.total,
    active: dir?.active,
    pending: dir?.pending,
    inactive: dir ? Math.max(0, dir.total - dir.active - dir.pending) : undefined,
  };
  const now = new Date();
  const endsSoon = (r: AssignmentRow) => {
    const t = r.expiresAt ? new Date(r.expiresAt).getTime() : Number.NaN;
    return (
      r.effective &&
      assignmentState(r, now) === 'active' &&
      t > now.getTime() &&
      t - now.getTime() <= SOON_MS
    );
  };
  const expiringSoon = source.filter(endsSoon).length;
  const roleOptions = new Map(source.map((row) => [gridRoleKey(row), assignmentRoleLabel(row)]));
  const selectedRole = roleOptions.has(role) ? role : '';
  const rows = source.filter((row) => {
    if (selectedRole && gridRoleKey(row) !== selectedRole) return false;
    if (scope === 'branches' && !row.warehouseIds.length) return false;
    if (scope === 'company' && (row.warehouseIds.length || !row.companyId)) return false;
    if (scope === 'workspace' && (row.warehouseIds.length || row.companyId)) return false;
    if (timing === 'soon') return endsSoon(row);
    if (timing === 'scheduled') return assignmentState(row, now) === 'scheduled';
    if (timing === 'permanent') return !row.expiresAt && row.effective;
    return true;
  });

  const cursor = useListCursor(rows, (row) => row.key, {
    onOpen: setEditing,
    enabled: view === 'list' && canManage,
  });
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);

  const clearPageFilters = () => {
    setTiming('');
    setScope('');
    setRole('');
  };
  const clearFilters = () => {
    clearPageFilters();
    setDraft('');
    setStatus(null, { resets: ['page'] });
  };
  const openAssign = () => setAssigning(true);
  const firstVisit = !directory.error && dir?.total === 0 && status === 'all' && !urlQuery;
  const emptyList = source.length
    ? { icon: <UserCogIcon />, title: 'No assignments match these filters on this page' }
    : urlQuery || status !== 'all'
      ? noMatchesEmpty({
          query: urlQuery,
          onClear: clearFilters,
          title: urlQuery ? 'No assignment matches that search' : 'No assignments in this state',
        })
      : { icon: <UserCogIcon />, title: 'No assignments here' };

  return (
    <ErpPage
      size="large"
      icon={UserCogIcon}
      eyebrow="People and access"
      title="Role assignments"
      description="Who holds which role, in which company, and until when."
      actions={
        <>
          {can('audit_logs:view') && (
            <ButtonLink
              to={`${erpModulePath('reports', 'audit-log')}?q=role&period=30d`}
              variant="quiet"
              icon={<HistoryIcon className="size-3.5" />}
            >
              Changes
            </ButtonLink>
          )}
          <RefreshButton
            loading={directory.loading}
            onClick={directory.reload}
            updatedAt={directory.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {dir ? (
          <KpiRow
            label="Assignments at a glance"
            className="xl:grid-cols-4"
            busy={directory.loading}
          >
            <StatTile label="Assignments" value={formatCount(dir.total)} icon={UserCogIcon} />
            <StatTile label="Active" value={formatCount(dir.active)} tone="good" />
            <StatTile
              label="Waiting for approval"
              value={formatCount(dir.pending)}
              tone={dir.pending > 0 ? 'warn' : 'neutral'}
              to={`${erpModulePath('access', 'assignments')}?status=pending`}
            />
            <StatTile
              label="Ending within 2 weeks"
              value={formatCount(expiringSoon)}
              hint="On this page"
              tone={expiringSoon > 0 ? 'warn' : 'neutral'}
            />
          </KpiRow>
        ) : (
          !directory.error && <KpiStripSkeleton count={4} />
        )}
        <ErpStack tight>
          <ErpToolbar
            label="Filter assignments"
            sticky
            start={
              <>
                <Segments
                  label="State"
                  value={status}
                  onChange={(value) => setStatus(value, { push: true, resets: ['page'] })}
                  options={STATUSES.map((value) => ({
                    value,
                    label: STATUS_LABELS[value],
                    count: counts[value],
                    ...(value === 'pending' ? { tone: 'warn' as const } : {}),
                  }))}
                />
                <SearchField
                  value={draft}
                  onChange={setDraft}
                  label="Search by person, email or role"
                  placeholder="Search people or roles"
                  className="max-w-xs min-w-[12rem] flex-1"
                  slashFocus
                />
              </>
            }
            end={
              <>
                <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                  {dir ? showingOf(source.length, dir.matched, 'assignment') : ''}
                </span>
                <ViewToggle
                  label="View"
                  options={VIEW_OPTIONS}
                  value={view}
                  onChange={(value) => setView(value, { push: true })}
                />
                {canAssign && !firstVisit && <NewButton label="Give a role" onClick={openAssign} />}
              </>
            }
          />
          {source.length > 0 && (
            <ErpToolbar
              label="Assignments on this page"
              start={
                <>
                  <select
                    aria-label="Role on this page"
                    className={cn(INPUT_CLS, 'erp-select w-48 max-w-full')}
                    value={selectedRole}
                    onChange={(event) => setRole(event.target.value)}
                  >
                    <option value="">All roles</option>
                    {[...roleOptions].map(([key, label]) => (
                      <option key={key} value={key}>
                        {label}
                      </option>
                    ))}
                  </select>
                  <select
                    aria-label="Access scope on this page"
                    className={cn(INPUT_CLS, 'erp-select w-48 max-w-full')}
                    value={scope}
                    onChange={(event) => setScope(event.target.value)}
                  >
                    <option value="">All scopes</option>
                    <option value="branches">Selected branches</option>
                    <option value="company">One whole company</option>
                    <option value="workspace">Every company</option>
                  </select>
                  <select
                    aria-label="Timing on this page"
                    className={cn(INPUT_CLS, 'erp-select w-48 max-w-full')}
                    value={timing}
                    onChange={(event) => setTiming(event.target.value)}
                  >
                    <option value="">All dates</option>
                    <option value="soon">Ending within 2 weeks</option>
                    <option value="scheduled">Starts later</option>
                    <option value="permanent">Active without expiry</option>
                  </select>
                </>
              }
              end={
                (scope || selectedRole || timing) && (
                  <Btn size="xs" variant="quiet" onClick={clearPageFilters}>
                    Clear filters · {formatCount(rows.length)} of {formatCount(source.length)} on
                    this page
                  </Btn>
                )
              }
            />
          )}
          {dir && directory.lastError && (
            <RefreshFailed
              quiet
              what="the latest assignments"
              error={directory.lastError}
              onRetry={directory.reload}
            />
          )}
          {directory.error && !dir && (
            <LoadFailed
              title="Role assignments could not load"
              error={directory.error}
              onRetry={directory.reload}
            />
          )}
          {firstVisit ? (
            <div ref={listRef} className="min-w-0">
              <EmptyStatePresentational
                icon={UserCogIcon}
                title={canAssign ? 'Give someone their first role' : 'No role assignments yet'}
                description="Who holds which role, in which company, and until when shows here."
              >
                {canAssign && <NewButton label="Give a role" onClick={openAssign} />}
              </EmptyStatePresentational>
            </div>
          ) : directory.error && !dir ? null : view === 'list' ? (
            <div ref={listRef} className="min-w-0">
              <DataTable
                label={LIST_LABEL}
                columns={assignmentListColumns(now, canPeople)}
                rows={rows}
                rowKey={(row) => row.key}
                loading={directory.loading}
                failed={Boolean(directory.error && !dir)}
                onRowActivate={canManage ? setEditing : undefined}
                activeKey={cursor.activeKey}
                empty={emptyList}
              />
            </div>
          ) : (
            <ErpSection
              title="People × roles"
              icon={Grid3x3Icon}
              description="This page’s assignments: one row per person, one column per role."
              landmark
              resetKeys={[status, urlQuery, page]}
            >
              {!dir ? (
                <div
                  role="status"
                  aria-label="Loading the grid"
                  className="flex flex-col gap-1.5 p-[var(--erp-panel-pad,0.75rem)]"
                >
                  {[0, 1, 2, 3].map((i) => (
                    <Skeleton key={i} className="h-7 w-full" />
                  ))}
                </div>
              ) : (
                <PeopleRoleGrid
                  rows={rows}
                  canPeople={canPeople}
                  onOpen={canManage ? setEditing : undefined}
                  empty={emptyList}
                />
              )}
            </ErpSection>
          )}
          <ListPager
            page={page}
            total={dir?.matched ?? 0}
            size={PAGE_SIZE}
            label="Assignment pages"
            onPageChange={(next) => {
              clearPageFilters();
              setPage(next);
            }}
          />
        </ErpStack>
      </ErpStack>
      {companyId && (
        <AssignRoleSheet
          open={assigning && canAssign}
          onClose={() => setAssigning(false)}
          companyId={companyId}
        />
      )}
      {canManage && (
        <AssignmentEditor row={editing} onClose={() => setEditing(null)} onRemoved={rescue} />
      )}
    </ErpPage>
  );
}
