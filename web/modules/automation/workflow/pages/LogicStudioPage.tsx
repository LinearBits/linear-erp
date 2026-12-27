import { useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2Icon, PlusIcon, RocketIcon, SlidersIcon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useModuleTitle } from '@erp/components/registryContext';
import { STARTER_SCENARIO } from '../decision-graph/graphEdit';
import { gridToJdm } from '../decision-table/jdm';
import { useTableDraft } from '../decision-table/useTableDraft';
import { useAutomationChangeSync } from '../lib/automationCatalog';
import { groupByModule } from '../lib/logicCatalog';
import {
  evaluateDecisionDraft,
  evaluateDecisionTable,
  hasRuleSwitch,
  type ValidationReport,
} from '../lib/logicStudio';
import { CreateCustomTableSheet } from './CreateCustomTableSheet';
import { DecisionTablesTab } from './DecisionTablesTab';
import { ExecutionsTab } from './LogicExecutionsTab';
import { LogicStudioDialogs } from './LogicStudioDialogs';
import { RevisionsTab, RuleSwitchesTab, SimulatorTab } from './LogicStudioTabs';
import { RuleCatalogGate } from './RuleCatalogGate';
import { useLogicStudioActions } from './useLogicStudioActions';
import { useLogicStudioReads } from './useLogicStudioReads';
import { rowIssuesFromReport, ValidationDiagnostics } from './ValidationDiagnostics';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';

type StudioTab = 'tables' | 'simulator' | 'revisions' | 'executions' | 'switches';
const STUDIO_TABS: readonly StudioTab[] = [
  'tables',
  'simulator',
  'revisions',
  'executions',
  'switches',
];
const DEFAULT_SIM_INPUT = '{\n  "amount": 250,\n  "quantity": 3\n}';

/**
 * `/erp/workflow/logic-studio`: one business rule at a time — its decision
 * tables in a visual grid, a simulator that evaluates or executes it, its
 * revisions (draft restore & live rollback), recent executions, and rule switches.
 */
export default function LogicStudioPage() {
  const moduleTitle = useModuleTitle();
  const can = useErpCan();
  const mayEdit = can('workflowlogic:edit');
  const mayPublish = can('workflowlogic:publish');
  const mayConfigure = can('workflows:configure');
  const [chosenKey, setChosenKey] = useQueryParam('rule', '');
  const [tab, setTab] = useQueryParam<StudioTab>('tab', 'tables', { allowed: STUDIO_TABS });
  const [startWith, setStartWith] = useQueryParam('new', '');
  const [simInput, setSimInput] = useState(DEFAULT_SIM_INPUT);
  const [simResult, setSimResult] = useState<{ readonly value: unknown } | null>(null);
  const [validationReport, setValidationReport] = useState<ValidationReport | null>(null);
  const draft = useTableDraft();
  const { guard, prompt } = useUnsavedChanges(draft.dirty, {
    body: 'The decision table in the editor has changes that are not saved.',
  });
  const tablesList = useRef<HTMLDivElement>(null);
  const newTable = useRef<HTMLButtonElement>(null);
  useFocusRescue(tablesList, { fallback: newTable });
  useAutomationChangeSync();

  const {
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
  } = useLogicStudioReads(chosenKey, tab === 'revisions', tab === 'executions');

  const actions = useLogicStudioActions({
    selectedKey,
    draft,
    draftRule,
    simInput,
    setChosenKey,
    setTab: (next) => setTab(next),
    setSimResult,
    setValidationReport,
  });

  const tabOptions: readonly SegmentOption<StudioTab>[] = [
    { value: 'tables', label: 'Decision tables', count: tables.data?.length },
    { value: 'simulator', label: 'Simulator & templates' },
    { value: 'revisions', label: 'Revisions' },
    { value: 'executions', label: 'Executions' },
    { value: 'switches', label: 'Rule switches' },
  ];

  const { startNew, startTree } = draft;
  useEffect(() => {
    const last = draftRule.current;
    draftRule.current = { chosen: chosenKey, rule: selectedKey };
    if (last === null || last.rule === selectedKey) return;
    startNew();
    setSimResult(null);
    setValidationReport(null);
  }, [chosenKey, selectedKey, startNew, draftRule]);

  const ruleGroups = useMemo(() => groupByModule(rules), [rules]);
  const existingKeys = useMemo(() => new Set(rules.map((r) => r.key)), [rules]);
  const rowIssues = useMemo(() => rowIssuesFromReport(validationReport), [validationReport]);

  useEffect(() => {
    if (!startWith) return;
    if (startWith === 'custom') {
      setStartWith('');
      if (mayEdit) actions.setCreateCustomOpen(true);
      return;
    }
    if (startWith !== 'tree' || !selectedKey) return;
    setStartWith('');
    if (mayEdit) startTree();
  }, [startWith, selectedKey, mayEdit, startTree, setStartWith, actions]);

  const selectedRule = rules.find((r) => r.key === selectedKey);
  const ruleSample = useMemo(() => {
    if (!selectedRule) return undefined;
    if (Object.keys(selectedRule.sample).length > 0) return selectedRule.sample;
    if (selectedRule.inputs.length > 0) {
      return Object.fromEntries(selectedRule.inputs.map((field) => [field, '']));
    }
    return selectedRule.sample;
  }, [selectedRule]);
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
      setValidationReport(null);
    });

  return (
    <ErpPage
      size="full"
      icon={SlidersIcon}
      eyebrow="Workflows"
      title="Rules & decision tables"
      description="Author decision tables and decision trees, trace the path a scenario takes, simulate or execute business rules, toggle rule switches, inspect executions, and restore rule revisions."
      actions={
        <>
          {mayEdit && (
            <Btn
              variant="ghost"
              disabled={actions.busy}
              icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => guard(() => actions.setCreateCustomOpen(true))}
            >
              New custom table
            </Btn>
          )}
          <Btn
            variant="ghost"
            disabled={(actions.busy && actions.running !== 'validate') || !selectedKey}
            loading={actions.running === 'validate'}
            icon={<CheckCircle2Icon aria-hidden="true" className="size-3.5" />}
            onClick={actions.validate}
          >
            Validate
          </Btn>
          {mayPublish && (
            <Btn
              variant="primary"
              disabled={(actions.busy && actions.running !== 'publish') || !selectedKey}
              loading={actions.running === 'publish'}
              icon={<RocketIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => actions.setPublishOpen(true)}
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
                {selectedKey && !existingKeys.has(selectedKey) && (
                  <option value={selectedKey}>{selectedKey}</option>
                )}
                {ruleGroups.map((group) => (
                  <optgroup
                    key={group.module}
                    label={group.module === 'custom' ? 'Custom tables' : moduleTitle(group.module)}
                  >
                    {group.rules.map((r) => (
                      <option key={r.key} value={r.key}>
                        {r.title} ({r.key})
                      </option>
                    ))}
                  </optgroup>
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

        {validationReport && (
          <ValidationDiagnostics
            report={validationReport}
            onDismiss={() => setValidationReport(null)}
          />
        )}

        {selectedKey && (
          <WhereUsedPanel kind="rule" id={selectedKey} title="Where this rule is used" compact />
        )}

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
              busy={actions.busy}
              saving={actions.running === 'save'}
              onSelect={(table) => guard(() => draft.edit(table))}
              onNew={() => guard(startNew)}
              onDelete={actions.setPendingDelete}
              onNameChange={draft.setName}
              onDocChange={draft.setDoc}
              onSave={actions.saveTable}
              onServerEvaluate={
                mayEdit && selectedKey
                  ? (input) =>
                      evaluateDecisionDraft(
                        selectedKey,
                        draft.locked
                          ? draft.locked.content
                          : gridToJdm(draft.doc, draft.name.trim() || 'Draft'),
                        input,
                      )
                  : draft.id
                    ? (input) => evaluateDecisionTable(draft.id, input)
                    : undefined
              }
              onJsonPending={draft.setJsonPending}
              listRef={tablesList}
              newRef={newTable}
              graph={draft.graph}
              onGraphChange={draft.setGraph}
              onNewTree={() => guard(draft.startTree)}
              onToTree={draft.toTree}
              onEvaluateDraft={
                mayEdit
                  ? (content, input) => evaluateDecisionDraft(selectedKey, content, input)
                  : draft.id
                    ? (_content, input) => evaluateDecisionTable(draft.id, input)
                    : undefined
              }
              scenario={treeScenario}
              inputFields={selectedRule?.inputs}
              outputFields={selectedRule?.outputs}
              rowIssues={rowIssues}
            />
          )}

          {tab === 'simulator' && (
            <SimulatorTab
              ruleKey={selectedKey}
              sample={ruleSample}
              input={simInput}
              result={simResult}
              templates={ruleTemplates}
              definition={logicDetail.data}
              definitionRead={logicDetail}
              mayEdit={mayEdit}
              busy={actions.busy}
              evaluating={
                actions.running === 'simulate' || actions.running === 'execute'
                  ? actions.running
                  : null
              }
              onInput={setSimInput}
              onEvaluate={(mode) => void actions.evaluate(mode)}
              onInstall={actions.installTemplate}
            />
          )}

          {tab === 'revisions' && (
            <RevisionsTab
              ruleKey={selectedKey}
              revisions={revisions.data}
              read={revisions}
              mayEdit={mayEdit}
              mayPublish={mayPublish}
              busy={actions.busy}
              onRestore={actions.setPendingRestore}
              onLiveRestore={actions.setPendingLiveRestore}
            />
          )}

          {tab === 'executions' && (
            <ExecutionsTab ruleKey={selectedKey} executions={executions.data} read={executions} />
          )}

          {tab === 'switches' && (
            <RuleSwitchesTab
              rules={rules.filter((rule) => hasRuleSwitch(rule.key))}
              switches={ruleSwitches}
              read={settingsInfo}
              mayConfigure={mayConfigure}
              busy={actions.busy}
              onToggle={actions.toggleRuleSwitch}
            />
          )}
        </RuleCatalogGate>
      </ErpStack>
      <LogicStudioDialogs
        ruleKey={selectedKey}
        busy={actions.busy}
        pendingRestore={actions.pendingRestore}
        pendingLiveRestore={actions.pendingLiveRestore}
        pendingDelete={actions.pendingDelete}
        publishOpen={actions.publishOpen}
        onConfirmRestore={actions.restoreRevision}
        onCloseRestore={() => actions.setPendingRestore(null)}
        onConfirmLiveRestore={actions.requestLiveRestore}
        onCloseLiveRestore={() => actions.setPendingLiveRestore(null)}
        onConfirmDelete={actions.removeTable}
        onCloseDelete={() => actions.setPendingDelete(null)}
        onConfirmPublish={actions.publish}
        onClosePublish={() => actions.setPublishOpen(false)}
      />
      <CreateCustomTableSheet
        open={actions.createCustomOpen}
        busy={actions.running === 'create-custom'}
        existingKeys={existingKeys}
        onCreate={actions.createCustomTable}
        onClose={() => actions.setCreateCustomOpen(false)}
      />
      {prompt}
    </ErpPage>
  );
}
