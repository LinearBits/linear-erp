import { chromeText, cn, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { failureHelp } from '../lib/failureHelp';
import { workflowStepPath } from '../lib/paths';
import type { RunStep } from '../lib/runTimeline';
import type { WorkflowRun } from '../lib/runs';
import { TextLink } from './links';

/** Where a run stopped, why, and what to do about it. */
export function RunFailure({
  run,
  step,
  retries,
}: {
  readonly run: WorkflowRun;
  /** The step that failed; undefined when the run never got to one. */
  readonly step: RunStep | undefined;
  /** What the viewer can do on this page: start again, or from the step that failed. */
  readonly retries: 'none' | 'start' | 'both';
}) {
  const help = step?.record ? failureHelp(step.record, step.data.actionType) : null;
  return (
    <section
      role="alert"
      aria-label="What went wrong"
      className={cn(
        chromeText.sm,
        RADIUS_SHELL,
        'flex flex-col gap-1.5 border border-edge bg-badbg p-3 text-ink',
      )}
    >
      <h2 className={cn(chromeText.sm, 'm-0 font-semibold text-bad')}>
        {step ? `It stopped at “${step.title}”` : 'It did not start its steps'}
      </h2>
      <p className="m-0 break-words">{help ? help.why : run.error}</p>
      {help && <p className="m-0">{help.next}</p>}
      {retries !== 'none' && (
        <p className={cn(chromeText.xs, 'm-0 text-ink2')}>
          {retries === 'both'
            ? '“Retry from failed step” keeps what already worked. “Retry” runs every step again, so messages are sent again.'
            : '“Retry” runs every step again, so messages are sent again.'}
        </p>
      )}
      {step && run.workflowId && (
        <p className="m-0">
          <TextLink to={workflowStepPath(run.workflowId, step.nodeId)}>
            {help?.inStep ? 'Open the step to correct it' : 'Open the step'}
          </TextLink>
        </p>
      )}
    </section>
  );
}
