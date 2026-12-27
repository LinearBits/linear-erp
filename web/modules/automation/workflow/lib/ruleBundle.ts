import { ruleSourceOf, type StandingRule } from '@erp/components/automationStanding';
import {
  isCustomRule,
  isHookRule,
  readRuleTerms,
  sampleInput,
  type RuleHook,
} from './logicCatalog';
import { parseDecisionTables, type DecisionTableRow } from './logicStudio';
import { schemaRuleFields, type RuleField } from './ruleFields';
import type { RuleStanding } from './ruleStanding';
import {
  readRuleNodes,
  readRuleSteps,
  TABLE_STEP,
  type RuleNode,
  type RuleStep,
} from './ruleSteps';
import { record, strings, text } from './value';

/**
 * A rule as its editor gets it (`GET /logic/{key}`): the company's draft when
 * it has one, else the version it inherits, and how that relates to what runs.
 */
export interface RuleBundle extends Pick<StandingRule, 'key' | 'source' | 'example' | 'switch'> {
  readonly title: string;
  readonly description: string;
  readonly hook?: RuleHook | undefined;
  readonly tables: readonly DecisionTableRow[];
  /** The steps as they are stored, for a save to send back with `graphVersion`. */
  readonly graph: unknown;
  readonly graphVersion: string;
  readonly nodes: readonly RuleNode[];
  /** The steps around the table in the order they run; none for a rule that only asks its table. */
  readonly steps: readonly RuleStep[];
  /** Steps of the ERP's version that this one leaves out. */
  readonly missingSteps: readonly RuleStep[];
  /** The steps are the ones the ERP comes with. */
  readonly standardSteps: boolean;
  readonly inputs: readonly RuleField[];
  readonly outputs: readonly RuleField[];
  /** What the table reads and answers, where steps before or after it work something out. */
  readonly tableInputs: readonly RuleField[];
  readonly tableOutputs: readonly RuleField[];
  /** The inputs the rule cannot be asked without. */
  readonly required: readonly string[];
  /** What the rule is told in an ordinary case. */
  readonly sample: Readonly<Record<string, unknown>>;
  /** The company's revision that decides; empty when none does. */
  readonly publishedRevisionId: string;
  /** The company's revision that waits for approval; empty when none does. */
  readonly pendingRevisionId: string;
  /** What is here differs from the company's revision that decides. */
  readonly hasUnpublishedChanges: boolean;
}

export function parseRuleBundle(raw: unknown): RuleBundle {
  const body = record(raw);
  const key = text(body['key']);
  return {
    key,
    title: text(body['title']) || key,
    description: text(body['description']),
    ...readRuleTerms(body),
    source: ruleSourceOf(body['source']),
    tables: parseDecisionTables(body['tables']),
    graph: body['graph'],
    graphVersion: text(body['graphVersion']),
    nodes: readRuleNodes(body['graph']),
    steps: readRuleSteps(body['steps']),
    missingSteps: readRuleSteps(body['missingSteps']),
    standardSteps: body['standardSteps'] !== false,
    inputs: schemaRuleFields(body['inputSchema']),
    outputs: schemaRuleFields(body['outputSchema']),
    tableInputs: schemaRuleFields(body['tableInputSchema'] ?? body['inputSchema']),
    tableOutputs: schemaRuleFields(body['tableOutputSchema'] ?? body['outputSchema']),
    required: strings(record(body['inputSchema'])['required']),
    sample: sampleInput(body['inputSchema']),
    publishedRevisionId: text(body['publishedRevisionId']),
    pendingRevisionId: text(body['pendingRevisionId']),
    hasUnpublishedChanges: body['hasUnpublishedChanges'] === true,
  };
}

const NO_STEPS: readonly RuleStep[] = [];

/** What is known of the steps a rule has or could have. */
export const knownSteps = (
  bundle: Pick<RuleBundle, 'steps' | 'missingSteps'> | null | undefined,
): readonly RuleStep[] => (bundle ? [...bundle.steps, ...bundle.missingSteps] : NO_STEPS);

const INHERITED: ReadonlySet<string> = new Set(['', 'tenant-default', 'template-table']);
const isInherited = (tableId: string) => INHERITED.has(tableId) || tableId.startsWith('platform-');

type WithTables = Pick<RuleBundle, 'tables' | 'nodes'>;

/** The tables the rule reads, each once, in the order of its steps. */
export function tablesInUse({ tables, nodes }: WithTables): readonly DecisionTableRow[] {
  const readers = nodes.filter((node) => node.type === TABLE_STEP);
  if (readers.length === 0) return tables.slice(0, 1);
  const read = readers.map((node) =>
    isInherited(node.tableId) ? tables[0] : tables.find((table) => table.id === node.tableId),
  );
  return [...new Set(read.filter((table): table is DecisionTableRow => table !== undefined))];
}

/** The company's own tables that no step of the rule reads. */
export function tablesNotInUse(
  bundle: WithTables & Pick<RuleBundle, 'source'>,
): readonly DecisionTableRow[] {
  if (bundle.source !== 'company') return [];
  const used = tablesInUse(bundle);
  return bundle.tables.filter((table) => !used.includes(table));
}

/**
 * Where the version that decides today is found: `here`, in the bundle's own
 * tables; in the company's published `revision`; or in the `standard` version
 * a draft of a built-in rule was made from. `nothing` decides for a rule of the
 * company's own that was never published.
 */
export type RunsFrom = 'here' | 'revision' | 'standard' | 'nothing';

export function runsFrom(
  bundle: Pick<RuleBundle, 'key' | 'source' | 'publishedRevisionId' | 'hasUnpublishedChanges'>,
): RunsFrom {
  if (bundle.publishedRevisionId) return bundle.hasUnpublishedChanges ? 'revision' : 'here';
  if (bundle.source !== 'company') return 'here';
  return isHookRule(bundle.key) || isCustomRule(bundle.key) ? 'nothing' : 'standard';
}

/** Whose version runs, as the catalog would list the rule. */
export function standingOf(
  bundle: Pick<
    RuleBundle,
    'key' | 'source' | 'publishedRevisionId' | 'hasUnpublishedChanges' | 'example' | 'switch'
  >,
): RuleStanding {
  const live = bundle.publishedRevisionId !== '';
  const source = live ? 'company' : bundle.source;
  return {
    key: bundle.key,
    source,
    published: source !== 'company' || live,
    hasUnpublishedChanges: bundle.hasUnpublishedChanges,
    example: bundle.example,
    switch: bundle.switch,
  };
}

/** What a version of a rule stores: the tables it reads, and its steps. */
export interface RuleVersion {
  readonly tables: readonly DecisionTableRow[];
  readonly nodes: readonly RuleNode[];
}

/** A revision's content (`{ graph, tables }`). */
export function revisionVersion(content: unknown): RuleVersion {
  const body = record(content);
  const nodes = readRuleNodes(body['graph']);
  return { tables: tablesInUse({ tables: parseDecisionTables(body['tables']), nodes }), nodes };
}
