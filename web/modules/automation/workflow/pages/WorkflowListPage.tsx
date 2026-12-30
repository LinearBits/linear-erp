import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ActivityIcon, CableIcon, LayoutTemplateIcon, WorkflowIcon } from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, Notice, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import { useModuleTitle } from '@erp/components/registryContext';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { countOf, showingOf } from '@erp/kit/format';
import { issueCount } from '../designer/canvasHelpers';
import {
  refreshWorkflows,
  useAutomationCatalog,
  useAutomationChangeSync,
} from '../lib/automationCatalog';
import { issueWords } from '../lib/issueWords';
import { connectionsPath, runsPath } from '../lib/paths';
import { listedWords } from '../lib/publication';
import { START_KINDS, startKindOf } from '../lib/startEvents';
import { recordTitle } from '../lib/valueChoices';
import { listWaitingWorkflows, WAITING_WORKFLOWS_KEY } from '../lib/waitingVersions';
import {
  deleteWorkflow,
  errorMessage,
  listWorkflows,
  setWorkflowEnabled,
  WORKFLOWS_KEY,
  type WorkflowSummary,
} from '../lib/workflowApi';
import {
  filterWorkflows,
  isWorkflowSort,
  sortWorkflows,
  WORKFLOW_SORTS,
  workflowRows,
  workflowStateCounts,
  type WorkflowRow,
  type WorkflowSort,
  type WorkflowStateFilter,
} from '../lib/workflowList';
import { FilterSelect } from '../components/FilterSelect';
import { TextLink } from '../components/links';
import { RunNow } from '../components/RunNow';
import { ShareSheet } from '../components/ShareSheet';
import { NewWorkflowSheet } from './NewWorkflowSheet';
import { workflowColumns } from './workflowColumns';

const NO_ROWS: readonly WorkflowSummary[] = [];
const STATES: readonly WorkflowStateFilter[] = ['all', 'on', 'off', 'failing'];

interface NewStart {
  readonly entity: string;
  readonly event: string;
}

const ANY_START: NewStart = { entity: '', event: '' };

/**
 * What the address asks to create: `?new=SalesOrder` for a workflow about a
 * kind of record, `?new=1` for any, with `&on=` for the event it starts on. It
 * is asked once and taken off the address, so Back never asks again.
 */
function useNewWorkflow(mayCreate: boolean) {
  const [asked, setAsked] = useQueryParam('new', '');
  const [event] = useQueryParam('on', '');
  const [start, setStart] = useState<NewStart | null>(null);
  useEffect(() => {
    if (!asked) return;
    if (mayCreate) setStart({ entity: asked === '1' ? '' : asked, event });
    setAsked(null, { resets: ['on'] });
  }, [asked, event, mayCreate, setAsked]);
  return {
    start,
    begin: useCallback(() => setStart(ANY_START), []),
    close: useCallback(() => setStart(null), []),
  } as const;
}

/** `/erp/workflow`: every automation of the workspace, with its switch. */
export default function WorkflowListPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const moduleTitle = useModuleTitle();
  const resource = useReviewResource(WORKFLOWS_KEY, listWorkflows);
  const waiting = useReviewResource(WAITING_WORKFLOWS_KEY, listWaitingWorkflows);
  const catalog = useAutomationCatalog();
  useAutomationChangeSync(refreshWorkflows);
  const [query, setQuery] = useQueryText('q');
  const [state, setState] = useQueryParam<WorkflowStateFilter>('state', 'all', { allowed: STATES });
  const [sort, setSort] = useQueryParam<WorkflowSort | ''>('sort', '', { allowed: WORKFLOW_SORTS });
  const [app, setApp] = useQueryParam('app', '');
  const [record, setRecord] = useQueryParam('record', '');
  const [start, setStart] = useQueryParam('start', '');
  const [owner, setOwner] = useQueryParam('owner', '');
  const [attention, setAttention] = useQueryParam<'waiting' | 'failed' | ''>('attention', '', {
    allowed: ['waiting', 'failed'],
  });
  const saving = useRef(false);
  const [toggling, setToggling] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<WorkflowRow | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [sharing, setSharing] = useState<WorkflowRow | null>(null);
  const [running, setRunning] = useState<WorkflowRow | null>(null);
  const mayCreate = can('workflows:create');
  const mayEdit = can('workflows:edit');
  const mayDelete = can('workflows:delete');
  const mayRun = can('workflows:manage');
  const adding = useNewWorkflow(mayCreate);

  const open = (id: string) =>
    void navigate(erpModulePath('workflow', `canvas/${encodeURIComponent(id)}`));

  const all = useMemo(
    () => workflowRows(resource.data ?? NO_ROWS, catalog.data, waiting.data),
    [catalog.data, resource.data, waiting.data],
  );
  const counts = useMemo(() => workflowStateCounts(all), [all]);
  const rows = useMemo(() => {
    const filtered = filterWorkflows(all, { query, state, module: app, recordType: record });
    return sortWorkflows(
      filtered.filter(
        (row) =>
          (!start || startKindOf(row.trigger || 'manual') === start) &&
          (!owner || row.ownerName === owner) &&
          (attention !== 'waiting' || row.waits) &&
          (attention !== 'failed' || row.recent.failed > 0),
      ),
      sort,
    );
  }, [all, app, query, record, sort, state, start, owner, attention]);
  const owners = useMemo(
    () => all.flatMap((row) => (row.ownerName ? [[row.ownerName, row.ownerName] as const] : [])),
    [all],
  );
  const resourceError = resource.lastError ?? resource.error;
  const waitingError = waiting.lastError ?? waiting.error;
  const ready = Boolean(resource.data && !resourceError && !resource.loading);
  const current = (row: WorkflowRow | null) => {
    if (!ready || !row) return undefined;
    return all.find(
      (item) =>
        item.id === row.id &&
        item.updatedAt === row.updatedAt &&
        item.name === row.name &&
        item.trigger === row.trigger &&
        item.enabled === row.enabled &&
        item.recordType === row.recordType,
    );
  };
  const canDelete = mayDelete && current(pendingDelete)?.canChange;
  const canShare = mayEdit && current(sharing)?.canShare;
  const canRun = mayRun && current(running)?.enabled;
  useEffect(() => {
    if (pendingDelete && !canDelete) setPendingDelete(null);
    if (sharing && !canShare) setSharing(null);
    if (running && !canRun) setRunning(null);
  }, [pendingDelete, canDelete, sharing, canShare, running, canRun]);
  const apps = useMemo(
    () =>
      all
        .map((row) => row.module)
        .filter(Boolean)
        .map((id) => [id, moduleTitle(id)] as const),
    [all, moduleTitle],
  );
  const records = useMemo(
    () =>
      all
        .filter((row) => row.recordType && (!app || row.module === app))
        .map((row) => [row.recordType, recordTitle(row.recordType)] as const),
    [all, app],
  );
  const waitingCount = all.filter((row) => row.waits).length;
  const known = resource.data ? counts : undefined;
  const stateOptions: readonly SegmentOption<WorkflowStateFilter>[] = [
    { value: 'all', label: 'All', count: known?.all },
    { value: 'on', label: 'On', count: known?.on, tone: 'good' },
    { value: 'off', label: 'Off', count: known?.off, tone: 'neutral' },
    { value: 'failing', label: 'Last run failed', count: known?.failing, tone: 'bad' },
  ];
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const narrowed =
    Boolean(query.trim() || app || record || start || owner || attention) || state !== 'all';
  const firstVisit = !narrowed && !resource.error && resource.data?.length === 0;
  const showAll = () => {
    setQuery('');
    setState('all');
    setApp(null);
    setRecord(null);
    setStart(null);
    setOwner(null);
    setAttention(null);
  };
  const { activeKey } = useListCursor(rows, (row) => row.id, { onOpen: (row) => open(row.id) });
  useFocusRescue(listRef, { fallback: searchRef });

  const toggle = async (row: WorkflowRow, enabled: boolean) => {
    if (saving.current || !mayEdit || !current(row)?.canChange) return;
    saving.current = true;
    setToggling(row.id);
    try {
      const answer = await setWorkflowEnabled(row.id, enabled, row.updatedAt);
      const [first] = enabled ? answer.issues : [];
      if (first) {
        const names = { catalog: catalog.data, appTitle: moduleTitle };
        toast.push(
          `${row.name} is now on. ${issueCount(answer.issues.length)} attention: ${issueWords(first, undefined, names)}`,
          'warn',
          { label: 'Open it', onClick: () => open(row.id) },
        );
        return;
      }
      const { detail } = listedWords({ ...row, enabled });
      toast.push(
        enabled ? `${row.name} is now on.${detail && ` ${detail}`}` : `${row.name} is now off.`,
        'success',
      );
    } catch (err) {
      toast.push(errorMessage(err, 'Could not switch the workflow.'), 'error');
    } finally {
      saving.current = false;
      setToggling(null);
      invalidateErpResources(WORKFLOWS_KEY);
    }
  };

  const remove = async () => {
    if (!pendingDelete || !canDelete || saving.current) return;
    saving.current = true;
    setDeleting(true);
    try {
      await deleteWorkflow(pendingDelete.id);
      toast.push(`${pendingDelete.name} was deleted.`, 'success');
      setPendingDelete(null);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not delete the workflow.'), 'error');
    } finally {
      saving.current = false;
      setDeleting(false);
      invalidateErpResources(WORKFLOWS_KEY);
    }
  };

  const columns = workflowColumns({
    moduleTitle,
    toggling,
    may: { edit: ready && mayEdit, delete: ready && mayDelete, run: ready && mayRun },
    onToggle: (row, enabled) => void toggle(row, enabled),
    onRun: setRunning,
    onShare: setSharing,
    onDelete: setPendingDelete,
  });

  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Automation"
      title="Workflows"
      description="What happens by itself when a record changes, at a set time, or when somebody starts it. New workflows start off."
      actions={
        <>
          <ButtonLink
            to={connectionsPath(record)}
            variant="quiet"
            icon={<CableIcon aria-hidden="true" className="size-3.5" />}
          >
            Connections
          </ButtonLink>
          <ButtonLink
            to={runsPath({ record })}
            variant="quiet"
            icon={<ActivityIcon aria-hidden="true" className="size-3.5" />}
          >
            View runs
          </ButtonLink>
          <ButtonLink
            to={erpModulePath('workflow', 'templates')}
            variant="quiet"
            icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
          >
            Templates
          </ButtonLink>
          <RefreshButton
            loading={resource.loading || waiting.loading}
            onClick={() => {
              resource.reload();
              waiting.reload();
            }}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {waitingCount > 0 && (
          <Notice
            compact
            badge="Waiting"
            badgeTone="warning"
            title={
              waitingCount === 1
                ? 'A version of a workflow waits for approval'
                : `Versions of ${countOf(waitingCount, 'workflow')} wait for approval`
            }
            description="What runs now keeps running until then."
            actions={
              can('workflowlogic:view') ? (
                <ButtonLink size="xs" to={erpModulePath('workflow', 'logic-changes')}>
                  See what waits
                </ButtonLink>
              ) : undefined
            }
          />
        )}
        {waitingError && (
          <RefreshFailed
            quiet
            what="the versions that wait for approval"
            error={waitingError}
            onRetry={waiting.reload}
          />
        )}
        {resource.data && (
          <StudioStatBar
            label="Workflow status"
            items={[
              {
                id: 'all',
                label: 'Total',
                value: counts.all,
                icon: WorkflowIcon,
                active: state === 'all',
                onClick: () => setState('all'),
              },
              {
                id: 'on',
                label: 'On',
                value: counts.on,
                tone: counts.on > 0 ? 'good' : 'neutral',
                active: state === 'on',
                onClick: () => setState('on'),
              },
              {
                id: 'off',
                label: 'Off',
                value: counts.off,
                active: state === 'off',
                onClick: () => setState('off'),
              },
              {
                id: 'failing',
                label: 'Last run failed',
                value: counts.failing,
                tone: counts.failing > 0 ? 'bad' : 'neutral',
                active: state === 'failing',
                onClick: () => setState('failing'),
              },
            ]}
          />
        )}
        <ErpToolbar
          label="Find workflows"
          sticky
          stickyFrom="lg"
          print="params"
          start={
            <>
              <SearchField
                label="Search workflows"
                printLabel="Search"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                inputRef={searchRef}
                className="w-full max-w-xs"
                slashFocus
              />
              <Segments<WorkflowStateFilter>
                label="Workflow state"
                options={stateOptions}
                value={state}
                onChange={setState}
              />
              <FilterSelect
                label="App"
                everything="All apps"
                value={app}
                current={app && moduleTitle(app)}
                options={apps}
                onChange={(next) => {
                  setApp(next || null);
                  setRecord(null);
                }}
              />
              <FilterSelect
                label="Record"
                everything="All records"
                value={record}
                current={record && recordTitle(record)}
                options={records}
                onChange={(next) => setRecord(next || null)}
              />
              <FilterSelect
                label="Starts"
                everything="Any trigger"
                value={start}
                current={start}
                options={START_KINDS.map(({ value, label }) => [value, label])}
                onChange={(next) => setStart(next || null)}
              />
              <FilterSelect
                label="Owner"
                everything="Any owner"
                value={owner}
                current={owner}
                options={owners}
                onChange={(next) => setOwner(next || null)}
              />
              <FilterSelect
                label="Review"
                everything="All workflows"
                value={attention}
                current={attention}
                options={[
                  ['failed', 'Failed this week'],
                  ['waiting', 'Awaiting approval'],
                ]}
                onChange={(next) =>
                  setAttention(next === 'waiting' || next === 'failed' ? next : null)
                }
              />
            </>
          }
          end={
            <>
              {resource.data && (
                <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {showingOf(rows.length, all.length, 'workflow')}
                </span>
              )}
              {mayCreate && <NewButton noun="workflow" onClick={adding.begin} />}
            </>
          }
        />
        {catalog.error && !catalog.data && all.length > 0 && (
          <RefreshFailed
            quiet
            what="which app each workflow belongs to"
            error={catalog.error}
            onRetry={catalog.reload}
          />
        )}
        {resourceError && !resource.data ? (
          <LoadFailed
            title="Workflows could not be loaded"
            error={resourceError}
            onRetry={resource.reload}
          />
        ) : (
          <div ref={listRef} className="contents">
            {resourceError && (
              <RefreshFailed
                quiet
                what="the latest workflows"
                error={resourceError}
                onRetry={resource.reload}
              />
            )}
            {firstVisit ? (
              <EmptyStatePresentational
                icon={WorkflowIcon}
                title={mayCreate ? 'Create your first workflow' : 'No workflows yet'}
                description="A workflow sends a notification, files a task, or calls an API when something happens."
              >
                {mayCreate && <NewButton noun="workflow" shortcut={false} onClick={adding.begin} />}
                <TextLink to={erpModulePath('workflow', 'templates')}>
                  Start from a template
                </TextLink>
              </EmptyStatePresentational>
            ) : (
              <div className="erp-stacked-records">
                <DataTable
                  label="Workflows"
                  columns={columns}
                  rows={rows}
                  rowKey={(row) => row.id}
                  loading={resource.loading}
                  failed={Boolean(resource.error)}
                  onRowActivate={(row) => open(row.id)}
                  activeKey={activeKey}
                  sort={sort || undefined}
                  onSort={(next) => setSort(isWorkflowSort(next) ? next : '')}
                  empty={
                    narrowed
                      ? noMatchesEmpty({
                          query,
                          onClear: showAll,
                          ...(query.trim() ? {} : { title: 'No workflow matches this filter' }),
                          hint: 'Try a different search or clear the filters.',
                        })
                      : { icon: <WorkflowIcon />, title: 'No workflows to show' }
                  }
                />
              </div>
            )}
          </div>
        )}
      </ErpStack>
      {adding.start && mayCreate && (
        <NewWorkflowSheet {...adding.start} onCreated={open} onClose={adding.close} />
      )}
      <RunNow workflow={canRun ? running : null} onClose={() => setRunning(null)} />
      <ShareSheet workflow={canShare ? sharing : null} onClose={() => setSharing(null)} />
      <ConfirmDialog
        open={Boolean(canDelete)}
        title={`Delete ${pendingDelete?.name ?? 'workflow'}?`}
        body="Nothing starts it any more and it leaves this list."
        confirmLabel="Delete workflow"
        busy={deleting}
        onConfirm={() => void remove()}
        onClose={() => setPendingDelete(null)}
      />
    </ErpPage>
  );
}
