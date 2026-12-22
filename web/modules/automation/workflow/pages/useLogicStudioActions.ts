import { useState, type MutableRefObject } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { graphToJdm } from '../decision-graph/graph';
import { gridToJdm } from '../decision-table/jdm';
import type { DecisionTableDoc } from '../decision-table/model';
import type { useTableDraft } from '../decision-table/useTableDraft';
import { isCustomRule, type LogicTemplate } from '../lib/logicCatalog';
import { broadcastAutomationChange } from '../lib/automationCatalog';
import { isVersionConflict, type WorkflowRevision } from '../lib/workflowApi';
import {
  DECISION_TABLES_ALL_KEY,
  deleteDecisionTable,
  evaluateRule,
  installLogicTemplate,
  LOGIC_KEY,
  logicTablesKey,
  parseValidationReport,
  publishRule,
  requestLogicLiveRestore,
  restoreLogicRevision,
  saveDecisionTable,
  setRuleSwitch,
  SETTINGS_INFO_KEY,
  validateRule,
  type DecisionTableRow,
  type EvaluateMode,
  type ValidationReport,
} from '../lib/logicStudio';

export type StudioAction =
  | 'validate'
  | 'publish'
  | EvaluateMode
  | 'save'
  | 'delete'
  | 'switch'
  | 'restore'
  | 'live-restore'
  | 'install'
  | 'create-custom';

const failure = (err: unknown, fallback: string) => (err instanceof Error ? err.message : fallback);

/** Owns Logic Studio mutations, busy lock, validation diagnostics, and dialog state. */
export function useLogicStudioActions({
  selectedKey,
  draft,
  draftRule,
  simInput,
  setChosenKey,
  setTab,
  setSimResult,
  setValidationReport,
}: {
  readonly selectedKey: string;
  readonly draft: ReturnType<typeof useTableDraft>;
  readonly draftRule: MutableRefObject<{ readonly chosen: string; readonly rule: string } | null>;
  readonly simInput: string;
  readonly setChosenKey: (key: string) => void;
  readonly setTab: (tab: 'tables') => void;
  readonly setSimResult: (result: { readonly value: unknown } | null) => void;
  readonly setValidationReport: (report: ValidationReport | null) => void;
}) {
  const toast = useToast();
  const [running, setRunning] = useState<StudioAction | null>(null);
  const [pendingDelete, setPendingDelete] = useState<DecisionTableRow | null>(null);
  const [pendingRestore, setPendingRestore] = useState<WorkflowRevision | null>(null);
  const [pendingLiveRestore, setPendingLiveRestore] = useState<WorkflowRevision | null>(null);
  const [publishOpen, setPublishOpen] = useState(false);
  const [createCustomOpen, setCreateCustomOpen] = useState(false);

  const withBusy = async (
    action: StudioAction,
    work: () => Promise<void>,
    fallback: string,
  ): Promise<boolean> => {
    setRunning(action);
    try {
      await work();
      return true;
    } catch (err) {
      toast.push(failure(err, fallback), 'error');
      return false;
    } finally {
      setRunning(null);
    }
  };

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
        const report = parseValidationReport(await validateRule(selectedKey));
        setValidationReport(report);
        const warningCount = report.issues.filter((i) => i.severity === 'warning').length;
        toast.push(
          !report.valid
            ? 'Validation failed — inspect diagnostics below'
            : warningCount > 0
              ? `Valid with ${warningCount} lint warning${warningCount === 1 ? '' : 's'}`
              : 'Rule bundle valid',
          !report.valid ? 'warn' : warningCount > 0 ? 'warn' : 'success',
        );
      },
      'Validation failed',
    );
  };

  const createCustomTable = (logicKey: string, name: string, doc: DecisionTableDoc) =>
    withBusy(
      'create-custom',
      async () => {
        const jdm = gridToJdm(doc, name);
        const stored = await saveDecisionTable(logicKey, '', name, jdm);
        setCreateCustomOpen(false);
        toast.push(`Custom table "${name}" created`, 'success');
        invalidateErpResources(LOGIC_KEY);
        invalidateErpResources(DECISION_TABLES_ALL_KEY);
        broadcastAutomationChange('decision_table', stored.id);
        draftRule.current = { chosen: logicKey, rule: logicKey };
        setChosenKey(logicKey);
        setTab('tables');
        setValidationReport(null);
        draft.edit({
          id: stored.id,
          name,
          content: jdm,
          state: 'draft',
          version: stored.version,
        });
      },
      'Could not create custom decision table',
    );

  const publish = (summary?: string) => {
    if (!selectedKey) return;
    void withBusy(
      'publish',
      async () => {
        try {
          const outcome = await publishRule(selectedKey, summary);
          setPublishOpen(false);
          setValidationReport(null);
          toast.push(
            outcome === 'pending'
              ? 'Submitted for approval. The rule goes live once a reviewer approves it.'
              : 'Business rule published',
            'success',
          );
          invalidateErpResources(LOGIC_KEY);
          invalidateErpResources(DECISION_TABLES_ALL_KEY);
          broadcastAutomationChange('logic', selectedKey);
        } catch (err) {
          if (err instanceof ErpApiError && err.status === 422 && err.details) {
            const report = parseValidationReport(err.details);
            if (!report.valid || report.issues.length > 0 || report.checks.length > 0) {
              setValidationReport(report);
              setPublishOpen(false);
            }
          }
          throw err;
        }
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
        setValidationReport(null);
        toast.push(id ? `${noun} updated` : `${noun} created`, 'success');
        invalidateErpResources(logicTablesKey(selectedKey));
        invalidateErpResources(DECISION_TABLES_ALL_KEY);
        broadcastAutomationChange('decision_table', id || selectedKey);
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
        setValidationReport(null);
        toast.push(`${table.name || 'The decision table'} was deleted.`, 'success');
        invalidateErpResources(logicTablesKey(selectedKey));
        invalidateErpResources(DECISION_TABLES_ALL_KEY);
        if (isCustomRule(selectedKey)) invalidateErpResources(LOGIC_KEY);
        broadcastAutomationChange('decision_table', table.id);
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
        broadcastAutomationChange('logic', key);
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
        broadcastAutomationChange('logic', selectedKey);
      },
      'Restore failed',
    );
  };

  const requestLiveRestore = (revision: WorkflowRevision) => {
    if (!selectedKey) return;
    void withBusy(
      'live-restore',
      async () => {
        await requestLogicLiveRestore(
          selectedKey,
          revision.id,
          `Live rollback to v${revision.version} from ERP Logic Studio`,
        );
        setPendingLiveRestore(null);
        toast.push(`Requested live rollback to v${revision.version}`, 'success');
        invalidateErpResources(LOGIC_KEY);
        broadcastAutomationChange('logic', selectedKey);
      },
      'Live rollback request failed',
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

  return {
    running,
    busy: running !== null,
    pendingDelete,
    setPendingDelete,
    pendingRestore,
    setPendingRestore,
    pendingLiveRestore,
    setPendingLiveRestore,
    publishOpen,
    setPublishOpen,
    createCustomOpen,
    setCreateCustomOpen,
    evaluate,
    validate,
    createCustomTable,
    publish,
    saveTable,
    removeTable,
    toggleRuleSwitch,
    restoreRevision,
    requestLiveRestore,
    installTemplate,
  };
}
