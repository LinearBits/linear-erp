import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ReactFlowProvider } from '@xyflow/react';
import { NetworkIcon, UsersIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyStatePresentational, Skeleton } from '@linearbits/sdk/ui';
import { ensureReactFlowCssLoaded } from '@/shell/erpHostSeam';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { LoadFailed } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useDepartments, usePatchParams, useStaff } from '../hooks/hooks';
import {
  departmentForest,
  flattenForest,
  orgNodeLabel,
  reportingForest,
  searchOrg,
  type OrgMode,
  type OrgNode,
} from '../lib/orgChart';
import { OrgCanvas } from '../orgChart/OrgCanvas';
import { OrgSearch } from '../orgChart/OrgSearch';

const MODES: readonly { readonly value: OrgMode; readonly label: string }[] = [
  { value: 'reporting', label: 'Reporting lines' },
  { value: 'departments', label: 'Departments' },
];

/** `/erp/hr/org-chart`: who reports to whom, or each department and its staff. Read-only. */
export default function OrgChartPage() {
  const can = useErpCan();
  const canAdd = can('employees:create');
  const canViewDepartments = can('department:view');
  const staff = useStaff();
  const departments = useDepartments();
  const [params, patch] = usePatchParams();
  const mode: OrgMode =
    canViewDepartments && params.get('view') === 'departments' ? 'departments' : 'reporting';
  const focusId = params.get('focus');
  const { queryClient } = useAppRuntime();
  const [query, setQuery] = useState('');
  const [focusTick, setFocusTick] = useState(focusId ? 1 : 0);
  const [showMap, setShowMap] = useScreenPref<boolean>('overviewMap', true);

  const cssQuery = useQuery(
    {
      queryKey: ['erp', 'hr', 'react-flow-css'],
      queryFn: () => ensureReactFlowCssLoaded().then(() => true),
      staleTime: Infinity,
      gcTime: Infinity,
      retry: false,
    },
    queryClient,
  );
  const cssReady = cssQuery.isSuccess;
  const cssError = cssQuery.isError ? 'Could not load the chart canvas.' : null;

  const people = useMemo(() => staff.data?.rows ?? [], [staff.data]);
  const byId = useMemo(() => new Map(people.map((p) => [p.id, p])), [people]);
  const deptNames = useMemo(
    () => new Map((departments.data ?? []).map((d) => [d.id, d.name])),
    [departments.data],
  );
  const reporting = useMemo(() => reportingForest(people), [people]);
  const reports = useMemo(
    () => new Map(flattenForest(reporting).map((node) => [node.id, node.children.length])),
    [reporting],
  );
  const gaps = useMemo(() => reporting.filter((root) => root.person?.managerId), [reporting]);
  const forest = useMemo(
    () => (mode === 'departments' ? departmentForest(people, departments.data ?? []) : reporting),
    [mode, people, departments.data, reporting],
  );
  const flat = useMemo(() => flattenForest(forest), [forest]);
  const results = useMemo(() => searchOrg(flat, query), [flat, query]);
  const branch = flat.find((node) => node.id === params.get('branch'));
  const showingGaps =
    !branch && mode === 'reporting' && params.get('gaps') === '1' && gaps.length > 0;
  const visible = useMemo(
    () => (branch ? [branch] : showingGaps ? gaps : forest),
    [branch, showingGaps, gaps, forest],
  );
  const visibleNodes = useMemo(() => flattenForest(visible), [visible]);
  const selected = visibleNodes.find((node) => node.id === focusId);
  const scoped = Boolean(branch || showingGaps);

  const select = (id: string | null, focus = false) => {
    const outside = id && !visibleNodes.some((node) => node.id === id);
    patch(outside ? { focus: id, branch: null, gaps: null } : { focus: id });
    if (id && focus) setFocusTick((t) => t + 1);
  };
  const setMode = (value: OrgMode) => {
    setQuery('');
    const focus = selected?.person?.id ?? null;
    patch(
      { view: value === 'reporting' ? null : value, focus, branch: null, gaps: null },
      { push: true },
    );
    if (focus) setFocusTick((t) => t + 1);
  };
  const setScope = (branchId: string | null, reviewGaps = false) => {
    setQuery('');
    patch(
      {
        branch: branchId,
        gaps: reviewGaps ? '1' : null,
        focus: reviewGaps ? null : (selected?.id ?? null),
      },
      { push: true },
    );
  };
  const pick = (node: OrgNode) => {
    select(node.id, true);
    setQuery('');
  };
  const reload = () => {
    staff.reload();
    if (canViewDepartments) departments.reload();
  };

  const loading = !staff.data || (mode === 'departments' && !departments.data) || !cssReady;
  const staffError = staff.lastError ?? staff.error;
  const departmentError = canViewDepartments ? (departments.lastError ?? departments.error) : null;
  const failed =
    (staffError && !staff.data) || (mode === 'departments' && departmentError && !departments.data);

  return (
    <ErpPage
      size="full"
      icon={NetworkIcon}
      eyebrow="HR"
      title="Org chart"
      description="Reporting lines from each employee's manager, or departments with their staff. Edit a manager on the employee's record."
      actions={
        <RefreshButton
          loading={staff.loading || departments.loading}
          onClick={reload}
          updatedAt={[staff.updatedAt, departments.updatedAt]}
        />
      }
      fill
    >
      <ErpToolbar
        label="Chart controls"
        className="border-b border-edge px-[var(--hpad,1rem)] py-2"
        start={
          <>
            <OrgSearch
              label={mode === 'reporting' ? 'Find a person' : 'Find a person or department'}
              query={query}
              results={results}
              onQuery={setQuery}
              onPick={pick}
            />
            {canViewDepartments && (
              <Segments label="Arrange by" options={MODES} value={mode} onChange={setMode} />
            )}
            {scoped && (
              <Btn variant="quiet" onClick={() => setScope(null)}>
                Show whole chart
              </Btn>
            )}
            {selected && selected.children.length > 0 && selected !== branch && (
              <Btn variant="quiet" onClick={() => setScope(selected.id)}>
                Show only this branch
              </Btn>
            )}
          </>
        }
        end={
          <>
            {staff.data && (
              <span
                className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1.5 text-ink3')}
                aria-live="polite"
              >
                <Chip tone="accent" icon={null}>
                  {branch && `${orgNodeLabel(branch)} · `}
                  {showingGaps &&
                    `${countOf(gaps.length, 'unresolved manager', 'unresolved managers')} · `}
                  {countOf(visibleNodes.filter((node) => node.person).length, 'person', 'people')}
                </Chip>
                {mode === 'reporting' && !scoped && (
                  <span>{`${formatCount(people.length - reporting.length)} with a manager set`}</span>
                )}
                {mode === 'reporting' && gaps.length > 0 && !showingGaps && (
                  <Btn variant="quiet" onClick={() => setScope(null, true)}>
                    {countOf(gaps.length, 'unresolved manager', 'unresolved managers')}
                  </Btn>
                )}
                {staff.data.truncated && (
                  <Chip tone="warn" icon={null}>
                    {`First ${formatCount(people.length)} of ${formatCount(staff.data.total)}`}
                  </Chip>
                )}
              </span>
            )}
            <ErpSwitch
              label="Overview map"
              checked={showMap}
              onChange={setShowMap}
              className="hidden lg:flex"
            />
          </>
        }
      />
      {!failed && (staffError || departmentError) && (
        <RefreshFailed
          quiet
          what={staffError ? 'staff' : 'departments'}
          error={staffError ?? departmentError}
          onRetry={reload}
        />
      )}
      <div className="relative min-h-[24rem] flex-1">
        {failed ? (
          <div className="p-[var(--hpad,1rem)]">
            <LoadFailed
              title="Could not load the org chart."
              error={!staff.data ? staffError : departmentError}
              onRetry={reload}
            />
          </div>
        ) : cssError ? (
          <div className="p-[var(--hpad,1rem)]">
            <LoadFailed title={cssError} onRetry={() => window.location.reload()} />
          </div>
        ) : loading ? (
          <div
            className="flex h-full flex-col items-center justify-center gap-[var(--erp-section-gap,0.75rem)] p-6"
            role="status"
            aria-label="Loading the org chart"
          >
            <Skeleton className="h-16 w-52" />
            <div className="flex gap-[var(--erp-section-gap,0.75rem)]">
              <Skeleton className="h-16 w-44" />
              <Skeleton className="h-16 w-44" />
              <Skeleton className="hidden h-16 w-44 sm:block" />
            </div>
          </div>
        ) : people.length === 0 ? (
          <div className="p-[var(--hpad,1rem)]">
            <EmptyStatePresentational
              icon={UsersIcon}
              title={canAdd ? 'Add an employee to start the chart' : 'No one on staff yet'}
              description="The chart draws who reports to whom from the manager set on each employee."
            >
              {canAdd && (
                <NewButton noun="employee" to={`${erpModulePath('hr', 'employees')}?new=1`} />
              )}
            </EmptyStatePresentational>
          </div>
        ) : (
          <PanelBoundary
            what="the org chart"
            resetKeys={[mode]}
            fallbackClassName="p-[var(--hpad,1rem)]"
          >
            <ReactFlowProvider key={JSON.stringify([mode, branch?.id, showingGaps])}>
              <OrgCanvas
                forest={visible}
                selectedId={selected?.id ?? null}
                reports={reports}
                unresolvedManager={gaps.some((root) => root.id === selected?.id)}
                focusTick={focusTick}
                query={query}
                showMap={showMap}
                byId={byId}
                departmentName={(id) => deptNames.get(id) ?? ''}
                onSelect={select}
              />
            </ReactFlowProvider>
          </PanelBoundary>
        )}
      </div>
    </ErpPage>
  );
}
