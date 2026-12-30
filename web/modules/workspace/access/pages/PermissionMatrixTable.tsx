import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import {
  MATRIX_ACTIONS,
  MATRIX_ACTION_LABELS,
  extraActions,
  grants,
  grantSummary,
  roleReach,
  type Grant,
  type MatrixRole,
  type MatrixRow,
} from '../lib/permissionMatrix';
import {
  GRID_CELL,
  GRID_COLUMN,
  GRID_CORNER,
  GRID_ROW_HEAD,
  GRID_SCROLL,
  GRID_TABLE,
} from '../components/gridTable';

export interface MatrixColumn extends MatrixRole {
  readonly system: boolean;
  /** Its grants could not be read. */
  readonly unreadable: boolean;
}

/** Four dots: view, create, edit, delete; a full grant is one solid bar. */
function GrantCell({ grant, role, area }: { grant: Grant; role: string; area: string }) {
  const extra = extraActions(grant);
  const label = `${role} on ${area}: ${grantSummary(grant)}`;
  if (grant.all) {
    return (
      <span
        role="img"
        aria-label={label}
        title={label}
        className={cn(
          chromeText.xs,
          'inline-flex h-4 items-center rounded-full bg-[image:var(--eh-grad)] px-2 font-semibold text-[var(--eh-contrast)]',
        )}
      >
        All
      </span>
    );
  }
  return (
    <span role="img" aria-label={label} title={label} className="inline-flex items-center gap-1">
      {MATRIX_ACTIONS.map((action) => (
        <span
          key={action}
          aria-hidden="true"
          className={cn(
            'size-2 rounded-full border',
            grants(grant, action)
              ? 'border-[var(--eh)] bg-[var(--eh)]'
              : 'border-[color-mix(in_oklab,var(--text)_22%,transparent)] bg-transparent',
          )}
        />
      ))}
      {extra.length > 0 && (
        <span aria-hidden="true" className={cn(chromeText.xs, 'ms-0.5 text-[var(--eh-ink)]')}>
          +{formatCount(extra.length)}
        </span>
      )}
    </span>
  );
}

/** The dot key: which of the four dots stands for which action. */
export function MatrixLegend() {
  return (
    <p
      className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}
      aria-hidden="true"
    >
      {MATRIX_ACTIONS.map((a, i) => (
        <span key={a} className="inline-flex items-center gap-1">
          <span className="inline-flex gap-0.5">
            {MATRIX_ACTIONS.map((b, j) => (
              <span
                key={b}
                className={cn(
                  'size-1.5 rounded-full border',
                  i === j ? 'border-[var(--eh)] bg-[var(--eh)]' : 'border-edge2',
                )}
              />
            ))}
          </span>
          {MATRIX_ACTION_LABELS[a]}
        </span>
      ))}
    </p>
  );
}

/** Roles across, areas down; the header and the area column stay put while scrolling. */
export function PermissionMatrixTable({
  roles,
  rows,
}: {
  readonly roles: readonly MatrixColumn[];
  readonly rows: readonly MatrixRow[];
}) {
  const columns = new Map(
    roles.filter((role) => !role.unreadable).map((role, index) => [role.id, index]),
  );
  return (
    <div
      className={cn(
        GRID_SCROLL,
        'max-h-[70vh] rounded-[var(--radius)] border border-edge bg-panel',
      )}
    >
      <table className={GRID_TABLE}>
        <caption className="sr-only">
          {`Permissions of ${countOf(roles.length, 'role')} across ${countOf(rows.length, 'area')}`}
        </caption>
        <thead>
          <tr>
            <th scope="col" className={GRID_CORNER}>
              Area
            </th>
            {roles.map((role) => {
              const reach = roleReach(role);
              return (
                <th key={role.id} scope="col" className={cn(GRID_COLUMN, 'min-w-[7.5rem]')}>
                  <span className={cn(chromeText.xs, 'block truncate font-semibold text-ink')}>
                    {role.name}
                  </span>
                  <span className="mt-0.5 flex items-center gap-1">
                    <Chip tone={role.system ? 'muted' : 'accent'} icon={null}>
                      {role.system ? 'Built in' : 'Custom'}
                    </Chip>
                    <span className={cn(chromeText.xs, 'erp-num font-normal text-ink3')}>
                      {role.unreadable
                        ? 'Unreadable'
                        : reach.everything
                          ? 'Everything'
                          : countOf(reach.resources, 'area')}
                    </span>
                  </span>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.resource} className="group">
              <th scope="row" className={GRID_ROW_HEAD}>
                <span className="flex items-center gap-1.5">
                  <span className="truncate text-ink">{row.label}</span>
                  {row.differs && (
                    <span
                      role="img"
                      aria-label="Roles differ here"
                      title="Roles differ here"
                      className="size-1.5 shrink-0 rounded-full bg-warn"
                    />
                  )}
                </span>
              </th>
              {roles.map((role) => {
                const cell = row.cells[columns.get(role.id) ?? -1];
                return (
                  <td key={role.id} className={GRID_CELL}>
                    {role.unreadable ? (
                      <span role="img" aria-label={`${role.name} on ${row.label}: unreadable`}>
                        —
                      </span>
                    ) : (
                      cell && <GrantCell grant={cell} role={role.name} area={row.label} />
                    )}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
