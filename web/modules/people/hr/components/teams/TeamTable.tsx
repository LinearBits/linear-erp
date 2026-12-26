import { Link } from 'react-router-dom';
import { Building2Icon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { DataTable, type SortValue } from '@erp/components/DataTable';
import type { DepartmentCard } from '../../lib/departments';
import { departmentStaffLink } from '../../lib/links';
import { TeamLinks, TeamManager } from './TeamCard';

const figure = (value: number) => (value > 0 ? formatCount(value) : '—');

/** The departments as one table, for comparing headcounts at a glance. */
export function TeamTable({
  cards,
  parentOf,
  managerOf,
  canEdit,
  sort,
  onSort,
}: {
  readonly cards: readonly DepartmentCard[];
  readonly parentOf: (card: DepartmentCard) => string;
  readonly managerOf: (card: DepartmentCard) => string;
  readonly canEdit: boolean;
  /** `key` or `-key`; empty keeps the tree order. */
  readonly sort: string;
  readonly onSort: (next: SortValue) => void;
}) {
  return (
    <DataTable
      label="Departments"
      rows={cards}
      rowKey={(card) => card.id}
      sort={sort || undefined}
      onSort={onSort}
      empty={{ icon: <Building2Icon />, title: 'No department matches' }}
      columns={[
        {
          key: 'name',
          header: 'Department',
          sortable: true,
          render: (card) => (
            <span className="flex min-w-0 items-center gap-2">
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                  {card.name}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {parentOf(card) ? `In ${parentOf(card)}` : 'Top level'}
                </span>
              </span>
              {!card.active && (
                <Chip tone="muted" icon={null}>
                  Inactive
                </Chip>
              )}
            </span>
          ),
        },
        {
          key: 'manager',
          header: 'Manager',
          sortable: true,
          render: (card) => (
            <span className="flex min-w-[10rem]">
              <TeamManager card={card} manager={managerOf(card)} />
            </span>
          ),
        },
        {
          key: 'direct',
          header: 'People',
          align: 'right',
          sortable: true,
          render: (card) => (
            <Link
              to={departmentStaffLink(card.id)}
              aria-label={`${countOf(card.direct, 'person', 'people')} in ${card.name}`}
              className={cn(focusRing, 'rounded font-semibold text-ink hover:underline')}
            >
              {formatCount(card.direct)}
            </Link>
          ),
        },
        {
          key: 'total',
          header: 'With sub-teams',
          align: 'right',
          sortable: true,
          render: (card) => formatCount(card.total),
        },
        {
          key: 'new',
          header: 'New',
          align: 'right',
          sortable: true,
          render: (card) => figure(card.newHires),
        },
        {
          key: 'leave',
          header: 'On leave',
          align: 'right',
          sortable: true,
          render: (card) => figure(card.onLeave),
        },
        {
          key: 'probation',
          header: 'On probation',
          align: 'right',
          sortable: true,
          render: (card) => figure(card.probation),
        },
        {
          key: 'links',
          header: 'Links',
          headerHidden: true,
          render: (card) => (
            <span className="flex items-center justify-end gap-0.5">
              <TeamLinks card={card} canEdit={canEdit} />
            </span>
          ),
        },
      ]}
    />
  );
}
