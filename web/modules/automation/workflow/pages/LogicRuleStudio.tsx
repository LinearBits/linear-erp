import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { RocketIcon, SlidersIcon } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { CopyButton } from '@erp/components/CopyButton';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack } from '@erp/components/PageKit';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { erpModulePath } from '@erp/erpPaths';
import { ReadGate } from '../components/ReadGate';
import { tableAsGraph } from '../decision-graph/graphEdit';
import { rowPlace } from '../decision-table/decidingRows';
import { draftProblems, reportProblems, type RuleProblem } from '../decision-table/ruleProblems';
import { useRuleRoles } from '../decision-table/useRuleRoles';
import { useStoredTable } from '../decision-table/useStoredTable';
import { draftContent, openDocument, useTableDraft } from '../decision-table/useTableDraft';
import { useAutomationChangeSync } from '../lib/automationCatalog';
import { isCustomRule } from '../lib/logicCatalog';
import { refreshRules, type ValidationReport } from '../lib/logicStudio';
import { startTable, type NewRule } from '../lib/newRule';
import { knownSteps, standingOf, tablesInUse, type RuleBundle } from '../lib/ruleBundle';
import { hasUnpublishedWork, isSwitchedOff, type RuleStanding } from '../lib/ruleStanding';
import { DecisionTablesTab, type WriteFrom } from './DecisionTablesTab';
import { RULE_EDITOR, type EditedKind } from './LogicRuleEditor';
import { LogicPublishSheet } from './LogicPublishSheet';
import { LogicRuleStanding } from './LogicRuleStanding';
import { LogicTryPanel } from './LogicTryPanel';
import { ExecutionsTab } from './LogicExecutionsTab';
import { RevisionsTab } from './LogicStudioTabs';
import { useLogicStudioActions } from './useLogicStudioActions';
import { useLogicStudioReads } from './useLogicStudioReads';
import { useRuleAccess } from './useRuleAccess';
import { useRuleTry, type TriedRule } from './useRuleTry';
import { ValidationDiagnostics } from './ValidationDiagnostics';

export type StudioTab = 'tables' | 'simulator' | 'revisions' | 'executions';
export const STUDIO_TABS: readonly StudioTab[] = ['tables', 'simulator', 'revisions', 'executions'];

const TAB_LABELS: Readonly<Record<StudioTab, string>> = {
  tables: 'The rule',
  simulator: 'Try it',
  revisions: 'Versions',
  executions: 'What it decided',
};

const NOT_MADE = (ruleKey: string): RuleStanding => ({
  key: ruleKey,
  source: 'company',
  published: false,
  hasUnpublishedChanges: true,
});

const storedTable = (bundle: RuleBundle | null | undefined) =>
  bundle?.source === 'company' ? tablesInUse(bundle)[0] : undefined;

/**
 * One rule: what runs, the company's version while it is written, trying it,
 * its versions and what it decided. Mount it anew for another rule.
 */
export function LogicRuleStudio({
  ruleKey,
  title,
  when,
  description,
  newRule,
  tab,
  onTab,
  onDirty,
}: {
  readonly ruleKey: string;
  readonly title: string;
  /** "When a sales order is created"; empty when only the description says it. */
  readonly when: string;
  readonly description: string;
  /** What was chosen when the rule was added; null for one that is there already. */
  readonly newRule: NewRule | null;
  readonly tab: StudioTab;
  readonly onTab: (tab: StudioTab) => void;
  /** Told whether something here would be lost by opening another rule. */
  readonly onDirty: (dirty: boolean) => void;
}) {
  const navigate = useNavigate();
  const may = useRuleAccess();
  const { chains } = useAutomationAccess();
  const draft = useTableDraft();
  const { guard, prompt } = useUnsavedChanges(draft.dirty, {
    body: 'What you changed in this rule is not saved.',
  });
  const { dirty } = draft;
  useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);
  const reads = useLogicStudioReads(ruleKey, {
    versions: tab === 'revisions',
    runs: tab === 'executions',
  });
  const roles = useRuleRoles();
  const [report, setReport] = useState<ValidationReport | null>(null);
  const [goTo, setGoTo] = useState<RuleProblem | null>(null);
  const [publishing, setPublishing] = useState(false);
  const [showBlockers, setShowBlockers] = useState(false);
  // Many buttons here go away once they did their work: "Change it", "Turn it off", "Publish…".
  const parts = useRef<HTMLElement>(null);
  const keepFocus = useFocusRescue(parts);
  const { words, ruleWords, running, hook } = reads;
  const bundle = reads.bundle.data;
  const actions = useLogicStudioActions({ ruleKey, draft, bundle, onReport: setReport });
  useAutomationChangeSync(refreshRules);

  const stored = useMemo(() => storedTable(bundle), [bundle]);
  useStoredTable(draft, stored, may.edit);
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

  const { startNew } = draft;
  const start = useCallback(() => {
    if (!words) return;
    const doc = startTable(words, newRule?.starter);
    const name = newRule?.name ?? '';
    startNew(name, newRule?.shape === 'tree' ? { graph: tableAsGraph(doc, name) } : { doc });
  }, [words, newRule, startNew]);

  // A rule that was just named opens ready to be written, once.
  const started = useRef(false);
  const empty = bundle === null || (bundle !== undefined && bundle.tables.length === 0);
  useEffect(() => {
    if (started.current || !newRule || !may.edit || !words || !empty) return;
    started.current = true;
    start();
  }, [newRule, may.edit, words, empty, start]);

  const { open, name, doc, graph, locked } = draft;
  /** What is in the editor, or what is stored for whoever may only look. */
  const written = useMemo(() => {
    if (open) return { name, doc, graph, locked };
    return stored ? { name: stored.name, ...openDocument(stored.content) } : null;
  }, [open, name, doc, graph, locked, stored]);
  const blockers = useMemo(
    () => (words && open && written ? draftProblems(written, words) : []),
    [words, open, written],
  );
  const found = useMemo(
    () => (words && report && written ? reportProblems(report, written, words) : []),
    [words, report, written],
  );
  const blocked = blockers.some((problem) => problem.severity === 'error');
  useEffect(() => {
    if (!blocked) setShowBlockers(false);
  }, [blocked]);

  const go = (problem: RuleProblem) => {
    if (tab !== 'tables') onTab('tables');
    setGoTo(problem);
  };
  const arrived = useCallback(() => setGoTo(null), []);
  /** Does `work` with the rule, unless something in it cannot be saved yet: then that is listed. */
  const whenWritten = (work: () => void) => {
    if (draft.unsaved && blocked) setShowBlockers(true);
    else work();
  };
  /** Opens the editor on a copy of what runs, as it is or as a tree, or on a new rule. */
  const write = (from?: WriteFrom, shape?: 'tree') => {
    keepFocus(() => {
      const editor = document.getElementById(RULE_EDITOR);
      const cell = editor?.querySelector('[data-rule-row] [data-rule-cell]');
      return (cell ?? editor)?.querySelector<HTMLElement>('input, select, textarea');
    });
    if (!from) start();
    else if (shape) {
      const opened = openDocument(from.content);
      startNew(from.name, { graph: opened.graph ?? tableAsGraph(opened.doc, from.name) });
    } else draft.startFrom(from.name, from.content);
  };
  const publish = async (summary: string) => {
    const done = await actions.publish(summary);
    if (done) keepFocus();
    return done;
  };
  const discard = () => {
    if (stored && draft.id !== '') draft.edit(stored);
    else draft.close();
    setShowBlockers(false);
  };

  const standing = bundle ? standingOf(bundle) : NOT_MADE(ruleKey);
  const kind: EditedKind = hook ? 'hook' : isCustomRule(ruleKey) ? 'custom' : 'built-in';
  const waiting = Boolean(bundle?.pendingRevisionId);
  const unpublished = draft.unsaved || (stored !== undefined && hasUnpublishedWork(standing));
  const publishable = may.publish && unpublished;
  const needsApproval = reads.gate.data?.enabled;
  /** A rule of the company's own is gone with what was written; another goes on as it came. */
  const deleteRule = async () => {
    const done = await actions.deleteRule();
    if (done && kind !== 'built-in') void navigate(erpModulePath('workflow', 'logic'));
    return done;
  };

  const runningTable = running?.version?.tables[0];
  const steps = (bundle?.nodes ?? []).map((node) => `${node.type} ${node.settings}`).join('\n');
  /** The rule this page is about: what is written, or else what runs. */
  const rule = useMemo((): TriedRule | null => {
    if (written) {
      const { doc: table, graph: tree, locked: kept } = written;
      const content = () => draftContent(written);
      return { doc: table, graph: tree, locked: kept, content, saved: !draft.unsaved, steps };
    }
    if (!runningTable) return null;
    const { content } = runningTable;
    return { ...openDocument(content), content: () => content, saved: true, steps };
  }, [written, draft.unsaved, runningTable, steps]);

  // Trying an unsaved rule, or one with steps, takes the right to edit it.
  const mayTry = may.edit || (rule !== null && !severalSteps);
  const tabs: readonly SegmentOption<StudioTab>[] = STUDIO_TABS.filter(
    (value) => value !== 'simulator' || mayTry,
  ).map((value) => ({ value, label: TAB_LABELS[value] }));
  const shown = tab === 'simulator' && !mayTry ? 'tables' : tab;
  const read = reads.bundle.error || !hook ? reads.bundle : reads.guide;

  return (
    <ErpPage
      size="full"
      icon={SlidersIcon}
      eyebrow="Business rules"
      title={title}
      description={kind === 'built-in' && description ? description : when}
      actions={
        <>
          <ButtonLink to={erpModulePath('workflow', 'logic')}>All rules</ButtonLink>
          {bundle && !read.error && !read.lastError && (
            <>
              <LogicFlowButton
                target={{
                  kind: 'rule',
                  id: ruleKey,
                  title,
                  subtitle: when || undefined,
                  trace:
                    trying.last && trying.last.trace.length > 0 ? trying.last.trace : undefined,
                }}
              >
                View flow canvas
              </LogicFlowButton>
              <CopyButton value={ruleKey} text="Copy rule key" />
              {mayTry && Object.keys(bundle.sample).length > 0 && (
                <CopyButton
                  value={JSON.stringify(bundle.sample, null, 2)}
                  text="Copy sample input"
                />
              )}
              {(may.publish || may.approve) && (
                <ButtonLink
                  to={
                    erpModulePath('workflow', 'logic-changes') +
                    '?' +
                    new URLSearchParams({ q: ruleKey }).toString()
                  }
                >
                  Review changes for this rule
                </ButtonLink>
              )}
            </>
          )}
          {publishable && (
            <Btn
              variant="primary"
              disabled={actions.busy}
              icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => setPublishing(true)}
            >
              Publish…
            </Btn>
          )}
        </>
      }
    >
      <ReadGate read={read} ready={bundle !== undefined && words !== undefined} what="this rule">
        <ErpStack ref={parts}>
          <LogicRuleStanding
            standing={standing}
            waiting={waiting}
            mayTurnOff={may.publish && (!needsApproval || may.approve)}
            onTurnOn={publishable ? () => setPublishing(true) : undefined}
            onTurnOff={actions.turnOff}
            onDelete={may.edit && bundle?.source === 'company' ? deleteRule : undefined}
            busy={actions.busy}
          />
          {may.edit && !may.publish && unpublished && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              Your role lets you write rules. Somebody who may publish them puts this one into use.
            </p>
          )}
          {report && (
            <ValidationDiagnostics problems={found} onGo={go} onDismiss={() => setReport(null)} />
          )}
          <Segments<StudioTab>
            label="Parts of the rule"
            value={shown}
            onChange={(next) => {
              if (draft.jsonPending) guard(() => onTab(next));
              else onTab(next);
            }}
            options={tabs}
          />
          {words && ruleWords && shown === 'tables' && (
            <DecisionTablesTab
              ruleKey={ruleKey}
              kind={kind}
              when={when}
              reads={reads}
              words={words}
              ruleWords={ruleWords}
              roles={roles}
              draft={draft}
              stored={stored}
              rule={rule}
              standing={standing}
              mine={written !== null}
              unpublished={unpublished}
              mayEdit={may.edit}
              maySwitch={may.switchRules}
              mayOpenChains={chains}
              found={found}
              blockers={blockers}
              showBlockers={showBlockers}
              goTo={goTo}
              lastTry={trying.last}
              actions={actions}
              onWrite={write}
              onGo={go}
              onArrived={arrived}
              onSave={() => whenWritten(() => void actions.save())}
              onCheck={() => whenWritten(() => void actions.check())}
              onDiscard={discard}
            />
          )}
          {words && ruleWords && shown === 'simulator' && (
            <LogicTryPanel
              ruleKey={ruleKey}
              trying={trying}
              rule={rule}
              words={words}
              ruleWords={ruleWords}
              roles={roles}
              sample={bundle?.sample}
              severalSteps={severalSteps}
              published={standing.published}
              mayEdit={may.edit}
              busy={actions.busy}
              onShow={(row) => (row ? go(rowPlace(row)) : onTab('tables'))}
              onSave={() => whenWritten(() => void actions.save())}
              onExecute={actions.execute}
            />
          )}
          {words && shown === 'revisions' && (
            <RevisionsTab
              ruleKey={ruleKey}
              versions={reads.revisions.data}
              read={reads.revisions}
              words={words}
              steps={knownSteps(bundle)}
              waiting={waiting}
              needsApproval={needsApproval === true}
              replaces={draft.unsaved || stored !== undefined}
              mayEdit={may.edit}
              mayPublish={may.publish}
              actions={actions}
            />
          )}
          {words && ruleWords && shown === 'executions' && (
            <ExecutionsTab
              executions={reads.executions.data}
              ready={reads.executions.data !== undefined}
              read={reads.executions}
              words={words}
              ruleWords={ruleWords}
              rule={rule}
              example={running?.example ?? false}
            />
          )}
        </ErpStack>
      </ReadGate>
      <LogicPublishSheet
        open={publishing}
        ruleKey={ruleKey}
        title={title}
        // What a check found is about what was saved: a change since may have put it right.
        problems={draft.unsaved ? blockers : [...blockers, ...found]}
        unsaved={draft.unsaved}
        needsApproval={needsApproval}
        waiting={waiting}
        switchedOff={isSwitchedOff(standing)}
        switching={actions.running === 'switch' || reads.bundle.loading}
        busy={actions.running === 'publish'}
        onGo={go}
        onSwitchOn={may.switchRules ? () => void actions.switchRule(true) : undefined}
        onPublish={publish}
        onClose={() => setPublishing(false)}
      />
      {prompt}
    </ErpPage>
  );
}
