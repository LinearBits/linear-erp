import { Link } from 'react-router-dom';
import { Building2Icon, LogOutIcon, MonitorSmartphoneIcon, ShieldCheckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { roleLabel } from '../roles';
import type { AssignmentRow } from '../lib/assignments';
import { deviceLabel } from '../lib/format';
import { assignmentColumns } from '../ui/assignmentColumns';
import { When } from '../ui/When';

export interface CompanyAccess {
  readonly company_id: string;
  readonly company_name?: string;
  readonly role?: string;
  readonly is_default?: boolean;
  readonly is_active?: boolean;
  readonly archived?: boolean;
}

export interface SessionRow {
  readonly id?: string;
  readonly owner_id?: string;
  readonly active: boolean;
  readonly ip_address?: string;
  readonly device_type?: string;
  readonly browser?: string;
  readonly os?: string;
  readonly last_activity?: string;
}

interface Loaded<T> {
  readonly rows: readonly T[];
  readonly loaded: boolean;
  readonly loading: boolean;
  readonly error: string | null | undefined;
  readonly reload: () => void;
}

/** The companies a member can open, with their role in each. */
export function CompanyAccessList({
  rows,
  loading,
  error,
  hidden = false,
  onRetry,
}: {
  readonly rows: readonly CompanyAccess[];
  readonly loading: boolean;
  readonly error: string | null | undefined;
  /** The viewer's role may not read another member's companies. */
  readonly hidden?: boolean;
  readonly onRetry: () => void;
}) {
  if (hidden) {
    return (
      <EmptyState
        icon={<Building2Icon />}
        title="Their companies are not visible to your role"
        hint="A workspace owner or admin sees which companies a member can open."
        className="py-6"
      />
    );
  }
  if (error) {
    return (
      <LoadFailed bare title="Their companies could not load" error={error} onRetry={onRetry} />
    );
  }
  if (loading) {
    return (
      <div
        role="status"
        aria-label="Loading companies"
        className="flex flex-col gap-2 p-[var(--erp-panel-pad,0.75rem)]"
      >
        <Skeleton className="h-5 w-full" />
        <Skeleton className="h-5 w-2/3" />
      </div>
    );
  }
  if (rows.length === 0) {
    return (
      <EmptyState
        icon={<Building2Icon />}
        title="No company yet"
        hint="Give them a role in a company to let them in."
        className="py-6"
      />
    );
  }
  return (
    <ul aria-label="Companies they can open" className="m-0 list-none divide-y divide-edge p-0">
      {rows.map((c) => (
        <li
          key={c.company_id}
          className="flex flex-wrap items-center gap-2 px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]"
        >
          <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
            {c.company_name || 'Company'}
          </span>
          {c.is_default && (
            <Chip tone="muted" icon={null}>
              Opens first
            </Chip>
          )}
          {c.role && (
            <Chip tone="accent" icon={null}>
              {roleLabel(c.role)}
            </Chip>
          )}
        </li>
      ))}
    </ul>
  );
}

/** Every role assignment a member holds, with a link to change them. */
export function PersonRolesSection({
  data,
  changeLink,
}: {
  readonly data: Loaded<AssignmentRow>;
  readonly changeLink: string;
}) {
  return (
    <ErpSection
      title="Role assignments"
      icon={ShieldCheckIcon}
      count={data.loaded ? data.rows.length : undefined}
      landmark
      actions={
        <Link
          to={changeLink}
          aria-label="Change their roles"
          className={cn(chromeText.xs, focusRing, 'text-[var(--eh-ink)] hover:underline')}
        >
          Change
        </Link>
      }
    >
      {data.error ? (
        <LoadFailed
          bare
          title="Their roles could not load"
          error={data.error}
          onRetry={data.reload}
        />
      ) : (
        <DataTable
          label="Role assignments"
          columns={assignmentColumns(new Date(), { leading: true })}
          rows={data.rows}
          rowKey={(row) => row.key}
          loading={data.loading}
          empty={{
            icon: <ShieldCheckIcon />,
            title: 'No role assignments',
            action: (
              <Link
                to={changeLink}
                className={cn(chromeText.sm, focusRing, 'text-[var(--eh-ink)] hover:underline')}
              >
                Give them a role
              </Link>
            ),
          }}
        />
      )}
    </ErpSection>
  );
}

/** Where a member is signed in; `onSignOut` (when allowed) ends one session or all of them. */
export function PersonSessionsSection({
  data,
  onSignOut,
}: {
  readonly data: Loaded<SessionRow>;
  readonly onSignOut: ((sessions: readonly SessionRow[]) => void) | undefined;
}) {
  const active = data.rows.filter((s) => s.active && s.id);
  const columns: DataTableColumn<SessionRow>[] = [
    { key: 'device', header: 'Device', render: deviceLabel },
    { key: 'ip', header: 'IP address', render: (row) => row.ip_address || '—' },
    {
      key: 'last',
      header: 'Last active',
      render: (row) => <When value={row.last_activity} show="relative" />,
    },
    {
      key: 'status',
      header: 'Status',
      render: (row) => (
        <Chip tone={row.active ? 'good' : 'muted'} icon={null}>
          {row.active ? 'Signed in' : 'Ended'}
        </Chip>
      ),
    },
    ...(onSignOut
      ? [
          {
            key: '__out',
            header: 'Sign out',
            headerHidden: true,
            align: 'right' as const,
            render: (row: SessionRow) =>
              row.active && row.id ? (
                <Btn
                  size="xs"
                  variant="danger"
                  aria-label={`Sign out on ${deviceLabel(row)}`}
                  onClick={() => onSignOut([row])}
                >
                  Sign out
                </Btn>
              ) : null,
          },
        ]
      : []),
  ];
  return (
    <ErpSection
      title="Sessions"
      icon={MonitorSmartphoneIcon}
      count={data.loaded ? data.rows.length : undefined}
      landmark
      actions={
        onSignOut && active.length > 1 ? (
          <Btn
            size="xs"
            variant="danger"
            icon={<LogOutIcon className="size-3.5" />}
            onClick={() => onSignOut(active)}
          >
            Sign out everywhere
          </Btn>
        ) : undefined
      }
    >
      {data.error ? (
        <LoadFailed
          bare
          title="Their sessions could not load"
          error={data.error}
          onRetry={data.reload}
        />
      ) : (
        <DataTable
          label="Sessions"
          columns={columns}
          rows={data.rows}
          rowKey={(row, i) => row.id ?? String(i)}
          loading={data.loading}
          empty={{ icon: <MonitorSmartphoneIcon />, title: 'No sessions in this company' }}
        />
      )}
    </ErpSection>
  );
}
