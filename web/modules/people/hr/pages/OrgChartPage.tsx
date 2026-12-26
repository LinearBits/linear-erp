import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ReactFlowProvider } from '@xyflow/react';
import { NetworkIcon, UsersIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyStatePresentational, Skeleton } from '@linearbits/sdk/ui';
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
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useDepartments, usePatchParams, useStaff } from '../hooks/hooks';
import {
  departmentForest,
  flattenForest,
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
  const canAdd = useErpCan()('employees:create');
  const staff = useStaff();
  const departments = useDepartments();
  const [params, patch] = usePatchParams();
  const mode: OrgMode = params.get('view') === 'departments' ? 'departments' : 'reporting';
  const selectedId = params.get('focus');
  const { queryClient } = useAppRuntime();
  const [query, setQuery] = useState('');
  const [focusTick, setFocusTick] = useState(selectedId ? 1 : 0);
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
  const forest = useMemo(
    () =>
      mode === 'departments'
        ? departmentForest(people, departments.data ?? [])
        : reportingForest(people),
    [mode, people, departments.data],
  );
  const flat = useMemo(() => flattenForest(forest), [forest]);
  const results = useMemo(() => searchOrg(flat, query), [flat, query]);
  const withManager = useMemo(
    () => people.filter((p) => p.managerId && byId.has(p.managerId)).length,
    [people, byId],
  );

  const select = (id: string | null, focus = false) => {
    patch({ focus: id });
    if (id && focus) setFocusTick((t) => t + 1);
  };
  const setMode = (value: OrgMode) =>
    patch({ view: value === 'reporting' ? null : value, focus: null }, { push: true });
  const pick = (node: OrgNode) => {
    select(node.id, true);
    setQuery('');
  };
  const reload = () => {
    staff.reload();
    departments.reload();
  };

  const loading = !staff.data || !departments.data || !cssReady;
  const failed = (staff.error && !staff.data) || (departments.error && !departments.data);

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
            <Segments label="Arrange by" options={MODES} value={mode} onChange={setMode} />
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
                  {countOf(people.length, 'person', 'people')}
                </Chip>
                {mode === 'reporting' && (
                  <span>{`${formatCount(withManager)} with a manager set`}</span>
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
      <div className="relative min-h-[24rem] flex-1">
        {failed ? (
          <div className="p-[var(--hpad,1rem)]">
            <LoadFailed
              title="Could not load the org chart."
              error={staff.error ?? departments.error}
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
            <ReactFlowProvider key={mode}>
              <OrgCanvas
                forest={forest}
                selectedId={selectedId}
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
