import { useState } from 'react';
import {
  Building2Icon,
  LogOutIcon,
  MonitorSmartphoneIcon,
  PlusIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { matchTerms } from '@erp/kit/termSearch';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { roleLabel } from '../lib/roles';
import {
  ASSIGNMENT_STATES,
  assignmentRoleLabel,
  assignmentState,
  type AssignmentRow,
} from '../lib/assignments';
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

export const MAX_SESSION_REVOCATIONS = 100;

interface Loaded<T> {
  readonly rows: readonly T[];
  readonly truncated?: boolean | undefined;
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
  readonly onOpen?: ((row: AssignmentRow) => void) | undefined;
  /** Absent when the viewer may not give this person a role. */
  readonly onAdd?: (() => void) | undefined;
}) {
  const [state, setState] = useState('');
  const now = new Date();
  const rows = data.rows.filter((row) => !state || assignmentState(row, now) === state);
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
      count={data.loaded ? rows.length : undefined}
      landmark
      actions={
        <>
          {data.rows.length > 0 && (
            <select
              aria-label="Role status"
              className={cn(INPUT_CLS, 'w-auto')}
              value={state}
              onChange={(event) => setState(event.target.value)}
            >
              <option value="">All roles</option>
              {Object.entries(ASSIGNMENT_STATES).map(([value, { label }]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          )}
          {add}
        </>
      }
    >
      {data.truncated && (
        <p role="status" className={cn(chromeText.sm, 'p-2 text-warn')}>
          Some role assignments are missing. Refresh before editing.
        </p>
      )}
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
          columns={assignmentColumns(now, { leading: true })}
          rows={rows}
          rowKey={(row) => row.key}
          loading={data.loading}
          onRowActivate={onOpen}
          empty={{
            icon: <ShieldCheckIcon />,
            title: state ? 'No roles with this status' : 'No roles yet',
            hint: state
              ? 'Show all roles to see other assignments.'
              : 'They cannot open anything until they have one.',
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
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const matches = matchTerms(query);
  const rows = data.rows.filter(
    (row) =>
      (!status || row.active === (status === 'active')) &&
      matches(deviceLabel(row), row.ip_address ?? ''),
  );
  const active = rows.filter((s) => s.active && s.id);
  const filtered = Boolean(query.trim() || status);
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
      count={data.loaded ? rows.length : undefined}
      landmark
      actions={
        onSignOut &&
        !data.truncated &&
        active.length > 1 &&
        active.length <= MAX_SESSION_REVOCATIONS ? (
          <Btn
            size="xs"
            variant="danger"
            icon={<LogOutIcon className="size-3.5" />}
            onClick={() => onSignOut(active)}
          >
            {filtered ? 'Sign out matching sessions' : 'Sign out everywhere'}
          </Btn>
        ) : undefined
      }
    >
      {data.truncated && (
        <p role="status" className={cn(chromeText.sm, 'p-2 text-warn')}>
          Some sessions are missing. Only individual sessions can be ended.
        </p>
      )}
      {onSignOut && !data.truncated && active.length > MAX_SESSION_REVOCATIONS && (
        <p role="status" className={cn(chromeText.sm, 'p-2 text-warn')}>
          Narrow the list to {MAX_SESSION_REVOCATIONS} active sessions or fewer to sign them out
          together.
        </p>
      )}
      {data.rows.length > 0 && (
        <ErpToolbar
          label="Filter member sessions"
          start={
            <>
              <SearchField
                label="Find a session"
                placeholder="Device or IP address"
                value={query}
                onChange={setQuery}
              />
              <select
                aria-label="Session status"
                className={cn(INPUT_CLS, 'w-auto')}
                value={status}
                onChange={(event) => setStatus(event.target.value)}
              >
                <option value="">All sessions</option>
                <option value="active">Signed in</option>
                <option value="ended">Ended</option>
              </select>
              {filtered && (
                <Btn
                  variant="quiet"
                  onClick={() => {
                    setStatus('');
                    setQuery('');
                  }}
                >
                  Reset sessions
                </Btn>
              )}
            </>
          }
        />
      )}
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
          rows={rows}
          rowKey={(row, i) => row.id ?? String(i)}
          loading={data.loading}
          empty={{
            icon: <MonitorSmartphoneIcon />,
            title: filtered ? 'No matching sessions' : 'No sessions in this company',
          }}
        />
      )}
    </ErpSection>
  );
}
