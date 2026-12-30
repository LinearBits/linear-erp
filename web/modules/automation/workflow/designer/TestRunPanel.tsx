import type { MouseEventHandler } from 'react';
import { CrosshairIcon, ExternalLinkIcon, RefreshCwIcon, XIcon } from 'lucide-react';
import { CopyButton } from '@erp/components/CopyButton';
import { Btn, chromeText, cn, focusRing, RADIUS_CTRL, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import {
  buildRunSteps,
  formatDuration,
  runDurationMs,
  summarizeRunSteps,
} from '../lib/runTimeline';
import { runPresentation, type WorkflowRun } from '../lib/runs';
import { RunStatusChip } from '../components/RunStatusChip';

/** The latest test run, inline on the canvas: status, progress, the error, and where to look next. */
export function TestRunPanel({
  run,
  error,
  loading,
  onRefresh,
  visibleSteps,
  now,
  onShowStep,
  onClose,
  leaveVia,
}: {
  readonly run: WorkflowRun | undefined;
  readonly error: string | null;
  readonly loading: boolean;
  readonly onRefresh: () => void;
  readonly visibleSteps: readonly string[];
  readonly now: number;
  readonly onShowStep: (nodeId: string) => void;
  readonly onClose: () => void;
  /** Click handler for the link out of the designer (asks first while there are unsaved changes). */
  readonly leaveVia: (to: string) => MouseEventHandler<HTMLAnchorElement>;
}) {
  const steps = run ? buildRunSteps(run) : [];
  const summary = run ? summarizeRunSteps(steps) : null;
  const onCanvas = steps.filter((step) => visibleSteps.includes(step.nodeId));
  const problem = onCanvas.find((step) => runPresentation(step.record?.status).phase === 'failed');
  const waiting = onCanvas.find((step) => runPresentation(step.record?.status).phase === 'waiting');
  const warning = onCanvas.find((step) => step.record?.warnings.length);
  const focus = problem ?? waiting ?? warning;
  const focusLabel = problem ? 'Show failed step' : waiting ? 'Show waiting step' : 'Show warning';
  const live = run ? runPresentation(run.status).live : true;
  const duration = run ? formatDuration(runDurationMs(run, now)) : '';
  const runPath = run ? erpModulePath('workflow', `executions/${encodeURIComponent(run.id)}`) : '';
  const progress = summary
    ? `${formatCount(summary.done)} of ${countOf(summary.total, 'step')} done`
    : '';
  return (
    <section
      aria-label="Test run"
      className={cn(
        RADIUS_SHELL,
        'pointer-events-auto flex w-[min(22rem,calc(100vw-2rem))] flex-col gap-2 border border-edge bg-panel p-3 shadow-[var(--shadow-md)]',
      )}
    >
      <header className="flex items-center gap-2">
        <h2 className={cn(chromeText.sm, 'flex-1 font-semibold text-ink')}>Test run</h2>
        {run ? (
          <RunStatusChip status={run.status} />
        ) : (
          !error && <RunStatusChip status="submitted" />
        )}
        {run && <CopyButton value={run.id} label="Copy test run ID" />}
        <Btn
          size="xs"
          variant="ghost"
          aria-label="Refresh test run"
          loading={loading}
          icon={<RefreshCwIcon aria-hidden="true" className="size-3.5" />}
          onClick={onRefresh}
        />
        <button
          tabIndex={0}
          type="button"
          aria-label="Close the test run"
          onClick={onClose}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'grid size-7 place-items-center text-ink3 hover:bg-panel2 hover:text-ink',
          )}
        >
          <XIcon aria-hidden="true" className="size-3.5" />
        </button>
      </header>
      <p className="sr-only" role="status">
        {run ? `Test run ${runPresentation(run.status).label.toLowerCase()}, ${progress}` : ''}
      </p>
      {summary && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {progress}
          {summary.failed > 0 ? `, ${formatCount(summary.failed)} failed` : ''}
          {duration ? ` · ${duration}` : ''}
          {live && !error ? ' · updating…' : ''}
        </p>
      )}
      {run?.error && (
        <p
          className={cn(
            chromeText.sm,
            RADIUS_CTRL,
            'line-clamp-4 bg-badbg px-2 py-1.5 break-words text-bad',
          )}
        >
          {run.error}
        </p>
      )}
      {error && (
        <p role="alert" className={cn(chromeText.sm, 'text-bad')}>
          {run ? 'Could not refresh the run. ' : ''}
          {error}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {focus && (
          <Btn
            variant="ghost"
            size="xs"
            icon={<CrosshairIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => onShowStep(focus.nodeId)}
          >
            {focusLabel}
          </Btn>
        )}
        {run && (
          <ButtonLink
            to={runPath}
            variant="ghost"
            size="xs"
            className="ms-auto"
            onClick={leaveVia(runPath)}
          >
            Open run details
            <ExternalLinkIcon aria-hidden="true" className="size-3" />
          </ButtonLink>
        )}
      </div>
    </section>
  );
}
