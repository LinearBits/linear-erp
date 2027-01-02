import { useMemo } from 'react';
import { ActivityIcon, GitForkIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { decisionWords } from '@erp/components/automationWords';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RuleAskedBy } from '@erp/components/RuleAskedBy';
import { Timestamp } from '@erp/components/Timestamp';
import { JsonBlock } from '../components/JsonBlock';
import { ReadGate, type ReadState } from '../components/ReadGate';
import { RecordLink } from '../components/RecordLink';
import { TraceSteps } from '../decision-graph/TraceSteps';
import { useNamesOf } from '../decision-table/useRecordNames';
import type { RecordNames } from '../decision-table/words';
import type { LogicExecutionRow } from '../lib/logicStudio';
import { FILL_PREFIX, unlistedField, type RuleVocabulary } from '../lib/ruleFields';
import { matchedRows, parseRuleAnswer, wasTry } from '../lib/ruleTrials';
import { LogicStepRuns } from './LogicStepRuns';
import { DecidingRows, RuleAnswerValues, RuleFacts } from './LogicTryOutcome';
import type { TriedRule } from './useRuleTry';

/** How one run ended: the decision of a rule on a record, else only whether it worked. */
function outcomeOf(run: LogicExecutionRow, words: RuleVocabulary) {
  const failed = run.error !== '' || run.status === 'error' || run.status === 'failed';
  if (words.hook) {
    return decisionWords(
      { status: failed ? 'error' : run.status, output: run.output, error: run.error },
      (field) =>
        words.answerByPath.get(`${FILL_PREFIX}${field}`)?.label ?? unlistedField(field).label,
    );
  }
  return failed
    ? { label: 'Failed', tone: 'bad' as const, detail: run.error }
    : { label: 'Answered', tone: 'good' as const, detail: '' };
}

const factsOf = (value: unknown): Readonly<Record<string, unknown>> =>
  value !== null && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};

interface RunWords {
  /** What the table of the rule reads and answers. */
  readonly words: RuleVocabulary;
  /** What the rule as a whole is told and answers. */
  readonly ruleWords: RuleVocabulary;
}

function RunDetails({
  run,
  words,
  ruleWords,
  rule,
}: RunWords & {
  readonly run: LogicExecutionRow;
  readonly rule: TriedRule | null;
}) {
  const { result, trace, steps } = useMemo(
    () => parseRuleAnswer({ output: run.output, trace: run.trace }),
    [run],
  );
  const matched = useMemo(() => matchedRows(trace), [trace]);
  const facts = factsOf(run.input);
  const listed = rule && !rule.graph && rule.doc.rules.some((row) => matched.has(row.id));
  return (
    <ErpStack tight className="mt-3 ps-1">
      {listed ? (
        <div>
          <DecidingRows doc={rule.doc} matched={matched} words={words} />
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            As the row reads now. It may have said something else then.
          </p>
        </div>
      ) : (
        trace.length > 0 && (
          <TraceSteps trace={trace} graph={rule?.graph ?? undefined} words={words} />
        )
      )}
      {steps.length > 0 && <LogicStepRuns steps={steps} words={words} ruleWords={ruleWords} />}
      {Object.keys(result).length > 0 && <RuleAnswerValues answer={result} words={ruleWords} />}
      <details>
        <summary className={cn(chromeText.xs, 'cursor-pointer text-ink2')}>
          What the rule was told
        </summary>
        <div className="mt-2 space-y-2">
          <RuleFacts facts={facts} words={ruleWords} />
          <JsonBlock label="As the rule received it" value={facts} />
        </div>
      </details>
    </ErpStack>
  );
}

function Run({
  run,
  words,
  ruleWords,
  rule,
  names,
  onViewFlow,
}: RunWords & {
  readonly run: LogicExecutionRow;
  readonly rule: TriedRule | null;
  readonly names: RecordNames;
  readonly onViewFlow?: ((run: LogicExecutionRow) => void) | undefined;
}) {
  const { label, tone, detail } = outcomeOf(run, words);
  const { trace } = useMemo(
    () => parseRuleAnswer({ output: run.output, trace: run.trace }),
    [run.output, run.trace],
  );
  return (
    <li className="px-3 py-2.5">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Chip tone={tone} icon={null}>
          {label}
        </Chip>
        {run.entityType && run.entityId && (
          <RecordLink
            entityType={run.entityType}
            id={run.entityId}
            name={names.get(run.entityId) ?? ''}
            className={cn(chromeText.sm, 'min-w-0 wrap-anywhere')}
          />
        )}
        {wasTry(run.trace) && (
          <span className={cn(chromeText.xs, 'text-ink3')}>A try of the draft</span>
        )}
        {run.askedBy && (
          <span className={cn(chromeText.xs, 'min-w-0 wrap-anywhere text-ink3')}>
            <RuleAskedBy by={run.askedBy} />
          </span>
        )}
        <span className="ms-auto flex items-center gap-2">
          {onViewFlow ? (
            <Btn
              size="xs"
              variant="ghost"
              icon={<GitForkIcon className="size-3" aria-hidden="true" />}
              onClick={() => onViewFlow(run)}
            >
              View flow
            </Btn>
          ) : (
            <LogicFlowButton
              target={{
                kind: 'rule',
                id: run.logicKey,
                executionId: run.id,
                trace: trace.length > 0 ? trace : undefined,
                duration: run.durationMs && run.durationMs > 0 ? `${run.durationMs} ms` : undefined,
                entityType: run.entityType || undefined,
                entityId: run.entityId || undefined,
              }}
            >
              View flow
            </LogicFlowButton>
          )}
          {run.createdAt && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              <Timestamp value={run.createdAt} />
            </span>
          )}
        </span>
      </div>
      {detail && <p className={cn(chromeText.sm, 'm-0 mt-1 wrap-anywhere text-ink2')}>{detail}</p>}
      <details className="mt-1">
        <summary className={cn(chromeText.xs, 'cursor-pointer text-ink2')}>Why</summary>
        <RunDetails run={run} words={words} ruleWords={ruleWords} rule={rule} />
      </details>
    </li>
  );
}

const NO_RUNS: readonly LogicExecutionRow[] = [];

/** The last times a rule was asked: about which record, what it decided, and why. */
export function ExecutionsTab({
  executions = NO_RUNS,
  ready,
  read,
  words,
  ruleWords,
  rule,
  example,
  onViewFlow,
}: RunWords & {
  readonly executions: readonly LogicExecutionRow[] | undefined;
  readonly ready: boolean;
  readonly read: ReadState;
  /** The rule as it reads now, to name the row that decided. */
  readonly rule: TriedRule | null;
  /** All there is of the rule is an example, whose answers the ERP does not act on. */
  readonly example: boolean;
  /** Optional handler to show this run's path inside an already-open canvas dialog. */
  readonly onViewFlow?: ((run: LogicExecutionRow) => void) | undefined;
}) {
  const named = useMemo(
    () =>
      executions
        .filter((run) => run.entityType && run.entityId)
        .map((run) => ({ entity: run.entityType, id: run.entityId })),
    [executions],
  );
  const names = useNamesOf(named);
  return (
    <ErpSection
      id="rule-executions"
      title="What it decided"
      description={`The last times this rule was asked, newest first.${example ? ' What the example answered changed nothing.' : ''}`}
      count={ready ? executions.length : undefined}
      collapsible={false}
      landmark
    >
      <ReadGate
        read={read}
        ready={ready}
        what="what the rule decided"
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        {executions.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<ActivityIcon />}
            title="It has not decided anything yet"
            hint="Once the rule is in use, you see here what it decided and why."
          />
        ) : (
          <ul aria-label="What the rule decided" className="m-0 list-none divide-y divide-edge p-0">
            {executions.map((run) => (
              <Run
                key={run.id}
                run={run}
                words={words}
                ruleWords={ruleWords}
                rule={rule}
                names={names}
                onViewFlow={onViewFlow}
              />
            ))}
          </ul>
        )}
      </ReadGate>
    </ErpSection>
  );
}
