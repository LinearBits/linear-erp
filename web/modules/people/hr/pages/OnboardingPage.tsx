import { useDeferredValue, useMemo } from 'react';
import {
  ClipboardCheckIcon,
  LayoutGridIcon,
  ListIcon,
  UserRoundIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, Chip, cn, EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, localIsoDay } from '@erp/kit/days';
import { formatCount, showingOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompanyId } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpToolbar,
  SplitView,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { loadChecklists } from '../lib/data';
import { useDepartments, usePatchParams, useStaff } from '../hooks/hooks';
import {
  filterRoster,
  isCurrent,
  onboardingRoster,
  onboardingTotals,
  type RosterFilter,
} from '../lib/people';
import { Checklist } from '../components/onboarding/Checklist';
import { RosterItem, type RosterLayout } from '../components/onboarding/RosterItem';

const NEW_HIRE_DAYS = 90;
const FILTER_VALUES: readonly RosterFilter[] = ['all', 'open', 'none', 'done'];
const FILTERS: readonly { readonly value: RosterFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'open', label: 'In progress' },
  { value: 'none', label: 'No checklist' },
  { value: 'done', label: 'Done' },
];
const LAYOUTS: readonly RosterLayout[] = ['list', 'grid'];
const LAYOUT_OPTIONS: readonly ViewToggleOption<RosterLayout>[] = [
  { value: 'list', label: 'List', icon: ListIcon },
  { value: 'grid', label: 'Cards', icon: LayoutGridIcon },
];
const CHECKLIST_PANE = 'checklist';

/** A short stable fingerprint of the roster, so the checklist read follows staff changes. */
function fingerprint(ids: readonly string[]): string {
  let hash = 0;
  for (const id of ids)
    for (let i = 0; i < id.length; i += 1) hash = (hash * 31 + id.charCodeAt(i)) | 0;
  return `${ids.length}:${(hash >>> 0).toString(36)}`;
}

/**
 * `/erp/hr/onboarding` (linear-erp `OnboardingHub`): current staff, newest
 * hires first, each with their onboarding checklist. A checklist item is a
 * Task linked to the employee, so it also shows in the company's tasks.
 */
export default function OnboardingPage() {
  const today = localIsoDay();
  const newSince = addDays(today, -NEW_HIRE_DAYS);
  const companyId = useErpCompanyId();
  const staff = useStaff();
  const departments = useDepartments();
  const [params, patch] = usePatchParams();
  const [search, setSearch] = useQueryText('q');
  const [hire, setHire] = useQueryParam<string>('hire', '', {
    allowed: ['', 'recent', 'upcoming'],
  });
  const [sort, setSort] = useQueryParam<string>('sort', '', { allowed: ['', 'open'] });
  const department = departments.data ? (params.get('department') ?? '') : '';
  const [filter, setFilter] = useQueryParam<RosterFilter>('show', 'all', {
    allowed: FILTER_VALUES,
  });
  const needle = useDeferredValue(search);
  const [layout, setLayout] = useViewMode(LAYOUTS, 'list', 'rosterView');
  const [checklistOpen, setChecklistOpen] = useScreenPref<boolean>(CHECKLIST_PANE, true);

  const people = useMemo(() => (staff.data?.rows ?? []).filter(isCurrent), [staff.data]);
  const ids = useMemo(() => people.map((p) => p.id).sort(), [people]);
  const checklists = useErpResource(
    staff.data ? `entity:Task:onboarding:${fingerprint(ids)}` : null,
    (signal) => loadChecklists(ids, signal),
  );
  const roster = useMemo(
    () => onboardingRoster(people, departments.data ?? [], checklists.data ?? []),
    [people, departments.data, checklists.data],
  );
  const visible = useMemo(() => {
    const matches = filterRoster(roster, needle, checklists.data ? filter : 'all').filter(
      ({ person }) => {
        if (department && person.departmentId !== department) return false;
        if (hire === 'recent')
          return person.hireDate && person.hireDate >= newSince && person.hireDate <= today;
        if (hire === 'upcoming') return person.hireDate && person.hireDate > today;
        return true;
      },
    );
    if (sort === 'open' && checklists.data) {
      matches.sort(
        (a, b) => b.progress.total - b.progress.done - (a.progress.total - a.progress.done),
      );
    }
    return matches;
  }, [roster, needle, filter, department, hire, newSince, today, sort, checklists.data]);
  const totals = useMemo(
    () => onboardingTotals(roster, newSince, today),
    [roster, newSince, today],
  );
  const checklistError = checklists.lastError ?? checklists.error;
  const departmentError = departments.lastError ?? departments.error;
  const selectedId = params.get('employee');
  const selected = roster.find((entry) => entry.person.id === selectedId) ?? null;

  const pick = (id: string) => {
    patch({ employee: id });
    setChecklistOpen(true);
  };
  const { rowProps } = useListCursor(visible, (entry) => entry.person.id, {
    onOpen: (entry) => pick(entry.person.id),
  });
  const clearFilters = () => {
    setSearch('');
    patch({ q: null, show: null, hire: null, department: null, sort: null });
  };

  const reload = () => {
    staff.reload();
    departments.reload();
    checklists.reload();
  };

  const grid = layout === 'grid';
  const roll = visible.map((entry) => (
    <RosterItem
      key={entry.person.id}
      entry={entry}
      hasChecklistData={Boolean(checklists.data)}
      hasDepartmentData={Boolean(departments.data)}
      active={entry.person.id === selectedId}
      cursor={rowProps(entry.person.id)}
      today={today}
      newSince={newSince}
      layout={layout}
      onPick={() => pick(entry.person.id)}
    />
  ));

  const checklistPane = selected ? (
    checklists.data ? (
      <Checklist
        key={selected.person.id}
        entry={selected}
        companyId={companyId}
        readOnly={Boolean(checklistError || staff.lastError)}
        onChanged={checklists.reload}
      />
    ) : checklistError ? (
      <LoadFailed
        title="Could not load the checklist."
        error={checklistError}
        onRetry={checklists.reload}
        bare
        quiet
      />
    ) : (
      <div className="flex flex-col gap-2 p-[var(--erp-panel-pad,0.75rem)]" aria-hidden="true">
        <Skeleton className="h-6 w-48" />
        <Skeleton className="h-24 w-full" />
      </div>
    )
  ) : (
    <EmptyState
      className="py-12"
      icon={<UserRoundIcon />}
      title={selectedId && staff.data ? 'Employee unavailable' : 'Pick someone'}
      hint="Choose a person from the staff list to see and work through their checklist."
    />
  );

  return (
    <ErpPage
      size="full"
      icon={ClipboardCheckIcon}
      eyebrow="HR"
      title="Onboarding"
      description="Everyone on staff, newest hires first, with their onboarding checklist. Pick a person to tick off or add steps."
      actions={
        <RefreshButton
          loading={staff.loading || departments.loading || checklists.loading}
          onClick={reload}
          updatedAt={[staff.updatedAt, departments.updatedAt, checklists.updatedAt]}
        />
      }
    >
      <ErpStack>
        {staff.data && staff.lastError && (
          <InlineLoadFailed quiet what="staff" error={staff.lastError} onRetry={staff.reload} />
        )}
        {staff.error && !staff.data ? (
          <LoadFailed title="Could not load staff." error={staff.error} onRetry={staff.reload} />
        ) : (
          <>
            {!staff.data ? (
              <KpiStripSkeleton count={6} />
            ) : (
              <KpiRow label="Onboarding at a glance" busy={staff.loading || checklists.loading}>
                <StatTile
                  label="Current staff"
                  value={formatCount(roster.length)}
                  hint="Active, probation, on leave"
                />
                <StatTile
                  label="New hires"
                  value={formatCount(totals.newHires)}
                  hint={`Last ${NEW_HIRE_DAYS} days`}
                  tone={totals.newHires > 0 ? 'good' : 'neutral'}
                />
                {checklists.data ? (
                  <>
                    <StatTile
                      label="In progress"
                      value={formatCount(totals.inProgress)}
                      hint="Checklists with steps left"
                    />
                    <StatTile
                      label="Fully onboarded"
                      value={formatCount(totals.finished)}
                      hint="Every step done"
                      tone={totals.finished > 0 ? 'good' : 'neutral'}
                    />
                    <StatTile
                      label="No checklist"
                      value={formatCount(totals.without)}
                      hint="Nothing assigned yet"
                      tone={totals.without > 0 ? 'warn' : 'neutral'}
                    />
                    <StatTile
                      label="Open steps"
                      value={formatCount(totals.openItems)}
                      hint="Across everyone"
                    />
                  </>
                ) : checklistError ? null : (
                  [0, 1, 2, 3].map((n) => <StatTileSkeleton key={n} />)
                )}
              </KpiRow>
            )}
            {departmentError && (
              <InlineLoadFailed
                quiet
                what="departments"
                error={departmentError}
                onRetry={departments.reload}
              />
            )}
            {checklistError && (
              <InlineLoadFailed
                quiet={checklists.data !== undefined}
                what="the checklists"
                error={checklistError}
                onRetry={checklists.reload}
              />
            )}
            <SplitView
              inspectorTitle="Checklist"
              inspector={checklistPane}
              prefKey={CHECKLIST_PANE}
              open={checklistOpen}
              onOpenChange={setChecklistOpen}
              width="26rem"
              inspectorResetKeys={[selectedId]}
            >
              <ErpStack tight>
                <ErpToolbar
                  label="Find staff"
                  sticky
                  start={
                    <>
                      <SearchField
                        value={search}
                        onChange={setSearch}
                        onClear={() => setSearch('')}
                        label="Find a person"
                        placeholder="Name, job title, department"
                        className="w-full sm:w-64"
                        slashFocus
                      />
                      {checklists.data && (
                        <Segments
                          label="Show"
                          options={FILTERS}
                          value={filter}
                          onChange={(value) => setFilter(value, { push: true })}
                        />
                      )}
                      <select
                        aria-label="Hire date"
                        className={cn(INPUT_CLS, 'w-auto max-w-full')}
                        value={hire}
                        onChange={(event) => setHire(event.target.value)}
                      >
                        <option value="">All hire dates</option>
                        <option value="recent">Hired in the last {NEW_HIRE_DAYS} days</option>
                        <option value="upcoming">Upcoming starts</option>
                      </select>
                      {departments.data && (
                        <select
                          aria-label="Department"
                          className={cn(INPUT_CLS, 'w-auto max-w-full')}
                          value={department}
                          onChange={(event) => patch({ department: event.target.value || null })}
                        >
                          <option value="">All departments</option>
                          {departments.data.map((item) => (
                            <option key={item.id} value={item.id}>
                              {item.name}
                            </option>
                          ))}
                        </select>
                      )}
                      {checklists.data && (
                        <select
                          aria-label="Staff order"
                          className={cn(INPUT_CLS, 'w-auto max-w-full')}
                          value={sort}
                          onChange={(event) => setSort(event.target.value)}
                        >
                          <option value="">Newest hires first</option>
                          <option value="open">Most open steps first</option>
                        </select>
                      )}
                      {(search || filter !== 'all' || hire || department || sort) && (
                        <Btn variant="quiet" onClick={clearFilters}>
                          Reset roster
                        </Btn>
                      )}
                    </>
                  }
                  end={
                    <ViewToggle
                      label="Staff layout"
                      options={LAYOUT_OPTIONS}
                      value={layout}
                      onChange={setLayout}
                    />
                  }
                />
                <ErpSection
                  title="Staff"
                  description="Pick someone to open their checklist."
                  count={staff.data ? visible.length : undefined}
                  landmark
                >
                  <div
                    className={cn(
                      'max-h-[28rem] overflow-y-auto lg:max-h-none lg:overflow-visible print:max-h-none print:overflow-visible',
                      grid ? 'p-[var(--erp-panel-pad,0.75rem)]' : 'p-1.5',
                    )}
                  >
                    {!staff.data ? (
                      <div className="flex flex-col gap-1.5" aria-hidden="true">
                        {[0, 1, 2, 3, 4].map((n) => (
                          <Skeleton key={n} className="h-12 w-full" />
                        ))}
                      </div>
                    ) : roster.length === 0 ? (
                      <EmptyState
                        icon={<UsersIcon />}
                        title="No one on staff"
                        hint="Add employees to start onboarding them."
                        action={
                          <ButtonLink to={erpModulePath('hr', 'employees')}>
                            Go to Employees
                          </ButtonLink>
                        }
                      />
                    ) : visible.length === 0 ? (
                      <NoMatches
                        bare
                        query={needle}
                        hint="Try another name, job title or department, or show everyone."
                        onClear={clearFilters}
                        clearLabel="Clear search and filter"
                      />
                    ) : grid ? (
                      <ErpGrid as="ul" min="15rem" label="Staff to onboard">
                        {roll}
                      </ErpGrid>
                    ) : (
                      <ul className="flex flex-col gap-0.5" aria-label="Staff to onboard">
                        {roll}
                      </ul>
                    )}
                  </div>
                </ErpSection>
              </ErpStack>
            </SplitView>
            {staff.data?.truncated && (
              <Chip tone="warn" icon={null} className="self-start">
                {showingOf(staff.data.rows.length, staff.data.total, 'employee')}
              </Chip>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
