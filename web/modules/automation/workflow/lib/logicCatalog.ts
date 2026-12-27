import {
  readRuleSwitch,
  ruleSourceOf,
  type RuleSource,
  type StandingRule,
} from '@erp/components/automationStanding';
import { isChosenInput, schemaRuleFields, type RuleField } from './ruleFields';
import { objects, record, strings, text } from './value';

/**
 * The business-rule catalog (`GET /logic/catalog`: every rule a company can
 * run, the rules it made itself among them, with whose version is live) and
 * the starter templates for them (`GET /logic/templates`: platform defaults,
 * variants, workspace defaults and the company's saved templates).
 */

/** When a rule is asked. The key of a rule tells whether the company made it, not this. */
export interface RuleHook {
  /** The moment in words: "When a sales order is created". */
  readonly when: string;
  /** The record and the moment, or the action, a rule of the company's own stands before. */
  readonly entity?: string | undefined;
  readonly moment?: string | undefined;
  readonly function?: string | undefined;
}

export interface LogicRule extends StandingRule {
  readonly title: string;
  readonly description: string;
  readonly module: string;
  readonly kind: string;
  readonly representation: string;
  readonly status: string;
  readonly hasUnpublishedChanges: boolean;
  readonly tags: readonly string[];
  readonly inputs: readonly string[];
  readonly outputs: readonly string[];
  /** The JSON type of each output the schema types (boolean, number, string…). */
  readonly outputTypes?: Readonly<Record<string, string>> | undefined;
  /** A request the rule accepts, built from its input schema, to start a scenario from. */
  readonly sample: Readonly<Record<string, unknown>>;
  readonly hook?: RuleHook | undefined;
  readonly inputFields?: readonly RuleField[] | undefined;
  readonly outputFields?: readonly RuleField[] | undefined;
}

export interface LogicTemplate {
  readonly id: string;
  readonly logicKey: string;
  readonly name: string;
  readonly description: string;
  readonly module: string;
  readonly source: string;
  readonly tags: readonly string[];
  readonly hasGraph: boolean;
  readonly hasTable: boolean;
  readonly installable: boolean;
}

/** A sample value for one property of a JSON schema, or undefined to leave it out. `typed`: any text will do. */
function sampleValue(property: Record<string, unknown>, typed: boolean): unknown {
  const options = Array.isArray(property['enum']) ? property['enum'] : [];
  if (options.length > 0) return options[0];
  if ('example' in property) return property['example'];
  const examples: unknown[] = Array.isArray(property['examples']) ? property['examples'] : [];
  if (examples.length > 0) return examples[0];
  if ('default' in property) return property['default'];
  switch (property['type']) {
    case 'number':
    case 'integer': {
      const min = typeof property['minimum'] === 'number' ? property['minimum'] : null;
      const above =
        typeof property['exclusiveMinimum'] === 'number' ? property['exclusiveMinimum'] + 1 : null;
      return above ?? (min !== null && min > 0 ? min : 100);
    }
    case 'boolean':
      return false;
    case 'string':
      return typed ? 'example' : undefined;
    default:
      return undefined;
  }
}

/**
 * What a rule is told in an ordinary case, by its JSON schema: every field with
 * a sensible value (numbers, switches and choices; free text only when
 * required). A record or a role is left for somebody to choose.
 */
export function sampleInput(schema: unknown): Record<string, unknown> {
  const body = record(schema);
  const required = new Set(strings(body['required']));
  const out: Record<string, unknown> = {};
  for (const [field, raw] of Object.entries(record(body['properties']))) {
    const value = sampleValue(record(raw), required.has(field) && !isChosenInput(field));
    if (value !== undefined) out[field] = value;
  }
  return out;
}

/** Top-level property names of a JSON schema (`{ properties: { … } }`). */
function schemaFields(schema: unknown): string[] {
  return Object.keys(record(record(schema)['properties']));
}

function schemaTypes(schema: unknown): Record<string, string> {
  return Object.fromEntries(
    Object.entries(record(record(schema)['properties']))
      .map(([field, prop]) => [field, text(record(prop)['type'])] as const)
      .filter(([, type]) => type !== ''),
  );
}

function hookOf(raw: unknown): RuleHook | undefined {
  const hook = record(raw);
  const when = text(hook['when']);
  if (when === '') return undefined;
  return {
    when,
    entity: text(hook['entity']) || undefined,
    moment: text(hook['moment']) || undefined,
    function: text(hook['function']) || undefined,
  };
}

/** When a rule is asked, whether it is only an example, and its switch: the same in the list and on its page. */
export const readRuleTerms = (
  raw: Readonly<Record<string, unknown>>,
): Pick<LogicRule, 'hook' | 'example' | 'switch'> => ({
  hook: hookOf(raw['hook']),
  example: raw['example'] === true,
  switch: readRuleSwitch(raw['switch']),
});

/** A process runs through its own steps and waits; it is not decided in one evaluation. */
export function isProcessRule(rule: Pick<LogicRule, 'kind' | 'representation'>): boolean {
  return rule.kind === 'process' || rule.representation === 'process';
}

export function readLogicCatalog(payload: unknown): LogicRule[] {
  return objects<Record<string, unknown>>(record(payload)['entries'])
    .map((e) => ({
      key: text(e['key']),
      title: text(e['title']) || text(e['key']),
      description: text(e['description']),
      module: text(e['module']) || 'logic',
      kind: text(e['kind']),
      representation: text(e['representation']),
      status: text(e['status']) || 'draft',
      source: ruleSourceOf(e['source']),
      published: e['published'] === true,
      hasUnpublishedChanges: e['hasUnpublishedChanges'] === true,
      tags: strings(e['tags']),
      inputs: schemaFields(e['inputSchema']),
      outputs: schemaFields(e['outputSchema']),
      outputTypes: schemaTypes(e['outputSchema']),
      sample: sampleInput(e['inputSchema']),
      ...readRuleTerms(e),
      inputFields: schemaRuleFields(e['inputSchema']),
      outputFields: schemaRuleFields(e['outputSchema']),
    }))
    .filter((r) => r.key);
}

export function readLogicTemplates(payload: unknown): LogicTemplate[] {
  return objects<Record<string, unknown>>(record(payload)['templates'])
    .map((t) => ({
      id: text(t['id']),
      logicKey: text(t['logicKey']),
      name: text(t['name']) || text(t['logicKey']),
      description: text(t['description']),
      module: text(t['module']) || 'logic',
      source: text(t['source']),
      tags: strings(t['tags']),
      hasGraph: t['hasGraph'] === true,
      hasTable: t['hasTable'] === true,
      installable: t['installable'] === true,
    }))
    .filter((t) => t.id && t.logicKey);
}

export const CUSTOM_RULE_PREFIX = 'custom.';

/** True when `rule` (or its key) is a company-defined standalone custom table. */
export function isCustomRule(ruleOrKey: string | Pick<LogicRule, 'key' | 'module'>): boolean {
  if (typeof ruleOrKey === 'string') return ruleOrKey.startsWith(CUSTOM_RULE_PREFIX);
  return ruleOrKey.module === 'custom' || ruleOrKey.key.startsWith(CUSTOM_RULE_PREFIX);
}

/** Whether a key is a rule on a record or an action, which the ERP asks itself. */
export function isHookRule(ruleOrKey: string | Pick<LogicRule, 'key'>): boolean {
  const key = typeof ruleOrKey === 'string' ? ruleOrKey : ruleOrKey.key;
  return key.startsWith('record.') || key.startsWith('action.');
}

export interface RuleGroup {
  /** The app, or what stands in for one. */
  readonly title: string;
  readonly rules: readonly LogicRule[];
}

export const OWN_TABLES_TITLE = 'Tables of your own';
/** What a rule that belongs to no app is listed under. */
const NO_APP: Readonly<Record<string, string>> = {
  custom: OWN_TABLES_TITLE,
  system: 'Every app',
};

/** The name a rule's app is listed under. */
export const ruleAppTitle =
  (moduleTitle: (module: string) => string) =>
  (module: string): string =>
    NO_APP[module] ?? moduleTitle(module);

/** Rules under the name of their app, all in the order of the alphabet; the company's own tables stand last. */
export function groupByApp(
  rules: readonly LogicRule[],
  moduleTitle: (module: string) => string,
): RuleGroup[] {
  const titleOf = ruleAppTitle(moduleTitle);
  const byApp = new Map<string, LogicRule[]>();
  for (const rule of rules) {
    const title = titleOf(rule.module);
    const list = byApp.get(title);
    if (list) list.push(rule);
    else byApp.set(title, [rule]);
  }
  return [...byApp]
    .sort(
      ([a], [b]) =>
        Number(a === OWN_TABLES_TITLE) - Number(b === OWN_TABLES_TITLE) || a.localeCompare(b),
    )
    .map(([title, list]) => ({
      title,
      rules: list.sort((a, b) => a.title.localeCompare(b.title)),
    }));
}

const SOURCE_LABEL: Readonly<Record<RuleSource, string>> = {
  company: 'Your version',
  tenant: 'The workspace’s version',
  platform: 'Standard version',
};

export function sourceLabel(source: RuleSource): string {
  return SOURCE_LABEL[source];
}
