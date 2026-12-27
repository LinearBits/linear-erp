import { useMemo } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { wordsFor } from '../decision-table/ruleChanges';
import { openDocument } from '../decision-table/useTableDraft';
import { isCustomRule, isHookRule } from '../lib/logicCatalog';
import {
  fetchLogicTemplates,
  listLogicExecutions,
  listLogicRevisions,
  LOGIC_TEMPLATES_KEY,
  logicExecutionsKey,
  logicRevisionsKey,
  type DecisionTableRow,
} from '../lib/logicStudio';
import { APPROVAL_GATE_KEY, fetchApprovalGate } from '../lib/logicStudioApproval';
import {
  revisionVersion,
  runsFrom,
  standingOf,
  tablesInUse,
  type RuleBundle,
  type RunsFrom,
  type RuleVersion,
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
import { isAsked, isOnlyExample } from '../lib/ruleStanding';
import type { ReadState } from '../components/ReadGate';

/** What decides today, wherever it is kept. */
export interface RunningRule {
  readonly from: RunsFrom;
  /** It is an example the rule comes with, and decides nothing. */
  readonly example: boolean;
  /** Undefined while it is read; without tables when nothing decides. */
  readonly version: RuleVersion | undefined;
  readonly read: ReadState;
}

const NO_BUNDLE_WORDS = schemaVocabulary([], [], true);
const NO_TABLES: readonly DecisionTableRow[] = [];
const NOTHING_RUNS: RuleVersion = { tables: [], nodes: [] };

const versionOf = (bundle: RuleBundle): RuleVersion => ({
  tables: tablesInUse(bundle),
  nodes: bundle.nodes,
});

/** The words the table of a rule is written in: its guide's, or its schema's with what its tables add. */
function wordsOf(
  bundle: RuleBundle | null | undefined,
  guide: RuleVocabulary | undefined,
  hook: boolean,
  tables: readonly DecisionTableRow[],
): RuleVocabulary | undefined {
  const listed = hook
    ? guide
    : bundle
      ? schemaVocabulary(bundle.tableInputs, bundle.tableOutputs, isCustomRule(bundle.key))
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
  const { data } = bundle;
  const from: RunsFrom | null = data ? runsFrom(data) : null;
  const standard = useErpResource(
    from === 'standard' || data?.standardSteps === false ? standardRuleKey(ruleKey) : null,
    (signal) => fetchStandardRule(ruleKey, signal),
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

  const versions = revisions.data;
  const version = useMemo((): RuleVersion | undefined => {
    switch (data ? from : null) {
      case 'here':
        return data ? versionOf(data) : undefined;
      case 'revision': {
        const live = versions?.find((revision) => revision.id === data?.publishedRevisionId);
        return versions && revisionVersion(live?.content);
      }
      case 'standard':
        return standard.data && versionOf(standard.data);
      default:
        return NOTHING_RUNS;
    }
  }, [data, from, versions, standard.data]);
  const standing = data ? standingOf(data) : undefined;
  const running: RunningRule | null = from && {
    from,
    example: standing ? isOnlyExample(standing) : false,
    version,
    read: from === 'revision' ? revisions : from === 'standard' ? standard : bundle,
  };
  const words = useMemo(
    () =>
      wordsOf(data, guide.data, hook, [...(data?.tables ?? []), ...(version?.tables ?? NO_TABLES)]),
    [data, guide.data, hook, version],
  );
  /** The words of the rule as a whole, whose steps may tell its table more than the rule is told. */
  const ruleWords = useMemo(
    () =>
      data && !hook && data.steps.length > 0
        ? schemaVocabulary(data.inputs, data.outputs, false)
        : words,
    [data, hook, words],
  );
  const ruleTemplates = useMemo(
    () => (templates.data ?? []).filter((template) => template.logicKey === ruleKey),
    [templates.data, ruleKey],
  );
  return {
    hook,
    bundle,
    guide,
    words,
    ruleWords,
    standing,
    running,
    standard,
    revisions,
    executions,
    gate,
    ruleTemplates,
    /** False when the ERP does not ask the rule; a rule without a switch is always asked. */
    asked: standing ? isAsked(standing) : true,
  };
}

export type RuleReads = ReturnType<typeof useLogicStudioReads>;
