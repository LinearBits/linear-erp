import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { useReviewResource } from '@erp/components/useReviewResource';
import {
  ArrowLeftIcon,
  CircleStopIcon,
  InfoIcon,
  PlayCircleIcon,
  RotateCcwIcon,
  WorkflowIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Notice, useToast } from '@linearbits/sdk/ui';
import { workflowDesignerPath, workflowRunPath } from '@erp/components/automationPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StatusDot } from '@erp/components/StatusDot';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { countOf, formatCount, formatDateTime } from '@erp/kit/format';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { runsPath } from '../lib/paths';
import {
  buildRunSteps,
  formatDuration,
  runDurationMs,
  summarizeRunSteps,
} from '../lib/runTimeline';
import {
  cancelRun,
  canCancelRun,
  canRetryRun,
  getRun,
  retryRun,
  runKey,
  runPresentation,
  runStarted,
  stepPresentation,
  RUNS_KEY,
  type WorkflowRun,
} from '../lib/runs';
import { stepResult } from '../lib/stepResult';
import { recordTitle } from '../lib/valueChoices';
import { errorMessage, listWorkflows, WORKFLOWS_KEY } from '../lib/workflowApi';
import { runWaterfall } from '../lib/waterfall';
import { JsonBlock } from '../components/JsonBlock';
import { TextLink } from '../components/links';
import { RecordLink } from '../components/RecordLink';
import { RunFailure } from '../components/RunFailure';
import { RunWaterfall } from '../components/RunWaterfall';
import { RunStatusChip } from '../components/RunStatusChip';
import { StepItem } from '../components/RunStepItem';
import { usePeopleNames } from '../components/usePeopleNames';
import { usePolling, WAITING_POLL_MS } from '../components/usePolling';
import { WhenCell } from '../components/WhenCell';

const LIVE_POLL_MS = 2000;
const STEP_FILTERS = ['', 'attention', 'waiting', 'done'] as const;
type StepFilter = (typeof STEP_FILTERS)[number];

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 wrap-anywhere text-ink')}>{children}</dd>
    </div>
  );
}

/** `/erp/workflow/executions/:runId`: one run, its step timeline, and retry / cancel. */
export default function RunDetailPage() {
  const { runId = '' } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const previous = location.state?.runSearch;
  const fromHistory = typeof previous === 'string' && (previous === '' || previous.startsWith('?'));
  const listPath = fromHistory ? runsPath() + previous : runsPath();
  const toast = useToast();
  const can = useErpCan();
  const resource = useReviewResource(runId ? runKey(runId) : null, (signal) =>
    getRun(runId, signal),
  );
  const workflows = useErpResource(WORKFLOWS_KEY, listWorkflows);
  const catalog = useAutomationCatalog();
  const [now, setNow] = useState(() => Date.now());
  const [busy, setBusy] = useState<'retry' | 'retry-failed' | 'cancel' | null>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [expandData, setExpandData] = useScreenPref<boolean>('expand-step-data', false);
  const [selected, setSelected] = useQueryParam('step', '');
  const [filter, setFilter] = useQueryParam<StepFilter>('steps', '', { allowed: STEP_FILTERS });
  const bodyRef = useRef<HTMLDivElement>(null);
  const retryRef = useRef<HTMLButtonElement>(null);
  const armFocus = useFocusRescue(bodyRef);
  const run = resource.data;
  const presentation = run && runPresentation(run.status);
  const live = presentation?.live ?? false;
  const { reload } = resource;
  const tick = useCallback(() => {
    setNow(Date.now());
    reload();
  }, [reload]);
  usePolling(live, tick, presentation?.phase === 'waiting' ? WAITING_POLL_MS : LIVE_POLL_MS);

  const steps = useMemo(() => (run ? buildRunSteps(run) : []), [run]);
  const people = usePeopleNames([
    run?.startedBy,
    ...steps.map((step) => stepResult(step, catalog.data)?.person),
  ]);
  const mayRun = can('workflows:manage');

  const retry = async (target: WorkflowRun, from: 'start' | 'failed') => {
    if (busy) return;
    setBusy(from === 'failed' ? 'retry-failed' : 'retry');
    try {
      const next = await retryRun(target.id, from);
      invalidateErpResources(RUNS_KEY);
      toast.push(
        from === 'failed' ? 'Retry started from the failed step.' : 'Retry started.',
        'success',
      );
      void navigate(workflowRunPath(next.id), { state: { runSearch: previous } });
    } catch (err) {
      toast.push(errorMessage(err, 'Could not retry this run.'), 'error');
    } finally {
      setBusy(null);
    }
  };

  const cancel = async (target: WorkflowRun) => {
    if (busy) return;
    setBusy('cancel');
    try {
      const stopped = await cancelRun(target.id);
      armFocus(retryRef);
      toast.push(
        stopped ? 'Run cancelled.' : 'The run had already finished.',
        stopped ? 'success' : 'info',
      );
      setConfirmCancel(false);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not cancel this run.'), 'error');
    } finally {
      setBusy(null);
      invalidateErpResources(RUNS_KEY);
      invalidateErpResources(runKey(target.id));
    }
  };

  const back = (
    <ButtonLink
      to={listPath}
      variant="quiet"
      icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
    >
      {fromHistory ? 'Back to runs' : 'All runs'}
    </ButtonLink>
  );

  if (!run) {
    return (
      <ErpPage
        size="full"
        icon={PlayCircleIcon}
        eyebrow="Runs"
        title="Workflow run"
        actions={back}
        fill
      >
        {resource.error ? (
          <div className="flex flex-1 items-center justify-center p-8">
            <RecordLoadFailed
              noun="run"
              title="This run could not be opened"
              record={resource}
              back={{ to: listPath, label: fromHistory ? 'Back to runs' : 'All runs' }}
            />
          </div>
        ) : (
          <ErpLoading label="Loading the run…" />
        )}
      </ErpPage>
    );
  }

  const name =
    run.workflowName ||
    workflows.data?.find((w) => w.id === run.workflowId)?.name ||
    'Workflow run';
  const summary = summarizeRunSteps(steps);
  const waterfall = runWaterfall(run, steps, now);
  const duration = formatDuration(runDurationMs(run, now));
  const failed = runPresentation(run.status).phase === 'failed';
  const attention: typeof steps = [];
  const waiting: typeof steps = [];
  const done: typeof steps = [];
  let failedStep: (typeof steps)[number] | undefined;
  for (const step of steps) {
    const phase = stepPresentation(step.record?.status).phase;
    if (phase === 'failed') failedStep ??= step;
    if (phase === 'failed' || step.record?.warnings.length) attention.push(step);
    if (phase === 'waiting') waiting.push(step);
    if (phase === 'succeeded') done.push(step);
  }
  const visible = { '': steps, attention, waiting, done }[selected ? '' : filter];
  const started = formatDateTime(run.startedAt || run.createdAt);
  const retryable = mayRun && canRetryRun(run.status);
  // The server keeps no event to start from again half way.
  const retryFromFailed = retryable && failed && Boolean(failedStep) && run.mode !== 'event';

  return (
    <ErpPage
      size="default"
      icon={PlayCircleIcon}
      eyebrow="Runs"
      title={name}
      description={`${started ? `Started ${started}` : 'Not started yet'}${run.entityName ? ` for ${run.entityName}` : ''}.`}
      actions={
        <>
          {back}
          <LogicFlowButton
            variant="ghost"
            target={{
              kind: 'workflow',
              id: run.workflowId,
              runId: run.id,
              title: name,
            }}
          >
            View on canvas
          </LogicFlowButton>
          {run.workflowId && (
            <ButtonLink
              to={workflowDesignerPath(run.workflowId)}
              variant="quiet"
              icon={<WorkflowIcon aria-hidden="true" className="size-3.5" />}
            >
              Open workflow
            </ButtonLink>
          )}
          <RefreshButton loading={resource.loading} onClick={tick} updatedAt={resource.updatedAt} />
          {mayRun && canCancelRun(run.status) && (
            <Btn
              variant="ghost"
              icon={<CircleStopIcon aria-hidden="true" className="size-3.5" />}
              disabled={busy !== null}
              loading={busy === 'cancel'}
              onClick={() => setConfirmCancel(true)}
            >
              Cancel run
            </Btn>
          )}
          {retryable && (
            <>
              {retryFromFailed && (
                <Btn
                  variant="ghost"
                  icon={<RotateCcwIcon aria-hidden="true" className="size-3.5" />}
                  disabled={busy !== null && busy !== 'retry-failed'}
                  loading={busy === 'retry-failed'}
                  onClick={() => void retry(run, 'failed')}
                >
                  {busy === 'retry-failed' ? 'Retrying…' : 'Retry from failed step'}
                </Btn>
              )}
              <Btn
                ref={retryRef}
                variant="primary"
                icon={<RotateCcwIcon aria-hidden="true" className="size-3.5" />}
                disabled={busy !== null && busy !== 'retry'}
                loading={busy === 'retry'}
                onClick={() => void retry(run, 'start')}
              >
                {busy === 'retry' ? 'Retrying…' : 'Retry'}
              </Btn>
            </>
          )}
        </>
      }
    >
      <ErpStack ref={bodyRef}>
        {resource.data && resource.lastError && (
          <RefreshFailed
            quiet
            what="this run"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        <ErpSection padded>
          <ErpGrid as="dl" min="9rem" label="About this run">
            <Fact label="Status">
              <span className="inline-flex items-center gap-1.5">
                {live && <StatusDot tone="good" size="sm" pulse label="Live run polling" />}
                <RunStatusChip status={run.status} />
              </span>
              <span className="sr-only" aria-live="polite">
                {`Run ${runPresentation(run.status).label.toLowerCase()}, ${formatCount(summary.done)} of ${countOf(summary.total, 'step')} done`}
              </span>
            </Fact>
            <Fact label="Started">
              <WhenCell value={run.startedAt || run.createdAt} />
            </Fact>
            <Fact label="Finished">
              <WhenCell value={run.endedAt} />
            </Fact>
            <Fact label="Duration">
              <span className="tabular-nums">{duration || '—'}</span>
            </Fact>
            <Fact label="Steps done">
              <span className="tabular-nums">
                {`${formatCount(summary.done)} of ${formatCount(summary.total)}`}
              </span>
              {summary.failed > 0 && (
                <span className="text-bad">{` · ${formatCount(summary.failed)} failed`}</span>
              )}
            </Fact>
            <Fact label="Started by">
              {runStarted(run, people.get(run.startedBy) ?? '') || '—'}
            </Fact>
            {run.entityType && (
              <Fact label={recordTitle(run.entityType)}>
                <RecordLink entityType={run.entityType} id={run.entityId} name={run.entityName} />
              </Fact>
            )}
            {run.entityType && run.entityId && (
              <Fact label="Other runs">
                <TextLink to={runsPath({ record: run.entityType, id: run.entityId })}>
                  All runs for this record
                </TextLink>
              </Fact>
            )}
            {run.retryOf && (
              <Fact label="Retry of">
                <TextLink to={workflowRunPath(run.retryOf)}>The earlier run</TextLink>
              </Fact>
            )}
          </ErpGrid>
        </ErpSection>
        {failed && (
          <RunFailure
            run={run}
            step={failedStep}
            retries={retryFromFailed ? 'both' : retryable ? 'start' : 'none'}
          />
        )}
        {run.dataHidden && (
          <Notice
            compact
            badge="Hidden"
            title="Some step data is not shown to you"
            description={run.dataHidden}
          />
        )}
        {waterfall.bars.length > 1 && (
          <ErpSection
            title="Timeline"
            description="When each step started and how long it took; the slowest is outlined."
            padded
          >
            <RunWaterfall
              waterfall={waterfall}
              onSelect={(key) => setSelected(key, { push: key !== selected, resets: ['steps'] })}
            />
          </ErpSection>
        )}
        <ErpSection
          title="Steps"
          count={steps.length}
          landmark
          actions={
            steps.length > 0 && (
              <>
                {steps.length > 1 && (
                  <Segments<StepFilter>
                    label="Filter steps"
                    options={[
                      { value: '', label: 'All', count: steps.length },
                      { value: 'attention', label: 'Needs attention', count: attention.length },
                      { value: 'waiting', label: 'Waiting', count: waiting.length },
                      { value: 'done', label: 'Done', count: done.length },
                    ]}
                    value={selected ? '' : filter}
                    onChange={(value) => setFilter(value, { push: true, resets: ['step'] })}
                  />
                )}
                <ErpSwitch
                  label="Show the data of every step"
                  checked={expandData}
                  onChange={setExpandData}
                />
              </>
            )
          }
        >
          {selected && !steps.some((step) => step.key === selected) && (
            <Notice compact title="This step is unavailable in this run." />
          )}
          {steps.length === 0 ? (
            <EmptyState
              className="py-8"
              icon={<InfoIcon />}
              title={live ? 'The run has not reported a step yet.' : 'This run reported no steps.'}
              action={
                !live && run.workflowId ? (
                  <TextLink to={workflowDesignerPath(run.workflowId)}>Open the workflow</TextLink>
                ) : undefined
              }
            />
          ) : visible.length === 0 ? (
            <EmptyState
              icon={<InfoIcon />}
              title="No steps match this filter."
              action={
                <Btn variant="quiet" onClick={() => setFilter(null)}>
                  Show all steps
                </Btn>
              }
            />
          ) : (
            <ol className="m-0 p-[var(--erp-panel-pad,0.75rem)]" aria-label="Steps of the run">
              {visible.map((step, index) => (
                <StepItem
                  key={step.key}
                  step={step}
                  last={index === visible.length - 1}
                  selected={step.key === selected}
                  catalog={catalog.data}
                  people={people}
                  mayDecide={can('approvalworkflow:view')}
                  runFailed={failed}
                  expandData={expandData}
                />
              ))}
            </ol>
          )}
        </ErpSection>
        <ErpSection
          title="For developers"
          padded
          actions={<CopyButton value={run.id} label="Copy the id of the run" text="Copy id" />}
        >
          {run.parameters ? (
            <JsonBlock label="What the run started with" value={run.parameters} />
          ) : (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {run.entityId ? 'It started with this record only.' : 'It started with no data.'}
            </p>
          )}
        </ErpSection>
      </ErpStack>
      <ConfirmDialog
        open={confirmCancel}
        title="Cancel this run?"
        body="It stops before its next step starts, and a run waiting for an approval stops waiting. You can retry it later."
        confirmLabel="Cancel run"
        cancelLabel="Keep running"
        busy={busy === 'cancel'}
        onConfirm={() => void cancel(run)}
        onClose={() => setConfirmCancel(false)}
      />
    </ErpPage>
  );
}
