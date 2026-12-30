import {
  isAsked,
  isOnlyExample,
  isOwnRule,
  isSwitchedOff,
  ruleRuns,
  type RuleRuns,
  type StandingRule,
} from '@erp/components/automationStanding';
import { isCustomRule, type LogicRule } from './logicCatalog';
import { matchTerms } from '@erp/kit/termSearch';

export { isAsked, isOnlyExample, isOwnRule, isSwitchedOff, ruleRuns };

/** When a rule is asked and what runs for it today, as a shop owner would say it. */

/** The moment a rule decides at; empty when the server does not say. */
export const ruleWhen = (rule: Pick<LogicRule, 'key' | 'hook'>): string =>
  rule.hook?.when ?? (isCustomRule(rule.key) ? 'When a workflow asks it' : '');

/** What of a rule says whose version runs, and whether something of it waits. */
export type RuleStanding = StandingRule & Pick<LogicRule, 'hasUnpublishedChanges'>;

/** Whether the company has work on the rule that does not decide anything yet. */
export function hasUnpublishedWork(
  rule: Pick<LogicRule, 'source' | 'published' | 'hasUnpublishedChanges'>,
): boolean {
  return rule.source === 'company' && (rule.hasUnpublishedChanges || !rule.published);
}

/** What runs, in one sentence. */
export function ruleRunsSentence(rule: StandingRule): string {
  if (isSwitchedOff(rule)) return 'This rule is switched off. The ERP decides without it.';
  if (!isAsked(rule) && !isOnlyExample(rule)) {
    return 'The ERP does not ask the standard version. It asks yours once you publish one.';
  }
  switch (ruleRuns(rule)) {
    case 'own':
      return isOwnRule(rule)
        ? 'This rule is on.'
        : 'Your version runs instead of the standard one.';
    case 'workspace':
      return 'The version your workspace set for all its companies runs.';
    case 'erp':
      if (isOnlyExample(rule)) {
        return rule.source === 'company'
          ? 'Nothing here decides yet. Yours is a draft until you publish it.'
          : 'Nothing here decides yet. The standard version is an example to start from.';
      }
      return rule.source === 'company'
        ? 'The standard version runs. Yours is a draft until you publish it.'
        : 'The standard version runs, the one that comes with the ERP.';
    case 'nothing':
      return isOwnRule(rule)
        ? 'This rule is off. It decides nothing until you publish it.'
        : 'Nothing runs for this rule.';
  }
}

export interface StandingChip {
  readonly label: string;
  readonly tone: 'good' | 'warn' | 'default';
}

const RUNS_CHIP: Readonly<Record<RuleRuns, StandingChip>> = {
  own: { label: 'Your version', tone: 'good' },
  workspace: { label: 'The workspace’s version', tone: 'default' },
  erp: { label: 'Standard version', tone: 'default' },
  nothing: { label: 'Off', tone: 'default' },
};

function firstChip(rule: RuleStanding, runs: RuleRuns): StandingChip {
  if (isSwitchedOff(rule)) return { label: 'Switched off', tone: 'warn' };
  if (isOnlyExample(rule)) return { label: 'Only an example', tone: 'default' };
  if (!isAsked(rule)) return { label: 'Not asked', tone: 'default' };
  return runs === 'own' && isOwnRule(rule) ? { label: 'On', tone: 'good' } : RUNS_CHIP[runs];
}

/** How a rule stands, at a glance: whether it decides, whose version does, and what waits. */
export function standingChips(
  rule: RuleStanding,
  { waiting = false }: { readonly waiting?: boolean } = {},
): StandingChip[] {
  const runs = ruleRuns(rule);
  const first = firstChip(rule, runs);
  if (waiting) return [first, { label: 'Waits for approval', tone: 'warn' }];
  return runs !== 'nothing' && hasUnpublishedWork(rule)
    ? [first, { label: 'Changes not published', tone: 'warn' }]
    : [first];
}

export type RuleShow = '' | 'own' | 'erp' | 'draft';

const SHOWS: Readonly<Record<RuleShow, (rule: LogicRule) => boolean>> = {
  '': () => true,
  own: (rule) => rule.source === 'company',
  erp: (rule) => rule.source !== 'company',
  draft: hasUnpublishedWork,
};

export const countRules = (rules: readonly LogicRule[], show: RuleShow): number =>
  rules.filter(SHOWS[show]).length;

/** The rules `show` lists that hold every word of the search, in what is on the screen or in their key. */
export function filterRules(
  rules: readonly LogicRule[],
  show: RuleShow,
  query: string,
  appTitle: (module: string) => string = (module) => module,
): LogicRule[] {
  const matches = matchTerms(query);
  return rules.filter((rule) => {
    if (!SHOWS[show](rule)) return false;
    return matches(
      rule.title,
      ruleWhen(rule),
      rule.description,
      appTitle(rule.module),
      rule.key,
      ...rule.tags,
      ...rule.inputs,
      ...rule.outputs,
    );
  });
}
