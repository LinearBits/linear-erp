import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { draftContent, type TableDraft } from '../decision-table/useTableDraft';
import { broadcastAutomationChange } from '../lib/automationCatalog';
import { isCustomRule, isHookRule, type LogicTemplate } from '../lib/logicCatalog';
import {
  DECISION_TABLES_ALL_KEY,
  deleteDecisionTable,
  deleteLogicTemplate,
  evaluateRule,
  installLogicTemplate,
  LOGIC_KEY,
  LOGIC_TEMPLATES_KEY,
  logicExecutionsKey,
  parseValidationReport,
  publishRule,
  renameLogicTemplate,
  requestLogicLiveRestore,
  restoreLogicRevision,
  restoreRuleSteps,
  saveDecisionTable,
  saveRuleSteps,
  setRuleSwitch,
  validateRule,
  type DecisionTableRow,
  type ValidationReport,
} from '../lib/logicStudio';
import { standingOf, type RuleBundle } from '../lib/ruleBundle';
import { deleteRuleDraft, fetchRuleBundle, unpublishRule } from '../lib/ruleGuide';
import { isOnlyExample, isSwitchedOff } from '../lib/ruleStanding';
import { withoutStep, type StepLine } from '../lib/ruleSteps';
import { errorMessage, isVersionConflict, type WorkflowRevision } from '../lib/workflowApi';

export type StudioAction =
  | 'save'
  | 'check'
  | 'publish'
  | 'turn-off'
  | 'delete'
  | 'switch'
  | 'restore'
  | 'live-restore'
  | 'install'
  | 'rename-template'
  | 'delete-template'
  | 'execute'
  | 'steps'
  | `step:${string}`;

const CHANGED_ELSEWHERE =
  'Somebody saved this rule after you opened it. Discard your changes to see their version, then make yours again.';
const STEPS_CHANGED_ELSEWHERE =
  'Somebody changed the steps of this rule after you opened it. They stand here as they are now. Look at them, then try again.';

/** What to say when it is done: plainly, or as something to look at. */
type Outcome = string | readonly [message: string, tone: 'warn'];

/** What the rule's publish checks found, when that is why it was refused. */
function refusedReport(err: unknown): ValidationReport | null {
  if (!(err instanceof ErpApiError) || err.status !== 422 || !err.details) return null;
  const report = parseValidationReport(err.details);
  return report.checks.length > 0 || report.issues.length > 0 ? report : null;
}

/** Everything the pages of one rule change, one thing at a time. Each answers whether it was done. */
export function useLogicStudioActions({
  ruleKey,
  draft,
  bundle,
  onReport,
}: {
  readonly ruleKey: string;
  readonly draft: TableDraft;
  /** The rule as it was read last; null for one nobody saved yet. */
  readonly bundle: RuleBundle | null | undefined;
  /** The server's findings about the saved rule; null when they no longer hold. */
  readonly onReport: (report: ValidationReport | null) => void;
}) {
  const toast = useToast();
  const [running, setRunning] = useState<StudioAction | null>(null);
  const own = isHookRule(ruleKey) || isCustomRule(ruleKey);
  const switchedOff = bundle ? isSwitchedOff(bundle) : false;

  const perform = async (
    action: StudioAction,
    work: () => Promise<Outcome>,
    fallback: string,
  ): Promise<boolean> => {
    setRunning(action);
    try {
      const outcome = await work();
      if (typeof outcome === 'string') toast.push(outcome, 'success');
      else toast.push(...outcome);
      return true;
    } catch (err) {
      toast.push(errorMessage(err, fallback), 'error');
      return false;
    } finally {
      setRunning(null);
    }
  };

  const changed = (kind: 'logic' | 'decision_table', id: string) => {
    invalidateErpResources(LOGIC_KEY);
    invalidateErpResources(DECISION_TABLES_ALL_KEY);
    broadcastAutomationChange(kind, id);
  };

  const store = async (): Promise<void> => {
    const { id, version, session, doc, graph } = draft;
    const name = draft.name.trim();
    try {
      const stored = await saveDecisionTable(ruleKey, id, name, draftContent(draft), version);
      draft.saved(session, { name, doc, graph }, stored);
      onReport(null);
      changed('decision_table', stored.id || id);
    } catch (err) {
      if (!isVersionConflict(err)) throw err;
      invalidateErpResources(LOGIC_KEY);
      throw new Error(id ? CHANGED_ELSEWHERE : errorMessage(err, CHANGED_ELSEWHERE), {
        cause: err,
      });
    }
  };

  const save = () =>
    perform(
      'save',
      async () => {
        await store();
        return 'Saved as a draft. It decides nothing until you publish it.';
      },
      'Could not save the rule.',
    );

  /** Saves what is not saved, then asks the server what would stop the rule from being published. */
  const check = () =>
    perform(
      'check',
      async () => {
        if (draft.unsaved) await store();
        const report = await validateRule(ruleKey);
        onReport(report);
        return report.valid
          ? 'Checked. The rule can be published.'
          : ['Checked. Something has to be put right before it can be published.', 'warn'];
      },
      'Could not check the rule.',
    );

  /** Saves what is not saved, then publishes it; what stops it goes to `onReport`. */
  const publish = (summary: string) =>
    perform(
      'publish',
      async () => {
        if (draft.unsaved) await store();
        try {
          const outcome = await publishRule(ruleKey, summary);
          onReport(null);
          changed('logic', ruleKey);
          if (outcome === 'pending') {
            return 'Sent for approval. It decides once somebody else approves it.';
          }
          if (switchedOff) return 'Published. It decides once “Ask this rule” is on.';
          return own
            ? 'Published. The rule is on and decides from now on.'
            : 'Published. Your version decides from now on.';
        } catch (err) {
          const report = refusedReport(err);
          if (!report) throw err;
          onReport(report);
          throw new Error(
            'It was not published: something in the rule has to be put right first.',
            {
              cause: err,
            },
          );
        }
      },
      'Could not publish the rule.',
    );

  const turnOff = () =>
    perform(
      'turn-off',
      async () => {
        await unpublishRule(ruleKey);
        changed('logic', ruleKey);
        return own
          ? 'The rule is off and decides nothing. What you wrote is kept.'
          : 'Your version no longer decides. What you wrote is kept as a draft.';
      },
      'Could not turn the rule off.',
    );

  const deleteRule = () =>
    perform(
      'delete',
      async () => {
        await deleteRuleDraft(ruleKey);
        draft.close();
        onReport(null);
        changed('logic', ruleKey);
        return own ? 'The rule was deleted.' : 'Your draft was deleted.';
      },
      own ? 'Could not delete the rule.' : 'Could not delete your draft.',
    );

  const removeTable = (table: DecisionTableRow) =>
    perform(
      'delete',
      async () => {
        await deleteDecisionTable(table.id);
        if (draft.id === table.id) draft.close();
        onReport(null);
        changed('decision_table', table.id);
        return `${table.name || 'The table'} was deleted.`;
      },
      'Could not delete the table.',
    );

  const switchRule = (on: boolean) =>
    perform(
      'switch',
      async () => {
        await setRuleSwitch(bundle?.switch?.flag ?? '', on);
        changed('logic', ruleKey);
        return on
          ? 'The rule is asked from now on.'
          : 'The rule is not asked. The ERP decides without it.';
      },
      'Could not change the switch.',
    );

  /**
   * Changes the steps of the draft. The table goes with them, so what is
   * written there is saved first, and the steps are read again after that.
   */
  const changeSteps = async (change: (rule: RuleBundle) => Promise<void>): Promise<boolean> => {
    const written = draft.unsaved;
    if (written) await store();
    const rule = written ? await fetchRuleBundle(ruleKey) : bundle;
    if (!rule) throw new Error('This rule has no steps to change.');
    try {
      await change(rule);
    } catch (err) {
      if (!isVersionConflict(err)) throw err;
      invalidateErpResources(LOGIC_KEY);
      throw new Error(STEPS_CHANGED_ELSEWHERE, { cause: err });
    }
    onReport(null);
    changed('logic', ruleKey);
    return !written && rule.source !== 'company' && isOnlyExample(standingOf(rule));
  };

  /** What a change of the steps comes to: a draft, which for an example holds rows nobody wrote. */
  const inTheDraft = (what: string, copied: boolean): Outcome =>
    copied
      ? [
          `${what} Your draft now holds the rows of the example too: go through them before you publish it.`,
          'warn',
        ]
      : `${what} It counts once you publish the rule.`;

  const leaveOut = (step: StepLine) =>
    perform(
      `step:${step.type}`,
      async () =>
        inTheDraft(
          `“${step.title}” is left out.`,
          await changeSteps(async ({ steps, graph, graphVersion }) => {
            // The first save of the table may have given the steps other ids.
            const there =
              steps.find((other) => other.id === step.id) ??
              steps.find((other) => other.type === step.type);
            if (there) await saveRuleSteps(ruleKey, withoutStep(graph, there.id), graphVersion);
          }),
        ),
      'Could not leave the step out.',
    );

  /** Has a step the ERP comes with run again. What else is left out stays out. */
  const putBack = (step: StepLine) =>
    perform(
      `step:${step.type}`,
      async () =>
        inTheDraft(
          `“${step.title}” is back.`,
          await changeSteps((rule) =>
            restoreRuleSteps(
              ruleKey,
              rule.missingSteps
                .filter((other) => other.optional && other.type !== step.type)
                .map((other) => other.type),
              rule.graphVersion,
            ),
          ),
        ),
      'Could not put the step back.',
    );

  const restoreSteps = () =>
    perform(
      'steps',
      async () =>
        inTheDraft(
          'The standard steps are back.',
          await changeSteps((rule) => restoreRuleSteps(ruleKey, [], rule.graphVersion)),
        ),
      'Could not put the standard steps back.',
    );

  const restoreRevision = (revision: WorkflowRevision) =>
    perform(
      'restore',
      async () => {
        await restoreLogicRevision(ruleKey, revision.id);
        draft.close();
        onReport(null);
        changed('logic', ruleKey);
        return `Version ${revision.version} is in the editor. Publish it to put it into use.`;
      },
      'Could not open that version.',
    );

  const requestLiveRestore = (revision: WorkflowRevision, waits: boolean) =>
    perform(
      'live-restore',
      async () => {
        await requestLogicLiveRestore(ruleKey, revision.id, `Back to version ${revision.version}`);
        changed('logic', ruleKey);
        if (waits) {
          return `Sent for approval. Version ${revision.version} decides once somebody else approves it.`;
        }
        return switchedOff
          ? `Version ${revision.version} is published again. It decides once “Ask this rule” is on.`
          : `Version ${revision.version} decides again.`;
      },
      'Could not put that version back into use.',
    );

  const installTemplate = (template: LogicTemplate) =>
    perform(
      'install',
      async () => {
        await installLogicTemplate(template.id);
        draft.close();
        onReport(null);
        changed('logic', ruleKey);
        return `${template.name} is in the editor. Publish it to put it into use.`;
      },
      'Could not use that example.',
    );

  const renameTemplate = (template: LogicTemplate, name: string) =>
    perform(
      'rename-template',
      async () => {
        await renameLogicTemplate(template.id, name);
        invalidateErpResources(LOGIC_TEMPLATES_KEY);
        return `Renamed to "${name.trim()}".`;
      },
      'Could not rename that example.',
    );

  const removeTemplate = (template: LogicTemplate) =>
    perform(
      'delete-template',
      async () => {
        await deleteLogicTemplate(template.id);
        invalidateErpResources(LOGIC_TEMPLATES_KEY);
        return `Deleted "${template.name}".`;
      },
      'Could not delete that example.',
    );

  /** Asks the version in use, for real: its steps do what they do, and the run is kept. */
  const execute = (told: Readonly<Record<string, unknown>>) =>
    perform(
      'execute',
      async () => {
        await evaluateRule(ruleKey, 'execute', { ...told });
        invalidateErpResources(logicExecutionsKey(ruleKey));
        return 'Done. The run is under “What it decided”.';
      },
      'The rule could not be run.',
    );

  return {
    running,
    busy: running !== null,
    save,
    check,
    publish,
    turnOff,
    deleteRule,
    removeTable,
    switchRule,
    leaveOut,
    putBack,
    restoreSteps,
    restoreRevision,
    requestLiveRestore,
    installTemplate,
    renameTemplate,
    removeTemplate,
    execute,
  };
}

export type RuleActions = ReturnType<typeof useLogicStudioActions>;
