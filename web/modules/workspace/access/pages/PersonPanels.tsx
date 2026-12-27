import {
  Building2Icon,
  LogOutIcon,
  MonitorSmartphoneIcon,
  PlusIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { roleLabel } from '../lib/roles';
import { assignmentRoleLabel, type AssignmentRow } from '../lib/assignments';
import { deviceLabel } from '../lib/format';
import { assignmentColumns } from '../components/assignmentColumns';
import { When } from '../components/When';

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

/** The companies a member can open, with their roles in each. */
export function CompanyAccessList({
  rows,
  roles = [],
  loading,
  error,
  hidden = false,
  onRetry,
}: {
  readonly rows: readonly CompanyAccess[];
  /** Their roles as the viewer may read them; without them, the one the company names. */
  readonly roles?: readonly AssignmentRow[];
  readonly loading: boolean;
  readonly error: string | null | undefined;
  /** The viewer's role may not read another member's companies. */
  readonly hidden?: boolean;
  readonly onRetry: () => void;
}) {
  const rolesIn = (company: CompanyAccess): readonly string[] => {
    const held = roles
      .filter((r) => r.effective && (!r.companyId || r.companyId === company.company_id))
      .map(assignmentRoleLabel);
    if (held.length > 0) return [...new Set(held)];
    return company.role ? [roleLabel(company.role)] : [];
  };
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
          {rolesIn(c).map((role) => (
            <Chip key={role} tone="accent" icon={null}>
              {role}
            </Chip>
          ))}
        </li>
      ))}
    </ul>
  );
}

/** Every role a member holds, in each company; a row opens it for changing. */
export function PersonRolesSection({
  data,
  onOpen,
  onAdd,
}: {
  readonly data: Loaded<AssignmentRow>;
  readonly onOpen: (row: AssignmentRow) => void;
  /** Absent when the viewer may not give this person a role. */
  readonly onAdd?: (() => void) | undefined;
}) {
  const add = onAdd && (
    <Btn size="xs" variant="quiet" icon={<PlusIcon className="size-3.5" />} onClick={onAdd}>
      Add a role
    </Btn>
  );
  return (
    <ErpSection
      title="Roles"
      icon={ShieldCheckIcon}
      description="What each role allows adds up."
      count={data.loaded ? data.rows.length : undefined}
      landmark
      actions={add}
    >
      {data.loaded && data.error && (
        <RefreshFailed quiet what="their latest roles" error={data.error} onRetry={data.reload} />
      )}
      {data.error && !data.loaded ? (
        <LoadFailed
          bare
          title="Their roles could not load"
          error={data.error}
          onRetry={data.reload}
        />
      ) : (
        <DataTable
          label="Roles"
          columns={assignmentColumns(new Date(), { leading: true })}
          rows={data.rows}
          rowKey={(row) => row.key}
          loading={data.loading}
          onRowActivate={onOpen}
          empty={{
            icon: <ShieldCheckIcon />,
            title: 'No roles yet',
            hint: 'They cannot open anything until they have one.',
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
      {data.loaded && data.error && (
        <RefreshFailed
          quiet
          what="their latest sessions"
          error={data.error}
          onRetry={data.reload}
        />
      )}
      {data.error && !data.loaded ? (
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
