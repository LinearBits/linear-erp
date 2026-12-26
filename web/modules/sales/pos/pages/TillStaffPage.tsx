import { useMemo, useState } from 'react';
import { ExternalLinkIcon, UsersIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyStatePresentational } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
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
import { tillRoleName, tillStaffMember, type TillStaffMember } from '../lib/tillStaff';

const matches = (member: TillStaffMember, q: string) =>
  [
    member.name,
    member.employeeNumber,
    member.badgeId,
    tillRoleName(member.role),
    ...member.accountRoles,
  ].some((text) => text.toLowerCase().includes(q));

function columns(placeNames: ReadonlyMap<string, string>): DataTableColumn<TillStaffMember>[] {
  return [
    {
      key: 'name',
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
      header: 'PIN',
      render: (m) => (
        <Chip tone={m.lockedUntil || !m.hasPin ? 'warn' : 'good'} icon={null}>
          <PinState member={m} />
        </Chip>
      ),
    },
    { key: 'badge', header: 'Badge', render: (m) => m.badgeId || '—' },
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
  const [staffFilter, setStaffFilter] = useQueryParam<
    'all' | 'missing_pin' | 'locked' | 'badge' | 'managers'
  >('filter', 'all', {
    allowed: ['all', 'missing_pin', 'locked', 'badge', 'managers'] as const,
  });
  const { registers, locations } = useTillPlaces();
  const q = applied.trim().toLowerCase();
  const members = useMemo(
    () => (staff.data ?? []).map((row) => tillStaffMember(row)),
    [staff.data],
  );
  const missingPinCount = members.filter((m) => !m.hasPin).length;
  const lockedCount = members.filter((m) => Boolean(m.lockedUntil)).length;
  const badgeCount = members.filter((m) => Boolean(m.badgeId)).length;
  const managerCount = members.filter((m) => m.tier !== 'cashier').length;
  const rows = useMemo(
    () =>
      members.filter((m) => {
        if (staffFilter === 'missing_pin' && m.hasPin) return false;
        if (staffFilter === 'locked' && !m.lockedUntil) return false;
        if (staffFilter === 'badge' && !m.badgeId) return false;
        if (staffFilter === 'managers' && m.tier === 'cashier') return false;
        return !q || matches(m, q);
      }),
    [members, q, staffFilter],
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
  const withoutPin = members.filter((m) => !m.hasPin).length;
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
            className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink2 underline')}
          >
            <ExternalLinkIcon className="size-3.5" aria-hidden="true" />
            Open the paired till
          </a>
        </>
      }
    >
      <ErpStack>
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
              { value: 'missing_pin', label: 'Missing PIN', count: missingPinCount, tone: 'warn' },
              { value: 'locked', label: 'Locked', count: lockedCount, tone: 'bad' },
              { value: 'badge', label: 'Has badge', count: badgeCount, tone: 'accent' },
              { value: 'managers', label: 'Managers', count: managerCount },
            ]}
          />
        )}
        <ErpToolbar
          label="Find till staff"
          sticky
          start={
            <SearchField
              value={draft}
              onChange={setDraft}
              label="Search till staff"
              placeholder="Search by name, badge or role"
              className="max-w-sm min-w-[12rem] flex-1"
              slashFocus
            />
          }
          end={
            <>
              <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                {staff.data &&
                  [
                    showingOf(rows.length, members.length, 'person', 'people'),
                    withoutPin > 0 && `${withoutPin} without a PIN`,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
              </p>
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
            empty={noMatchesEmpty({
              onClear: () => {
                setDraft('');
                setStaffFilter('all');
              },
              ...(q
                ? {
                    title: 'No one matches that search',
                    hint: 'Try another name, badge or role.',
                  }
                : {
                    title: 'No one matches this filter',
                    hint: 'Clear it to see everyone who can open the till.',
                  }),
              clearLabel: staffFilter === 'all' ? 'Clear the search' : 'Clear filters',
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
