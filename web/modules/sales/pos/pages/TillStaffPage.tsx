import { useEffect, useMemo, useState } from 'react';
import { ExternalLinkIcon, UsersIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyStatePresentational, INPUT_CLS } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { ERP_PATHS } from '@erp/erpPaths';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioFilterPills, StudioStatBar } from '@erp/components/StudioStatBar';
import { Timestamp } from '@erp/components/Timestamp';
import { AddPosStaffSheet } from '../components/AddPosStaffSheet';
import { PinState, TillPersonSheet } from '../components/TillPersonSheet';
import { useTillPlaces } from '../components/TillStaffFields';
import { fetchPosUsers } from '../lib/posRegisterApi';
import { sortValues } from '../lib/tableSort';
import { tillRoleName, tillStaffMember, type TillStaffMember } from '../lib/tillStaff';

const matches = (member: TillStaffMember, q: string) =>
  [
    member.name,
    member.employeeNumber,
    member.badgeId,
    tillRoleName(member.role),
    ...member.accountRoles,
  ].some((text) => text.toLowerCase().includes(q));

const SORT_BY = {
  name: (m: TillStaffMember) => m.name,
  role: (m: TillStaffMember) => tillRoleName(m.role),
  pin: (m: TillStaffMember) => (m.lockedUntil ? 0 : m.hasPin ? 2 : 1),
  badge: (m: TillStaffMember) => m.badgeId,
  last: (m: TillStaffMember) => Date.parse(m.lastSignIn),
};
const SORTS = sortValues(Object.keys(SORT_BY));

function columns(placeNames: ReadonlyMap<string, string>): DataTableColumn<TillStaffMember>[] {
  return [
    {
      key: 'name',
      sortable: true,
      header: 'Name',
      render: (m) => (
        <span className="font-medium text-ink">
          {m.name}
          {m.isYou && <span className="font-normal text-ink3"> (you)</span>}
        </span>
      ),
    },
    {
      key: 'role',
      sortable: true,
      header: 'Role at the till',
      render: (m) => (
        <span className="inline-flex flex-wrap items-center gap-1">
          <Chip tone={m.tier === 'cashier' ? 'default' : 'accent'} icon={null}>
            {tillRoleName(m.role)}
          </Chip>
          {m.tillOnly && <span className={cn(chromeText.xs, 'text-ink3')}>till only</span>}
          {m.accountRoles.length > 1 && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {`Roles: ${m.accountRoles.join(', ')}`}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'pin',
      sortable: true,
      header: 'PIN',
      render: (m) => (
        <Chip tone={m.lockedUntil || !m.hasPin ? 'warn' : 'good'} icon={null}>
          <PinState member={m} />
        </Chip>
      ),
    },
    { key: 'badge', header: 'Badge', sortable: true, render: (m) => m.badgeId || '—' },
    {
      key: 'places',
      header: 'Works at',
      wrap: true,
      render: (m) => {
        const ids = [...m.registerIds, ...m.warehouseIds];
        if (ids.length === 0) return <span className="text-ink3">Everywhere</span>;
        const names = ids.map((id) => placeNames.get(id)).filter(Boolean);
        return names.length === ids.length ? names.join(', ') : `${ids.length} places`;
      },
    },
    {
      key: 'last',
      sortable: true,
      header: 'Last at the till',
      render: (m) => (m.lastSignIn ? <Timestamp value={m.lastSignIn} show="relative" /> : '—'),
    },
  ];
}

/**
 * Who can open the till: their PIN, role, badge and registers. `?person=`
 * opens one; `?q=` searches.
 */
export default function TillStaffPage() {
  const staff = useErpResource('pos:users', fetchPosUsers);
  const [draft, setDraft, applied] = useQueryText('q');
  const [personId, setPersonId] = useQueryParam('person', '');
  const [adding, setAdding] = useState(false);
  const [place, setPlace] = useQueryParam('place', '');
  const [sort, setSort] = useQueryParam('sort', '', { allowed: SORTS });
  const [now, setNow] = useState(() => Date.now());
  const [staffFilter, setStaffFilter] = useQueryParam<
    'all' | 'pin_set' | 'missing_pin' | 'locked' | 'badge' | 'managers' | 'till_only'
  >('filter', 'all', {
    allowed: ['all', 'pin_set', 'missing_pin', 'locked', 'badge', 'managers', 'till_only'] as const,
  });
  const { registers, locations } = useTillPlaces();
  const q = applied.trim().toLowerCase();
  const members = useMemo(
    () => (staff.data ?? []).map((row) => tillStaffMember(row, now)),
    [staff.data, now],
  );
  useEffect(() => {
    const expires = members.reduce(
      (first, member) =>
        member.lockedUntil ? Math.min(first, Date.parse(member.lockedUntil)) : first,
      Infinity,
    );
    if (!Number.isFinite(expires)) return;
    const timer = window.setTimeout(
      () => setNow(Date.now()),
      Math.max(1, Math.min(expires - Date.now(), 2_147_483_647)),
    );
    return () => window.clearTimeout(timer);
  }, [members]);
  const missingPinCount = members.filter((m) => !m.hasPin).length;
  const lockedCount = members.filter((m) => Boolean(m.lockedUntil)).length;
  const badgeCount = members.filter((m) => Boolean(m.badgeId)).length;
  const managerCount = members.filter((m) => m.tier !== 'cashier').length;
  const tillOnlyCount = members.filter((m) => m.tillOnly).length;
  const clearFilters = () => {
    setDraft('');
    setStaffFilter('all', { resets: ['place', 'sort'] });
  };
  const rows = useMemo(
    () =>
      sortRowsBy(
        members.filter((m) => {
          if (place === 'everywhere' && (m.registerIds.length || m.warehouseIds.length))
            return false;
          if (
            place &&
            place !== 'everywhere' &&
            !m.registerIds.includes(place) &&
            !m.warehouseIds.includes(place)
          )
            return false;
          if (staffFilter === 'pin_set' && !m.hasPin) return false;
          if (staffFilter === 'till_only' && !m.tillOnly) return false;
          if (staffFilter === 'missing_pin' && m.hasPin) return false;
          if (staffFilter === 'locked' && !m.lockedUntil) return false;
          if (staffFilter === 'badge' && !m.badgeId) return false;
          if (staffFilter === 'managers' && m.tier === 'cashier') return false;
          return !q || matches(m, q);
        }),
        sort,
        SORT_BY,
      ),
    [members, q, staffFilter, place, sort],
  );
  const person = members.find((m) => m.employeeId === personId);
  // The staff profile links here for anybody, whether or not they have a PIN yet.
  const notYet = staff.data && personId && !person ? personId : '';
  const placeNames = useMemo(
    () => new Map([...registers, ...locations].map((p) => [p.id, p.name])),
    [registers, locations],
  );
  const cursor = useListCursor(rows, (m) => m.employeeId, {
    onOpen: (m) => setPersonId(m.employeeId),
  });
  const firstVisit = staff.data !== undefined && members.length === 0 && !staff.error;
  const addStaff = <NewButton label="Add till staff" onClick={() => setAdding(true)} />;

  return (
    <ErpPage
      size="default"
      icon={UsersIcon}
      eyebrow="Point of sale"
      title="Till staff"
      description="Who can open the till, and what they may do there."
      actions={
        <>
          <RefreshButton
            loading={staff.loading}
            onClick={staff.reload}
            updatedAt={staff.updatedAt}
          />
          <a
            href={ERP_PATHS.posTerminal}
            target="_blank"
            rel="noopener noreferrer"
            className={cn(
              chromeText.xs,
              'inline-flex items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-1.5 font-medium text-ink hover:bg-panel2',
            )}
          >
            <ExternalLinkIcon className="size-3.5" aria-hidden="true" />
            Open the paired till
          </a>
        </>
      }
    >
      <ErpStack tight>
        {staff.data && (
          <StudioStatBar
            label="Till staff readiness"
            items={[
              {
                id: 'all',
                label: 'Total staff',
                value: members.length,
                active: staffFilter === 'all',
                onClick: () => setStaffFilter('all'),
              },
              {
                id: 'pin-ok',
                label: 'PIN set',
                value: members.length - missingPinCount,
                tone: members.length - missingPinCount > 0 ? 'good' : 'neutral',
                active: staffFilter === 'pin_set',
                onClick: () => setStaffFilter('pin_set'),
              },
              {
                id: 'missing',
                label: 'Missing PIN',
                value: missingPinCount,
                tone: missingPinCount > 0 ? 'warn' : 'neutral',
                active: staffFilter === 'missing_pin',
                onClick: () => setStaffFilter('missing_pin'),
              },
              {
                id: 'locked',
                label: 'Locked out',
                value: lockedCount,
                tone: lockedCount > 0 ? 'bad' : 'neutral',
                active: staffFilter === 'locked',
                onClick: () => setStaffFilter('locked'),
              },
              {
                id: 'badge',
                label: 'With badge',
                value: badgeCount,
                tone: badgeCount > 0 ? 'accent' : 'neutral',
                active: staffFilter === 'badge',
                onClick: () => setStaffFilter('badge'),
              },
              {
                id: 'managers',
                label: 'Managers',
                value: managerCount,
                active: staffFilter === 'managers',
                onClick: () => setStaffFilter('managers'),
              },
            ]}
          />
        )}
        {members.length > 0 && (
          <StudioFilterPills
            label="Filter till staff"
            value={staffFilter}
            onChange={setStaffFilter}
            options={[
              { value: 'all', label: 'All', count: members.length },
              { value: 'pin_set', label: 'PIN set', count: members.length - missingPinCount },
              { value: 'missing_pin', label: 'Missing PIN', count: missingPinCount, tone: 'warn' },
              { value: 'locked', label: 'Locked', count: lockedCount, tone: 'bad' },
              { value: 'badge', label: 'Has badge', count: badgeCount, tone: 'accent' },
              { value: 'managers', label: 'Managers', count: managerCount },
              { value: 'till_only', label: 'Till only', count: tillOnlyCount },
            ]}
          />
        )}
        <ErpToolbar
          label="Find till staff"
          sticky
          start={
            <>
              <SearchField
                value={draft}
                onChange={setDraft}
                label="Search till staff"
                placeholder="Name, employee number, badge or role"
                className="max-w-sm min-w-[12rem] flex-1"
                slashFocus
              />
              <select
                aria-label="Assigned place"
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                value={place}
                onChange={(event) => setPlace(event.target.value)}
              >
                <option value="">All assignments</option>
                <option value="everywhere">Everywhere</option>
                {registers.length > 0 && (
                  <optgroup label="Registers">
                    {registers.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                  </optgroup>
                )}
                {locations.length > 0 && (
                  <optgroup label="Locations">
                    {locations.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                  </optgroup>
                )}
              </select>
            </>
          }
          end={
            <>
              <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                {staff.data &&
                  [
                    showingOf(rows.length, members.length, 'person', 'people'),
                    missingPinCount > 0 && `${missingPinCount} without a PIN`,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
              </p>
              {rows.length > 0 && (q || place || staffFilter !== 'all' || sort) && (
                <Btn variant="quiet" onClick={clearFilters}>
                  Clear filters
                </Btn>
              )}
              {!firstVisit && addStaff}
            </>
          }
        />
        {staff.error && (
          <LoadFailed
            title="The till staff could not load"
            error={staff.error}
            onRetry={staff.reload}
          />
        )}
        {firstVisit && (
          <EmptyStatePresentational
            icon={UsersIcon}
            title="Add your first cashier"
            description="Choose who can open the till, and give each person their own PIN."
          >
            {addStaff}
          </EmptyStatePresentational>
        )}
        {!firstVisit && (staff.data || !staff.error) && (
          <DataTable
            label="Till staff"
            columns={columns(placeNames)}
            rows={rows}
            rowKey={(m) => m.employeeId}
            loading={staff.loading}
            failed={Boolean(staff.error)}
            onRowActivate={(m) => setPersonId(m.employeeId)}
            activeKey={cursor.activeKey}
            sort={sort || undefined}
            onSort={(next) => setSort(next ?? null)}
            empty={noMatchesEmpty({
              onClear: clearFilters,
              ...(q
                ? {
                    title: 'No one matches that search',
                    hint: 'Try another name, badge or role.',
                  }
                : {
                    title: 'No one matches this filter',
                    hint: 'Clear it to see everyone who can open the till.',
                  }),
              clearLabel:
                staffFilter === 'all' && !place && !sort ? 'Clear the search' : 'Clear filters',
            })}
          />
        )}
      </ErpStack>
      {(adding || notYet) && (
        <AddPosStaffSheet
          key={notYet}
          employeeId={notYet}
          onClose={() => {
            setAdding(false);
            if (notYet) setPersonId('');
          }}
          onAdded={staff.reload}
        />
      )}
      {person && (
        <TillPersonSheet
          key={person.employeeId}
          member={person}
          onClose={() => setPersonId('')}
          onChanged={staff.reload}
        />
      )}
    </ErpPage>
  );
}
