import { useEffect, useRef, type ReactNode } from 'react';
import { Link, useHref, useLocation } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ruleStudioPath, workflowRunPath } from '@erp/components/automationPaths';
import { ruleName, versionWords } from '@erp/components/automationWords';
import { CopyButton } from '@erp/components/CopyButton';
import { LogicFlowButton, LogicFlowLink } from '@erp/components/LogicFlowButton';
import { Timestamp } from '@erp/components/Timestamp';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { TraceSteps } from '../decision-graph/TraceSteps';
import { readExplanation, type TraceStep } from '../decision-graph/trace';
import type { AutomationCatalog } from '../lib/automationCatalog';
import { warningWords } from '../lib/failureHelp';
import { formatDuration, type RunStep } from '../lib/runTimeline';
import { skipReasonLabel, stepPresentation } from '../lib/runs';
import { stepResult, type StepResult } from '../lib/stepResult';
import { finiteNumber, record, text } from '../lib/value';
import { Alert } from './Alert';
import { JsonBlock } from './JsonBlock';
import { RecordLink } from './RecordLink';
import { RunStatusChip } from './RunStatusChip';
import { KIND_VISUALS, stepIcon, stepKindLabel } from './visuals';

const LINK = 'text-accent underline-offset-2 hover:underline';

interface DecisionTrace {
  readonly steps: readonly TraceStep[];
  readonly source: string;
  readonly revision: number;
  readonly ruleKey: string;
  readonly tableId: string;
  readonly duration: string;
}

/** How a rule or a table came to its answer, and whose version of it decided. */
function decisionTrace(outputs: unknown): DecisionTrace | null {
  const out = record(outputs);
  const trace = record(out['trace']);
  const read: DecisionTrace = {
    steps: readExplanation({ trace: trace['steps'] }).trace,
    source: text(trace['source']) || text(out['source']),
    revision: finiteNumber(out['revision']) ?? 0,
    ruleKey: text(trace['ruleKey']),
    tableId: text(trace['tableId']),
    duration: text(trace['duration']),
  };
  return read.steps.length > 0 || read.ruleKey || read.tableId ? read : null;
}

function traceSource({ source, revision, ruleKey }: DecisionTrace): string {
  if (source === 'draft') return 'the draft, to try it out';
  if (!ruleKey) return '';
  return source === 'platform' ? 'the standard version' : versionWords(source, revision);
}

function Details({
  title,
  open = false,
  children,
}: {
  readonly title: string;
  readonly open?: boolean | undefined;
  readonly children: ReactNode;
}) {
  return (
    <details open={open}>
      <summary
        className={cn(
          chromeText.xs,
          focusRing,
          RADIUS_CTRL,
          'w-fit cursor-pointer px-1 font-medium text-accent select-none',
        )}
      >
        {title}
      </summary>
      <div className="mt-2">{children}</div>
    </details>
  );
}

function StepData({
  label,
  title,
  value,
}: {
  readonly label: string;
  readonly title: string;
  readonly value: unknown;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className={cn(chromeText.xs, 'text-ink3')}>{label}</span>
      {value ? (
        <JsonBlock label={`${label}, ${title}`} value={value} />
      ) : (
        <span className={cn(chromeText.xs, 'text-ink3')}>Nothing</span>
      )}
    </div>
  );
}

function ResultLine({
  result,
  people,
  mayDecide,
}: {
  readonly result: StepResult;
  readonly people: ReadonlyMap<string, string>;
  readonly mayDecide: boolean;
}) {
  const person = result.person ? people.get(result.person) : undefined;
  return (
    <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-ink2')}>
      <Chip tone={result.tone} icon={null}>
        {result.label}
      </Chip>
      {result.about && (
        <RecordLink entityType={result.about.type} id={result.about.id} name={result.about.name} />
      )}
      {result.detail && <span className="min-w-0 break-words">{result.detail}</span>}
      {person && <span>{result.inbox ? `${person} decides.` : `by ${person}`}</span>}
      {result.inbox && mayDecide && (
        <Link to={erpModulePath('operations', 'inbox')} className={cn(focusRing, LINK)}>
          Open the approvals inbox
        </Link>
      )}
    </p>
  );
}

/** One step of a run: what it is, how it went, what it decided or did, and its data for developers. */
export function StepItem({
  step,
  last,
  catalog,
  people,
  mayDecide = false,
  runFailed = false,
  expandData = false,
  selected = false,
}: {
  readonly step: RunStep;
  readonly last: boolean;
  /** The names of rules, tables and kinds of step; undefined while they are not known. */
  readonly catalog: AutomationCatalog | undefined;
  readonly people: ReadonlyMap<string, string>;
  /** The viewer has an approvals inbox. */
  readonly mayDecide?: boolean | undefined;
  readonly runFailed?: boolean | undefined;
  /** Opens every step's data. */
  readonly expandData?: boolean | undefined;
  readonly selected?: boolean | undefined;
}) {
  const heading = useRef<HTMLHeadingElement>(null);
  const { key } = useLocation();
  const href = useHref({ search: new URLSearchParams({ step: step.key }).toString() });
  useEffect(() => {
    if (!selected) return;
    heading.current?.focus({ preventScroll: true });
    heading.current?.scrollIntoView({ block: 'center' });
  }, [selected, key]);
  const Icon = stepIcon(step.kind, step.data);
  const rec = step.record;
  const failed = stepPresentation(rec?.status).phase === 'failed';
  const decision = decisionTrace(rec?.outputs);
  const result = stepResult(step, catalog);
  const kind =
    step.kind === 'logic'
      ? (catalog?.stepTypes[step.data.backendType ?? '']?.name ?? 'Step of its own kind')
      : stepKindLabel(step.kind, step.data);
  const rule = catalog?.rules.find(({ key }) => key === decision?.ruleKey);
  const table = catalog?.decisionTables.find(({ id }) => id === decision?.tableId);
  const version = decision ? traceSource(decision) : '';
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
          <h3
            ref={heading}
            aria-current={selected ? 'step' : undefined}
            tabIndex={-1}
            className={cn(chromeText.sm, focusRing, 'min-w-0 truncate font-semibold text-ink')}
          >
            {step.title}
          </h3>
          {kind !== step.title && <span className={cn(chromeText.xs, 'text-ink3')}>{kind}</span>}
          <span className="ms-auto flex items-center gap-2">
            <CopyButton
              value={new URL(href, window.location.href).href}
              label={`Copy link to ${step.title}${rec && rec.attempt > 1 ? `, attempt ${formatCount(rec.attempt)}` : ''}`}
            />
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
        {result && <ResultLine result={result} people={people} mayDecide={mayDecide} />}
        {decision && (decision.ruleKey || table || version) && (
          <div className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
            <span>
              {decision.ruleKey && (
                <LogicFlowLink
                  target={{
                    kind: 'rule',
                    id: decision.ruleKey,
                    title: rule?.title || ruleName(decision.ruleKey),
                    trace: decision.steps.length > 0 ? decision.steps : undefined,
                    duration: decision.duration || undefined,
                  }}
                  fallbackTo={ruleStudioPath(decision.ruleKey)}
                  className={cn(focusRing, LINK)}
                >
                  {rule?.title || ruleName(decision.ruleKey)}
                </LogicFlowLink>
              )}
              {!decision.ruleKey && table && `Decided by the table “${table.name}”`}
              {version && `${decision.ruleKey || table ? ', ' : 'Decided by '}${version}`}
            </span>
            {(decision.ruleKey || decision.tableId) && (
              <LogicFlowButton
                target={
                  decision.ruleKey
                    ? {
                        kind: 'rule',
                        id: decision.ruleKey,
                        title: rule?.title || ruleName(decision.ruleKey),
                        trace: decision.steps.length > 0 ? decision.steps : undefined,
                        duration: decision.duration || undefined,
                      }
                    : {
                        kind: 'table',
                        id: decision.tableId,
                        title: table?.name || 'Decision table',
                        trace: decision.steps.length > 0 ? decision.steps : undefined,
                        duration: decision.duration || undefined,
                      }
                }
              >
                {decision.steps.length > 0 ? 'View decision path' : 'View flow'}
              </LogicFlowButton>
            )}
          </div>
        )}
        {rec?.skipReason && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{skipReasonLabel(rec.skipReason)}</p>
        )}
        {rec?.error && <Alert tone="bad">{rec.error}</Alert>}
        {failed && !runFailed && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            The run went on with the steps after “If it fails”.
          </p>
        )}
        {rec?.warnings.map((warning, index) => (
          <Alert key={index} tone="warn">
            {warningWords(warning, step.data.actionType)}
          </Alert>
        ))}
        {rec && (rec.startedAt || rec.attempt > 1 || rec.reusedFrom || rec.itemCount > 0) && (
          <p className={cn(chromeText.xs, 'm-0 flex flex-wrap gap-x-3 text-ink3')}>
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
                <LogicFlowLink
                  className={cn(focusRing, LINK)}
                  target={{ kind: 'workflow', id: '', runId: rec.reusedFrom }}
                  fallbackTo={workflowRunPath(rec.reusedFrom)}
                >
                  the earlier run
                </LogicFlowLink>
              </span>
            )}
          </p>
        )}
        {decision && decision.steps.length > 0 && (
          <Details title="How it was decided">
            <TraceSteps trace={decision.steps} duration={decision.duration || undefined} />
          </Details>
        )}
        {(rec?.inputs || rec?.outputs) && (
          <Details title="Data, for developers" open={expandData}>
            <div className="grid gap-[var(--erp-gap,0.5rem)] lg:grid-cols-2">
              <StepData label="What it was given" title={step.title} value={rec.inputs} />
              <StepData label="What it answered" title={step.title} value={rec.outputs} />
            </div>
          </Details>
        )}
      </div>
    </li>
  );
}
