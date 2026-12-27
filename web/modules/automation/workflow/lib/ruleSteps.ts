import type { RuleChange } from '../decision-table/ruleChanges';
import { objects, record, text } from './value';

/**
 * The few rules that work in several steps (`GET /logic/{key}`): what each step
 * does, whether the company may leave it out, and what happens then. The ERP
 * does most of them itself; one asks the rule's table.
 */

export const TABLE_STEP = 'decision-table';

export interface RuleStep {
  readonly id: string;
  readonly type: string;
  readonly title: string;
  readonly what: string;
  readonly optional: boolean;
  /** What happens without it; empty for a step the rule needs. */
  readonly without: string;
  /** The table the step asks. */
  readonly tableId: string;
}

/**
 * A step in its place: one the rule `needs`, one of the ERP's that may be left
 * out (`optional`), one that was (`out`), or one the company `added`.
 */
export interface StepLine extends RuleStep {
  readonly place: 'needs' | 'optional' | 'out' | 'added';
}

/** A step as a version of the rule stores it. */
export interface RuleNode {
  readonly id: string;
  readonly name: string;
  readonly type: string;
  /** The table it reads: one the company stored, or a name for the inherited one. */
  readonly tableId: string;
  /** What else is set for it, to compare. */
  readonly settings: string;
}

type Raw = Record<string, unknown>;

export function readRuleSteps(raw: unknown): RuleStep[] {
  return objects<Raw>(raw)
    .map((step) => ({
      id: text(step['id']),
      type: text(step['type']),
      title: text(step['title']) || text(step['id']),
      what: text(step['what']),
      optional: step['optional'] === true,
      without: text(step['without']),
      tableId: text(step['table']),
    }))
    .filter((step) => step.id !== '' && step.type !== '');
}

/** Settings that only say which table a step asks. */
const TABLE_SETTINGS: ReadonlySet<string> = new Set(['tableId', 'tableKey', 'logicKey']);

function settingsOf(node: Raw): string {
  const settings = [
    ...Object.entries(record(node['metadata'])),
    ...objects<Raw>(node['inputs']).map((input) => [text(input['name']), input['value']] as const),
  ].filter(([name, value]) => !TABLE_SETTINGS.has(name) && value != null && value !== '');
  return JSON.stringify(settings.sort(([a], [b]) => a.localeCompare(b)));
}

export function readRuleNodes(graph: unknown): RuleNode[] {
  return objects<Raw>(record(graph)['nodes'])
    .map((node) => ({
      id: text(node['id']),
      name: text(node['name']) || text(node['id']),
      type: text(node['type']),
      tableId: text(record(node['metadata'])['tableId']),
      settings: settingsOf(node),
    }))
    .filter((node) => node.id !== '');
}

/**
 * The steps in the order they run, with the standard ones that were left out
 * where they would stand. `standard` holds the types of the standard steps in
 * their order; until it is known, what was left out stands before the last step.
 */
export function stepLines(
  steps: readonly RuleStep[],
  missing: readonly RuleStep[],
  standard: readonly string[] | undefined,
): readonly StepLine[] {
  const lines = steps.map((step, index): StepLine => {
    const second = steps.findIndex((other) => other.type === step.type) < index;
    const known = standard ? standard.includes(step.type) : step.without !== '';
    return {
      ...step,
      place: !step.optional ? 'needs' : known && !second ? 'optional' : 'added',
    };
  });
  for (const step of missing) {
    const earlier = new Set(standard?.slice(0, standard.indexOf(step.type) + 1));
    const at = earlier.size
      ? lines.reduce((after, line, index) => (earlier.has(line.type) ? index + 1 : after), 0)
      : Math.max(lines.length - 1, 0);
    lines.splice(at, 0, { ...step, place: 'out' });
  }
  return lines;
}

/** The steps as they are stored without one of them. The server joins the ways to and from it. */
export function withoutStep(graph: unknown, id: string): unknown {
  const stored = record(graph);
  return {
    ...stored,
    nodes: objects<Raw>(stored['nodes']).filter((node) => text(node['id']) !== id),
  };
}

/** A sentence of the server's, which it writes without a full stop. */
export const sentence = (words: string): string => {
  const said = words.trim();
  return said === '' || /[.!?…]$/.test(said) ? said : `${said}.`;
};

/** The types of the steps that one version of a rule has and the other has not, or not as often. */
export function stepsApart(
  one: readonly RuleNode[],
  other: readonly RuleNode[],
): ReadonlySet<string> {
  const count = (nodes: readonly RuleNode[], type: string) =>
    nodes.filter((node) => node.type === type).length;
  const types = new Set([...one, ...other].map((node) => node.type));
  return new Set([...types].filter((type) => count(one, type) !== count(other, type)));
}

const stepPlace = (title: string) => `The step “${title}”`;

/** What a later version of a rule does to its steps, beside the rows of its table. */
export function stepChanges(
  before: readonly RuleNode[],
  after: readonly RuleNode[],
  known: readonly RuleStep[],
): RuleChange[] {
  const words = new Map(known.map((step) => [step.type, step]));
  const change = (kind: RuleChange['kind'], node: RuleNode, said: Partial<RuleChange>) => ({
    kind,
    place: stepPlace(words.get(node.type)?.title ?? node.name),
    ...said,
  });
  const left = [...before];
  const partner = (node: RuleNode) => {
    const at = left.findIndex((other) => other.type === node.type);
    return at < 0 ? undefined : left.splice(at, 1)[0];
  };
  const kept = after.flatMap((node): RuleChange[] => {
    const was = partner(node);
    if (!was) {
      const what = words.get(node.type)?.what;
      return [change('added', node, what ? { after: sentence(what) } : {})];
    }
    return was.settings === node.settings
      ? []
      : [change('changed', node, { after: 'It has other settings.' })];
  });
  const gone = left.map((node) => {
    const without = words.get(node.type)?.without;
    return change('removed', node, without ? { after: sentence(without) } : {});
  });
  return [...kept, ...gone];
}
