import { useCallback } from 'react';
import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { SpokenChanges } from '../decision-table/SpokenValues';
import { answerLabel, readLabel, unlistedField, type RuleVocabulary } from '../lib/ruleFields';
import { sentence } from '../lib/ruleSteps';
import type { StepRun } from '../lib/ruleTrials';

/** The steps that only take what the rule is told, and hand over what it answers. */
export const EDGE_STEPS: ReadonlySet<string> = new Set(['logic-input', 'logic-output']);

export interface StepWords {
  /** What the table of the rule reads and answers. */
  readonly words: RuleVocabulary;
  /** What the rule as a whole is told and answers. */
  readonly ruleWords: RuleVocabulary;
}

/** What a step did in a run: the values it changed, or why it changed none. */
export function StepRunWords({
  run,
  tried = false,
  words,
  ruleWords,
}: StepWords & {
  readonly run: StepRun;
  /** It was a try, which waits for nobody. */
  readonly tried?: boolean | undefined;
}) {
  const nameOf = useCallback(
    (path: string) => {
      const read = words.readByPath.get(path);
      if (read) return { ...read, label: readLabel(words, path) };
      const known = words.answerByPath.has(path) ? words : ruleWords;
      const answer = known.answerByPath.get(path);
      return answer ? { ...answer, label: answerLabel(known, path) } : unlistedField(path);
    },
    [words, ruleWords],
  );
  switch (run.ended) {
    case 'waits':
      return tried ? 'A try does not wait for a person.' : 'It waits for somebody to decide.';
    case 'failed':
      return (
        <span className="text-bad">
          {run.error ? `It failed: ${sentence(run.error)}` : 'It failed.'}
        </span>
      );
    case 'not-reached':
      return 'It was not reached.';
    case 'done':
      return run.changed.length > 0 ? (
        <SpokenChanges
          changes={run.changed}
          nameOf={nameOf}
          label={`What “${run.title}” changed`}
        />
      ) : (
        'It changed nothing.'
      );
  }
}

/** The steps of a rule in the order they ran, each with what it did. */
export function LogicStepRuns({
  steps,
  tried,
  words,
  ruleWords,
}: StepWords & {
  readonly steps: readonly StepRun[];
  readonly tried?: boolean | undefined;
}) {
  return (
    <ol aria-label="What each step did" className="m-0 grid list-none gap-1 p-0">
      {steps
        .filter((step) => !EDGE_STEPS.has(step.type))
        .map((step, index) => (
          <li
            key={step.id}
            className={cn(RADIUS_CTRL, 'min-w-0 border border-edge bg-panel px-2.5 py-2 text-sm')}
          >
            <p className="m-0 font-medium wrap-anywhere text-ink">
              {index + 1}. {step.title}
            </p>
            <div className={cn(chromeText.sm, 'text-ink2')}>
              <StepRunWords run={step} tried={tried} words={words} ruleWords={ruleWords} />
            </div>
          </li>
        ))}
    </ol>
  );
}
