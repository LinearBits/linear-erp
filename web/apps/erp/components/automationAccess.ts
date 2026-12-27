import { useContext, useMemo } from 'react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpRegistryContext } from './registryContext';

export interface AutomationAccess {
  /** Something of it may be seen: without this nothing is drawn and nothing is read. */
  readonly any: boolean;
  readonly rules: boolean;
  readonly editRules: boolean;
  readonly workflows: boolean;
  readonly createWorkflows: boolean;
  readonly editWorkflows: boolean;
  readonly runWorkflows: boolean;
  readonly chains: boolean;
  readonly createChains: boolean;
}

/** What the person may see and change of the rules, workflows and approvals that act on records. */
export function useAutomationAccess(): AutomationAccess {
  const can = useErpCan();
  const { enabledModules } = useContext(ErpRegistryContext);
  return useMemo(() => {
    const on = areBackendCodesEnabled(['workflow'], enabledModules);
    const rules = on && can('workflowlogic:view');
    const workflows = on && can('workflows:view');
    const any = rules || workflows;
    return {
      any,
      rules,
      editRules: rules && can('workflowlogic:edit'),
      workflows,
      createWorkflows: workflows && can('workflows:create'),
      editWorkflows: workflows && can('workflows:edit'),
      runWorkflows: workflows && can('workflows:manage'),
      chains: any && can('approval_chains:view'),
      createChains: any && can('approval_chains:create'),
    };
  }, [can, enabledModules]);
}
