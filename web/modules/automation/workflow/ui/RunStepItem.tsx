import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { humanize } from '@erp/kit/entity';
import { Timestamp } from '@erp/components/Timestamp';
import { countOf, formatCount } from '@erp/kit/format';
import { TraceSteps } from '../decision-graph/TraceSteps';
import { readExplanation, type TraceStep } from '../decision-graph/trace';
import { formatDuration, type RunStep } from '../lib/runTimeline';
import { skipReasonLabel, stepPresentation } from '../lib/runs';
import { Alert } from './Alert';
import { JsonBlock } from './JsonBlock';
import { RunStatusChip } from './RunStatusChip';
import { KIND_VISUALS, stepIcon, stepKindLabel } from './visuals';

const runPath = (id: string) => erpModulePath('workflow', `executions/${encodeURIComponent(id)}`);

interface DecisionTraceMeta {
  readonly steps: readonly TraceStep[];
  readonly source: string;
  readonly revision: number;
  readonly ruleKey: string;
  readonly tableId: string;
  readonly duration: string;
}

const SOURCE_BADGE: Readonly<
  Record<string, { readonly label: string; readonly tone: 'good' | 'warn' | 'muted' }>
> = {
  published: { label: 'Published', tone: 'good' },
  company: { label: 'Company rule', tone: 'good' },
  tenant: { label: 'Workspace default', tone: 'muted' },
  platform: { label: 'Platform default', tone: 'muted' },
  draft: { label: 'Draft preview', tone: 'warn' },
};

/** Extracts matched-rule trace steps and provenance from a decision-table or business-rule output. */
function decisionTrace(outputs: unknown): DecisionTraceMeta | null {
  if (!outputs || typeof outputs !== 'object') return null;
  const out = outputs as Record<string, unknown>;
  const trace = out['trace'];
  if (!trace || typeof trace !== 'object') return null;
  const t = trace as Record<string, unknown>;
  const steps = readExplanation({ trace: t['steps'] }).trace;
  const source =
    typeof t['source'] === 'string'
      ? t['source']
      : typeof out['source'] === 'string'
        ? out['source']
        : '';
  const revision = typeof out['revision'] === 'number' ? out['revision'] : 0;
  const ruleKey = typeof t['ruleKey'] === 'string' ? t['ruleKey'] : '';
  const tableId = typeof t['tableId'] === 'string' ? t['tableId'] : '';
  const duration = typeof t['duration'] === 'string' ? t['duration'] : '';
  if (steps.length === 0 && !source && !ruleKey && !tableId) return null;
  return { steps, source, revision, ruleKey, tableId, duration };
}

function StepData({
  label,
  title,
  value,
}: {
  readonly label: 'Input' | 'Output';
  readonly title: string;
  readonly value: unknown;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className={cn(chromeText.xs, 'text-ink3')}>{label}</span>
      {value ? (
        <JsonBlock label={`${label} of ${title}`} value={value} />
      ) : (
        <span className={cn(chromeText.xs, 'text-ink3')}>None</span>
      )}
    </div>
  );
}

function kindLabel(step: RunStep): string {
  return step.kind === 'logic'
    ? humanize(step.data.backendType ?? 'Logic step')
    : stepKindLabel(step.kind, step.data);
}

/** One step of a run on its timeline: kind, status, timing, problems, and its data. */
export function StepItem({
  step,
  last,
  expandData = false,
}: {
  readonly step: RunStep;
  readonly last: boolean;
  /** Opens every step's input and output, not only a failed step's. */
  readonly expandData?: boolean | undefined;
}) {
  const Icon = stepIcon(step.kind, step.data);
  const rec = step.record;
  const shown = stepPresentation(rec?.status);
  const failed = shown.phase === 'failed';
  const decision = decisionTrace(rec?.outputs);
  const sourceBadge = decision?.source ? SOURCE_BADGE[decision.source] : undefined;
  return (
    <li className="relative flex gap-3">
      <div className="flex flex-col items-center">
        <span
          aria-hidden="true"
          className={cn(
            RADIUS_CTRL,
            'grid size-8 shrink-0 place-items-center',
            step.reported ? KIND_VISUALS[step.kind].tile : 'bg-panel2 text-ink3',
          )}
        >
          <Icon className="size-4" />
        </span>
        {!last && <span aria-hidden="true" className="my-1 w-px flex-1 bg-edge" />}
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2 pb-5">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <h3 className={cn(chromeText.sm, 'min-w-0 truncate font-semibold text-ink')}>
            {step.title}
          </h3>
          <span className={cn(chromeText.xs, 'text-ink3')}>{kindLabel(step)}</span>
          <span className="ms-auto flex items-center gap-2">
            {step.durationMs !== null && (
              <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                {formatDuration(step.durationMs)}
              </span>
            )}
            {step.reported ? (
              <RunStatusChip status={rec?.status ?? 'pending'} step />
            ) : (
              <span className={cn(chromeText.xs, 'text-ink3')}>Not reached</span>
            )}
          </span>
        </div>
        {rec && (rec.startedAt || rec.attempt > 1 || rec.reusedFrom || rec.itemCount > 0) && (
          <p className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 text-ink3')}>
            {rec.startedAt && (
              <span>
                Started <Timestamp value={rec.startedAt} />
              </span>
            )}
            {rec.attempt > 1 && <span>{`Attempt ${formatCount(rec.attempt)}`}</span>}
            {rec.itemCount > 0 && <span>{countOf(rec.itemCount, 'item')}</span>}
            {rec.reusedFrom && (
              <span>
                Kept from{' '}
                <Link className="text-accent hover:underline" to={runPath(rec.reusedFrom)}>
                  the earlier run
                </Link>
              </span>
            )}
          </p>
        )}
        {rec?.skipReason && (
          <p className={cn(chromeText.xs, 'text-ink3')}>{skipReasonLabel(rec.skipReason)}</p>
        )}
        {rec?.error && <Alert tone="bad">{rec.error}</Alert>}
        {rec?.warnings.map((warning, index) => (
          <Alert key={index} tone="warn">
            {warning}
          </Alert>
        ))}
        {decision && (
          <div className="flex flex-col gap-1.5">
            {(sourceBadge || decision.revision > 0 || decision.ruleKey || decision.tableId) && (
              <div className="flex flex-wrap items-center gap-1.5">
                {sourceBadge && (
                  <Chip tone={sourceBadge.tone} icon={null}>
                    {sourceBadge.label}
                  </Chip>
                )}
                {decision.revision > 0 && (
                  <Chip tone="muted" icon={null}>
                    {`v${decision.revision}`}
                  </Chip>
                )}
                {decision.ruleKey && (
                  <Link
                    to={ruleStudioPath(decision.ruleKey)}
                    className={cn(chromeText.xs, 'font-mono text-accent hover:underline')}
                  >
                    {decision.ruleKey}
                  </Link>
                )}
                {!decision.ruleKey && decision.tableId && (
                  <span className={cn(chromeText.xs, 'font-mono text-ink3')}>
                    Table {decision.tableId}
                  </span>
                )}
              </div>
            )}
            {decision.steps.length > 0 && (
              <TraceSteps trace={decision.steps} duration={decision.duration || undefined} />
            )}
          </div>
        )}
        {(rec?.inputs || rec?.outputs) && (
          <details className="group" open={failed || expandData}>
            <summary
              className={cn(
                chromeText.xs,
                focusRing,
                RADIUS_CTRL,
                'w-fit cursor-pointer px-1 font-medium text-accent select-none',
              )}
            >
              Input and output
            </summary>
            <div className="mt-2 grid gap-[var(--erp-gap,0.5rem)] lg:grid-cols-2">
              <StepData label="Input" title={step.title} value={rec.inputs} />
              <StepData label="Output" title={step.title} value={rec.outputs} />
            </div>
          </details>
        )}
      </div>
    </li>
  );
}
