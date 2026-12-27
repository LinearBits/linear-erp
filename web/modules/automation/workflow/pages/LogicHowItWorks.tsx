import { useMemo, useState } from 'react';
import { LoadFailed as PartFailed } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import type { ReadState } from '../components/ReadGate';
import { decidingRows, type DecidingRow } from '../decision-table/decidingRows';
import { ruleUse, type RuleUse } from '../decision-table/ruleUse';
import type { OpenedDocument } from '../decision-table/useTableDraft';
import type { RuleBundle } from '../lib/ruleBundle';
import { answerMeaning, FILL_PREFIX, type RuleField, type RuleVocabulary } from '../lib/ruleFields';
import { isAsked, isSwitchedOff, type RuleStanding } from '../lib/ruleStanding';
import { sentence, stepLines, stepsApart, TABLE_STEP, type RuleNode } from '../lib/ruleSteps';
import { matchedRows } from '../lib/ruleTrials';
import { Fields, LastTry, More, Part, Say } from './HowItWorksParts';
import { LogicDecider, nounOf, type WayToTable, type Whose } from './LogicDecider';
import type { EditedKind } from './LogicRuleEditor';
import { LogicRuleSteps } from './LogicRuleSteps';
import { RuleAnswerValues, verdictOf } from './LogicTryOutcome';
import type { RuleActions } from './useLogicStudioActions';
import type { RuleTry } from './useRuleTry';

const NO_NODES: readonly RuleNode[] = [];

/** When the ERP asks the rule, and that it does not while its switch is off. */
function whenWords(when: string, standing: RuleStanding): string {
  const asked = sentence(when);
  if (isSwitchedOff(standing)) {
    return `${asked} It is switched off now, so the ERP decides without it.`;
  }
  return isAsked(standing)
    ? asked
    : `${asked} Here the ERP asks only a version of your own, once you publish one.`;
}

function WhatItAsks({
  rule,
  use,
  words,
}: {
  readonly rule: OpenedDocument | null;
  readonly use: RuleUse;
  readonly words: RuleVocabulary;
}) {
  const meaning = (field: RuleField) => field.description ?? '';
  const noun = rule ? nounOf(rule) : 'table';
  return (
    <>
      {use.asks.length > 0 ? (
        <>
          <Say>The {noun} asks about:</Say>
          <Fields label="What the rule looks at" fields={use.asks} meaning={meaning} />
        </>
      ) : (
        <Say>
          {!rule
            ? 'Nothing yet.'
            : rule.locked
              ? 'This page cannot tell what this table asks about.'
              : `The ${noun} asks about nothing, so it always gives the same answer.`}
        </Say>
      )}
      {words.hook ? (
        <Say>
          It can also ask about: {[...new Set(words.reads.map((group) => group.label))].join(', ')}.
        </Say>
      ) : (
        use.couldAsk.length > 0 && (
          <More title={`What else it can ask about (${use.couldAsk.length})`}>
            <Fields label="What else it can ask about" fields={use.couldAsk} meaning={meaning} />
          </More>
        )
      )}
    </>
  );
}

const NO_FIT: Readonly<Record<EditedKind, string>> = {
  hook: 'When no row fits, the rule has nothing against it.',
  custom: 'The workflow that asked goes on with the answer. When no row fits, there is none.',
  'built-in': 'When no row fits, the ERP does what it does without the rule.',
};

function WhatHappens({
  rule,
  use,
  kind,
  severalSteps,
  words,
}: {
  readonly rule: OpenedDocument | null;
  readonly use: RuleUse;
  readonly kind: EditedKind;
  readonly severalSteps: boolean;
  readonly words: RuleVocabulary;
}) {
  const meaning = (field: RuleField) => answerMeaning(words, field.path);
  const isFill = (field: RuleField) => words.hook && field.path.startsWith(FILL_PREFIX);
  const fills = use.couldAnswer.some(isFill);
  const others = use.couldAnswer.filter((field) => !isFill(field));
  return (
    <>
      {use.answers.length > 0 ? (
        <Fields label="What the rule answers" fields={use.answers} meaning={meaning} />
      ) : (
        <Say>{rule?.locked ? 'Its answers are in the table.' : 'It answers nothing yet.'}</Say>
      )}
      {!severalSteps && <Say>{NO_FIT[kind]}</Say>}
      {(others.length > 0 || fills) && (
        <More title="What else it can answer">
          <Fields label="What else it can answer" fields={others} meaning={meaning} />
          {fills && (
            <p className="m-0 mt-1">
              <span className="font-medium text-ink">Fill in a field</span>: The rule puts a value
              into the record before it is saved.
            </p>
          )}
        </More>
      )}
    </>
  );
}

/** What the last try answered, or why it did not. */
function LastAnswer({
  last,
  words,
  ruleWords,
}: {
  readonly last: RuleTry | null;
  readonly words: RuleVocabulary;
  readonly ruleWords: RuleVocabulary;
}) {
  if (last?.trial) {
    return (
      <LastTry>
        <Say>{verdictOf(last.trial).title}.</Say>
      </LastTry>
    );
  }
  const answer = last?.answer;
  if (!answer || answer.onlyTable) return null;
  if (answer.error) {
    return (
      <LastTry>
        <p className="m-0 text-bad">The rule failed: {sentence(answer.error)}</p>
      </LastTry>
    );
  }
  return Object.keys(answer.result).length > 0 ? (
    <LastTry>
      <RuleAnswerValues answer={answer.result} words={last.whole ? ruleWords : words} />
    </LastTry>
  ) : null;
}

/**
 * The types of the standard steps in their order. It is kept once it is known:
 * after a step was left out it is read anew, and the switches stay meanwhile.
 */
function useStandardOrder(
  bundle: RuleBundle | null,
  standard: RuleBundle | null | undefined,
): readonly string[] | undefined {
  const read = useMemo(
    () => (bundle?.standardSteps ? bundle.steps : standard?.nodes)?.map((step) => step.type),
    [bundle, standard],
  );
  const [known, setKnown] = useState(read);
  if (read && read !== known) setKnown(read);
  return read ?? known;
}

/**
 * How a rule works, from the question to what happens with the answer: when it
 * is asked, what it looks at, what decides, and the steps around the table for
 * the few rules that have them. It tells about the version that is written
 * here, or else about the one that runs.
 */
export function LogicHowItWorks({
  when,
  kind,
  standing,
  mine,
  unpublished,
  bundle,
  rule,
  runningSteps,
  standard,
  words,
  ruleWords,
  last,
  settling,
  mayEdit,
  way,
  actions,
  onShow,
  onBranch,
  onShowRow,
}: Whose & {
  readonly when: string;
  readonly kind: EditedKind;
  /** Null for a rule nobody saved yet. */
  readonly bundle: RuleBundle | null;
  /** Null while nobody has written the rule. */
  readonly rule: OpenedDocument | null;
  /** The steps of the version that decides now, when that is another one. */
  readonly runningSteps: readonly RuleNode[] | undefined;
  /** The version that comes with the ERP, which is read when the steps here are not its own. */
  readonly standard: ReadState & { readonly data?: RuleBundle | null | undefined };
  readonly words: RuleVocabulary;
  readonly ruleWords: RuleVocabulary;
  /** The last try, as long as the rule is still what it was then. */
  readonly last: RuleTry | null;
  /** The rule is read again after a change. */
  readonly settling: boolean;
  readonly mayEdit: boolean;
  readonly way: WayToTable;
  readonly actions: RuleActions;
  readonly onShow: () => void;
  readonly onBranch?: (() => void) | undefined;
  readonly onShowRow: (row: DecidingRow) => void;
}) {
  const nodes = bundle?.nodes ?? NO_NODES;
  const order = useStandardOrder(bundle, standard.data);
  const steps = useMemo(
    () => stepLines(bundle?.steps ?? [], bundle?.missingSteps ?? [], order),
    [bundle, order],
  );
  const newSteps = useMemo(() => stepsApart(nodes, runningSteps ?? nodes), [nodes, runningSteps]);
  const use = useMemo(
    () =>
      rule
        ? ruleUse(rule, words)
        : {
            asks: [],
            couldAsk: [...words.readByPath.values()],
            answers: [],
            couldAnswer: words.answers,
          },
    [rule, words],
  );
  const rows = useMemo(() => {
    if (!last || last.answer?.error || last.answer?.onlyTable) return null;
    const decided = decidingRows(last, last.trace);
    // The rows of a rule that was tried as it is saved are not all in the editor.
    return decided.length === 0 && matchedRows(last.trace).size > 0 ? null : decided;
  }, [last]);
  const changeable = mayEdit && order !== undefined;
  const decider = (
    <LogicDecider
      rule={rule}
      standing={standing}
      mine={mine}
      unpublished={unpublished}
      inStep={steps.length > 0}
      rows={rows}
      way={way}
      onShow={onShow}
      onBranch={onBranch}
      onShowRow={onShowRow}
    />
  );
  return (
    <ErpSection
      id="rule-how"
      title="How this rule works"
      description="From the question to what happens with the answer."
      defaultCollapsed={bundle === null}
      landmark
      padded
    >
      <ol aria-label="How this rule works" className="m-0 list-none p-0">
        <Part place={1} title="When it is asked">
          <Say>{whenWords(when, standing)}</Say>
        </Part>
        <Part place={2} title="What it looks at">
          <WhatItAsks rule={rule} use={use} words={words} />
        </Part>
        <Part place={3} title="What decides">
          {steps.length === 0 ? (
            decider
          ) : (
            <>
              <Say>
                The ERP works through these steps, from the top.
                {nodes.some((node) => node.type === TABLE_STEP) && ' One of them asks the table.'}
                {changeable &&
                  steps.some((step) => step.optional) &&
                  ' A step with a switch can be left out.'}
              </Say>
              {mayEdit && order === undefined && standard.error && (
                <PartFailed
                  quiet
                  what="the standard steps, so the steps cannot be changed now"
                  error={standard.error}
                  onRetry={standard.reload}
                />
              )}
              <LogicRuleSteps
                steps={steps}
                changeable={changeable}
                standard={bundle?.standardSteps ?? true}
                unpublished={newSteps}
                runs={last?.answer?.steps ?? []}
                settling={settling}
                actions={actions}
                words={words}
                ruleWords={ruleWords}
              >
                {decider}
              </LogicRuleSteps>
            </>
          )}
        </Part>
        <Part place={4} title="What happens with each answer">
          <WhatHappens
            rule={rule}
            use={use}
            kind={kind}
            severalSteps={steps.length > 0}
            words={words}
          />
          <LastAnswer last={last} words={words} ruleWords={ruleWords} />
        </Part>
      </ol>
    </ErpSection>
  );
}
