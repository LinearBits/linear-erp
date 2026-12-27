import { useMemo } from 'react';
import { useAutomationAccess } from '@erp/components/automationAccess';
import {
  fetchApprovalChains,
  fetchRuleIndex,
  fetchRulePlaces,
  fetchSwitchedOffRules,
  hasRuleSwitch,
} from '@erp/components/automationIndex';
import { CHAINS_KEY } from '@erp/components/EntityAutomationsApprovals';
import { PLACES_KEY, SWITCHES_KEY } from '@erp/components/EntityAutomationsRules';
import { useModuleTitle } from '@erp/components/registryContext';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { oldestRead, readTimeOf } from '@erp/kit/format';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import {
  refreshWorkflows,
  useAutomationCatalog,
  useAutomationChangeSync,
} from '../lib/automationCatalog';
import { connect } from '../lib/connections';
import { listWorkflows, WORKFLOWS_KEY } from '../lib/workflowApi';
import { workflowRows } from '../lib/workflowList';

const NOTHING: readonly never[] = [];

/** A failure stays one while it is tried again. */
const failureOf = ({ data, error, lastError }: ErpResource<unknown>) =>
  data === undefined ? (error ?? lastError ?? null) : null;

const answered = (read: ErpResource<unknown>) =>
  read.data !== undefined || failureOf(read) !== null || !read.loading;

/** Everything the Connections page joins, and which parts of it could not be read. */
export function useConnections() {
  const access = useAutomationAccess();
  const appTitle = useModuleTitle();
  useAutomationChangeSync(refreshWorkflows);
  const catalog = useAutomationCatalog();
  const workflows = useErpResource(access.workflows ? WORKFLOWS_KEY : null, listWorkflows);
  const places = useErpResource(access.rules ? PLACES_KEY : null, fetchRulePlaces);
  const rules = useErpResource(
    access.rules ? `${RECORD_AUTOMATION_KEY}logic:all` : null,
    (signal) => fetchRuleIndex(signal),
  );
  const chains = useErpResource(access.chains ? `${CHAINS_KEY}all` : null, (signal) =>
    fetchApprovalChains(signal),
  );
  const switched = (rules.data ?? NOTHING).some((rule) => hasRuleSwitch(rule.key));
  const switches = useErpResource(switched ? SWITCHES_KEY : null, fetchSwitchedOffRules);

  const rows = useMemo(
    () => workflowRows(workflows.data ?? NOTHING, catalog.data),
    [catalog.data, workflows.data],
  );
  const connections = useMemo(
    () =>
      connect(
        {
          places: places.data,
          catalog: catalog.data,
          rules: rules.data ?? NOTHING,
          workflows: rows,
          chains: chains.data ?? NOTHING,
        },
        appTitle,
      ),
    [appTitle, catalog.data, chains.data, places.data, rows, rules.data],
  );

  const reads = [
    { what: 'the records of the apps', read: catalog },
    { what: 'where rules can stand', read: places },
    { what: 'the rules', read: rules },
    { what: 'the workflows', read: workflows },
    { what: 'the approval chains', read: chains },
  ];
  return {
    access,
    connections,
    workflows: rows,
    switchedOff: switches.data,
    /** Every part has answered, or failed. */
    ready: reads.every(({ read }) => answered(read)),
    failures: reads.flatMap(({ what, read }) => {
      const error = failureOf(read);
      return error === null ? [] : [{ what, error, retry: read.reload }];
    }),
    nothingRead: reads.every(({ read }) => read.data === undefined),
    loading: reads.some(({ read }) => read.loading),
    updatedAt: oldestRead(...reads.map(({ read }) => readTimeOf(read))),
    reload: () => {
      for (const { read } of reads) read.reload();
      switches.reload();
    },
  };
}
