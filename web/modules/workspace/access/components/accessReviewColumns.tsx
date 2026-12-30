import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { personPath } from '../lib/assignments';
import {
  endsSoon,
  heldRoleName,
  heldRoleReach,
  isQuiet,
  pairKey,
  pairLabel,
  personName,
  type PersonAccess,
} from '../lib/duties';
import { When } from './When';

/** Who, with which roles and where, when they last came, and what they hold together. */
export function accessReviewColumns(
  now: Date,
  canOpenPerson: boolean,
): DataTableColumn<PersonAccess>[] {
  return [
    {
      key: 'person',
      header: 'Person',
      sortable: true,
      render: (person) => (
        <span className="flex min-w-0 flex-col">
          {canOpenPerson ? (
            <Link
              to={personPath(person.user_id)}
              className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
            >
              {personName(person)}
            </Link>
          ) : (
            <span className="truncate font-medium text-ink">{personName(person)}</span>
          )}
          {person.name && person.email && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>{person.email}</span>
          )}
        </span>
      ),
    },
    {
      key: 'roles',
      header: 'Roles',
      sortable: true,
      render: (person) => (
        <ul className="flex flex-col gap-0.5">
          {person.roles.length === 0 && <li className="text-ink3">No roles assigned</li>}
          {person.roles.map((role, i) => (
            <li key={i}>
              {heldRoleName(role)}
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {` · ${heldRoleReach(role)}`}
                {role.ends_at && (
                  <>
                    {' · until '}
                    <When value={role.ends_at} />
                  </>
                )}
              </span>
              {endsSoon(role, now) && (
                <Chip tone="warn" icon={null}>
                  Ends soon
                </Chip>
              )}
            </li>
          ))}
        </ul>
      ),
    },
    {
      key: 'last',
      header: 'Last sign-in',
      sortable: true,
      render: (person) =>
        !person.can_sign_in ? (
          <Chip tone="muted" icon={null}>
            Cannot sign in
          </Chip>
        ) : (
          <span className={isQuiet(person, now) ? 'text-warn' : undefined}>
            <When value={person.last_sign_in} empty="Never" />
          </span>
        ),
    },
    {
      key: 'pairs',
      header: 'Holds together',
      sortable: true,
      render: (person) =>
        person.administrator ? (
          <span className="text-ink3">Everything, as an administrator</span>
        ) : person.pairs.length === 0 ? (
          <span className="text-ink3">Nothing kept apart</span>
        ) : (
          <ul className="flex flex-col gap-0.5">
            {person.pairs.map((pair) => (
              <li key={pairKey(pair)} title={pair.reason || undefined} className="text-warn">
                {pairLabel(pair)}
              </li>
            ))}
          </ul>
        ),
    },
  ];
}
