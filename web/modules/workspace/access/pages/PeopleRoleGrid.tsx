import { useMemo, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { ToneDot } from '@erp/components/ToneDot';
import {
  ASSIGNMENT_STATES,
  assignmentState,
  buildPeopleGrid,
  cellKey,
  personPath,
  type AssignmentRow,
} from '../lib/assignments';
import {
  GRID_CELL,
  GRID_COLUMN,
  GRID_CORNER,
  GRID_ROW_HEAD,
  GRID_SCROLL,
  GRID_TABLE,
} from '../components/gridTable';

/** People down, roles across: each cell shows the state of that person's role. */
export function PeopleRoleGrid({
  rows,
  onOpen,
  canPeople,
  empty,
}: {
  readonly rows: readonly AssignmentRow[];
  readonly onOpen?: ((row: AssignmentRow) => void) | undefined;
  readonly canPeople: boolean;
  readonly empty: {
    readonly icon?: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
}) {
  const grid = useMemo(() => buildPeopleGrid(rows), [rows]);
  const memberIds = new Set(rows.map((row) => row.userId));
  const now = new Date();
  if (grid.people.length === 0) {
    return <EmptyState className="py-8" {...empty} />;
  }
  return (
    <div className={cn(GRID_SCROLL, 'max-h-[65vh]')}>
      <table className={GRID_TABLE}>
        <caption className="sr-only">People down, roles across</caption>
        <thead>
          <tr>
            <th scope="col" className={GRID_CORNER}>
              Person
            </th>
            {grid.roles.map((role) => (
              <th
                key={role.key}
                scope="col"
                className={cn(GRID_COLUMN, chromeText.xs, 'min-w-[6.5rem] font-semibold text-ink')}
              >
                {role.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {grid.people.map((p) => {
            const person = (
              <>
                <span className="block truncate text-ink">{p.name}</span>
                {p.email && (
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{p.email}</span>
                )}
              </>
            );
            return (
              <tr key={p.userId} className="group">
                <th scope="row" className={GRID_ROW_HEAD}>
                  {canPeople && memberIds.has(p.userId) ? (
                    <Link to={personPath(p.userId)} className={cn(focusRing, 'block min-w-0')}>
                      {person}
                    </Link>
                  ) : (
                    person
                  )}
                </th>
                {grid.roles.map((role) => {
                  const held = grid.cells.get(cellKey(p.userId, role.key)) ?? [];
                  return (
                    <td key={role.key} className={GRID_CELL}>
                      {held.length ? (
                        <div className="flex flex-col gap-1">
                          {held.map((row) => {
                            const state = ASSIGNMENT_STATES[assignmentState(row, now)];
                            const company =
                              row.companyName || (row.companyId ? 'One company' : 'Every company');
                            const content = (
                              <>
                                <ToneDot tone={state.tone} />
                                <span>
                                  {state.label}
                                  {held.length > 1 && (
                                    <span className="block text-ink3">{company}</span>
                                  )}
                                </span>
                              </>
                            );
                            const label = `${p.name} · ${role.label}: ${state.label} · ${company}`;
                            const style = cn(
                              chromeText.xs,
                              'inline-flex min-h-7 items-center gap-1.5 px-1 py-0.5 text-ink2',
                            );
                            return onOpen ? (
                              <button
                                key={row.key}
                                tabIndex={0}
                                type="button"
                                onClick={() => onOpen(row)}
                                title={label}
                                aria-label={label}
                                className={cn(
                                  style,
                                  focusRing,
                                  'rounded hover:bg-[var(--eh-soft)]',
                                )}
                              >
                                {content}
                              </button>
                            ) : (
                              <span key={row.key} className={style}>
                                {content}
                              </span>
                            );
                          })}
                        </div>
                      ) : (
                        <span role="img" aria-label="Not held" className="text-ink3">
                          ·
                        </span>
                      )}
                    </td>
                  );
                })}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
