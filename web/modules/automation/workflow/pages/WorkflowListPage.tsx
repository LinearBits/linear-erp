import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ActivityIcon,
  CableIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  ListIcon,
  SlidersHorizontalIcon,
  UploadIcon,
  WorkflowIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyStatePresentational, Notice, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { useListCursor, usePageKeys } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import { useModuleTitle } from '@erp/components/registryContext';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { countOf, showingOf } from '@erp/kit/format';
import { issueCount } from '../designer/canvasHelpers';
import { refreshWorkflows, useAutomationCatalog, useAutomationChangeSync } from '../lib/automationCatalog';
import { issueWords } from '../lib/issueWords';
import { connectionsPath, runsPath } from '../lib/paths';
import { listedWords } from '../lib/publication';
import { START_KINDS, startKindOf } from '../lib/startEvents';
import { recordTitle } from '../lib/valueChoices';
import { listWaitingWorkflows, WAITING_WORKFLOWS_KEY } from '../lib/waitingVersions';
import {
  createWorkflow, deleteWorkflow, errorMessage, getWorkflow, listWorkflows,
  saveWorkflow, setWorkflowEnabled, WORKFLOWS_KEY, type WorkflowSummary,
} from '../lib/workflowApi';
import {
  filterWorkflows, isWorkflowSort, sortWorkflows, WORKFLOW_SORTS,
  workflowRows, workflowStateCounts, type WorkflowRow, type WorkflowSort, type WorkflowStateFilter,
} from '../lib/workflowList';
import {
  downloadJson, portableGraph, slugFilename, workflowToPortable, type PortableWorkflow,
} from '../lib/workflowPortable';
import { FilterSelect } from '../components/FilterSelect';
import { TextLink } from '../components/links';
import { RunNow } from '../components/RunNow';
import { ShareSheet } from '../components/ShareSheet';
import { WorkflowBulkBar } from '../components/WorkflowBulkBar';
import { WorkflowCards } from '../components/WorkflowCards';
import { WorkflowImportSheet } from '../components/WorkflowImportSheet';
import { WorkflowRenameSheet } from '../components/WorkflowRenameSheet';
import { NewWorkflowSheet } from './NewWorkflowSheet';
import { workflowColumns } from './workflowColumns';

const NO_ROWS: readonly WorkflowSummary[] = [];
const STATES: readonly WorkflowStateFilter[] = ['all', 'on', 'off', 'failing'];
const VIEW_OPTIONS = [
  { value: 'table', label: 'Table', icon: ListIcon },
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
] as const;

interface NewStart {
  readonly entity: string;
  readonly event: string;
}
const ANY_START: NewStart = { entity: '', event: '' };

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

/** `/erp/workflow`: compact automation workspace with table/cards, pinning, bulk actions, import/export, duplicate, rename, quick views, and shortcuts. */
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
  const [view, setView] = useViewMode(['table', 'cards'] as const, 'table', 'workflowView');
  const [pinnedRaw, setPinnedRaw] = useScreenPref<string>('pinned', '');
  const pinnedIds = useMemo(() => (pinnedRaw ? pinnedRaw.split(',').filter(Boolean) : []), [pinnedRaw]);
  const setPinnedIds = (next: readonly string[]) => setPinnedRaw(next.join(','));
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set());
  const [importOpen, setImportOpen] = useState(false);
  const [renaming, setRenaming] = useState<WorkflowRow | null>(null);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [confirmBulkDelete, setConfirmBulkDelete] = useState(false);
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

  const pinnedSet = useMemo(() => new Set(pinnedIds), [pinnedIds]);
  const togglePin = (id: string) =>
    setPinnedIds(pinnedSet.has(id) ? pinnedIds.filter((p) => p !== id) : [...pinnedIds, id]);

  const all = useMemo(
    () => workflowRows(resource.data ?? NO_ROWS, catalog.data, waiting.data),
    [catalog.data, resource.data, waiting.data],
  );
  const counts = useMemo(() => workflowStateCounts(all), [all]);
  const rows = useMemo(() => {
    const filtered = filterWorkflows(all, { query, state, module: app, recordType: record });
    const sorted = sortWorkflows(
      filtered.filter(
        (row) =>
          (!start || startKindOf(row.trigger || 'manual') === start) &&
          (!owner || row.ownerName === owner) &&
          (attention !== 'waiting' || row.waits) &&
          (attention !== 'failed' || row.recent.failed > 0),
      ),
      sort,
    );
    return [...sorted].sort((a, b) => Number(pinnedSet.has(b.id)) - Number(pinnedSet.has(a.id)));
  }, [all, app, query, record, sort, state, start, owner, attention, pinnedSet]);

  const liveSelected = useMemo(
    () => new Set([...selected].filter((id) => all.some((row) => row.id === id))),
    [all, selected],
  );
  const secondaryCount = [app, record, start, owner, attention].filter(Boolean).length;
  const showMoreFilters = filtersOpen || secondaryCount > 0;
  const resourceError = resource.lastError ?? resource.error;
  const waitingError = waiting.lastError ?? waiting.error;
  const ready = Boolean(resource.data && !resourceError && !resource.loading);
  const current = (row: WorkflowRow | null) =>
    !ready || !row
      ? undefined
      : all.find((item) => item.id === row.id && item.updatedAt === row.updatedAt && item.name === row.name && item.trigger === row.trigger && item.enabled === row.enabled && item.recordType === row.recordType);
  const canDelete = mayDelete && current(pendingDelete)?.canChange;
  const canShare = mayEdit && current(sharing)?.canShare;
  const canRun = mayRun && current(running)?.enabled;
  useEffect(() => {
    if (pendingDelete && !canDelete) setPendingDelete(null);
    if (sharing && !canShare) setSharing(null);
    if (running && !canRun) setRunning(null);
  }, [pendingDelete, canDelete, sharing, canShare, running, canRun]);

  const apps = useMemo(() => [...new Map(all.map((r) => r.module).filter(Boolean).map((id) => [id, moduleTitle(id)] as const)).entries()], [all, moduleTitle]);
  const records = useMemo(() => [...new Map(all.filter((r) => r.recordType && (!app || r.module === app)).map((r) => [r.recordType, recordTitle(r.recordType)] as const)).entries()], [all, app]);
  const owners = useMemo(() => [...new Map(all.flatMap((r) => (r.ownerName ? [[r.ownerName, r.ownerName] as const] : []))).entries()], [all]);
  const waitingCount = all.filter((row) => row.waits).length;
  const healthyPct = counts.on > 0 ? Math.round(((counts.on - counts.failing) / counts.on) * 100) : 100;
  const known = resource.data ? counts : undefined;
  const stateOptions: readonly SegmentOption<WorkflowStateFilter>[] = [
    { value: 'all', label: 'All', count: known?.all },
    { value: 'on', label: 'On', count: known?.on, tone: 'good' },
    { value: 'off', label: 'Off', count: known?.off, tone: 'neutral' },
    { value: 'failing', label: 'Last run failed', count: known?.failing, tone: 'bad' },
  ];
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const narrowed = Boolean(query.trim() || secondaryCount > 0) || state !== 'all';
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
  usePageKeys({ '?': { run: () => setShortcutsOpen(true), label: 'Show workflow shortcuts' } });
  useFocusRescue(listRef, { fallback: searchRef });

  const toggle = async (row: WorkflowRow, enabled: boolean) => {
    if (saving.current || !mayEdit || !current(row)?.canChange) return;
    saving.current = true;
    setToggling(row.id);
    try {
      const answer = await setWorkflowEnabled(row.id, enabled, row.updatedAt);
      const [first] = enabled ? answer.issues : [];
      if (first) {
        toast.push(`${row.name} is now on. ${issueCount(answer.issues.length)} attention: ${issueWords(first, undefined, { catalog: catalog.data, appTitle: moduleTitle })}`, 'warn', { label: 'Open it', onClick: () => open(row.id) });
        return;
      }
      const { detail } = listedWords({ ...row, enabled });
      toast.push(enabled ? `${row.name} is now on.${detail && ` ${detail}`}` : `${row.name} is now off.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not switch the workflow.'), 'error');
    } finally {
      saving.current = false;
      setToggling(null);
      invalidateErpResources(WORKFLOWS_KEY);
    }
  };

  const duplicate = async (row: WorkflowRow) => {
    if (!mayCreate || saving.current) return;
    saving.current = true;
    try {
      const doc = await getWorkflow(row.id);
      const copy = await createWorkflow(`${row.name} (Copy)`, { nodes: doc.nodes, edges: doc.edges, ...(doc.view ? { view: doc.view } : {}) }, doc.tags);
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(`Duplicated as “${copy.name}”.`, 'success', { label: 'Open', onClick: () => open(copy.id) });
    } catch (err) {
      toast.push(errorMessage(err, 'Could not duplicate the workflow.'), 'error');
    } finally {
      saving.current = false;
    }
  };
  const exportOne = async (row: WorkflowRow) => {
    try {
      downloadJson(slugFilename(row.name), workflowToPortable(await getWorkflow(row.id)));
      toast.push(`Exported ${row.name}.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not export the workflow.'), 'error');
    }
  };
  const copyLink = async (row: WorkflowRow) => {
    const url = `${window.location.origin}${erpModulePath('workflow', `canvas/${encodeURIComponent(row.id)}`)}`;
    try {
      await navigator.clipboard.writeText(url);
      toast.push('Workflow link copied.', 'success');
    } catch {
      toast.push('Could not access clipboard.', 'error');
    }
  };
  const rename = async (row: WorkflowRow, nextName: string) => {
    setBulkBusy(true);
    try {
      const doc = await getWorkflow(row.id);
      await saveWorkflow(row.id, { name: nextName, version: doc.updatedAt, nodes: doc.nodes, edges: doc.edges, ...(doc.view ? { view: doc.view } : {}), tags: doc.tags });
      invalidateErpResources(WORKFLOWS_KEY);
      setRenaming(null);
      toast.push(`Renamed to “${nextName}”.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not rename the workflow.'), 'error');
    } finally {
      setBulkBusy(false);
    }
  };
  const importWorkflows = async (items: readonly PortableWorkflow[]) => {
    setBulkBusy(true);
    try {
      let lastId = '';
      for (const item of items) {
        const created = await createWorkflow(item.name, portableGraph(item), item.tags);
        lastId = created.id;
      }
      invalidateErpResources(WORKFLOWS_KEY);
      setImportOpen(false);
      toast.push(`Imported ${countOf(items.length, 'workflow')}.`, 'success', lastId && items.length === 1 ? { label: 'Open', onClick: () => open(lastId) } : undefined);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not import the workflow.'), 'error');
    } finally {
      setBulkBusy(false);
    }
  };
  const bulkToggle = async (enabled: boolean) => {
    setBulkBusy(true);
    try {
      const targets = all.filter((row) => liveSelected.has(row.id) && row.canChange && row.enabled !== enabled);
      for (const row of targets) await setWorkflowEnabled(row.id, enabled, row.updatedAt);
      setSelected(new Set());
      toast.push(`${enabled ? 'Turned on' : 'Turned off'} ${countOf(targets.length, 'workflow')}.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not update selected workflows.'), 'error');
    } finally {
      invalidateErpResources(WORKFLOWS_KEY);
      setBulkBusy(false);
    }
  };
  const bulkExport = async () => {
    setBulkBusy(true);
    try {
      const ids = [...liveSelected];
      const docs = await Promise.all(ids.map((id) => getWorkflow(id)));
      downloadJson('workflows-export.json', { workflows: docs.map(workflowToPortable) });
      toast.push(`Exported ${countOf(docs.length, 'workflow')}.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not export selected workflows.'), 'error');
    } finally {
      setBulkBusy(false);
    }
  };
  const bulkDelete = async () => {
    setBulkBusy(true);
    try {
      const targets = all.filter((row) => liveSelected.has(row.id) && row.canChange);
      for (const row of targets) await deleteWorkflow(row.id);
      setSelected(new Set());
      setConfirmBulkDelete(false);
      toast.push(`Deleted ${countOf(targets.length, 'workflow')}.`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not delete selected workflows.'), 'error');
    } finally {
      invalidateErpResources(WORKFLOWS_KEY);
      setBulkBusy(false);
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

  const toggleSelect = (id: string, checked: boolean) =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  const viewRuns = (row: WorkflowRow) => void navigate(runsPath({ workflow: row.id }));
  const sharedMay = { create: ready && mayCreate, edit: ready && mayEdit, delete: ready && mayDelete, run: ready && mayRun };
  const columns = workflowColumns({
    moduleTitle, toggling, selected: liveSelected, pinned: pinnedSet, may: sharedMay,
    onSelect: toggleSelect, onPin: togglePin, onToggle: (row, enabled) => void toggle(row, enabled),
    onRun: setRunning, onDuplicate: (row) => void duplicate(row), onExport: (row) => void exportOne(row),
    onRename: setRenaming, onCopyLink: (row) => void copyLink(row), onViewRuns: viewRuns, onShare: setSharing, onDelete: setPendingDelete,
  });

  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Automation"
      title="Workflows"
      description="Automations triggered by records, schedules, or manual runs."
      actions={
        <>
          <ButtonLink to={connectionsPath(record)} variant="quiet" icon={<CableIcon aria-hidden="true" className="size-3.5" />}>Connections</ButtonLink>
          <ButtonLink to={runsPath({ record })} variant="quiet" icon={<ActivityIcon aria-hidden="true" className="size-3.5" />}>View runs</ButtonLink>
          <ButtonLink to={erpModulePath('workflow', 'templates')} variant="quiet" icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}>Templates</ButtonLink>
          {mayCreate && (
            <Btn size="sm" variant="quiet" icon={<UploadIcon aria-hidden="true" className="size-3.5" />} onClick={() => setImportOpen(true)}>
              Import JSON
            </Btn>
          )}
          <RefreshButton loading={resource.loading || waiting.loading} onClick={() => { resource.reload(); waiting.reload(); }} updatedAt={resource.updatedAt} />
        </>
      }
    >
      <ErpStack tight>
        {waitingCount > 0 && (
          <Notice
            compact
            badge="Waiting"
            badgeTone="warning"
            title={waitingCount === 1 ? 'A version of a workflow waits for approval' : `Versions of ${countOf(waitingCount, 'workflow')} wait for approval`}
            description="What runs now keeps running until then."
            actions={can('workflowlogic:view') ? <ButtonLink size="xs" to={erpModulePath('workflow', 'logic-changes')}>See what waits</ButtonLink> : undefined}
          />
        )}
        {waitingError && <RefreshFailed quiet what="the versions that wait for approval" error={waitingError} onRetry={waiting.reload} />}
        {resource.data && (
          <StudioStatBar
            label="Workflow status"
            items={[
              { id: 'all', label: 'Total', value: counts.all, icon: WorkflowIcon, active: state === 'all' && !attention, onClick: () => { setState('all'); setAttention(null); } },
              { id: 'on', label: 'On', value: counts.on, tone: counts.on > 0 ? 'good' : 'neutral', active: state === 'on', onClick: () => setState('on') },
              { id: 'off', label: 'Off', value: counts.off, active: state === 'off', onClick: () => setState('off') },
              { id: 'failing', label: 'Last run failed', value: counts.failing, tone: counts.failing > 0 ? 'bad' : 'neutral', active: state === 'failing', onClick: () => setState('failing') },
              { id: 'waiting', label: 'Awaiting approval', value: waitingCount, tone: waitingCount > 0 ? 'warn' : 'neutral', active: attention === 'waiting', onClick: () => setAttention(attention === 'waiting' ? null : 'waiting') },
              { id: 'health', label: 'Healthy', value: `${healthyPct}%`, tone: healthyPct === 100 ? 'good' : 'warn' },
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
              <SearchField label="Search workflows" printLabel="Search" value={query} onChange={setQuery} onClear={() => setQuery('')} inputRef={searchRef} className="w-full max-w-xs" slashFocus />
              <Segments<WorkflowStateFilter> label="Workflow state" options={stateOptions} value={state} onChange={setState} />
              <Btn size="xs" variant={showMoreFilters ? 'primary' : 'ghost'} icon={<SlidersHorizontalIcon className="size-3" aria-hidden="true" />} onClick={() => setFiltersOpen((v) => !v)}>
                {secondaryCount > 0 ? `Filters (${secondaryCount})` : 'Filters'}
              </Btn>
            </>
          }
          end={
            <>
              {resource.data && <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>{showingOf(rows.length, all.length, 'workflow')}</span>}
              <ViewToggle label="Workflow layout" options={VIEW_OPTIONS} value={view} onChange={setView} />
              {mayCreate && <NewButton noun="workflow" onClick={adding.begin} />}
            </>
          }
        />
        {showMoreFilters && (
          <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-3 py-2">
            <div className="flex w-full flex-wrap items-center gap-1 border-b border-edge pb-2">
              <Btn size="xs" variant={!start && !attention ? 'primary' : 'quiet'} onClick={() => { setStart(null); setAttention(null); }}>All</Btn>
              <Btn size="xs" variant={attention === 'failed' ? 'primary' : 'quiet'} onClick={() => setAttention(attention === 'failed' ? null : 'failed')}>Needs attention</Btn>
              <Btn size="xs" variant={start === 'manual' ? 'primary' : 'quiet'} onClick={() => setStart(start === 'manual' ? null : 'manual')}>Manual</Btn>
              <Btn size="xs" variant={start === 'schedule' ? 'primary' : 'quiet'} onClick={() => setStart(start === 'schedule' ? null : 'schedule')}>Scheduled</Btn>
              <Btn size="xs" variant={start === 'event' ? 'primary' : 'quiet'} onClick={() => setStart(start === 'event' ? null : 'event')}>Event-driven</Btn>
            </div>
            <FilterSelect label="App" everything="All apps" value={app} current={app && moduleTitle(app)} options={apps} onChange={(next) => { setApp(next || null); setRecord(null); }} />
            <FilterSelect label="Record" everything="All records" value={record} current={record && recordTitle(record)} options={records} onChange={(next) => setRecord(next || null)} />
            <FilterSelect label="Starts" everything="Any trigger" value={start} current={start} options={START_KINDS.map(({ value, label }) => [value, label])} onChange={(next) => setStart(next || null)} />
            <FilterSelect label="Owner" everything="Any owner" value={owner} current={owner} options={owners} onChange={(next) => setOwner(next || null)} />
            <FilterSelect label="Review" everything="All workflows" value={attention} current={attention} options={[['failed', 'Failed this week'], ['waiting', 'Awaiting approval']]} onChange={(next) => setAttention(next === 'waiting' || next === 'failed' ? next : null)} />
            {narrowed && <Btn size="xs" variant="quiet" onClick={showAll}>Clear all</Btn>}
          </div>
        )}
        <WorkflowBulkBar
          count={liveSelected.size}
          busy={bulkBusy}
          mayEdit={ready && mayEdit}
          mayDelete={ready && mayDelete}
          onEnable={() => void bulkToggle(true)}
          onDisable={() => void bulkToggle(false)}
          onExport={() => void bulkExport()}
          onDelete={() => setConfirmBulkDelete(true)}
          onClear={() => setSelected(new Set())}
        />
        {catalog.error && !catalog.data && all.length > 0 && <RefreshFailed quiet what="which app each workflow belongs to" error={catalog.error} onRetry={catalog.reload} />}
        {resourceError && !resource.data ? (
          <LoadFailed title="Workflows could not be loaded" error={resourceError} onRetry={resource.reload} />
        ) : (
          <div ref={listRef} className="contents">
            {resourceError && <RefreshFailed quiet what="the latest workflows" error={resourceError} onRetry={resource.reload} />}
            {firstVisit ? (
              <EmptyStatePresentational icon={WorkflowIcon} title={mayCreate ? 'Create your first workflow' : 'No workflows yet'} description="A workflow sends a notification, files a task, or calls an API when something happens.">
                {mayCreate && <NewButton noun="workflow" shortcut={false} onClick={adding.begin} />}
                <TextLink to={erpModulePath('workflow', 'templates')}>Start from a template</TextLink>
              </EmptyStatePresentational>
            ) : view === 'cards' && !resource.loading ? (
              rows.length === 0 ? (
                <div className="p-6 text-center text-sm text-ink3">
                  No workflow matches this filter. <button type="button" className="font-medium text-accent underline" onClick={showAll}>Clear filters</button>
                </div>
              ) : (
                <WorkflowCards rows={rows} selected={liveSelected} pinned={pinnedSet} toggling={toggling} may={sharedMay} onSelect={toggleSelect} onPin={togglePin} onOpen={open} onToggle={(row, enabled) => void toggle(row, enabled)} onRun={setRunning} onDuplicate={(row) => void duplicate(row)} onExport={(row) => void exportOne(row)} onRename={setRenaming} onCopyLink={(row) => void copyLink(row)} onViewRuns={viewRuns} onShare={setSharing} onDelete={setPendingDelete} />
              )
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
                  empty={narrowed ? noMatchesEmpty({ query, onClear: showAll, ...(query.trim() ? {} : { title: 'No workflow matches this filter' }), hint: 'Try a different search or clear the filters.' }) : { icon: <WorkflowIcon />, title: 'No workflows to show' }}
                />
              </div>
            )}
          </div>
        )}
      </ErpStack>
      {adding.start && mayCreate && <NewWorkflowSheet {...adding.start} onCreated={open} onClose={adding.close} />}
      <WorkflowImportSheet open={importOpen} busy={bulkBusy} onImport={importWorkflows} onClose={() => setImportOpen(false)} />
      <WorkflowRenameSheet key={renaming?.id ?? ''} workflow={renaming} busy={bulkBusy} onRename={rename} onClose={() => setRenaming(null)} />
      <RunNow workflow={canRun ? running : null} onClose={() => setRunning(null)} />
      <ShareSheet workflow={canShare ? sharing : null} onClose={() => setSharing(null)} />
      <ConfirmDialog open={Boolean(canDelete)} title={`Delete ${pendingDelete?.name ?? 'workflow'}?`} body="Nothing starts it any more and it leaves this list." confirmLabel="Delete workflow" busy={deleting} onConfirm={() => void remove()} onClose={() => setPendingDelete(null)} />
      <ConfirmDialog open={confirmBulkDelete} title={`Delete ${countOf(liveSelected.size, 'workflow')}?`} body="Nothing starts them any more and they leave this list." confirmLabel="Delete selected" tone="danger" busy={bulkBusy} onConfirm={() => void bulkDelete()} onClose={() => setConfirmBulkDelete(false)} />
      <ErpDialog open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} size="small" title="Workflow shortcuts">
        <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2')}>
          <dt className="font-mono font-semibold text-ink">n</dt><dd className="m-0 text-ink2">New workflow</dd>
          <dt className="font-mono font-semibold text-ink">/</dt><dd className="m-0 text-ink2">Focus search</dd>
          <dt className="font-mono font-semibold text-ink">j / k</dt><dd className="m-0 text-ink2">Move between rows</dd>
          <dt className="font-mono font-semibold text-ink">Enter</dt><dd className="m-0 text-ink2">Open selected workflow</dd>
          <dt className="font-mono font-semibold text-ink">?</dt><dd className="m-0 text-ink2">Show this help</dd>
        </dl>
      </ErpDialog>
    </ErpPage>
  );
}
