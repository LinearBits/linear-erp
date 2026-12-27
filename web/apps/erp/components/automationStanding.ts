/** Whose version of a business rule decides today, and whether the ERP asks it at all. */

export type RuleSource = 'company' | 'tenant' | 'platform';

/** The company's switch for whether a rule is asked at all. */
export interface RuleSwitch {
  /** The setting that keeps it. */
  readonly flag: string;
  readonly on: boolean;
  /** Somebody of the company set it. */
  readonly set: boolean;
}

/** What of a rule says whose version runs. */
export interface StandingRule {
  readonly key: string;
  /** Whose the version is that the company sees: its own, the workspace's, or the one built in. */
  readonly source: RuleSource;
  readonly published: boolean;
  /** The standard version only shows how the rule is written: it decides nothing. */
  readonly example?: boolean | undefined;
  readonly switch?: RuleSwitch | undefined;
}

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

/** `company_override`, `tenant_override` or `platform_default` (workflow bundle constants). */
export function ruleSourceOf(value: unknown): RuleSource {
  const source = text(value);
  if (source.startsWith('company')) return 'company';
  return source.startsWith('tenant') ? 'tenant' : 'platform';
}

export function readRuleSwitch(raw: unknown): RuleSwitch | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const { flag, on, set } = raw as Record<string, unknown>;
  return text(flag) === '' ? undefined : { flag: text(flag), on: on === true, set: set === true };
}

/** A rule the company made itself: on a record, an action, or a table of its own. Nothing stands in for it while it is off. */
export const isOwnRule = (rule: Pick<StandingRule, 'key'>): boolean =>
  /^(record|action|custom)\./.test(rule.key);

/** Whose version of a rule decides today. */
export type RuleRuns = 'own' | 'workspace' | 'erp' | 'nothing';

export function ruleRuns(rule: Pick<StandingRule, 'key' | 'source' | 'published'>): RuleRuns {
  if (rule.source === 'company') {
    if (rule.published) return 'own';
    return isOwnRule(rule) ? 'nothing' : 'erp';
  }
  if (!rule.published) return 'nothing';
  return rule.source === 'tenant' ? 'workspace' : 'erp';
}

/** Whether nobody wrote the rule yet and what it comes with is an example, so nothing of it decides. */
export const isOnlyExample = (rule: StandingRule): boolean =>
  rule.example === true && ruleRuns(rule) === 'erp';

/**
 * Whether the ERP asks the rule. A switch that is off because nobody set it
 * keeps out only the standard version: one of the company's own, or of its
 * workspace, is asked once it is published.
 */
export function isAsked(rule: StandingRule): boolean {
  if (!rule.switch || rule.switch.on) return true;
  const runs = ruleRuns(rule);
  return !rule.switch.set && (runs === 'own' || runs === 'workspace');
}

/** Whether the company switched the rule off, so that publishing alone does not make it decide. */
export const isSwitchedOff = (rule: Pick<StandingRule, 'switch'>): boolean =>
  rule.switch?.set === true && !rule.switch.on;
