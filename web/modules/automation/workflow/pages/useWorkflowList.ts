import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useFocusRescue } from '@erp/components/focusRescue';
import { useListCursor, usePageKeys } from '@erp/components/pageKeys';
import { type SegmentOption } from '@erp/components/Segments';
import { useModuleTitle } from '@erp/components/registryContext';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { countOf } from '@erp/kit/format';
import { issueCount } from '../designer/canvasHelpers';
import {
  refreshWorkflows,
  useAutomationCatalog,
  useAutomationChangeSync,
} from '../lib/automationCatalog';
import { issueWords } from '../lib/issueWords';
import { runsPath } from '../lib/paths';
import { listedWords } from '../lib/publication';
import { startKindOf } from '../lib/startEvents';
import { recordTitle } from '../lib/valueChoices';
import { listWaitingWorkflows, WAITING_WORKFLOWS_KEY } from '../lib/waitingVersions';
import {
  createWorkflow,
  deleteWorkflow,
  errorMessage,
  getWorkflow,
  listWorkflows,
  saveWorkflow,
  setWorkflowEnabled,
  WORKFLOWS_KEY,
  type WorkflowSummary,
} from '../lib/workflowApi';
import {
  filterWorkflows,
  sortWorkflows,
  WORKFLOW_SORTS,
  workflowRows,
  workflowStateCounts,
  type WorkflowRow,
  type WorkflowSort,
  type WorkflowStateFilter,
} from '../lib/workflowList';
import {
  downloadJson,
  portableGraph,
  slugFilename,
  workflowToPortable,
  type PortableWorkflow,
} from '../lib/workflowPortable';
import { workflowColumns } from './workflowColumns';

const NO_ROWS: readonly WorkflowSummary[] = [];
const STATES: readonly WorkflowStateFilter[] = ['all', 'on', 'off', 'failing'];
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

export function useWorkflowList() {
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
  const pinnedIds = useMemo(
    () => (pinnedRaw ? pinnedRaw.split(',').filter(Boolean) : []),
    [pinnedRaw],
  );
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
      : all.find(
          (item) =>
            item.id === row.id &&
            item.updatedAt === row.updatedAt &&
            item.name === row.name &&
            item.trigger === row.trigger &&
            item.enabled === row.enabled &&
            item.recordType === row.recordType,
        );
  const canDelete = mayDelete && current(pendingDelete)?.canChange;
  const canShare = mayEdit && current(sharing)?.canShare;
  const canRun = mayRun && current(running)?.enabled;
  useEffect(() => {
    if (pendingDelete && !canDelete) setPendingDelete(null);
    if (sharing && !canShare) setSharing(null);
    if (running && !canRun) setRunning(null);
  }, [pendingDelete, canDelete, sharing, canShare, running, canRun]);

  const apps = useMemo(
    () => [
      ...new Map(
        all
          .map((r) => r.module)
          .filter(Boolean)
          .map((id) => [id, moduleTitle(id)] as const),
      ).entries(),
    ],
    [all, moduleTitle],
  );
  const records = useMemo(
    () => [
      ...new Map(
        all
          .filter((r) => r.recordType && (!app || r.module === app))
          .map((r) => [r.recordType, recordTitle(r.recordType)] as const),
      ).entries(),
    ],
    [all, app],
  );
  const owners = useMemo(
    () => [
      ...new Map(
        all.flatMap((r) => (r.ownerName ? [[r.ownerName, r.ownerName] as const] : [])),
      ).entries(),
    ],
    [all],
  );
  const waitingCount = all.filter((row) => row.waits).length;
  const healthyPct =
    counts.on > 0 ? Math.round(((counts.on - counts.failing) / counts.on) * 100) : 100;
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
        toast.push(
          `${row.name} is now on. ${issueCount(answer.issues.length)} attention: ${issueWords(first, undefined, { catalog: catalog.data, appTitle: moduleTitle })}`,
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

  const duplicate = async (row: WorkflowRow) => {
    if (!mayCreate || saving.current) return;
    saving.current = true;
    try {
      const doc = await getWorkflow(row.id);
      const copy = await createWorkflow(
        `${row.name} (Copy)`,
        { nodes: doc.nodes, edges: doc.edges, ...(doc.view ? { view: doc.view } : {}) },
        doc.tags,
      );
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(`Duplicated as “${copy.name}”.`, 'success', {
        label: 'Open',
        onClick: () => open(copy.id),
      });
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
      await saveWorkflow(row.id, {
        name: nextName,
        version: doc.updatedAt,
        nodes: doc.nodes,
        edges: doc.edges,
        ...(doc.view ? { view: doc.view } : {}),
        tags: doc.tags,
      });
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
      toast.push(
        `Imported ${countOf(items.length, 'workflow')}.`,
        'success',
        lastId && items.length === 1 ? { label: 'Open', onClick: () => open(lastId) } : undefined,
      );
    } catch (err) {
      toast.push(errorMessage(err, 'Could not import the workflow.'), 'error');
    } finally {
      setBulkBusy(false);
    }
  };
  const bulkToggle = async (enabled: boolean) => {
    setBulkBusy(true);
    try {
      const targets = all.filter(
        (row) => liveSelected.has(row.id) && row.canChange && row.enabled !== enabled,
      );
      for (const row of targets) await setWorkflowEnabled(row.id, enabled, row.updatedAt);
      setSelected(new Set());
      toast.push(
        `${enabled ? 'Turned on' : 'Turned off'} ${countOf(targets.length, 'workflow')}.`,
        'success',
      );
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
  const sharedMay = {
    create: ready && mayCreate,
    edit: ready && mayEdit,
    delete: ready && mayDelete,
    run: ready && mayRun,
  };
  const columns = workflowColumns({
    moduleTitle,
    toggling,
    selected: liveSelected,
    pinned: pinnedSet,
    may: sharedMay,
    onSelect: toggleSelect,
    onPin: togglePin,
    onToggle: (row, enabled) => void toggle(row, enabled),
    onRun: setRunning,
    onDuplicate: (row) => void duplicate(row),
    onExport: (row) => void exportOne(row),
    onRename: setRenaming,
    onCopyLink: (row) => void copyLink(row),
    onViewRuns: viewRuns,
    onShare: setSharing,
    onDelete: setPendingDelete,
  });

  return {
    can,
    moduleTitle,
    resource,
    waiting,
    catalog,
    query,
    setQuery,
    state,
    setState,
    sort,
    setSort,
    app,
    setApp,
    record,
    setRecord,
    start,
    setStart,
    owner,
    setOwner,
    attention,
    setAttention,
    view,
    setView,
    setFiltersOpen,
    setSelected,
    importOpen,
    setImportOpen,
    renaming,
    setRenaming,
    shortcutsOpen,
    setShortcutsOpen,
    bulkBusy,
    confirmBulkDelete,
    setConfirmBulkDelete,
    toggling,
    pendingDelete,
    setPendingDelete,
    deleting,
    sharing,
    setSharing,
    running,
    setRunning,
    mayCreate,
    mayEdit,
    mayDelete,
    adding,
    open,
    pinnedSet,
    togglePin,
    all,
    counts,
    rows,
    liveSelected,
    secondaryCount,
    showMoreFilters,
    resourceError,
    waitingError,
    ready,
    canDelete,
    canShare,
    canRun,
    apps,
    records,
    owners,
    waitingCount,
    healthyPct,
    stateOptions,
    listRef,
    searchRef,
    narrowed,
    firstVisit,
    showAll,
    activeKey,
    toggle,
    duplicate,
    exportOne,
    copyLink,
    rename,
    importWorkflows,
    bulkToggle,
    bulkExport,
    bulkDelete,
    remove,
    toggleSelect,
    viewRuns,
    sharedMay,
    columns,
  };
}
