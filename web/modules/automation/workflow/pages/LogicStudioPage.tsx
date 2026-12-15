import { useEffect, useRef, useState } from 'react';
import { CheckCircle2, Rocket, Sliders } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { graphToJdm } from '../decision-graph/graph';
import { STARTER_SCENARIO } from '../decision-graph/graphEdit';
import { gridToJdm } from '../decision-table/jdm';
import { useTableDraft } from '../decision-table/useTableDraft';
import type { LogicTemplate } from '../lib/logicCatalog';
import { isVersionConflict, type WorkflowRevision } from '../lib/workflowApi';
import {
  deleteDecisionTable,
  evaluateDecisionDraft,
  evaluateDecisionTable,
  evaluateRule,
  hasRuleSwitch,
  installLogicTemplate,
  LOGIC_KEY,
  logicTablesKey,
  publishRule,
  restoreLogicRevision,
  saveDecisionTable,
  setRuleSwitch,
  SETTINGS_INFO_KEY,
  validateRule,
  type DecisionTableRow,
  type EvaluateMode,
} from '../lib/logicStudio';
import { DecisionTablesTab } from './DecisionTablesTab';
import { RevisionsTab, RuleSwitchesTab, SimulatorTab } from './LogicStudioTabs';
import { RuleCatalogGate } from './RuleCatalogGate';
import { useLogicStudioReads } from './useLogicStudioReads';

type StudioTab = 'tables' | 'simulator' | 'revisions' | 'switches';
type StudioAction =
  'validate' | 'publish' | EvaluateMode | 'save' | 'delete' | 'switch' | 'restore' | 'install';
const STUDIO_TABS: readonly StudioTab[] = ['tables', 'simulator', 'revisions', 'switches'];

const DEFAULT_SIM_INPUT = '{\n  "amount": 250,\n  "quantity": 3\n}';

const failure = (err: unknown, fallback: string) => (err instanceof Error ? err.message : fallback);

/**
 * `/erp/workflow/logic-studio`: one business rule at a time — its decision
 * tables in a visual grid, a simulator that evaluates or executes it, its
 * revisions, and the workspace's switches between custom and built-in logic.
 */
export default function LogicStudioPage() {
  const toast = useToast();
  // What the server lets the caller do to rules; controls it would refuse are not offered.
  const can = useErpCan();
  const mayEdit = can('workflowlogic:edit');
  const mayPublish = can('workflowlogic:publish');
  const mayConfigure = can('workflows:configure');
  const [chosenKey, setChosenKey] = useQueryParam('rule', '');
  const [tab, setTab] = useQueryParam<StudioTab>('tab', 'tables', { allowed: STUDIO_TABS });
  // `?new=tree` (the palette's "New decision tree") opens the editor on a new tree.
  const [startWith, setStartWith] = useQueryParam('new', '');
  const [simInput, setSimInput] = useState(DEFAULT_SIM_INPUT);
  const [simResult, setSimResult] = useState<{ readonly value: unknown } | null>(null);
  const draft = useTableDraft();
  const { guard, prompt } = useUnsavedChanges(draft.dirty, {
    body: 'The decision table in the editor has changes that are not saved.',
  });
  const [pendingDelete, setPendingDelete] = useState<DecisionTableRow | null>(null);
  const [pendingRestore, setPendingRestore] = useState<WorkflowRevision | null>(null);
  const [running, setRunning] = useState<StudioAction | null>(null);
  const busy = running !== null;
  const tablesList = useRef<HTMLDivElement>(null);
  const newTable = useRef<HTMLButtonElement>(null);
  useFocusRescue(tablesList, { fallback: newTable });

  const {
    catalog,
    settingsInfo,
    rules,
    draftRule,
    selectedKey,
    logicDetail,
    tables,
    revisions,
    ruleTemplates,
    ruleSwitches,
  } = useLogicStudioReads(chosenKey, tab === 'revisions');
  const tabOptions: readonly SegmentOption<StudioTab>[] = [
    { value: 'tables', label: 'Decision tables', count: tables.data?.length },
    { value: 'simulator', label: 'Simulator & templates' },
    { value: 'revisions', label: 'Revisions' },
    { value: 'switches', label: 'Rule switches' },
  ];

  /** Runs one call with the studio's controls disabled; a failure becomes a toast. */
  const withBusy = async (action: StudioAction, work: () => Promise<void>, fallback: string) => {
    setRunning(action);
    try {
      await work();
    } catch (err) {
      toast.push(failure(err, fallback), 'error');
    } finally {
      setRunning(null);
    }
  };

  const { startNew } = draft;
  useEffect(() => {
    const last = draftRule.current;
    draftRule.current = { chosen: chosenKey, rule: selectedKey };
    if (last === null || last.rule === selectedKey) return;
    startNew();
    setSimResult(null);
  }, [chosenKey, selectedKey, startNew, draftRule]);

  const { startTree } = draft;
  useEffect(() => {
    if (startWith !== 'tree' || !selectedKey) return;
    setStartWith('');
    if (mayEdit) startTree();
  }, [startWith, selectedKey, mayEdit, startTree, setStartWith]);

  const selectedRule = rules.find((r) => r.key === selectedKey);
  const ruleSample = selectedRule?.sample;
  // The simulator starts from a request the selected rule accepts, once per
  // rule: a catalog refetch (every publish) must not replace what was typed.
  const sampledRule = useRef('');
  useEffect(() => {
    if (!selectedKey || sampledRule.current === selectedKey) return;
    if (!ruleSample || Object.keys(ruleSample).length === 0) return;
    sampledRule.current = selectedKey;
    setSimInput(JSON.stringify(ruleSample, null, 2));
  }, [selectedKey, ruleSample]);
  const treeScenario = draft.id
    ? (ruleSample ?? {})
    : { ...STARTER_SCENARIO, ...(ruleSample ?? {}) };

  const selectRule = (key: string) =>
    guard(() => {
      draftRule.current = { chosen: key, rule: key };
      setChosenKey(key);
      startNew();
      setSimResult(null);
    });

  const evaluate = async (mode: EvaluateMode) => {
    if (!selectedKey) return;
    setRunning(mode);
    try {
      const input = simInput.trim() ? (JSON.parse(simInput) as Record<string, unknown>) : {};
      setSimResult({ value: await evaluateRule(selectedKey, mode, input) });
      toast.push(mode === 'simulate' ? 'Simulation completed' : 'Rule executed live', 'success');
    } catch (err) {
      setSimResult({ value: { error: failure(err, 'Failed') } });
      toast.push(failure(err, 'Evaluation failed'), 'error');
    } finally {
      setRunning(null);
    }
  };

  const validate = () => {
    if (!selectedKey) return;
    void withBusy(
      'validate',
      async () => {
        const valid = await validateRule(selectedKey);
        toast.push(
          valid ? 'Rule bundle valid' : 'Validation warnings returned',
          valid ? 'success' : 'warn',
        );
      },
      'Validation failed',
    );
  };

  const publish = () => {
    if (!selectedKey) return;
    void withBusy(
      'publish',
      async () => {
        const outcome = await publishRule(selectedKey);
        toast.push(
          outcome === 'pending'
            ? 'Submitted for approval. The rule goes live once a reviewer approves it.'
            : 'Business rule published',
          'success',
        );
        invalidateErpResources(LOGIC_KEY);
      },
      'Publish failed',
    );
  };

  const saveTable = () => {
    const name = draft.name.trim();
    if (!selectedKey || !name || draft.locked) return;
    const { id, version, session, doc, graph } = draft;
    void withBusy(
      'save',
      async () => {
        try {
          const stored = await saveDecisionTable(
            selectedKey,
            id,
            name,
            graph ? graphToJdm(graph) : gridToJdm(doc, name),
            version,
          );
          draft.saved(session, { name, doc, graph }, stored);
        } catch (err) {
          if (!id || !isVersionConflict(err)) throw err;
          invalidateErpResources(logicTablesKey(selectedKey));
          throw new Error(
            'Someone changed this table after you opened it. Open it again from the saved tables to see their version.',
          );
        }
        const noun = graph ? 'Decision tree' : 'Decision table';
        toast.push(id ? `${noun} updated` : `${noun} created`, 'success');
        invalidateErpResources(logicTablesKey(selectedKey));
      },
      'Could not save decision table',
    );
  };

  const removeTable = (table: DecisionTableRow) =>
    void withBusy(
      'delete',
      async () => {
        await deleteDecisionTable(table.id);
        setPendingDelete(null);
        if (draft.id === table.id) draft.startNew();
        toast.push(`${table.name || 'The decision table'} was deleted.`, 'success');
        invalidateErpResources(logicTablesKey(selectedKey));
      },
      'Could not delete decision table',
    );

  const toggleRuleSwitch = (key: string, enabled: boolean) =>
    void withBusy(
      'switch',
      async () => {
        await setRuleSwitch(key, enabled);
        toast.push(`${key} ${enabled ? 'enabled' : 'disabled'}`, 'success');
        invalidateErpResources(SETTINGS_INFO_KEY);
        invalidateErpResources(LOGIC_KEY);
      },
      'Could not update rule switch',
    );

  const restoreRevision = (revision: WorkflowRevision) => {
    if (!selectedKey) return;
    void withBusy(
      'restore',
      async () => {
        await restoreLogicRevision(selectedKey, revision.id);
        setPendingRestore(null);
        toast.push('Revision restored into draft', 'success');
        invalidateErpResources(LOGIC_KEY);
      },
      'Restore failed',
    );
  };

  const installTemplate = (template: LogicTemplate) =>
    void withBusy(
      'install',
      async () => {
        await installLogicTemplate(template.id);
        toast.push(`Installed ${template.name}`, 'success');
        invalidateErpResources(LOGIC_KEY);
      },
      'Install failed',
    );

  return (
    <ErpPage
      icon={Sliders}
      eyebrow="Workflows"
      title="Rules & decision tables"
      description="Author decision tables and decision trees, trace the path a scenario takes, simulate or execute business rules, toggle rule switches, and restore rule revisions."
      actions={
        <>
          <Btn
            variant="ghost"
            disabled={(busy && running !== 'validate') || !selectedKey}
            loading={running === 'validate'}
            icon={<CheckCircle2 aria-hidden="true" className="size-3.5" />}
            onClick={validate}
          >
            Validate
          </Btn>
          {mayPublish && (
            <Btn
              variant="primary"
              disabled={(busy && running !== 'publish') || !selectedKey}
              loading={running === 'publish'}
              icon={<Rocket aria-hidden="true" className="size-3.5" />}
              onClick={publish}
            >
              Publish
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Rule and section"
          align="end"
          start={
            <Field label="Business rule" className="max-w-md min-w-[min(18rem,100%)] flex-1" dense>
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={selectedKey}
                disabled={!catalog.data}
                onChange={(e) => selectRule(e.target.value)}
              >
                {rules.map((r) => (
                  <option key={r.key} value={r.key}>
                    {r.title} ({r.key})
                  </option>
                ))}
              </select>
            </Field>
          }
          end={
            <Segments<StudioTab>
              label="Logic studio section"
              value={tab}
              onChange={(next) => {
                const go = () => setTab(next, { push: true });
                if (draft.jsonPending) guard(go);
                else go();
              }}
              options={tabOptions}
            />
          }
        />

        <RuleCatalogGate catalog={catalog}>
          {tab === 'tables' && (
            <DecisionTablesTab
              session={draft.session}
              tables={tables.data}
              read={tables}
              editingId={draft.id}
              name={draft.name}
              doc={draft.doc}
              locked={draft.locked}
              readOnly={!mayEdit}
              busy={busy}
              saving={running === 'save'}
              onSelect={(table) => guard(() => draft.edit(table))}
              onNew={() => guard(startNew)}
              onDelete={setPendingDelete}
              onNameChange={draft.setName}
              onDocChange={draft.setDoc}
              onSave={saveTable}
              onServerEvaluate={
                draft.id ? (input) => evaluateDecisionTable(draft.id, input) : undefined
              }
              onJsonPending={draft.setJsonPending}
              listRef={tablesList}
              newRef={newTable}
              graph={draft.graph}
              onGraphChange={draft.setGraph}
              onNewTree={() => guard(draft.startTree)}
              onToTree={draft.toTree}
              onEvaluateDraft={
                // Only editors may evaluate what they drew; a reader's tree is
                // the saved one, decided as stored.
                mayEdit
                  ? (content, input) => evaluateDecisionDraft(selectedKey, content, input)
                  : draft.id
                    ? (_content, input) => evaluateDecisionTable(draft.id, input)
                    : undefined
              }
              scenario={treeScenario}
            />
          )}

          {tab === 'simulator' && (
            <SimulatorTab
              ruleKey={selectedKey}
              input={simInput}
              result={simResult}
              templates={ruleTemplates}
              definition={logicDetail.data}
              definitionRead={logicDetail}
              mayEdit={mayEdit}
              busy={busy}
              evaluating={running === 'simulate' || running === 'execute' ? running : null}
              onInput={setSimInput}
              onEvaluate={(mode) => void evaluate(mode)}
              onInstall={installTemplate}
            />
          )}

          {tab === 'revisions' && (
            <RevisionsTab
              ruleKey={selectedKey}
              revisions={revisions.data}
              read={revisions}
              mayEdit={mayEdit}
              busy={busy}
              onRestore={setPendingRestore}
            />
          )}

          {tab === 'switches' && (
            <RuleSwitchesTab
              rules={rules.filter((rule) => hasRuleSwitch(rule.key))}
              switches={ruleSwitches}
              read={settingsInfo}
              mayConfigure={mayConfigure}
              busy={busy}
              onToggle={toggleRuleSwitch}
            />
          )}
        </RuleCatalogGate>
      </ErpStack>
      <ConfirmDialog
        open={pendingRestore !== null}
        title={`Restore v${pendingRestore?.version ?? ''} into the draft?`}
        body="The rule's current draft is replaced by this revision. Publish afterwards to make it live."
        confirmLabel="Restore to draft"
        busy={busy}
        onConfirm={() => pendingRestore && restoreRevision(pendingRestore)}
        onClose={() => setPendingRestore(null)}
      />
      <ConfirmDialog
        open={pendingDelete !== null}
        title={`Delete ${pendingDelete?.name || 'this decision table'}?`}
        body="It is removed from this business rule's saved decision tables."
        confirmLabel="Delete table"
        busy={busy}
        onConfirm={() => pendingDelete && removeTable(pendingDelete)}
        onClose={() => setPendingDelete(null)}
      />
      {prompt}
    </ErpPage>
  );
}
