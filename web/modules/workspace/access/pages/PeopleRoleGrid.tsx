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
  empty,
}: {
  readonly rows: readonly AssignmentRow[];
  readonly onOpen: (row: AssignmentRow) => void;
  readonly empty: {
    readonly icon?: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
}) {
  const grid = useMemo(() => buildPeopleGrid(rows), [rows]);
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
          {grid.people.map((p) => (
            <tr key={p.userId} className="group">
              <th scope="row" className={GRID_ROW_HEAD}>
                <Link to={personPath(p.userId)} className={cn(focusRing, 'block min-w-0')}>
                  <span className="block truncate text-ink">{p.name}</span>
                  {p.email && (
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{p.email}</span>
                  )}
                </Link>
              </th>
              {grid.roles.map((role) => {
                const held = grid.cells.get(cellKey(p.userId, role.key)) ?? [];
                const first = held[0];
                const state = first ? assignmentState(first, now) : null;
                return (
                  <td key={role.key} className={GRID_CELL}>
                    {first && state ? (
                      <button
                        tabIndex={0}
                        type="button"
                        onClick={() => onOpen(first)}
                        title={`${p.name} · ${role.label}: ${ASSIGNMENT_STATES[state].label}`}
                        aria-label={`${p.name} · ${role.label}: ${ASSIGNMENT_STATES[state].label}${held.length > 1 ? ` (+${held.length - 1})` : ''}`}
                        className={cn(
                          focusRing,
                          chromeText.xs,
                          'inline-flex min-h-7 items-center gap-1.5 rounded px-1 py-0.5 text-ink2 hover:bg-[var(--eh-soft)]',
                        )}
                      >
                        <ToneDot tone={ASSIGNMENT_STATES[state].tone} />
                        {ASSIGNMENT_STATES[state].label}
                        {held.length > 1 && (
                          <span className="text-ink3">{`+${held.length - 1}`}</span>
                        )}
                      </button>
                    ) : (
                      <span role="img" aria-label="Not held" className="text-ink3">
                        ·
                      </span>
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
