import { useMemo, useState } from 'react';
import { ExternalLinkIcon, UsersIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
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
import { Timestamp } from '@erp/components/Timestamp';
import { AddPosStaffSheet } from '../components/AddPosStaffSheet';
import { PinState, TillPersonSheet } from '../components/TillPersonSheet';
import { useTillPlaces } from '../components/TillStaffFields';
import { fetchPosUsers } from '../lib/posRegisterApi';
import { tillRoleName, tillStaffMember, type TillStaffMember } from '../lib/tillStaff';

const matches = (member: TillStaffMember, q: string) =>
  [member.name, member.employeeNumber, member.badgeId, tillRoleName(member.role)].some((text) =>
    text.toLowerCase().includes(q),
  );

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
  const { registers, locations } = useTillPlaces();
  const q = applied.trim().toLowerCase();
  const members = useMemo(
    () => (staff.data ?? []).map((row) => tillStaffMember(row)),
    [staff.data],
  );
  const rows = q ? members.filter((m) => matches(m, q)) : members;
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

  return (
    <ErpPage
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
          <NewButton label="Add till staff" onClick={() => setAdding(true)} />
        </>
      }
    >
      <ErpStack>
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
            <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
              {staff.data &&
                [
                  showingOf(rows.length, members.length, 'person', 'people'),
                  withoutPin > 0 && `${withoutPin} without a PIN`,
                ]
                  .filter(Boolean)
                  .join(' · ')}
            </p>
          }
        />
        {staff.error && (
          <LoadFailed
            title="The till staff could not load"
            error={staff.error}
            onRetry={staff.reload}
          />
        )}
        {(staff.data || !staff.error) && (
          <DataTable
            label="Till staff"
            columns={columns(placeNames)}
            rows={rows}
            rowKey={(m) => m.employeeId}
            loading={staff.loading}
            failed={Boolean(staff.error)}
            onRowActivate={(m) => setPersonId(m.employeeId)}
            activeKey={cursor.activeKey}
            empty={
              q
                ? noMatchesEmpty({
                    query: applied,
                    onClear: () => setDraft(''),
                    clearLabel: 'Clear the search',
                    title: 'No one matches that search',
                    hint: 'Try another name, badge or role.',
                  })
                : {
                    icon: <UsersIcon />,
                    title: 'No one can open the till yet',
                    hint: 'Add your cashiers and give each a PIN.',
                    action: (
                      <Btn variant="primary" onClick={() => setAdding(true)}>
                        Add till staff
                      </Btn>
                    ),
                  }
            }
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
