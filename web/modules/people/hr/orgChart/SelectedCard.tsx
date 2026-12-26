import { Link } from 'react-router-dom';
import { ArrowUpRightIcon, Building2Icon, UserRoundIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { recordLink } from '../lib/links';
import { orgNodeLabel, type OrgNode } from '../lib/orgChart';
import type { Person } from '../lib/people';

/** The card pinned over the canvas for the selected person or department. */
export function SelectedCard({
  node,
  byId,
  departmentName,
  onSelect,
}: {
  readonly node: OrgNode;
  readonly byId: ReadonlyMap<string, Person>;
  readonly departmentName: (id: string) => string;
  readonly onSelect: (id: string) => void;
}) {
  const person = node.person;
  const manager = person?.managerId ? byId.get(person.managerId) : undefined;
  const record = person
    ? recordLink('employees', person.id)
    : node.department?.id
      ? recordLink('departments', node.department.id)
      : null;
  const reports = node.children.filter((c) => c.kind === 'person').length;
  return (
    <section
      aria-label={`Selected: ${orgNodeLabel(node)}`}
      className={cn(
        RADIUS_SHELL,
        'w-[min(17rem,calc(100vw-2.5rem))] border border-edge bg-panel p-3 shadow-[var(--shadow-md)]',
      )}
    >
      <div className="flex items-start gap-2">
        <span
          aria-hidden="true"
          className={cn(
            RADIUS_CTRL,
            'grid size-8 shrink-0 place-items-center bg-[var(--eh-soft)] text-[var(--eh-ink)]',
          )}
        >
          {person ? <UserRoundIcon className="size-4" /> : <Building2Icon className="size-4" />}
        </span>
        <div className="min-w-0 flex-1">
          <h2 className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>
            {orgNodeLabel(node)}
          </h2>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {person
              ? person.title || 'No job title'
              : countOf(node.headcount ?? 0, 'person', 'people')}
          </p>
        </div>
      </div>
      <dl className={cn(chromeText.xs, 'mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1')}>
        {person && (
          <>
            <dt className="text-ink3">Department</dt>
            <dd className="m-0 truncate text-ink">{departmentName(person.departmentId) || '—'}</dd>
            <dt className="text-ink3">Status</dt>
            <dd className="m-0 text-ink">{humanize(person.status)}</dd>
            <dt className="text-ink3">Manager</dt>
            <dd className="m-0 truncate">
              {manager ? (
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => onSelect(manager.id)}
                  className={cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline')}
                >
                  {manager.name}
                </button>
              ) : (
                <span className="text-ink">—</span>
              )}
            </dd>
          </>
        )}
        <dt className="text-ink3">{person ? 'Direct reports' : 'Staff here'}</dt>
        <dd className="m-0 text-ink tabular-nums">
          {formatCount(person ? reports : (node.headcount ?? 0))}
        </dd>
      </dl>
      {record && (
        <Link
          to={record}
          className={cn(
            chromeText.xs,
            focusRing,
            'mt-2.5 inline-flex items-center gap-1 font-medium text-[var(--eh-ink)] hover:underline',
          )}
        >
          {person ? 'Open employee record' : 'Open department'}
          <ArrowUpRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
        </Link>
      )}
    </section>
  );
}
