import { isCustomRule, isHookRule, sampleInput, sourceOf, type RuleSource } from './logicCatalog';
import { parseDecisionTables, type DecisionTableRow } from './logicStudio';
import { schemaRuleFields, type RuleField } from './ruleFields';
import type { RuleStanding } from './ruleStanding';
import { objects, record, text } from './value';

/** One step of a rule that works in several, most of which the ERP does itself. */
export interface RuleStep {
  readonly id: string;
  readonly name: string;
  readonly type: string;
  /** The table a step reads: one the company stored, or a name for the inherited one. */
  readonly tableId: string;
}

/**
 * A rule as its editor gets it (`GET /logic/{key}`): the company's draft when
 * it has one, else the version it inherits, and how that relates to what runs.
 */
export interface RuleBundle {
  readonly key: string;
  readonly title: string;
  readonly description: string;
  /** Whose tables these are. */
  readonly source: RuleSource;
  readonly tables: readonly DecisionTableRow[];
  readonly steps: readonly RuleStep[];
  readonly inputs: readonly RuleField[];
  readonly outputs: readonly RuleField[];
  /** What the rule is told in an ordinary case. */
  readonly sample: Readonly<Record<string, unknown>>;
  /** The company's revision that decides; empty when none does. */
  readonly publishedRevisionId: string;
  /** The company's revision that waits for approval; empty when none does. */
  readonly pendingRevisionId: string;
  /** The tables here differ from the company's revision that decides. */
  readonly hasUnpublishedChanges: boolean;
}

const TABLE_STEP = 'decision-table';

export function readRuleSteps(graph: unknown): RuleStep[] {
  return objects<Record<string, unknown>>(record(graph)['nodes'])
    .map((node) => ({
      id: text(node['id']),
      name: text(node['name']) || text(node['id']),
      type: text(node['type']),
      tableId: text(record(node['metadata'])['tableId']),
    }))
    .filter((step) => step.id !== '');
}

export function parseRuleBundle(raw: unknown): RuleBundle {
  const body = record(raw);
  const key = text(body['key']);
  return {
    key,
    title: text(body['title']) || key,
    description: text(body['description']),
    source: sourceOf(text(body['source'])),
    tables: parseDecisionTables(body['tables']),
    steps: readRuleSteps(body['graph']),
    inputs: schemaRuleFields(body['inputSchema']),
    outputs: schemaRuleFields(body['outputSchema']),
    sample: sampleInput(body['inputSchema']),
    publishedRevisionId: text(body['publishedRevisionId']),
    pendingRevisionId: text(body['pendingRevisionId']),
    hasUnpublishedChanges: body['hasUnpublishedChanges'] === true,
  };
}

const INHERITED: ReadonlySet<string> = new Set(['', 'tenant-default', 'template-table']);
const isInherited = (tableId: string) => INHERITED.has(tableId) || tableId.startsWith('platform-');

type WithTables = Pick<RuleBundle, 'tables' | 'steps'>;

/** The tables the rule reads, each once, in the order of its steps. */
export function tablesInUse({ tables, steps }: WithTables): readonly DecisionTableRow[] {
  const readers = steps.filter((step) => step.type === TABLE_STEP);
  if (readers.length === 0) return tables.slice(0, 1);
  const read = readers.map((step) =>
    isInherited(step.tableId) ? tables[0] : tables.find((table) => table.id === step.tableId),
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
  bundle: Pick<RuleBundle, 'key' | 'source' | 'publishedRevisionId' | 'hasUnpublishedChanges'>,
): RuleStanding {
  const live = bundle.publishedRevisionId !== '';
  const source = live ? 'company' : bundle.source;
  return {
    key: bundle.key,
    source,
    published: source !== 'company' || live,
    hasUnpublishedChanges: bundle.hasUnpublishedChanges,
  };
}

/** The table and steps of a published revision's content (`{ graph, tables }`). */
export function revisionTables(content: unknown): readonly DecisionTableRow[] {
  const body = record(content);
  return tablesInUse({
    tables: parseDecisionTables(body['tables']),
    steps: readRuleSteps(body['graph']),
  });
}
