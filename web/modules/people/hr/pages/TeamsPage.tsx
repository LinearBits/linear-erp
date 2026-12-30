import { useCallback, useMemo } from 'react';
import {
  Building2Icon,
  LayoutGridIcon,
  NetworkIcon,
  Table2Icon,
  UserRoundXIcon,
  UsersIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { useDepartments, useStaff } from '../hooks/hooks';
import {
  departmentCards,
  matchesDepartment,
  sortDepartmentCards,
  TEAM_SORTS,
  unplaced,
  type DepartmentCard,
} from '../lib/departments';
import { isCurrent } from '../lib/people';
import { TeamCard } from '../components/teams/TeamCard';
import { TeamTable } from '../components/teams/TeamTable';

type Show = 'all' | 'no-manager' | 'inactive';
const SHOWS: readonly Show[] = ['all', 'no-manager', 'inactive'];
type TeamView = 'cards' | 'table';
const NEW_HIRE_DAYS = 90;
const VIEWS: readonly TeamView[] = ['cards', 'table'];
const NEW_DEPARTMENT = `${erpModulePath('hr', 'departments')}?new=1`;
const VIEW_OPTIONS: readonly ViewToggleOption<TeamView>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Table', icon: Table2Icon },
];

/**
 * `/erp/hr/teams`: every department as a card: who leads it, how many people
 * it holds directly and with its sub-teams, its new hires and absences, and a
 * door to it on the org chart.
 */
export default function TeamsPage() {
  const can = useErpCan();
  const today = localIsoDay();
  const [view, setView] = useViewMode(VIEWS, 'cards');
  const [show, setShowParam] = useQueryParam<Show>('show', 'all', { allowed: SHOWS });
  const [query, setQuery] = useQueryText('q');
  const [sort, setSort] = useQueryParam('sort', '', { allowed: TEAM_SORTS });
  const [staffing, setStaffing] = useQueryParam<string>('staffing', '', {
    allowed: ['', 'new', 'away', 'probation', 'empty'],
  });
  const staff = useStaff();
  const departments = useDepartments();

  const people = useMemo(() => staff.data?.rows.filter(isCurrent) ?? [], [staff.data]);
  const names = useMemo(() => new Map(people.map((p) => [p.id, p.name])), [people]);
  const deptNames = useMemo(
    () => new Map((departments.data ?? []).map((d) => [d.id, d.name])),
    [departments.data],
  );
  const cards = useMemo(
    () => departmentCards(departments.data ?? [], people, today, NEW_HIRE_DAYS),
    [departments.data, people, today],
  );
  const managerName = useCallback(
    (card: DepartmentCard) =>
      card.managerId ? (names.get(card.managerId) ?? 'Former employee') : '',
    [names],
  );
  const parentName = (card: DepartmentCard) =>
    card.parentId ? (deptNames.get(card.parentId) ?? '') : '';
  const shown = useMemo(
    () =>
      cards.filter(
        (card) =>
          matchesDepartment(card, query, managerName(card)) &&
          (!staffing ||
            (staffing === 'new' && card.newHires > 0) ||
            (staffing === 'away' && card.onLeave > 0) ||
            (staffing === 'probation' && card.probation > 0) ||
            (staffing === 'empty' && !card.total)) &&
          (show === 'all' ||
            (show === 'no-manager' && card.managerMissing && card.active) ||
            (show === 'inactive' && !card.active)),
      ),
    [cards, query, managerName, show, staffing],
  );
  const sorted = useMemo(
    () => sortDepartmentCards(shown, sort, managerName),
    [shown, sort, managerName],
  );
  const max = Math.max(0, ...cards.map((c) => c.total));
  const active = cards.filter((c) => c.active);
  const noManager = active.filter((c) => c.managerMissing).length;
  const placedOut = staff.data && departments.data ? unplaced(departments.data, people) : 0;
  const largest = active.reduce<DepartmentCard | undefined>(
    (best, c) => (!best || c.direct > best.direct ? c : best),
    undefined,
  );
  const ready = Boolean(staff.data && departments.data);
  const canEdit = can('departments:edit');
  const canCreate = can('departments:create');

  const setShow = (value: Show) => setShowParam(value, { push: true });
  const clearFilters = () => {
    setQuery('');
    setShowParam(null);
    setStaffing(null);
  };
  const failed =
    departments.error && !departments.data
      ? { title: 'Could not load departments.', read: departments }
      : staff.error && !staff.data
        ? { title: 'Could not load staff.', read: staff }
        : null;

  return (
    <ErpPage
      size="default"
      icon={Building2Icon}
      eyebrow="HR"
      title="Teams"
      description="Every department with its manager and headcount, its sub-teams, and who is new or away. Open one on the org chart."
      actions={
        <>
          <ReportCsvButton
            title={'Departments ' + today}
            header={[
              'Department',
              'Parent',
              'Status',
              'Manager',
              'Direct staff',
              'Including sub-teams',
              'New hires',
              'On leave',
              'Probation',
            ]}
            disabled={
              !sorted.length ||
              !ready ||
              staff.data?.truncated ||
              staff.loading ||
              departments.loading ||
              Boolean(staff.error || staff.lastError || departments.error || departments.lastError)
            }
            rows={() =>
              sorted.map((card) => [
                card.name,
                parentName(card),
                card.active ? 'Active' : 'Inactive',
                managerName(card),
                String(card.direct),
                String(card.total),
                String(card.newHires),
                String(card.onLeave),
                String(card.probation),
              ])
            }
          />
          <ButtonLink
            to={erpModulePath('hr', 'org-chart') + '?view=departments'}
            icon={<NetworkIcon className="size-3.5" />}
          >
            Org chart
          </ButtonLink>
          <RefreshButton
            loading={staff.loading || departments.loading}
            onClick={() => {
              staff.reload();
              departments.reload();
            }}
            updatedAt={[staff.updatedAt, departments.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {staff.data && staff.lastError && (
          <RefreshFailed quiet what="staff" error={staff.lastError} onRetry={staff.reload} />
        )}
        {departments.data && departments.lastError && (
          <RefreshFailed
            quiet
            what="departments"
            error={departments.lastError}
            onRetry={departments.reload}
          />
        )}
        {failed ? (
          <LoadFailed title={failed.title} error={failed.read.error} onRetry={failed.read.reload} />
        ) : !ready ? (
          <KpiStripSkeleton count={5} />
        ) : (
          <KpiRow label="Teams at a glance" busy={staff.loading || departments.loading}>
            <StatTile
              label="Departments"
              value={formatCount(active.length)}
              hint="Active"
              icon={Building2Icon}
            />
            <StatTile
              label="People placed"
              value={formatCount(people.length - placedOut)}
              hint={`of ${formatCount(people.length)} on staff`}
              icon={UsersIcon}
            />
            <StatTile
              label="Not in a department"
              value={formatCount(placedOut)}
              tone={placedOut > 0 ? 'warn' : 'neutral'}
              to={erpModulePath('hr', 'employees')}
            />
            <StatTile
              label="Without a manager"
              value={formatCount(noManager)}
              hint="Unset, or the manager left"
              tone={noManager > 0 ? 'warn' : 'neutral'}
              icon={UserRoundXIcon}
            />
            <StatTile
              label="Largest team"
              value={largest ? formatCount(largest.direct) : '—'}
              hint={largest?.name ?? 'No departments yet'}
            />
          </KpiRow>
        )}

        <ErpToolbar
          label="Find departments"
          sticky
          start={
            <>
              <SearchField
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                label="Search departments or managers"
                className="w-64 max-w-full"
                slashFocus
              />
              <Segments<Show>
                label="Departments to show"
                value={show}
                onChange={setShow}
                options={[
                  { value: 'all', label: 'All', count: cards.length },
                  {
                    value: 'no-manager',
                    label: 'No manager',
                    count: noManager,
                    ...(noManager ? { tone: 'warn' as const } : {}),
                  },
                  { value: 'inactive', label: 'Inactive', count: cards.length - active.length },
                ]}
              />
            </>
          }
          end={
            <>
              <select
                aria-label="Staffing"
                className={cn(INPUT_CLS, 'w-auto')}
                value={staffing}
                onChange={(e) => setStaffing(e.target.value || null, { push: true })}
              >
                <option value="">All staffing</option>
                <option value="new">New hires</option>
                <option value="away">On leave</option>
                <option value="probation">On probation</option>
                <option value="empty">No staff</option>
              </select>
              {view === 'cards' && (
                <select
                  aria-label="Sort teams"
                  className={cn(INPUT_CLS, 'w-auto')}
                  value={sort}
                  onChange={(e) => setSort(e.target.value || null)}
                >
                  <option value="">Org chart order</option>
                  <option value="name">Name A–Z</option>
                  <option value="-name">Name Z–A</option>
                  <option value="-direct">Largest teams</option>
                  <option value="direct">Smallest teams</option>
                  <option value="-new">Most new hires</option>
                  <option value="-leave">Most on leave</option>
                  <option value="-probation">Most on probation</option>
                  <option value="-total">Most including sub-teams</option>
                  <option value="total">Fewest including sub-teams</option>
                  <option value="manager">Manager A–Z</option>
                  <option value="-manager">Manager Z–A</option>
                  <option value="new">Fewest new hires</option>
                  <option value="leave">Fewest on leave</option>
                  <option value="probation">Fewest on probation</option>
                </select>
              )}
              <ViewToggle label="Layout" options={VIEW_OPTIONS} value={view} onChange={setView} />
              {canCreate && <NewButton noun="department" to={NEW_DEPARTMENT} />}
            </>
          }
        />

        {!failed && (
          <ErpSection
            title="Departments"
            description="Each team with its manager, headcount, and who is new or away."
            count={ready ? shown.length : undefined}
            padded={view === 'cards' || !ready || shown.length === 0}
            landmark
            resetKeys={[view, show, staffing]}
          >
            {!ready ? (
              <ErpGrid min="18rem" role="status" aria-label="Loading departments">
                {[0, 1, 2].map((n) => (
                  <Skeleton key={n} className="h-44 w-full" />
                ))}
              </ErpGrid>
            ) : cards.length === 0 ? (
              <EmptyStatePresentational
                icon={Building2Icon}
                title={canCreate ? 'Add your first department' : 'No departments yet'}
                description="Departments group your staff and give each team a manager."
              >
                {canCreate && <NewButton noun="department" to={NEW_DEPARTMENT} shortcut={false} />}
              </EmptyStatePresentational>
            ) : shown.length === 0 ? (
              <NoMatches
                bare
                query={query}
                title={query.trim() ? undefined : 'No department matches'}
                hint="Search by department or manager name, or pick another view."
                onClear={clearFilters}
                clearLabel="Clear search and filter"
              />
            ) : view === 'table' ? (
              <TeamTable
                cards={sorted}
                parentOf={parentName}
                managerOf={managerName}
                canEdit={canEdit}
                sort={sort}
                onSort={(next) => setSort(next ?? null)}
              />
            ) : (
              <ErpGrid as="ul" min="18rem" label="Departments">
                {sorted.map((card) => (
                  <TeamCard
                    key={card.id}
                    card={card}
                    parent={parentName(card)}
                    manager={managerName(card)}
                    max={max}
                    canEdit={canEdit}
                  />
                ))}
              </ErpGrid>
            )}
          </ErpSection>
        )}
        {staff.data?.truncated && (
          <p role="status" className={cn(chromeText.xs, 'text-warn')}>
            {`Headcounts cover the first ${formatCount(people.length)} of ${formatCount(staff.data.total)} employees.`}
          </p>
        )}
      </ErpStack>
    </ErpPage>
  );
}
