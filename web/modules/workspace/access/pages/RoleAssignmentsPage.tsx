import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Grid3x3, History, List, UserCog, UserPlus } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  assignmentRoleLabel,
  personLabel,
  personPath,
  readAssignmentDirectory,
  type AssignmentRow,
} from '../lib/assignments';
import { refreshAssignments, updateAssignments } from '../lib/assignmentActions';
import { errorText } from '../lib/format';
import { usePageParam } from '../lib/urlParams';
import { useListCursor } from '@erp/components/pageKeys';
import { assignmentColumns } from '../ui/assignmentColumns';
import { ListPager } from '../ui/ListPager';
import { AssignRoleSheet } from './AssignRoleSheet';
import { EditAssignmentSheet, type PendingAssignment } from './EditAssignmentSheet';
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
  { value: 'list', label: 'List', icon: List },
  { value: 'grid', label: 'People × roles', icon: Grid3x3 },
] as const;
type AssignmentView = (typeof VIEW_OPTIONS)[number]['value'];
const VIEWS = VIEW_OPTIONS.map((o) => o.value);

function assignmentListColumns(now: Date): DataTableColumn<AssignmentRow>[] {
  return [
    {
      key: 'person',
      header: 'Person',
      render: (row) => (
        <span className="flex min-w-0 flex-col">
          {row.userId ? (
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
  const toast = useToast();
  const can = useErpCan();
  const session = useErpSession();
  const companyId = session.status === 'ready' ? session.selection.companyId : '';
  const [status, setStatus] = useQueryParam<StatusFilter>('status', 'all', { allowed: STATUSES });
  const [view, setView] = useQueryParam<AssignmentView>('view', 'list', { allowed: VIEWS });
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const urlQuery = applied.trim();
  const [page, setPage] = usePageParam();
  const [assigning, setAssigning] = useState(false);
  const [editing, setEditing] = useState<AssignmentRow | null>(null);
  const [pending, setPending] = useState<PendingAssignment | null>(null);
  const [busy, setBusy] = useState(false);
  const canManage = can('access_control:manage');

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
  const rows = useMemo(() => dir?.rows ?? [], [dir]);
  const counts: Record<StatusFilter, number | undefined> = {
    all: dir?.total,
    active: dir?.active,
    pending: dir?.pending,
    inactive: dir ? Math.max(0, dir.total - dir.active - dir.pending) : undefined,
  };
  const now = new Date();
  const expiringSoon = rows.filter((r) => {
    const t = r.expiresAt ? new Date(r.expiresAt).getTime() : Number.NaN;
    return !Number.isNaN(t) && t > now.getTime() && t - now.getTime() < SOON_MS;
  }).length;

  const cursor = useListCursor(rows, (row) => row.key, {
    onOpen: setEditing,
    enabled: view === 'list' && canManage,
  });
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);

  const clearFilters = () => {
    setDraft('');
    setStatus(null, { resets: ['page'] });
  };
  const emptyList =
    urlQuery || status !== 'all'
      ? noMatchesEmpty({
          query: urlQuery,
          onClear: clearFilters,
          title: urlQuery ? 'No assignment matches that search' : 'No assignments in this state',
        })
      : {
          icon: <UserCog />,
          title: 'No assignments here',
          ...(canAssign
            ? {
                hint: 'Give someone a role to start. Press n.',
                action: (
                  <Btn
                    variant="primary"
                    icon={<UserPlus className="size-3.5" />}
                    onClick={() => setAssigning(true)}
                  >
                    Give someone a role
                  </Btn>
                ),
              }
            : {}),
        };

  const confirm = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      if (pending.kind === 'revoke') {
        await callErpFunction('revokeUserRoles', { assignment_ids: pending.row.ids });
        toast.push(
          `${personLabel(pending.row)} no longer has ${assignmentRoleLabel(pending.row)}`,
          'success',
        );
      } else {
        await updateAssignments(pending.row.ids, { is_active: false });
        toast.push(
          `${assignmentRoleLabel(pending.row)} is off for ${personLabel(pending.row)}`,
          'success',
        );
      }
      rescue();
      setPending(null);
      setEditing(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not save.'), 'error');
    } finally {
      refreshAssignments();
      setBusy(false);
    }
  };

  return (
    <ErpPage
      icon={UserCog}
      eyebrow="People and access"
      title="Role assignments"
      description="Who holds which role, in which company, and until when."
      actions={
        <>
          <ButtonLink
            to={`${erpModulePath('reports', 'audit-log')}?q=role&period=30d`}
            variant="quiet"
            icon={<History className="size-3.5" />}
          >
            Changes
          </ButtonLink>
          <RefreshButton
            loading={directory.loading}
            onClick={directory.reload}
            updatedAt={directory.updatedAt}
          />
          {canAssign && <NewButton label="Give a role" onClick={() => setAssigning(true)} />}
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
            <StatTile label="Assignments" value={formatCount(dir.total)} icon={UserCog} />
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
                  {dir ? showingOf(rows.length, dir.matched, 'assignment') : ''}
                </span>
                <ViewToggle
                  label="View"
                  options={VIEW_OPTIONS}
                  value={view}
                  onChange={(value) => setView(value, { push: true })}
                />
              </>
            }
          />
          {directory.error && (
            <LoadFailed
              title="Role assignments could not load"
              error={directory.error}
              onRetry={directory.reload}
            />
          )}
          {directory.error && !dir ? null : view === 'list' ? (
            <div ref={listRef} className="min-w-0">
              <DataTable
                label={LIST_LABEL}
                columns={assignmentListColumns(now)}
                rows={rows}
                rowKey={(row) => row.key}
                loading={directory.loading}
                failed={Boolean(directory.error)}
                onRowActivate={canManage ? setEditing : undefined}
                activeKey={cursor.activeKey}
                empty={emptyList}
              />
            </div>
          ) : (
            <ErpSection
              title="People × roles"
              icon={Grid3x3}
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
                  onOpen={(row) => canManage && setEditing(row)}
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
            onPageChange={setPage}
          />
        </ErpStack>
      </ErpStack>
      {companyId && (
        <AssignRoleSheet
          open={assigning}
          onClose={() => setAssigning(false)}
          companyId={companyId}
        />
      )}
      {editing && (
        <EditAssignmentSheet
          key={editing.key}
          row={editing}
          onClose={() => setEditing(null)}
          onAsk={setPending}
        />
      )}
      <ConfirmDialog
        open={pending !== null}
        title={pending?.kind === 'revoke' ? 'Remove this role?' : 'Turn this role off?'}
        body={
          pending
            ? pending.kind === 'revoke'
              ? `${personLabel(pending.row)} loses ${assignmentRoleLabel(pending.row)} at once. The record stays in the audit trail.`
              : `${personLabel(pending.row)} loses ${assignmentRoleLabel(pending.row)} until it is turned back on.`
            : ''
        }
        confirmLabel={pending?.kind === 'revoke' ? 'Remove' : 'Turn off'}
        busy={busy}
        onConfirm={() => void confirm()}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}
