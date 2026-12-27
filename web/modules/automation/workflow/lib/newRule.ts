import type { ActionPlace, RecordPlace, RulePlaces } from '@erp/components/automationIndex';
import { ANY_VALUE, type DecisionCellCondition } from '../decision-table/conditions';
import { nextRuleId, type DecisionTableDoc } from '../decision-table/model';
import { DECISION_TABLE_STARTERS } from '../decision-table/starters';
import { ANSWER_ALLOWED, ANSWER_MESSAGE, type RuleField, type RuleVocabulary } from './ruleFields';
import { CUSTOM_RULE_PREFIX } from './logicCatalog';
import { record, text } from './value';

/** Starting a rule of the company's own: where it stands, and what is in it at first. */

export type RuleShape = 'table' | 'tree';

/** What was chosen before the editor opens. It travels with the link, not in the address. */
export interface NewRule {
  readonly name: string;
  readonly shape: RuleShape;
  /** A ready-made table to start from, by its id. */
  readonly starter?: string | undefined;
}

export const newRuleState = (rule: NewRule) => ({ newRule: rule });

export function readNewRule(state: unknown): NewRule | null {
  const raw = record(record(state)['newRule']);
  if (Object.keys(raw).length === 0) return null;
  const starter = text(raw['starter']);
  return {
    name: text(raw['name']),
    shape: raw['shape'] === 'tree' ? 'tree' : 'table',
    ...(starter ? { starter } : {}),
  };
}

const AMOUNTS = /(^|_)(total|amount|value|price|cost|quantity|qty|balance)(_|$)/;

/** The field most rules start with: how much it is about, else its state, else whatever has choices. */
export function firstField(words: RuleVocabulary): RuleField | undefined {
  const own = words.reads
    .filter((group) => group.name === '' || group.name === 'request')
    .flatMap((group) => group.fields);
  const numbers = own.filter((field) => field.kind === 'number');
  const named = (name: string) => own.find((field) => field.path === name);
  return (
    named('new_status') ??
    numbers.find((field) => AMOUNTS.test(field.path)) ??
    named('status') ??
    own.find((field) => field.options) ??
    numbers[0] ??
    own.find((field) => field.kind === 'text') ??
    own[0]
  );
}

const firstQuestion = (field: RuleField): DecisionCellCondition =>
  field.kind === 'number' && !field.options
    ? { op: '>', value: '' }
    : field.options
      ? { op: '==', value: '' }
      : ANY_VALUE;

/** A first row to fill in: when this is so, refuse it with this message. */
export function firstTable(words: RuleVocabulary): DecisionTableDoc {
  const field = firstField(words);
  const answers = words.hook
    ? { [ANSWER_ALLOWED]: 'false', [ANSWER_MESSAGE]: '' }
    : { [words.answers[0]?.path ?? 'result']: '' };
  const input = field?.path ?? 'category';
  return {
    hitPolicy: 'first',
    inputs: [input],
    outputs: Object.keys(answers),
    rules: [
      {
        id: nextRuleId(),
        when: { [input]: field ? firstQuestion(field) : { op: '==', value: '' } },
        then: answers,
      },
    ],
  };
}

export const startTable = (words: RuleVocabulary, starter: string | undefined): DecisionTableDoc =>
  DECISION_TABLE_STARTERS.find((table) => table.id === starter)?.doc ?? firstTable(words);

/** Something of the ERP a rule can stand before: a record type with its moments, or one action. */
export interface RuleSubject {
  readonly id: string;
  readonly title: string;
  readonly module: string;
  readonly moments: readonly { readonly key: string; readonly when: string }[];
}

const ofRecord = (place: RecordPlace): RuleSubject => ({
  id: `record:${place.type}`,
  title: place.title,
  module: place.module,
  moments: place.moments,
});

/** "Before: sell membership" as the name of a choice: "Sell membership". */
function ofAction(place: ActionPlace): RuleSubject {
  const said = place.when.replace(/^before:?\s+/i, '');
  return {
    id: place.key,
    title: said.charAt(0).toUpperCase() + said.slice(1),
    module: place.module,
    moments: [{ key: place.key, when: place.when }],
  };
}

export const ruleSubjects = (places: RulePlaces): readonly RuleSubject[] => [
  ...places.records.map(ofRecord),
  ...places.actions.map(ofAction),
];

/** What a rule key is about. The start of a key, `record.salesorder`, names the record alone. */
export const subjectOf = (
  subjects: readonly RuleSubject[],
  ruleKey: string,
): RuleSubject | undefined =>
  subjects.find(({ moments }) =>
    moments.some(({ key }) => key === ruleKey || key.startsWith(`${ruleKey}.`)),
  );

/** When a rule is asked, by the places of the ERP; empty for a key that is none of them. */
export const placeWhen = (places: RulePlaces | undefined, ruleKey: string): string =>
  places
    ? (subjectOf(ruleSubjects(places), ruleKey)?.moments.find((moment) => moment.key === ruleKey)
        ?.when ?? '')
    : '';

const TABLE_SLUG = /^[a-z0-9](?:[a-z0-9._-]{0,61}[a-z0-9])?$/;
const SLUG_LENGTH = 56;

export const isTableSlug = (slug: string): boolean => TABLE_SLUG.test(slug) && !slug.includes('..');

function tableSlug(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, '_')
    .replace(/\.{2,}/g, '.')
    .slice(0, SLUG_LENGTH)
    .replace(/^[^a-z0-9]+|[^a-z0-9]+$/g, '');
}

/** The end of the key of a table called `name` that no other table has: `shipping_tiers`, `shipping_tiers_2`. */
export function freeTableSlug(name: string, takenKeys: ReadonlySet<string>): string {
  const slug = tableSlug(name) || 'table';
  let free = slug;
  for (let number = 2; takenKeys.has(`${CUSTOM_RULE_PREFIX}${free}`); number += 1) {
    free = `${slug}_${number}`;
  }
  return free;
}
