import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { GitForkIcon, PencilIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { useAutomationAccess } from '@erp/components/automationAccess';
import type { LogicFlowTarget } from '@erp/components/logicFlowContext';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ReadGate } from './ReadGate';
import { LogicFlowCanvasPane } from './LogicFlowCanvasPane';
import { readExplanation, type TraceStep } from '../decision-graph/trace';
import { useRuleRoles } from '../decision-table/useRuleRoles';
import { useStoredTable } from '../decision-table/useStoredTable';
import { useTableDraft } from '../decision-table/useTableDraft';
import { useAutomationChangeSync } from '../lib/automationCatalog';
import { isCustomRule } from '../lib/logicCatalog';
import { refreshRules } from '../lib/logicStudio';
import { standingOf, tablesInUse, type RuleBundle } from '../lib/ruleBundle';
import { fetchTableRule } from '../lib/ruleGuide';
import { ruleWhen } from '../lib/ruleStanding';
import { parseRuleAnswer } from '../lib/ruleTrials';
import { record, text } from '../lib/value';
import { tenantPath } from '../lib/workflowApi';
import { ExecutionsTab } from '../pages/LogicExecutionsTab';
import { LogicRuleEditor, type EditedKind } from '../pages/LogicRuleEditor';
import { LogicRuleStanding } from '../pages/LogicRuleStanding';
import { RevisionsTab } from '../pages/LogicStudioTabs';
import { LogicTryPanel } from '../pages/LogicTryPanel';
import { useLogicStudioActions } from '../pages/useLogicStudioActions';
import { useLogicStudioReads } from '../pages/useLogicStudioReads';
import { useRuleAccess } from '../pages/useRuleAccess';
import { useRuleTry, type TriedRule } from '../pages/useRuleTry';
import { openDocument, draftContent } from '../decision-table/useTableDraft';
import { draftProblems } from '../decision-table/ruleProblems';
import { RuleInWords } from '../decision-table/RuleInWords';
import { ErpStack } from '@erp/components/PageKit';

type RuleViewTab = 'flow' | 'details' | 'try' | 'history' | 'versions';

const storedTable = (bundle: RuleBundle | null | undefined) =>
  bundle?.source === 'company' ? tablesInUse(bundle)[0] : undefined;

async function fetchExecutionTrace(executionId: string, signal?: AbortSignal) {
  const raw = unwrapData<unknown>(
    await erpRequest(tenantPath(`/logic-executions/${encodeURIComponent(executionId)}`), {
      signal,
    }),
  );
  const body = record(raw);
  const parsed = parseRuleAnswer({ output: body['output'], trace: body['trace'] });
  const durationMs = typeof body['durationMs'] === 'number' ? body['durationMs'] : null;
  return {
    trace: parsed.trace,
    steps: parsed.steps,
    duration: durationMs !== null && durationMs > 0 ? `${durationMs} ms` : '',
  };
}

/**
 * Interactive rule & decision-tree view inside `LogicFlowDialog`. Resolves
 * `kind: 'table'` IDs to their owning rule key automatically, supports live
 * execution trace loading, inline canvas editing for permitted editors, dry-run
 * tries that highlight the canvas path, history, and versions.
 */
export function LogicFlowRuleView({
  target,
  onResolvedMeta,
  onDirtyChange,
}: {
  readonly target: LogicFlowTarget;
  readonly onResolvedMeta?:
    | ((meta: { readonly title: string; readonly subtitle?: string }) => void)
    | undefined;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const resolved = useErpResource(
    target.kind === 'table' ? `logicflow:table-rule:${target.id}` : null,
    (signal) => fetchTableRule(target.id, signal),
  );
  const ruleKey = target.kind === 'rule' ? target.id : (resolved.data ?? '');

  if (target.kind === 'table' && !ruleKey) {
    return (
      <div className="p-4">
        <ReadGate read={resolved} ready={false} what="the decision table">
          {null}
        </ReadGate>
      </div>
    );
  }

  return (
    <LogicFlowRuleBody
      key={`${ruleKey}:${target.executionId ?? ''}`}
      ruleKey={ruleKey}
      target={target}
      onResolvedMeta={onResolvedMeta}
      onDirtyChange={onDirtyChange}
    />
  );
}

function LogicFlowRuleBody({
  ruleKey,
  target,
  onResolvedMeta,
  onDirtyChange,
}: {
  readonly ruleKey: string;
  readonly target: LogicFlowTarget;
  readonly onResolvedMeta?:
    | ((meta: { readonly title: string; readonly subtitle?: string }) => void)
    | undefined;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const may = useRuleAccess();
  const { chains } = useAutomationAccess();
  const initialTab: RuleViewTab =
    target.initialTab === 'try' ||
    target.initialTab === 'history' ||
    target.initialTab === 'versions' ||
    target.initialTab === 'details'
      ? target.initialTab
      : 'flow';
  const [tab, setTab] = useState<RuleViewTab>(initialTab);
  const [editing, setEditing] = useState(Boolean(target.startEditing));
  const [customTrace, setCustomTrace] = useState<{
    readonly trace: readonly TraceStep[];
    readonly duration?: string | undefined;
  } | null>(null);
  const [showBlockers, setShowBlockers] = useState(false);

  const reads = useLogicStudioReads(ruleKey, {
    versions: tab === 'versions',
    runs: tab === 'history',
  });
  const roles = useRuleRoles();
  const draft = useTableDraft();
  const bundle = reads.bundle.data;
  const actions = useLogicStudioActions({
    ruleKey,
    draft,
    bundle,
    onReport: () => undefined,
  });
  useAutomationChangeSync(refreshRules);

  const stored = useMemo(() => storedTable(bundle), [bundle]);
  useStoredTable(draft, stored, may.edit && editing);
  const lastDirty = useRef(false);
  useEffect(() => {
    const next = editing && draft.dirty;
    if (next !== lastDirty.current) {
      lastDirty.current = next;
      onDirtyChange?.(next);
    }
    return () => {
      if (lastDirty.current) {
        lastDirty.current = false;
        onDirtyChange?.(false);
      }
    };
  }, [draft.dirty, editing, onDirtyChange]);

  // Fetch execution trace lazily when opened from a record decision or history item.
  const execRead = useErpResource(
    target.executionId && !target.trace ? `logicflow:exec:${target.executionId}` : null,
    (signal) => fetchExecutionTrace(target.executionId!, signal),
  );

  const { words, ruleWords, running, hook } = reads;
  const severalSteps = (bundle?.steps.length ?? 0) > 0;
  const trying = useRuleTry({
    ruleKey,
    words,
    ruleWords,
    sample: bundle?.sample,
    required: bundle?.required,
    severalSteps,
    saved: !draft.unsaved,
    mayEdit: may.edit,
  });

  useEffect(() => {
    const title = bundle?.title || target.title || ruleKey;
    const when = bundle
      ? ruleWhen({
          key: bundle.key,
          hook: bundle.hook,
        })
      : target.subtitle;
    const subtitle = when || target.subtitle;
    onResolvedMeta?.(subtitle ? { title, subtitle } : { title });
  }, [bundle, onResolvedMeta, ruleKey, target.subtitle, target.title]);

  const runningTable = running?.version?.tables[0];
  const primaryContent =
    target.content !== undefined
      ? target.content
      : editing && draft.open
        ? (() => {
            try {
              return draftContent(draft);
            } catch {
              return stored?.content ?? runningTable?.content;
            }
          })()
        : (stored?.content ?? runningTable?.content);

  const activeTrace = useMemo(() => {
    if (customTrace) return customTrace.trace;
    if (target.trace && target.trace.length > 0) {
      return readExplanation({ trace: target.trace }).trace;
    }
    if (execRead.data?.trace.length) return execRead.data.trace;
    return null;
  }, [customTrace, execRead.data, target.trace]);

  const activeDuration =
    customTrace?.duration ?? target.duration ?? execRead.data?.duration ?? undefined;

  const activeStepRuns = execRead.data?.steps ?? trying.last?.answer?.steps;

  const standing = bundle ? standingOf(bundle) : undefined;
  const kind: EditedKind = hook ? 'hook' : isCustomRule(ruleKey) ? 'custom' : 'built-in';
  const steps = (bundle?.nodes ?? []).map((node) => `${node.type} ${node.settings}`).join('\n');

  const rule = useMemo((): TriedRule | null => {
    if (primaryContent === undefined) return null;
    const opened = openDocument(primaryContent);
    return {
      ...opened,
      content: () => primaryContent,
      saved: !draft.unsaved,
      steps,
    };
  }, [draft.unsaved, primaryContent, steps]);

  const mayTry = may.edit || (rule !== null && !severalSteps);
  const mayEditHere =
    may.edit && target.content === undefined && target.compareContent === undefined;
  const blockers = useMemo(
    () => (words && draft.open ? draftProblems(draft, words) : []),
    [draft, words],
  );

  const options = useMemo((): readonly SegmentOption<RuleViewTab>[] => {
    const list: SegmentOption<RuleViewTab>[] = [
      { value: 'flow', label: 'Flow' },
      { value: 'details', label: 'Rules & usage' },
    ];
    if (mayTry) list.push({ value: 'try', label: 'Try it' });
    list.push({ value: 'history', label: 'History' });
    list.push({ value: 'versions', label: 'Versions' });
    return list;
  }, [mayTry]);

  const read = reads.bundle.error || !hook ? reads.bundle : reads.guide;

  const enterEdit = useCallback(() => {
    if (!mayEditHere) return;
    if (!draft.open && primaryContent !== undefined) {
      draft.startFrom(stored?.name || bundle?.title || ruleKey, primaryContent);
    }
    setEditing(true);
    setTab('flow');
  }, [bundle?.title, draft, mayEditHere, primaryContent, ruleKey, stored?.name]);

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel px-4 py-2">
        <Segments<RuleViewTab>
          label="Logic flow sections"
          value={tab}
          onChange={setTab}
          options={options}
        />
        {mayEditHere && (
          <Btn
            size="xs"
            variant={editing ? 'primary' : 'ghost'}
            icon={
              editing ? (
                <GitForkIcon className="size-3" aria-hidden="true" />
              ) : (
                <PencilIcon className="size-3" aria-hidden="true" />
              )
            }
            onClick={() => (editing ? setEditing(false) : enterEdit())}
          >
            {editing ? 'View flow' : 'Edit'}
          </Btn>
        )}
      </div>

      <ReadGate
        read={read}
        ready={bundle !== undefined && words !== undefined}
        what="this rule"
        className="m-4"
      >
        {bundle && words && ruleWords && (
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
            {tab === 'flow' && !editing && (
              <LogicFlowCanvasPane
                title={bundle.title || ruleKey}
                content={primaryContent}
                compareContent={target.compareContent}
                compareLabel={target.compareLabel}
                contentLabel={target.contentLabel}
                words={words}
                pipelineSteps={bundle.steps}
                stepRuns={activeStepRuns}
                trace={activeTrace}
                duration={activeDuration}
              />
            )}

            {tab === 'flow' && editing && draft.open && (
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                <LogicRuleEditor
                  title={kind === 'built-in' ? 'Your version' : 'The rule'}
                  kind={kind}
                  draft={draft}
                  words={words}
                  roles={roles}
                  found={[]}
                  blockers={blockers}
                  showBlockers={showBlockers}
                  goTo={null}
                  lastTry={trying.last}
                  running={actions.running}
                  onGo={() => undefined}
                  onArrived={() => undefined}
                  onSave={() => {
                    if (blockers.some((b) => b.severity === 'error')) setShowBlockers(true);
                    else void actions.save();
                  }}
                  onCheck={() => {
                    if (blockers.some((b) => b.severity === 'error')) setShowBlockers(true);
                    else void actions.check();
                  }}
                  onDiscard={() => {
                    if (stored && draft.id !== '') draft.edit(stored);
                    else draft.close();
                    setEditing(false);
                    setShowBlockers(false);
                  }}
                />
              </div>
            )}

            {tab === 'details' && (
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                <ErpStack>
                  {standing && (
                    <LogicRuleStanding
                      standing={standing}
                      waiting={Boolean(bundle.pendingRevisionId)}
                      mayTurnOff={false}
                      onTurnOff={async () => false}
                      busy={false}
                    />
                  )}
                  {bundle.description && (
                    <p className="m-0 text-sm text-ink2">{bundle.description}</p>
                  )}
                  {primaryContent !== undefined && (
                    <RuleInWords
                      content={primaryContent}
                      words={words}
                      label="Decision logic"
                      trace={activeTrace ?? undefined}
                    />
                  )}
                  <WhereUsedPanel
                    kind="rule"
                    id={ruleKey}
                    title={chains ? 'Where this rule is used' : 'Workflows using this rule'}
                    compact
                  />
                </ErpStack>
              </div>
            )}

            {tab === 'try' && mayTry && (
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                <LogicTryPanel
                  ruleKey={ruleKey}
                  trying={trying}
                  rule={rule}
                  words={words}
                  ruleWords={ruleWords}
                  roles={roles}
                  sample={bundle.sample}
                  severalSteps={severalSteps}
                  published={standing?.published ?? false}
                  mayEdit={may.edit}
                  busy={actions.busy}
                  onShow={() => {
                    if (trying.last) {
                      setCustomTrace({ trace: trying.last.trace });
                    }
                    setEditing(false);
                    setTab('flow');
                  }}
                  onViewFlow={() => {
                    if (trying.last) {
                      setCustomTrace({ trace: trying.last.trace });
                    }
                    setEditing(false);
                    setTab('flow');
                  }}
                  onSave={() => void actions.save()}
                  onExecute={actions.execute}
                />
              </div>
            )}

            {tab === 'history' && (
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                <ExecutionsTab
                  executions={reads.executions.data}
                  ready={reads.executions.data !== undefined}
                  read={reads.executions}
                  words={words}
                  ruleWords={ruleWords}
                  rule={rule}
                  example={running?.example ?? false}
                  onViewFlow={(run) => {
                    const parsed = parseRuleAnswer({ output: run.output, trace: run.trace });
                    setCustomTrace({
                      trace: parsed.trace,
                      duration:
                        run.durationMs && run.durationMs > 0 ? `${run.durationMs} ms` : undefined,
                    });
                    setEditing(false);
                    setTab('flow');
                  }}
                />
              </div>
            )}

            {tab === 'versions' && (
              <div className="min-h-0 flex-1 overflow-y-auto p-4">
                <RevisionsTab
                  ruleKey={ruleKey}
                  versions={reads.revisions.data}
                  read={reads.revisions}
                  words={words}
                  steps={[...bundle.steps, ...bundle.missingSteps]}
                  waiting={Boolean(bundle.pendingRevisionId)}
                  needsApproval={reads.gate.data?.enabled === true}
                  replaces={draft.unsaved || stored !== undefined}
                  mayEdit={may.edit && !editing}
                  mayPublish={may.publish}
                  actions={actions}
                />
              </div>
            )}
          </div>
        )}
      </ReadGate>
      {text(target.entityType) && text(target.entityId) && tab === 'flow' && (
        <span className="sr-only">
          Context record: {target.entityType} {target.entityId}
        </span>
      )}
    </div>
  );
}
