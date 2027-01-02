import { useMemo } from 'react';
import {
  ArrowRightIcon,
  CheckCircle2Icon,
  CircleSlashIcon,
  GitForkIcon,
  UserCheckIcon,
} from 'lucide-react';
import { Accordion, AccordionItem, Btn, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack } from '@erp/components/PageKit';
import { formatList } from '@erp/kit/format';
import { JsonBlock } from '../components/JsonBlock';
import { TraceSteps } from '../decision-graph/TraceSteps';
import { decidingRows, type DecidingRow } from '../decision-table/decidingRows';
import type { DecisionTableDoc } from '../decision-table/model';
import { SpokenValues } from '../decision-table/SpokenValues';
import { useRecordNames } from '../decision-table/useRecordNames';
import { rowWords } from '../decision-table/words';
import {
  answerLabel,
  FILL_PREFIX,
  readLabel,
  unlistedField,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { roleLabel } from '../lib/ruleRoles';
import { matchedRows, type RuleAnswer, type RuleTrial } from '../lib/ruleTrials';
import { LogicStepRuns } from './LogicStepRuns';
import type { RuleTry } from './useRuleTry';

/** What a rule on a record or an action said, for the person who tries it. */
export function verdictOf(trial: RuleTrial) {
  const roles = formatList(
    trial.roles.map((role) => roleLabel(role)),
    'or',
  );
  if (!trial.allowed && trial.roles.length > 0) {
    return {
      tone: 'border-warn/40 bg-warnbg/35',
      icon: UserCheckIcon,
      title: `Only for ${roles}`,
      note: 'Your own role is not enough, so you would be refused.',
    };
  }
  if (!trial.allowed) {
    return {
      tone: 'border-bad/40 bg-badbg/35',
      icon: CircleSlashIcon,
      title: 'Refused',
      note: 'It would not be done.',
    };
  }
  return {
    tone: 'border-good/40 bg-goodbg/35',
    icon: CheckCircle2Icon,
    title: 'Allowed',
    note: !trial.answered
      ? 'No row fits, so the rule has nothing against it.'
      : trial.roles.length > 0
        ? `Only for ${roles}. You may do it.`
        : 'It would be done.',
  };
}

function TrialVerdict({
  trial,
  words,
}: {
  readonly trial: RuleTrial;
  readonly words: RuleVocabulary;
}) {
  const { tone, icon: Icon, title, note } = verdictOf(trial);
  const fieldOf = useMemo(
    () => (path: string) => words.answerByPath.get(`${FILL_PREFIX}${path}`),
    [words],
  );
  return (
    <div className={cn(RADIUS_CTRL, 'space-y-2 border p-3', tone)}>
      <p className="m-0 flex items-center gap-2 text-sm font-semibold text-ink">
        <Icon aria-hidden="true" className="size-4 shrink-0" />
        {title}
      </p>
      <p className="m-0 text-sm text-ink2">{note}</p>
      {trial.message && (
        <p className="m-0 text-sm text-ink">
          The person reads: <span className="font-medium">“{trial.message}”</span>
        </p>
      )}
      {Object.keys(trial.fills).length > 0 && (
        <div className="space-y-1">
          <p className="m-0 text-sm text-ink2">It fills in:</p>
          <SpokenValues
            values={trial.fills}
            fieldOf={fieldOf}
            labelOf={(path) => fieldOf(path)?.label ?? unlistedField(path).label}
            label="What it fills in"
          />
        </div>
      )}
    </div>
  );
}

/** What a rule answered, each value under its name. */
export function RuleAnswerValues({
  answer,
  words,
}: {
  readonly answer: Readonly<Record<string, unknown>>;
  readonly words: RuleVocabulary;
}) {
  const fieldOf = useMemo(() => (path: string) => words.answerByPath.get(path), [words]);
  return (
    <SpokenValues
      values={answer}
      fieldOf={fieldOf}
      labelOf={(path) => answerLabel(words, path)}
      label="What the rule answered"
    />
  );
}

function AnswerVerdict({
  answer,
  words,
}: {
  readonly answer: Readonly<Record<string, unknown>>;
  readonly words: RuleVocabulary;
}) {
  if (Object.keys(answer).length === 0) {
    return (
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        No row fits, so the rule answers nothing. A last row without conditions gives it an answer
        for everything else.
      </p>
    );
  }
  return (
    <div className={cn(RADIUS_CTRL, 'space-y-2 border border-edge bg-panel p-3')}>
      <p className="m-0 text-sm font-semibold text-ink">The rule answers</p>
      <RuleAnswerValues answer={answer} words={words} />
    </div>
  );
}

/** What the rule was told, for whoever wonders why it said that. */
export function RuleFacts({
  facts,
  words,
}: {
  readonly facts: Readonly<Record<string, unknown>>;
  readonly words: RuleVocabulary;
}) {
  const fieldOf = useMemo(() => (path: string) => words.readByPath.get(path), [words]);
  return (
    <SpokenValues
      values={facts}
      fieldOf={fieldOf}
      labelOf={(path) => readLabel(words, path)}
      label="What the rule was told"
    />
  );
}

/** The rows of a table that decided, read out. */
export function DecidingRows({
  doc,
  matched,
  words,
}: {
  readonly doc: DecisionTableDoc;
  readonly matched: ReadonlySet<string>;
  readonly words: RuleVocabulary;
}) {
  const names = useRecordNames(doc, words);
  return doc.rules.map((row, index) => {
    if (!matched.has(row.id)) return null;
    const { when, then } = rowWords(doc, index, words, names);
    return (
      <p key={row.id} className="m-0 text-sm text-ink2">
        <span className="font-medium text-ink">Row {index + 1} decided.</span> {when}: {then}.
      </p>
    );
  });
}

/** The answer came from the table alone, because a step of the rule could not do its part. */
function OnlyTheTable({ answer }: { readonly answer: RuleAnswer }) {
  const failed = answer.steps.find((step) => step.ended === 'failed');
  return (
    <p className={cn(chromeText.sm, 'm-0 text-warn')}>
      {failed ? `The step “${failed.title}” failed` : 'A step of the rule failed'}, so only the
      table was asked. This is not what the whole rule answers.
    </p>
  );
}

/** What the last try said, in words: the decision, the row that made it, and what it was told. */
export function LogicTryOutcome({
  ruleKey,
  last,
  words,
  ruleWords,
  stale,
  onShow,
  onViewFlow,
}: {
  readonly ruleKey?: string | undefined;
  readonly last: RuleTry;
  readonly words: RuleVocabulary;
  /** The words of the rule as a whole, for a try of all its steps. */
  readonly ruleWords: RuleVocabulary;
  /** The rule was changed since. */
  readonly stale: boolean;
  /** Shows the rule at the row that decided, or where it starts. */
  readonly onShow: (row?: DecidingRow) => void;
  /** When inside LogicFlowDialog, switches the current frame to Flow with this trace instead of pushing a duplicate frame. */
  readonly onViewFlow?: (() => void) | undefined;
}) {
  const { trial, answer, trace, doc, graph, whole } = last;
  const matched = useMemo(() => matchedRows(trace), [trace]);
  const rows = useMemo(() => decidingRows(last, trace), [last, trace]);
  return (
    <div role="status" aria-label="What the rule said" className="space-y-3">
      {stale && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          The rule was changed after this try. Try it again to see what it says now.
        </p>
      )}
      {trial && <TrialVerdict trial={trial} words={words} />}
      {answer?.onlyTable && <OnlyTheTable answer={answer} />}
      {answer &&
        (answer.error ? (
          <p className={cn(chromeText.sm, 'm-0 text-bad')}>The rule failed: {answer.error}</p>
        ) : (
          <AnswerVerdict answer={answer.result} words={whole ? ruleWords : words} />
        ))}
      {answer && answer.steps.length > 0 && (
        <LogicStepRuns steps={answer.steps} tried words={words} ruleWords={ruleWords} />
      )}
      {!graph && <DecidingRows doc={doc} matched={matched} words={words} />}
      {graph && trace.length > 0 && <TraceSteps trace={trace} graph={graph} words={words} />}
      {!stale && (rows.length > 0 || (graph !== null && trace.length > 0)) && (
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            size="xs"
            variant="ghost"
            icon={<ArrowRightIcon aria-hidden="true" className="size-3 rtl:rotate-180" />}
            onClick={() => onShow(rows[0])}
          >
            Show it in the rule
          </Btn>
          {ruleKey &&
            trace.length > 0 &&
            (onViewFlow ? (
              <Btn
                size="xs"
                variant="ghost"
                icon={<GitForkIcon className="size-3" aria-hidden="true" />}
                onClick={onViewFlow}
              >
                View path on canvas
              </Btn>
            ) : (
              <LogicFlowButton
                icon={<GitForkIcon className="size-3" aria-hidden="true" />}
                target={{
                  kind: 'rule',
                  id: ruleKey,
                  trace,
                }}
              >
                View path on canvas
              </LogicFlowButton>
            ))}
        </div>
      )}
      {trial && (
        <Accordion>
          <AccordionItem title="What the rule was told">
            <ErpStack tight>
              <RuleFacts facts={trial.facts} words={words} />
              <JsonBlock label="As the rule received it" value={trial.facts} />
            </ErpStack>
          </AccordionItem>
        </Accordion>
      )}
    </div>
  );
}
