import { currentSelection } from '@erp-platform/api/session';

/** Test cases somebody wrote for a rule, kept in this browser: the server has no place for them. */

const keyOf = (ruleKey: string): string => {
  const open = currentSelection();
  return `erp:rule-scenarios:${open?.tenantId ?? ''}:${open?.companyId ?? ''}:${ruleKey}`;
};

/** Empty when there are none, or the browser keeps nothing. */
export function keptScenarios(ruleKey: string): string {
  try {
    return window.localStorage.getItem(keyOf(ruleKey)) ?? '';
  } catch {
    return '';
  }
}

export function keepScenarios(ruleKey: string, cases: string): void {
  try {
    if (cases.trim() === '') window.localStorage.removeItem(keyOf(ruleKey));
    else window.localStorage.setItem(keyOf(ruleKey), cases);
  } catch {
    // Without storage they last as long as the page.
  }
}
