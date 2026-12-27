import { useMemo } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { wordsFor } from '../decision-table/ruleChanges';
import { openDocument } from '../decision-table/useTableDraft';
import { isCustomRule, isHookRule } from '../lib/logicCatalog';
import {
  fetchLogicTemplates,
  fetchWorkflowSettingsInfo,
  hasRuleSwitch,
  listLogicExecutions,
  listLogicRevisions,
  LOGIC_TEMPLATES_KEY,
  logicExecutionsKey,
  logicRevisionsKey,
  ruleSwitchesFrom,
  SETTINGS_INFO_KEY,
  type DecisionTableRow,
} from '../lib/logicStudio';
import { APPROVAL_GATE_KEY, fetchApprovalGate } from '../lib/logicStudioApproval';
import {
  revisionTables,
  runsFrom,
  standingOf,
  tablesInUse,
  type RuleBundle,
  type RunsFrom,
} from '../lib/ruleBundle';
import { schemaVocabulary, type RuleVocabulary } from '../lib/ruleFields';
import {
  fetchRuleBundle,
  fetchRuleGuide,
  fetchStandardRule,
  ruleBundleKey,
  ruleGuideKey,
  standardRuleKey,
} from '../lib/ruleGuide';
import { isOnlyExample } from '../lib/ruleStanding';
import type { ReadState } from '../components/ReadGate';

/** The tables that decide today, wherever they are kept. */
export interface RunningRule {
  readonly from: RunsFrom;
  /** They are an example the rule comes with, and decide nothing. */
  readonly example: boolean;
  /** Undefined while they are read; empty when nothing decides. */
  readonly tables: readonly DecisionTableRow[] | undefined;
  readonly read: ReadState;
}

const NO_BUNDLE_WORDS = schemaVocabulary([], [], true);
const NO_TABLES: readonly DecisionTableRow[] = [];

/** The words a rule is written in: its guide's, or its schema's with what its tables add. */
function wordsOf(
  bundle: RuleBundle | null | undefined,
  guide: RuleVocabulary | undefined,
  hook: boolean,
  tables: readonly DecisionTableRow[],
): RuleVocabulary | undefined {
  const listed = hook
    ? guide
    : bundle
      ? schemaVocabulary(
          bundle.inputs,
          bundle.outputs,
          isCustomRule(bundle.key) || bundle.steps.length > 0,
        )
      : bundle === null
        ? NO_BUNDLE_WORDS
        : undefined;
  return (
    listed &&
    wordsFor(
      listed,
      tables.map((table) => openDocument(table.content)),
    )
  );
}

/** Everything the pages of one rule read. Mount it anew for another rule. */
export function useLogicStudioReads(
  ruleKey: string,
  show: { readonly versions: boolean; readonly runs: boolean },
) {
  const hook = isHookRule(ruleKey);
  const bundle = useErpResource(ruleBundleKey(ruleKey), (signal) =>
    fetchRuleBundle(ruleKey, signal),
  );
  const guide = useErpResource(hook ? ruleGuideKey(ruleKey) : null, (signal) =>
    fetchRuleGuide(ruleKey, signal),
  );
  const from: RunsFrom | null = bundle.data ? runsFrom(bundle.data) : null;
  const standard = useErpResource(from === 'standard' ? standardRuleKey(ruleKey) : null, (signal) =>
    fetchStandardRule(ruleKey, signal),
  );
  const revisions = useErpResource(
    show.versions || from === 'revision' ? logicRevisionsKey(ruleKey) : null,
    (signal) => listLogicRevisions(ruleKey, signal),
  );
  const executions = useErpResource(show.runs ? logicExecutionsKey(ruleKey) : null, (signal) =>
    listLogicExecutions(ruleKey, 25, signal),
  );
  const gate = useErpResource(APPROVAL_GATE_KEY, fetchApprovalGate);
  const templates = useErpResource(LOGIC_TEMPLATES_KEY, fetchLogicTemplates);
  const settings = useErpResource(
    hasRuleSwitch(ruleKey) ? SETTINGS_INFO_KEY : null,
    fetchWorkflowSettingsInfo,
  );

  const { data } = bundle;
  const versions = revisions.data;
  const runningTables = useMemo(() => {
    switch (data ? from : null) {
      case 'here':
        return data ? tablesInUse(data) : undefined;
      case 'revision': {
        const live = versions?.find((revision) => revision.id === data?.publishedRevisionId);
        return versions && revisionTables(live?.content);
      }
      case 'standard':
        return standard.data && tablesInUse(standard.data);
      default:
        return NO_TABLES;
    }
  }, [data, from, versions, standard.data]);
  const running: RunningRule | null = from && {
    from,
    example: data ? isOnlyExample(standingOf(data)) : false,
    tables: runningTables,
    read: from === 'revision' ? revisions : from === 'standard' ? standard : bundle,
  };
  const words = useMemo(
    () => wordsOf(data, guide.data, hook, [...(data?.tables ?? []), ...(runningTables ?? [])]),
    [data, guide.data, hook, runningTables],
  );
  const ruleTemplates = useMemo(
    () => (templates.data ?? []).filter((template) => template.logicKey === ruleKey),
    [templates.data, ruleKey],
  );
  /** Undefined until it is known; a rule without a switch is always asked. */
  const asked = !hasRuleSwitch(ruleKey)
    ? true
    : settings.data === undefined
      ? undefined
      : ruleSwitchesFrom(settings.data)[ruleKey] !== false;
  return {
    hook,
    bundle,
    guide,
    words,
    running,
    revisions,
    executions,
    gate,
    ruleTemplates,
    settings,
    asked,
  };
}

export type RuleReads = ReturnType<typeof useLogicStudioReads>;
