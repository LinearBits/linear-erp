import { useErpCan } from '@erp/hooks/useErpSession';

/** What the person may do with the company's rules, as the server decides it. */
export function useRuleAccess() {
  const can = useErpCan();
  return {
    edit: can('workflowlogic:edit'),
    publish: can('workflowlogic:publish'),
    approve: can('workflowlogic:approve') || can('config_revision:approve'),
    /** Has a rule asked, or not. */
    switchRules: can('workflows:configure'),
    /** Sees whether a rule is asked. */
    seeSwitches: can('workflows:view'),
  };
}
