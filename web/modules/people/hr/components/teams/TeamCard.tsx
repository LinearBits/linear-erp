import { Link } from 'react-router-dom';
import { Building2Icon, NetworkIcon, PencilIcon, UserRoundXIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { Monogram } from '@erp/components/CommerceBlocks';
import type { DepartmentCard } from '../../lib/departments';
import { departmentOrgLink, departmentStaffLink, profileLink, recordLink } from '../../lib/links';

function Fact({
  label,
  value,
  tone,
}: {
  readonly label: string;
  readonly value: number;
  readonly tone?: string;
}) {
  if (value === 0) return null;
  return (
    <span className={cn(chromeText.xs, 'inline-flex items-center gap-1', tone ?? 'text-ink3')}>
      <span className="font-semibold tabular-nums">{formatCount(value)}</span>
      {label}
    </span>
  );
}

/** Who leads the department, or a warning that nobody does any more. */
export function TeamManager({
  card,
  manager,
}: {
  readonly card: DepartmentCard;
  readonly manager: string;
}) {
  return card.managerMissing ? (
    <span
      className={cn(chromeText.xs, 'inline-flex min-w-0 flex-1 items-center gap-1.5 text-warn')}
    >
      <UserRoundXIcon aria-hidden="true" className="size-3.5 shrink-0" />
      <span className="truncate">{card.managerId ? `${manager} (left)` : 'No manager set'}</span>
    </span>
  ) : (
    <Link
      to={profileLink(card.managerId)}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'flex min-w-0 flex-1 items-center gap-1.5 hover:underline',
      )}
    >
      <Monogram name={manager} size="sm" />
      <span className="min-w-0">
        <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>{manager}</span>
        <span className="block text-[0.625rem] text-ink3">Manager</span>
      </span>
    </Link>
  );
}

const ICON_LINK = cn(
  focusRing,
  RADIUS_CTRL,
  'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-[var(--eh-ink)]',
);

/** The department on the org chart, and its record for editing. */
export function TeamLinks({
  card,
  canEdit,
}: {
  readonly card: DepartmentCard;
  readonly canEdit: boolean;
}) {
  return (
    <>
      <Link
        to={departmentOrgLink(card.id)}
        aria-label={`${card.name} on the org chart`}
        title="On the org chart"
        className={ICON_LINK}
      >
        <NetworkIcon aria-hidden="true" className="size-3.5" />
      </Link>
      {canEdit && (
        <Link
          to={recordLink('departments', card.id)}
          aria-label={`Edit ${card.name}`}
          title="Edit"
          className={ICON_LINK}
        >
          <PencilIcon aria-hidden="true" className="size-3.5" />
        </Link>
      )}
    </>
  );
}

/** A department as a card: its manager, headcount against the largest team, and changes. */
export function TeamCard({
  card,
  parent,
  manager,
  max,
  canEdit,
}: {
  readonly card: DepartmentCard;
  readonly parent: string;
  readonly manager: string;
  readonly max: number;
  readonly canEdit: boolean;
}) {
  return (
    <li
      className={cn(
        'erp-panel flex min-w-0 flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]',
        !card.active && 'opacity-70',
      )}
    >
      <div className="flex min-w-0 items-start gap-2">
        <span aria-hidden="true" className="erp-chip size-8 shrink-0">
          <Building2Icon className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <h3 className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>{card.name}</h3>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {parent ? `In ${parent}` : 'Top level'}
            {card.children.length > 0 && ` · ${countOf(card.children.length, 'sub-team')}`}
          </p>
        </div>
        {!card.active && (
          <Chip tone="muted" icon={null}>
            Inactive
          </Chip>
        )}
      </div>

      <div className="flex items-end gap-2">
        <Link
          to={departmentStaffLink(card.id)}
          className={cn(
            focusRing,
            'rounded text-[length:var(--fs-xl)] leading-none font-semibold text-ink tabular-nums hover:underline',
          )}
          aria-label={`${countOf(card.direct, 'person', 'people')} in ${card.name}`}
        >
          {formatCount(card.direct)}
        </Link>
        <span className={cn(chromeText.xs, 'pb-0.5 text-ink3')}>
          {card.total !== card.direct
            ? `${plural(card.direct, 'person', 'people')} · ${formatCount(card.total)} with sub-teams`
            : plural(card.direct, 'person', 'people')}
        </span>
      </div>
      <div
        aria-hidden="true"
        className="h-1.5 overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--text)_8%,transparent)]"
      >
        <span
          className="block h-full rounded-full bg-[var(--eh)]"
          style={{
            width: `${max > 0 ? Math.max(card.total > 0 ? 4 : 0, (card.total / max) * 100) : 0}%`,
          }}
        />
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-0.5">
        <Fact label="new" value={card.newHires} tone="text-good" />
        <Fact label="on leave" value={card.onLeave} />
        <Fact label="on probation" value={card.probation} tone="text-warn" />
      </div>

      <div className="mt-auto flex min-w-0 items-center gap-2 border-t border-edge pt-2">
        <TeamManager card={card} manager={manager} />
        <TeamLinks card={card} canEdit={canEdit} />
      </div>
    </li>
  );
}
