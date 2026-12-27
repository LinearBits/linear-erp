import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { LOGIC_KEY } from './logicStudio';
import { parseRuleBundle, type RuleBundle } from './ruleBundle';
import { parseRuleGuide, type RuleVocabulary } from './ruleFields';
import { record, text } from './value';
import { tenantPath } from './workflowApi';

/** One rule of the company as its editor reads it, and the switch that turns the company's version off. */

export const RULE_PLACES_KEY = `${LOGIC_KEY}places`;
export const ruleGuideKey = (ruleKey: string) => `${LOGIC_KEY}guide:${ruleKey}`;
export const ruleBundleKey = (ruleKey: string) => `${LOGIC_KEY}bundle:${ruleKey}`;
export const standardRuleKey = (ruleKey: string) => `${LOGIC_KEY}standard:${ruleKey}`;
export const tableRuleKey = (tableId: string) => `${LOGIC_KEY}table:${tableId}`;

const rulePath = (ruleKey: string, tail = '') =>
  tenantPath(`/logic/${encodeURIComponent(ruleKey)}${tail}`);

const readRule = async (path: string, signal?: AbortSignal): Promise<RuleBundle> =>
  parseRuleBundle(unwrapData<unknown>(await erpRequest(path, { signal })));

/** The rule, or null for a rule of the company's own that nobody made yet. */
export async function fetchRuleBundle(
  ruleKey: string,
  signal?: AbortSignal,
): Promise<RuleBundle | null> {
  try {
    return await readRule(rulePath(ruleKey), signal);
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 404) return null;
    throw err;
  }
}

/** The version of a built-in rule that comes with the ERP. */
export const fetchStandardRule = (ruleKey: string, signal?: AbortSignal): Promise<RuleBundle> =>
  readRule(rulePath(ruleKey, '/platform-default'), signal);

/** What a rule on a record or an action can read and answer. */
export async function fetchRuleGuide(
  ruleKey: string,
  signal?: AbortSignal,
): Promise<RuleVocabulary> {
  return parseRuleGuide(
    unwrapData<unknown>(await erpRequest(rulePath(ruleKey, '/guide'), { signal })),
  );
}

/** The key of the rule a stored decision table belongs to. */
export async function fetchTableRule(tableId: string, signal?: AbortSignal): Promise<string> {
  const table = unwrapData<unknown>(
    await erpRequest(tenantPath(`/decision-tables/${encodeURIComponent(tableId)}`), { signal }),
  );
  return text(record(table)['logicKey']);
}

/** Takes the company's version out of use. Its draft stays, to publish again. */
export async function unpublishRule(ruleKey: string): Promise<void> {
  await erpRequest(rulePath(ruleKey, '/unpublish'), { method: 'POST', body: {} });
}

/** Deletes all the company wrote for a rule: one it made itself is gone, another decides as it came. */
export async function deleteRuleDraft(ruleKey: string): Promise<void> {
  await erpRequest(rulePath(ruleKey, '/reset'), { method: 'POST', body: {} });
}
