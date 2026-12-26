import { useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ActivityIcon,
  LayoutTemplateIcon,
  Share2Icon,
  Trash2Icon,
  WorkflowIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  ProgressRingSvg,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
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
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { showingOf } from '@erp/kit/format';
import { issueCount } from '../designer/canvasHelpers';
import { useAutomationChangeSync } from '../lib/automationCatalog';
import { newWorkflowGraph } from '../lib/graph';
import { triggerColumnLabel } from '../lib/stepKinds';
import {
  createWorkflow,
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
  workflowStateCounts,
  type WorkflowSort,
  type WorkflowStateFilter,
} from '../lib/workflowList';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { TextLink } from '../components/links';
import { ShareSheet } from '../components/ShareSheet';
import { RunStatusChip } from '../components/RunStatusChip';
import { WhenCell } from '../components/WhenCell';

const NO_ROWS: readonly WorkflowSummary[] = [];
const STATES: readonly WorkflowStateFilter[] = ['all', 'on', 'off', 'failing'];

/** `/erp/workflow`: every automation of the workspace, with its switch. */
export default function WorkflowListPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const resource = useErpResource(WORKFLOWS_KEY, listWorkflows);
  useAutomationChangeSync((ev) => {
    if (ev.kind === 'workflow' || ev.kind === 'module') invalidateErpResources(WORKFLOWS_KEY);
  });
  const [query, setQuery] = useQueryText('q');
  const [state, setState] = useQueryParam<WorkflowStateFilter>('state', 'all', { allowed: STATES });
  const [sort, setSort] = useQueryParam<WorkflowSort | ''>('sort', '', { allowed: WORKFLOW_SORTS });
  const [creating, setCreating] = useState(false);
  const [toggling, setToggling] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<WorkflowSummary | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [sharing, setSharing] = useState<WorkflowSummary | null>(null);
  const mayCreate = can('workflows:create');
  const mayEdit = can('workflows:edit');
  const mayDelete = can('workflows:delete');

  const open = (id: string) =>
    void navigate(erpModulePath('workflow', `canvas/${encodeURIComponent(id)}`));

  const all = resource.data ?? NO_ROWS;
  const counts = useMemo(() => workflowStateCounts(all), [all]);
  const rows = useMemo(
    () => sortWorkflows(filterWorkflows(all, query, state), sort),
    [all, query, state, sort],
  );
  const stateOptions: readonly SegmentOption<WorkflowStateFilter>[] = [
    { value: 'all', label: 'All', count: counts.all },
    { value: 'on', label: 'On', count: counts.on, tone: 'good' },
    { value: 'off', label: 'Off', count: counts.off, tone: 'neutral' },
    { value: 'failing', label: 'Last run failed', count: counts.failing, tone: 'bad' },
  ];
  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const narrowed = Boolean(query.trim()) || state !== 'all';
  const firstVisit = !narrowed && !resource.error && resource.data?.length === 0;
  const showAll = () => {
    setQuery('');
    setState('all');
  };
  const { activeKey } = useListCursor(rows, (row) => row.id, { onOpen: (row) => open(row.id) });
  useFocusRescue(listRef, { fallback: searchRef });

  const create = async () => {
    setCreating(true);
    try {
      const doc = await createWorkflow('Untitled workflow', newWorkflowGraph());
      invalidateErpResources(WORKFLOWS_KEY);
      open(doc.id);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not create the workflow.'), 'error');
    } finally {
      setCreating(false);
    }
  };

  const toggle = async (row: WorkflowSummary, enabled: boolean) => {
    setToggling(row.id);
    try {
      const answer = await setWorkflowEnabled(row.id, enabled, row.updatedAt);
      const warnings = answer.issues.length;
      const first = answer.issues[0]?.message;
      toast.push(
        enabled
          ? warnings > 0
            ? `${row.name} is now on. ${issueCount(warnings)} attention${first ? `: ${first}` : '.'}`
            : `${row.name} is now on.`
          : `${row.name} is now off.`,
        warnings > 0 ? 'warn' : 'success',
      );
    } catch (err) {
      toast.push(errorMessage(err, 'Could not switch the workflow.'), 'error');
    } finally {
      setToggling(null);
      invalidateErpResources(WORKFLOWS_KEY);
    }
  };

  const remove = async () => {
    if (!pendingDelete) return;
    setDeleting(true);
    try {
      await deleteWorkflow(pendingDelete.id);
      toast.push(`${pendingDelete.name} was deleted.`, 'success');
      setPendingDelete(null);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not delete the workflow.'), 'error');
    } finally {
      setDeleting(false);
      invalidateErpResources(WORKFLOWS_KEY);
    }
  };

  const columns: DataTableColumn<WorkflowSummary>[] = [
    {
      key: 'name',
      header: 'Name',
      sortable: true,
      render: (row) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium text-ink">{row.name}</span>
          {row.description && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>{row.description}</span>
          )}
        </span>
      ),
    },
    { key: 'trigger', header: 'Starts', render: (row) => triggerColumnLabel(row.trigger) },
    {
      key: 'publication',
      header: 'Revision',
      render: (row) =>
        row.publishedRevisionId ? (
          <Chip tone={row.status === 'draft' ? 'warn' : 'good'} icon={null}>
            {row.status === 'draft' ? 'Live · edits' : 'Published'}
          </Chip>
        ) : (
          <Chip tone="default" icon={null}>
            Draft
          </Chip>
        ),
    },
    {
      key: 'enabled',
      header: 'On',
      render: (row) => (
        <EnabledSwitch
          enabled={row.enabled}
          busy={toggling === row.id}
          disabled={!mayEdit || !row.canChange}
          label={`${row.enabled ? 'Turn off' : 'Turn on'} ${row.name}`}
          onChange={(next) => void toggle(row, next)}
        />
      ),
    },
    {
      key: 'lastRun',
      header: 'Last run',
      render: (row) =>
        row.lastRunStatus ? (
          <RunStatusChip status={row.lastRunStatus} />
        ) : (
          <span className="text-ink3">Never</span>
        ),
    },
    {
      key: 'updatedAt',
      header: 'Updated',
      sortable: true,
      render: (row) => <WhenCell value={row.updatedAt} show="relative" />,
    },
    {
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (row) => (
        <span className="inline-flex items-center gap-0.5" data-print="hide">
          {mayEdit && row.canShare && (
            <Btn
              variant="quiet"
              size="xs"
              aria-label={`Share ${row.name}`}
              title="Share"
              icon={<Share2Icon aria-hidden="true" className="size-3.5" />}
              onClick={(event) => {
                event.stopPropagation();
                setSharing(row);
              }}
            />
          )}
          {mayDelete && row.canChange && (
            <Btn
              variant="quiet"
              size="xs"
              aria-label={`Delete ${row.name}`}
              title="Delete"
              icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
              onClick={(event) => {
                event.stopPropagation();
                setPendingDelete(row);
              }}
            />
          )}
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      size="full"
      icon={WorkflowIcon}
      eyebrow="Automation"
      title="Workflows"
      description="Automations that run on ERP events, on a schedule, or when a webhook is called. New workflows start off."
      actions={
        <>
          <ButtonLink
            to={erpModulePath('workflow', 'executions')}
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
            loading={resource.loading}
            onClick={resource.reload}
            updatedAt={resource.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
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
                label: 'Active',
                value: counts.on,
                tone: counts.on > 0 ? 'good' : 'neutral',
                active: state === 'on',
                onClick: () => setState('on'),
              },
              {
                id: 'off',
                label: 'Paused',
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
                className="w-full max-w-sm"
                slashFocus
              />
              <Segments<WorkflowStateFilter>
                label="Workflow state"
                options={stateOptions}
                value={state}
                onChange={setState}
              />
            </>
          }
          end={
            <>
              {resource.data && (
                <div className="inline-flex items-center gap-2">
                  {all.length > 0 && (
                    <span
                      title={`${counts.on} of ${all.length} workflows enabled`}
                      className={cn(
                        chromeText.xs,
                        'hidden items-center gap-1 rounded-full border border-edge/70 bg-panel2/50 px-2 py-0.5 font-medium tabular-nums text-ink3 sm:inline-flex',
                      )}
                    >
                      <ProgressRingSvg
                        value={counts.on}
                        max={all.length}
                        size={15}
                        strokeWidth={2}
                        tone={counts.failing > 0 ? 'warn' : 'good'}
                      />
                      <span>
                        {counts.on}/{all.length} on
                      </span>
                    </span>
                  )}
                  <span role="status" className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {showingOf(rows.length, all.length, 'workflow')}
                  </span>
                </div>
              )}
              {mayCreate && (
                <NewButton noun="workflow" loading={creating} onClick={() => void create()} />
              )}
            </>
          }
        />
        {resource.error && !resource.data ? (
          <LoadFailed
            title="Workflows could not be loaded"
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : (
          <div ref={listRef} className="contents">
            {resource.error && (
              <RefreshFailed
                quiet
                what="the latest workflows"
                error={resource.error}
                onRetry={resource.reload}
              />
            )}
            {firstVisit ? (
              <EmptyStatePresentational
                icon={WorkflowIcon}
                title={mayCreate ? 'Create your first workflow' : 'No workflows yet'}
                description="A workflow sends a notification, files a task, or calls an API when something happens."
              >
                {mayCreate && (
                  <NewButton
                    noun="workflow"
                    shortcut={false}
                    loading={creating}
                    onClick={() => void create()}
                  />
                )}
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
                          hint: 'Try another name or state.',
                        })
                      : { icon: <WorkflowIcon />, title: 'No workflows to show' }
                  }
                />
              </div>
            )}
          </div>
        )}
      </ErpStack>
      <ShareSheet workflow={sharing} onClose={() => setSharing(null)} />
      <ConfirmDialog
        open={pendingDelete !== null}
        title={`Delete ${pendingDelete?.name ?? 'workflow'}?`}
        body="Its triggers stop at once and it leaves this list."
        confirmLabel="Delete workflow"
        busy={deleting}
        onConfirm={() => void remove()}
        onClose={() => setPendingDelete(null)}
      />
    </ErpPage>
  );
}
