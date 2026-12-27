import { CheckCircle2Icon, GitForkIcon, SaveIcon, Table2Icon, Undo2Icon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { DecisionGraphEditor, type TreeRun } from '../decision-graph/DecisionGraphEditor';
import { isSingleTable } from '../decision-graph/graph';
import { treeProblems, type StepProblem } from '../decision-graph/treeProblems';
import { treeWords } from '../decision-graph/treeWords';
import { DecisionTableEditor, TableSettings } from '../decision-table/DecisionTableEditor';
import type { DecisionTableDoc } from '../decision-table/model';
import type { TableProblem } from '../decision-table/problems';
import type { RuleProblem } from '../decision-table/ruleProblems';
import { StoredTableView } from '../decision-table/StoredTableView';
import type { TableDraft } from '../decision-table/useTableDraft';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { matchedRows } from '../lib/ruleTrials';
import { LogicProblems } from './LogicProblems';
import type { StudioAction } from './useLogicStudioActions';
import type { RuleTry } from './useRuleTry';

/** Where the editor is on the page, for the focus when it opens. */
export const RULE_EDITOR = 'rule-editor';

/** The kind of rule the editor holds, for what it asks and calls things. */
export type EditedKind = 'hook' | 'custom' | 'built-in';

const NAMES: Readonly<Record<EditedKind, { readonly label: string; readonly hint: string }>> = {
  hook: {
    label: 'Name of the rule',
    hint: 'People read it when the rule stops them.',
  },
  custom: { label: 'Name of the table', hint: 'Workflows list it by this name.' },
  'built-in': { label: 'Name of your version', hint: '' },
};

const cellsOf = (problems: readonly RuleProblem[]) =>
  problems.flatMap((problem): TableProblem[] => (problem.cell ? [problem.cell] : []));
const stepsOf = (problems: readonly RuleProblem[]) =>
  problems.flatMap((problem): StepProblem[] => (problem.step ? [problem.step] : []));

/** The only table of a tree that is one table, so it can go back to the grid. */
function tableOnly(draft: TableDraft): DecisionTableDoc | null {
  if (!draft.graph || !isSingleTable(draft.graph)) return null;
  const node = draft.graph.nodes.find((step) => step.kind === 'table');
  return node?.kind === 'table' ? node.table : null;
}

/**
 * The company's own version of a rule while it is written: its name, its table
 * or tree, and saving it. What keeps it from being saved is listed once
 * somebody tries to, each with the way to its place.
 */
export function LogicRuleEditor({
  title,
  kind,
  draft,
  words,
  roles,
  found,
  blockers,
  showBlockers,
  goTo,
  lastTry,
  running,
  onGo,
  onArrived,
  onSave,
  onCheck,
  onDiscard,
}: {
  readonly title: string;
  readonly kind: EditedKind;
  readonly draft: TableDraft;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  /** What the server found in the saved rule. */
  readonly found: readonly RuleProblem[];
  /** What keeps the rule from being saved. */
  readonly blockers: readonly RuleProblem[];
  readonly showBlockers: boolean;
  /** The problem to move to; `onArrived` clears it. */
  readonly goTo: RuleProblem | null;
  readonly lastTry: RuleTry | null;
  readonly running: StudioAction | null;
  readonly onGo: (problem: RuleProblem) => void;
  readonly onArrived: () => void;
  readonly onSave: () => void;
  readonly onCheck: () => void;
  readonly onDiscard: () => void;
}) {
  const { graph } = draft;
  const busy = running !== null;
  const alone = tableOnly(draft);
  const named = NAMES[kind];
  const treeRun: TreeRun | null =
    graph && lastTry?.graph === graph ? { on: graph, trace: lastTry.trace } : null;
  const matched = !graph && lastTry?.doc === draft.doc ? matchedRows(lastTry.trace) : undefined;

  return (
    <ErpSection
      id="rule-editor"
      domId={RULE_EDITOR}
      title={title}
      collapsible={false}
      resetKeys={[draft.session]}
      landmark
      padded
      actions={
        draft.locked ? undefined : graph ? (
          alone && (
            <Btn
              size="xs"
              variant="ghost"
              icon={<Table2Icon aria-hidden="true" className="size-3" />}
              onClick={() => draft.toTable(alone)}
            >
              Show it as a table
            </Btn>
          )
        ) : (
          <Btn
            size="xs"
            variant="ghost"
            icon={<GitForkIcon aria-hidden="true" className="size-3" />}
            title="Put this table into a decision tree, to split the way and add more tables"
            onClick={draft.toTree}
          >
            Turn it into a tree
          </Btn>
        )
      }
    >
      <ErpStack tight>
        {draft.locked ? (
          <StoredTableView key={draft.session} locked={draft.locked} />
        ) : (
          <>
            {(kind !== 'built-in' || draft.doc.hitPolicy === 'collect') && (
              <TableSettings
                name={draft.name}
                nameLabel={named.label}
                nameHint={named.hint || undefined}
                doc={graph ? null : draft.doc}
                severalRows={kind === 'custom'}
                onNameChange={draft.setName}
                onChange={draft.setDoc}
              />
            )}
            {graph ? (
              <DecisionGraphEditor
                key={draft.session}
                graph={graph}
                words={words}
                roles={roles}
                problems={[...treeProblems(graph, treeWords(graph, words)), ...stepsOf(found)]}
                run={treeRun}
                goTo={goTo?.step}
                onArrived={onArrived}
                onChange={draft.setGraph}
              />
            ) : (
              <DecisionTableEditor
                key={draft.session}
                name={draft.name}
                doc={draft.doc}
                words={words}
                roles={roles}
                matched={matched}
                problems={cellsOf(found)}
                goTo={goTo?.cell}
                onArrived={onArrived}
                onChange={draft.setDoc}
                onJsonPending={draft.setJsonPending}
              />
            )}
          </>
        )}
        {showBlockers && blockers.length > 0 && (
          <LogicProblems problems={blockers} label="Before you can save" onGo={onGo} />
        )}
        {!draft.locked && (
          <ErpToolbar
            label="Your version"
            start={
              <>
                <Btn
                  variant="primary"
                  disabled={(busy && running !== 'save') || !draft.unsaved}
                  loading={running === 'save'}
                  icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
                  onClick={onSave}
                >
                  Save
                </Btn>
                <Btn
                  variant="ghost"
                  disabled={busy && running !== 'check'}
                  loading={running === 'check'}
                  icon={<CheckCircle2Icon aria-hidden="true" className="size-3.5" />}
                  onClick={onCheck}
                >
                  {draft.unsaved ? 'Save and check' : 'Check it'}
                </Btn>
              </>
            }
            end={
              draft.unsaved && (
                <Btn
                  variant="quiet"
                  disabled={busy}
                  icon={<Undo2Icon aria-hidden="true" className="size-3.5" />}
                  onClick={onDiscard}
                >
                  Discard changes
                </Btn>
              )
            }
          />
        )}
      </ErpStack>
    </ErpSection>
  );
}
