import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeftIcon,
  CircleStopIcon,
  InfoIcon,
  PlayCircleIcon,
  RotateCcwIcon,
  WorkflowIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Notice, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { humanize } from '@erp/kit/entity';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StatusDot } from '@erp/components/StatusDot';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { countOf, formatCount, formatDateTime } from '@erp/kit/format';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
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
  runHeadline,
  runModeLabel,
  runPresentation,
  RUNS_KEY,
  type WorkflowRun,
} from '../lib/runs';
import { errorMessage, listWorkflows, WORKFLOWS_KEY } from '../lib/workflowApi';
import { runWaterfall } from '../lib/waterfall';
import { Alert } from '../components/Alert';
import { JsonBlock } from '../components/JsonBlock';
import { TextLink } from '../components/links';
import { RunWaterfall } from '../components/RunWaterfall';
import { RunStatusChip } from '../components/RunStatusChip';
import { StepItem } from '../components/RunStepItem';
import { usePolling, WAITING_POLL_MS } from '../components/usePolling';
import { WhenCell } from '../components/WhenCell';

const LIVE_POLL_MS = 2000;

const runPath = (id: string) => erpModulePath('workflow', `executions/${encodeURIComponent(id)}`);

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 truncate text-ink')}>{children}</dd>
    </div>
  );
}

/** `/erp/workflow/executions/:runId`: one run, its step timeline, and retry / cancel. */
export default function RunDetailPage() {
  const { runId = '' } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const resource = useErpResource(runId ? runKey(runId) : null, (signal) => getRun(runId, signal));
  const workflows = useErpResource(WORKFLOWS_KEY, listWorkflows);
  const [now, setNow] = useState(() => Date.now());
  const [busy, setBusy] = useState<'retry' | 'retry-failed' | 'cancel' | null>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [expandData, setExpandData] = useScreenPref<boolean>('expand-step-data', false);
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
  const mayRun = can('workflows:manage');

  const retry = async (target: WorkflowRun, from: 'start' | 'failed') => {
    setBusy(from === 'failed' ? 'retry-failed' : 'retry');
    try {
      const next = await retryRun(target.id, from);
      invalidateErpResources(RUNS_KEY);
      toast.push(
        from === 'failed' ? 'Retry started from the failed step.' : 'Retry started.',
        'success',
      );
      void navigate(runPath(next.id));
    } catch (err) {
      toast.push(errorMessage(err, 'Could not retry this run.'), 'error');
    } finally {
      setBusy(null);
    }
  };

  const cancel = async (target: WorkflowRun) => {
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
    }
  };

  const back = (
    <ButtonLink
      to={erpModulePath('workflow', 'executions')}
      variant="quiet"
      icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
    >
      All runs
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
              back={{ to: erpModulePath('workflow', 'executions'), label: 'All runs' }}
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
  const mode = runModeLabel(run.mode);
  const failed = runPresentation(run.status).phase === 'failed';
  const started = formatDateTime(run.startedAt || run.createdAt);

  return (
    <ErpPage
      size="default"
      icon={PlayCircleIcon}
      eyebrow="Runs"
      title={name}
      description={`${runHeadline(run.mode)}, ${started ? `started ${started}` : 'not started yet'}.`}
      actions={
        <>
          {back}
          {run.workflowId && (
            <ButtonLink
              to={erpModulePath('workflow', `canvas/${encodeURIComponent(run.workflowId)}`)}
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
          {mayRun && canRetryRun(run.status) && (
            <>
              {failed && run.mode !== 'event' && (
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
            <Fact label="Started by">{mode || '—'}</Fact>
            {run.entityName && (
              <Fact label={run.entityType ? humanize(run.entityType) : 'Record'}>
                {run.entityName}
              </Fact>
            )}
            {run.retryOf && (
              <Fact label="Retry of">
                <Link className="text-accent hover:underline" to={runPath(run.retryOf)}>
                  The earlier run
                </Link>
              </Fact>
            )}
          </ErpGrid>
        </ErpSection>
        {run.error && <Alert tone="bad">{run.error}</Alert>}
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
            <RunWaterfall waterfall={waterfall} />
          </ErpSection>
        )}
        <ErpSection
          title="Steps"
          count={steps.length}
          landmark
          actions={
            steps.length > 0 && (
              <ErpSwitch
                label="Show every step's data"
                checked={expandData}
                onChange={setExpandData}
              />
            )
          }
        >
          {steps.length === 0 ? (
            <EmptyState
              className="py-8"
              icon={<InfoIcon />}
              title={live ? 'The run has not reported a step yet.' : 'This run reported no steps.'}
              action={
                !live && run.workflowId ? (
                  <TextLink
                    to={erpModulePath('workflow', `canvas/${encodeURIComponent(run.workflowId)}`)}
                  >
                    Open the workflow
                  </TextLink>
                ) : undefined
              }
            />
          ) : (
            <ol className="m-0 p-[var(--erp-panel-pad,0.75rem)]" aria-label="Steps of the run">
              {steps.map((step, index) => (
                <StepItem
                  key={step.key}
                  step={step}
                  last={index === steps.length - 1}
                  expandData={expandData}
                />
              ))}
            </ol>
          )}
        </ErpSection>
        {run.parameters && (
          <ErpSection title="Run input" padded>
            <JsonBlock label="Run input" value={run.parameters} />
          </ErpSection>
        )}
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
