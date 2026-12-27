import { useMemo, useState } from 'react';
import type { DecisionGraph } from '../decision-graph/graph';
import type { TraceStep } from '../decision-graph/trace';
import type { DecisionTableDoc } from '../decision-table/model';
import { requestValues, typedSample, type TypedValues } from '../decision-table/trialValues';
import type { OpenedDocument } from '../decision-table/useTableDraft';
import { evaluateDecisionDraft, evaluateRule } from '../lib/logicStudio';
import { readLabel, type RuleField, type RuleVocabulary } from '../lib/ruleFields';
import { parseRuleAnswer, tryRule, type RuleAnswer, type RuleTrial } from '../lib/ruleTrials';
import { record } from '../lib/value';
import { errorMessage } from '../lib/workflowApi';

/** The rule that is tried: as it stands in the editor, or as it runs. */
export interface TriedRule extends OpenedDocument {
  /** The document to send; throws while something in it cannot be written. */
  readonly content: () => unknown;
  /** It is on the server as it is here. */
  readonly saved: boolean;
  /** The steps around the table, as they were read. */
  readonly steps: string;
}

/** One try: the rule as it was then, and what it said. */
export interface RuleTry {
  readonly of: TriedRule;
  readonly doc: DecisionTableDoc;
  readonly graph: DecisionGraph | null;
  readonly trace: readonly TraceStep[];
  /** For a rule on a record or an action. */
  readonly trial: RuleTrial | null;
  /** For a rule the ERP or a workflow asks. */
  readonly answer: RuleAnswer | null;
  /** Every step of the rule was asked, as it is saved. */
  readonly whole: boolean;
}

/** Whether the rule is still what it was when it was tried. */
export const isCurrent = (last: RuleTry, rule: TriedRule | null): boolean =>
  rule !== null &&
  last.of.doc === rule.doc &&
  last.of.graph === rule.graph &&
  last.of.steps === rule.steps;

const REQUEST = 'request';

/** What a rule on a record or an action is asked about: `create`, `update`…, or `action`. */
export function momentOf(ruleKey: string): string {
  const [kind = '', , moment = ''] = ruleKey.split('.');
  return kind === 'action' ? 'action' : kind === 'record' ? moment : '';
}

/** The fields somebody can fill in to try the rule. */
export function tryFields(ruleKey: string, words: RuleVocabulary): readonly RuleField[] {
  switch (momentOf(ruleKey)) {
    case '':
      return words.reads.flatMap((group) =>
        group.name
          ? group.fields.map((field) => ({ ...field, label: readLabel(words, field.path) }))
          : group.fields,
      );
    case 'action': {
      const asked = words.reads.find((group) => group.name === REQUEST)?.fields ?? [];
      const subject = asked.filter((field) => field.record && field.record === words.about);
      // The record it is about is chosen by name, and the server puts its id in.
      return subject.length === 1 ? asked.filter((field) => field !== subject[0]) : asked;
    }
    case 'create':
    case 'update':
    case 'status':
      return words.reads.find((group) => group.name === '' && group.record)?.fields ?? [];
    default:
      return [];
  }
}

const NO_TABLE: DecisionTableDoc = { hitPolicy: 'first', inputs: [], outputs: [], rules: [] };
const NOTHING: Readonly<Record<string, unknown>> = {};
const NO_FIELDS: readonly RuleField[] = [];
const NO_NAMES: readonly string[] = [];

/** What was typed to try a rule and what it said, kept while the person looks at another tab. */
export function useRuleTry({
  ruleKey,
  words,
  ruleWords,
  sample = NOTHING,
  required = NO_NAMES,
  severalSteps,
  saved,
  mayEdit,
}: {
  readonly ruleKey: string;
  /** The words of the rule's table. */
  readonly words: RuleVocabulary | undefined;
  /** The words of the rule as a whole. */
  readonly ruleWords: RuleVocabulary | undefined;
  /** What the rule is told in an ordinary case, to start from. */
  readonly sample?: Readonly<Record<string, unknown>> | undefined;
  /** What the rule as a whole cannot be asked without. */
  readonly required?: readonly string[] | undefined;
  /** The rule has steps around its table, which can be tried together. */
  readonly severalSteps: boolean;
  /** The rule is on the server as it is here. */
  readonly saved: boolean;
  /** Whoever may only look tries the rule as it is saved. */
  readonly mayEdit: boolean;
}) {
  const [recordId, setRecordId] = useState('');
  const [typed, setTyped] = useState<TypedValues>({});
  const [added, setAdded] = useState<readonly string[]>([]);
  const [extra, setExtra] = useState(NOTHING);
  const [chosen, setWhole] = useState<boolean | null>(null);
  const [last, setLast] = useState<RuleTry | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const moment = momentOf(ruleKey);
  const whole = severalSteps && (chosen ?? saved);
  const asSaved = whole || !mayEdit;
  const asked = whole ? ruleWords : words;
  const fields = useMemo(() => (asked ? tryFields(ruleKey, asked) : NO_FIELDS), [ruleKey, asked]);
  const start = useMemo(() => typedSample(fields, sample), [fields, sample]);
  const values = useMemo(() => ({ ...start, ...typed }), [start, typed]);
  const needed = moment === '' ? required : NO_NAMES;

  const ask = async (rule: TriedRule): Promise<RuleTry> => {
    const told = requestValues(fields, values);
    const { doc, graph } = rule;
    if (moment) {
      const trial = await tryRule(ruleKey, {
        ...(recordId ? { recordId } : {}),
        ...(moment === 'action' ? { request: record(told[REQUEST]) } : { changes: told }),
        ...(mayEdit ? { content: rule.content() } : {}),
      });
      return { of: rule, doc, graph, trace: trial.trace, trial, answer: null, whole: false };
    }
    const facts = { ...extra, ...told };
    const answer = parseRuleAnswer(
      asSaved
        ? await evaluateRule(ruleKey, 'simulate', facts)
        : await evaluateDecisionDraft(ruleKey, rule.content(), facts),
    );
    // The rows of a rule tried as it is saved are not the ones in the editor.
    const shown = asSaved && !rule.saved ? { doc: NO_TABLE, graph: null } : { doc, graph };
    return { of: rule, ...shown, trace: answer.trace, trial: null, answer, whole };
  };

  const run = async (rule: TriedRule): Promise<void> => {
    setBusy(true);
    setError('');
    try {
      setLast(await ask(rule));
    } catch (err) {
      setLast(null);
      setError(errorMessage(err, 'The rule could not be tried.'));
    } finally {
      setBusy(false);
    }
  };

  /** Fills the form from an object; what no field stands for is told as it is. */
  const tell = (told: Readonly<Record<string, unknown>>) => {
    const known = new Set(fields.map((field) => field.path.split('.')[0]));
    const texts = typedSample(fields, told);
    setTyped(Object.fromEntries(fields.map(({ path }) => [path, texts[path] ?? ''])));
    setAdded(Object.keys(texts));
    setExtra(Object.fromEntries(Object.entries(told).filter(([name]) => !known.has(name))));
  };

  return {
    moment,
    recordId,
    setRecordId,
    fields,
    values,
    type: (path: string, text: string) => setTyped((now) => ({ ...now, [path]: text })),
    /** The fields that stand on the form of themselves: an ordinary case has them, or the rule needs them. */
    usual: moment === '' ? [...Object.keys(start), ...needed] : NO_NAMES,
    /** The fields somebody chose to fill in beside those and the ones the rule reads. */
    added,
    add: (path: string) => setAdded((now) => [...now, path]),
    /** What still has to be filled in before the server takes the question. */
    missing: asSaved ? needed.filter((path) => (values[path] ?? '').trim() === '') : NO_NAMES,
    extra,
    tell,
    whole,
    setWhole,
    last,
    error,
    busy,
    run,
  };
}

export type RuleTrying = ReturnType<typeof useRuleTry>;
