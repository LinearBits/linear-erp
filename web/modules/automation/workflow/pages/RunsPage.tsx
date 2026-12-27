import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ActivityIcon } from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, INPUT_CLS, Pager } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { LoadingOpacity } from '@erp/components/LoadingOpacity';
import { bucketLogVolume, LogsBarChart } from '@erp/components/LogsBarChart';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScrollFade } from '@erp/components/ScrollFade';
import { Segments } from '@erp/components/Segments';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { formatDuration, runDurationMs } from '../lib/runTimeline';
import {
  listRuns,
  RUN_STATUS_TABS,
  runCountLabel,
  runListKey,
  runModeLabel,
  runPageCount,
  runPresentation,
  type RunStatusTab,
  type WorkflowRun,
} from '../lib/runs';
import { listWorkflows, WORKFLOWS_KEY } from '../lib/workflowApi';
import { TextLink } from '../components/links';
import { RunStatusChip } from '../components/RunStatusChip';
import { usePolling } from '../components/usePolling';
import { WhenCell } from '../components/WhenCell';

const PAGE_SIZE = 25;
const LIVE_POLL_MS = 4000;
/** A run waits for a decision or a time, often for days. */
const WAITING_POLL_MS = 60_000;
const STATUSES: readonly RunStatusTab[] = RUN_STATUS_TABS.map((tab) => tab.value);
const ON: readonly string[] = ['1'];
const PUSH = { push: true } as const;

/** `/erp/workflow/executions`: every run of the workspace's workflows, newest first. */
export default function RunsPage() {
  const navigate = useNavigate();
  const mayTurnOn = useErpCan()('workflows:edit');
  const [status, setStatus] = useQueryParam<RunStatusTab>('status', '', { allowed: STATUSES });
  const [workflowId, setWorkflowId] = useQueryParam('workflow', '');
  const [test, setTest] = useQueryParam('test', '', { allowed: ON });
  const [pageParam, setPage] = useQueryParam('page', '');
  const includeTest = test === '1';
  const requestedPage = Number(pageParam);
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0 ? requestedPage : 1;
  const filter = useMemo(
    () => ({ status, workflowId, page, size: PAGE_SIZE, includeTest }),
    [status, workflowId, page, includeTest],
  );
  const resource = useErpResource(runListKey(filter), (signal) => listRuns(filter, signal));
  const workflows = useErpResource(WORKFLOWS_KEY, listWorkflows);
  const [now, setNow] = useState(() => Date.now());

  const names = useMemo(
    () => new Map((workflows.data ?? []).map((w) => [w.id, w.name])),
    [workflows.data],
  );
  const runs = resource.data?.runs ?? [];
  const live = runs.map((run) => runPresentation(run.status)).filter((shown) => shown.live);
  const working = live.some((shown) => shown.phase !== 'waiting');
  const { reload } = resource;
  const tick = useCallback(() => {
    setNow(Date.now());
    reload();
  }, [reload]);
  usePolling(live.length > 0, tick, working ? LIVE_POLL_MS : WAITING_POLL_MS);

  const lastPage = resource.data
    ? Math.max(1, Math.ceil(resource.data.total / resource.data.size))
    : page;
  const pastEnd =
    resource.data?.runs.length === 0 && !resource.loading && !resource.error && page > lastPage;
  useEffect(() => {
    if (pastEnd) setPage(lastPage > 1 ? String(lastPage) : null);
  }, [pastEnd, lastPage, setPage]);

  const firstPage = () => setPage(null, PUSH);
  const clearFilters = () => {
    setStatus(null, PUSH);
    setWorkflowId(null, PUSH);
    firstPage();
  };

  const openRun = (run: WorkflowRun) =>
    void navigate(erpModulePath('workflow', `executions/${encodeURIComponent(run.id)}`));
  const { activeKey } = useListCursor(runs, (run) => run.id, { onOpen: openRun });

  const workflowName = (run: WorkflowRun) =>
    run.workflowName ||
    names.get(run.workflowId) ||
    (workflows.loading ? 'Loading workflow…' : 'Workflow unavailable');

  const columns: DataTableColumn<WorkflowRun>[] = [
    { key: 'status', header: 'Status', render: (run) => <RunStatusChip status={run.status} /> },
    {
      key: 'workflow',
      header: 'Workflow',
      render: (run) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium text-ink">{workflowName(run)}</span>
          {run.entityName && (
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>{run.entityName}</span>
          )}
        </span>
      ),
    },
    { key: 'mode', header: 'Started by', render: (run) => runModeLabel(run.mode) || '—' },
    {
      key: 'startedAt',
      header: 'Started',
      render: (run) => <WhenCell value={run.startedAt || run.createdAt} />,
    },
    {
      key: 'endedAt',
      header: 'Finished',
      render: (run) => <WhenCell value={run.endedAt} />,
    },
    {
      key: 'duration',
      header: 'Duration',
      align: 'right',
      render: (run) => (
        <span className="erp-num">{formatDuration(runDurationMs(run, now)) || '—'}</span>
      ),
    },
  ];

  const filtered = Boolean(status || workflowId);
  const firstVisit = !filtered && !resource.error && resource.data?.total === 0;
  const count = resource.data ? runCountLabel(resource.data.total) : '';
  const pageCount = resource.data ? runPageCount(resource.data) : 1;
  const filteredName = workflowId ? names.get(workflowId) : undefined;
  const volumeBuckets = useMemo(
    () =>
      bucketLogVolume(
        runs,
        (run) => run.startedAt || run.createdAt,
        (run) => run.status === 'failed' || run.status === 'error',
      ),
    [runs],
  );

  return (
    <ErpPage
      size="default"
      icon={ActivityIcon}
      eyebrow="Workflows"
      title="Runs"
      description="Every time a workflow ran: what started it, how long it took, and where it stopped."
      actions={
        <RefreshButton
          loading={resource.loading || workflows.loading}
          onClick={() => {
            tick();
            workflows.reload();
          }}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Filter runs"
          sticky
          stickyFrom="lg"
          print="params"
          start={
            <>
              <ScrollFade className="max-w-full">
                <Segments<RunStatusTab>
                  label="Run status"
                  options={RUN_STATUS_TABS}
                  value={status}
                  onChange={(value) => {
                    setStatus(value, PUSH);
                    firstPage();
                  }}
                />
              </ScrollFade>
              <label className="flex min-w-0 max-w-full items-center gap-2">
                <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>Workflow</span>
                <select
                  className={cn(INPUT_CLS, 'erp-select w-56 min-w-0 max-w-full')}
                  value={workflowId}
                  onChange={(e) => {
                    setWorkflowId(e.target.value, PUSH);
                    firstPage();
                  }}
                >
                  <option value="">All workflows</option>
                  {workflowId && !filteredName && <option value={workflowId}>This workflow</option>}
                  {(workflows.data ?? []).map((w) => (
                    <option key={w.id} value={w.id}>
                      {w.name}
                    </option>
                  ))}
                </select>
              </label>
              <ErpSwitch
                label="Include test runs"
                checked={includeTest}
                onChange={(next) => {
                  setTest(next ? '1' : null, PUSH);
                  firstPage();
                }}
              />
            </>
          }
          end={
            count && (
              <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
                {count}
              </span>
            )
          }
        />
        {workflows.error && (
          <RefreshFailed
            quiet
            what="workflow names and filters"
            error={workflows.error}
            onRetry={workflows.reload}
          />
        )}
        {resource.error && !resource.data ? (
          <LoadFailed
            title="Runs could not be loaded"
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : (
          <>
            {resource.error && (
              <RefreshFailed
                quiet
                what="the latest runs"
                error={resource.error}
                onRetry={resource.reload}
              />
            )}
            {volumeBuckets.length > 0 && runs.length >= 2 && (
              <LogsBarChart data={volumeBuckets} title="Run volume (this page)" />
            )}
            <LoadingOpacity loading={resource.loading && runs.length > 0}>
              {firstVisit ? (
                <EmptyStatePresentational
                  icon={ActivityIcon}
                  title={mayTurnOn ? 'Turn on a workflow to see its runs' : 'No runs yet'}
                  description={`A run appears here each time a workflow that is on starts: by hand, on a schedule, on an ERP event, or from a webhook.${includeTest ? '' : ' Test runs show with Include test runs.'}`}
                >
                  <TextLink to={erpModulePath('workflow')}>Go to workflows</TextLink>
                </EmptyStatePresentational>
              ) : (
                <div className="erp-stacked-records">
                  <DataTable
                    label="Workflow runs"
                    columns={columns}
                    rows={runs}
                    rowKey={(run) => run.id}
                    loading={resource.loading && runs.length === 0}
                    failed={Boolean(resource.error)}
                    onRowActivate={openRun}
                    activeKey={activeKey}
                    empty={
                      filtered
                        ? noMatchesEmpty({
                            title: 'No run matches these filters',
                            hint: 'Try another status or workflow.',
                            onClear: clearFilters,
                          })
                        : { icon: <ActivityIcon />, title: 'No runs on this page' }
                    }
                  />
                </div>
              )}
            </LoadingOpacity>
          </>
        )}
        {pageCount > 1 && (
          <Pager
            page={page - 1}
            pageCount={pageCount}
            label="Run pages"
            onPageChange={(next) => setPage(next > 0 ? String(next + 1) : null, PUSH)}
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
