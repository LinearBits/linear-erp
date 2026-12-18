import { useMemo, useRef } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { isCustomRule } from '../lib/logicCatalog';
import {
  fetchLogicCatalog,
  fetchLogicDetail,
  fetchLogicTemplates,
  fetchWorkflowSettingsInfo,
  listDecisionTables,
  listLogicExecutions,
  listLogicRevisions,
  LOGIC_CATALOG_KEY,
  LOGIC_TEMPLATES_KEY,
  logicDetailKey,
  logicExecutionsKey,
  logicRevisionsKey,
  logicTablesKey,
  ruleSwitchesFrom,
  SETTINGS_INFO_KEY,
} from '../lib/logicStudio';

export function useLogicStudioReads(
  chosenKey: string,
  withRevisions: boolean,
  withExecutions = false,
) {
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const templates = useErpResource(LOGIC_TEMPLATES_KEY, fetchLogicTemplates);
  const settingsInfo = useErpResource(SETTINGS_INFO_KEY, fetchWorkflowSettingsInfo);
  const rules = useMemo(() => catalog.data ?? [], [catalog.data]);
  const knownChoice =
    !catalog.data || isCustomRule(chosenKey) || rules.some((r) => r.key === chosenKey);
  const draftRule = useRef<{ readonly chosen: string; readonly rule: string } | null>(null);
  const shown = draftRule.current;
  const keptRule =
    shown?.chosen === chosenKey && rules.some((r) => r.key === shown.rule) ? shown.rule : '';
  const selectedKey = (knownChoice && chosenKey) || keptRule || rules[0]?.key || '';

  const logicDetail = useErpResource(selectedKey ? logicDetailKey(selectedKey) : null, (signal) =>
    fetchLogicDetail(selectedKey, signal),
  );
  const tables = useErpResource(selectedKey ? logicTablesKey(selectedKey) : null, (signal) =>
    listDecisionTables(selectedKey, signal),
  );
  const revisions = useErpResource(
    selectedKey && withRevisions ? logicRevisionsKey(selectedKey) : null,
    (signal) => listLogicRevisions(selectedKey, signal),
  );
  const executions = useErpResource(
    selectedKey && withExecutions ? logicExecutionsKey(selectedKey) : null,
    (signal) => listLogicExecutions(selectedKey, 25, signal),
  );

  const ruleTemplates = useMemo(
    () => (templates.data ?? []).filter((t) => t.logicKey === selectedKey),
    [templates.data, selectedKey],
  );
  const ruleSwitches = useMemo(
    () => (settingsInfo.data === undefined ? undefined : ruleSwitchesFrom(settingsInfo.data)),
    [settingsInfo.data],
  );
  return {
    catalog,
    settingsInfo,
    rules,
    draftRule,
    selectedKey,
    logicDetail,
    tables,
    revisions,
    executions,
    ruleTemplates,
    ruleSwitches,
  };
}
