import { objects, record, strings, text } from './value';

/**
 * The business-rule catalog (`GET /logic/catalog`: every rule a company can
 * run, with whose version is live) and the starter templates for them
 * (`GET /logic/templates`: platform defaults, variants, workspace defaults
 * and the company's saved templates). Read-only here: installing a template
 * rewrites the company's rule tables at once, so it stays in linear-erp's
 * logic editor.
 */

export type RuleSource = 'company' | 'tenant' | 'platform';

export interface LogicRule {
  readonly key: string;
  readonly title: string;
  readonly description: string;
  readonly module: string;
  readonly kind: string;
  readonly representation: string;
  readonly status: string;
  readonly source: RuleSource;
  readonly published: boolean;
  readonly hasUnpublishedChanges: boolean;
  readonly tags: readonly string[];
  readonly inputs: readonly string[];
  readonly outputs: readonly string[];
  /** The JSON type of each output the schema types (boolean, number, string…). */
  readonly outputTypes?: Readonly<Record<string, string>> | undefined;
  /** A request the rule accepts, built from its input schema, to start a scenario from. */
  readonly sample: Readonly<Record<string, unknown>>;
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

/** `company_override`, `tenant_override` or `platform_default` (workflow bundle constants). */
function sourceOf(value: string): RuleSource {
  if (value.startsWith('company')) return 'company';
  if (value.startsWith('tenant')) return 'tenant';
  return 'platform';
}

/** A sample value for one property of a JSON schema, or undefined to leave it out. */
function sampleValue(property: Record<string, unknown>, required: boolean): unknown {
  const options = Array.isArray(property['enum']) ? property['enum'] : [];
  if (options.length > 0) return options[0];
  if ('example' in property) return property['example'];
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
      return required ? 'example' : undefined;
    default:
      return undefined;
  }
}

/**
 * A request matching a JSON schema closely enough to start a scenario from:
 * every required field, and the optional ones with a sensible value (numbers,
 * switches and choices; free text only when required).
 */
export function sampleInput(schema: unknown): Record<string, unknown> {
  const body = record(schema);
  const required = new Set(strings(body['required']));
  const out: Record<string, unknown> = {};
  for (const [field, raw] of Object.entries(record(body['properties']))) {
    const value = sampleValue(record(raw), required.has(field));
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
      source: sourceOf(text(e['source'])),
      published: e['published'] === true,
      hasUnpublishedChanges: e['hasUnpublishedChanges'] === true,
      tags: strings(e['tags']),
      inputs: schemaFields(e['inputSchema']),
      outputs: schemaFields(e['outputSchema']),
      outputTypes: schemaTypes(e['outputSchema']),
      sample: sampleInput(e['inputSchema']),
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

export type SourceFilter = RuleSource | '';

/** Rules matching a source and a search across key, title, description and module. */
export function filterRules(
  rules: readonly LogicRule[],
  source: SourceFilter,
  query: string,
): LogicRule[] {
  const q = query.trim().toLowerCase();
  return rules.filter(
    (r) =>
      (!source || r.source === source) &&
      (!q || `${r.key} ${r.title} ${r.description} ${r.module}`.toLowerCase().includes(q)),
  );
}

export interface ModuleGroup {
  readonly module: string;
  readonly rules: readonly LogicRule[];
}

export const CUSTOM_RULE_PREFIX = 'custom.';

/** True when `rule` (or its key) is a company-defined standalone custom table. */
export function isCustomRule(ruleOrKey: string | Pick<LogicRule, 'key' | 'module'>): boolean {
  if (typeof ruleOrKey === 'string') return ruleOrKey.startsWith(CUSTOM_RULE_PREFIX);
  return ruleOrKey.module === 'custom' || ruleOrKey.key.startsWith(CUSTOM_RULE_PREFIX);
}

/** Rules grouped by module, custom tables first, then modules and rules in title order. */
export function groupByModule(rules: readonly LogicRule[]): ModuleGroup[] {
  const byModule = new Map<string, LogicRule[]>();
  for (const rule of rules) {
    const list = byModule.get(rule.module) ?? [];
    list.push(rule);
    byModule.set(rule.module, list);
  }
  return [...byModule.entries()]
    .sort(([a], [b]) => {
      if (a === 'custom' && b !== 'custom') return -1;
      if (b === 'custom' && a !== 'custom') return 1;
      return a.localeCompare(b);
    })
    .map(([module, list]) => ({
      module,
      rules: [...list].sort((a, b) => a.title.localeCompare(b.title)),
    }));
}

/** Rules in title order, for the ungrouped catalog. */
export function sortByTitle(rules: readonly LogicRule[]): LogicRule[] {
  return [...rules].sort((a, b) => a.title.localeCompare(b.title));
}

export interface CatalogStats {
  readonly total: number;
  readonly company: number;
  readonly tenant: number;
  readonly platform: number;
  readonly unpublished: number;
}

export function catalogStats(rules: readonly LogicRule[]): CatalogStats {
  return {
    total: rules.length,
    company: rules.filter((r) => r.source === 'company').length,
    tenant: rules.filter((r) => r.source === 'tenant').length,
    platform: rules.filter((r) => r.source === 'platform').length,
    unpublished: rules.filter((r) => r.hasUnpublishedChanges || !r.published).length,
  };
}

/** Starter templates per rule key. */
export function templatesByKey(templates: readonly LogicTemplate[]): Map<string, LogicTemplate[]> {
  const out = new Map<string, LogicTemplate[]>();
  for (const t of templates) {
    const list = out.get(t.logicKey) ?? [];
    list.push(t);
    out.set(t.logicKey, list);
  }
  return out;
}

const SOURCE_LABEL: Readonly<Record<RuleSource, string>> = {
  company: 'This company’s version',
  tenant: 'Workspace default',
  platform: 'LinearBits default',
};

export function sourceLabel(source: RuleSource): string {
  return SOURCE_LABEL[source];
}
