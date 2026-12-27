import { useEffect, useRef, type ReactNode } from 'react';
import { PencilIcon, Table2Icon } from 'lucide-react';
import { Btn, EmptyState, Notice } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpStack, ErpSwitch, focusSectionHeading } from '@erp/components/PageKit';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import { erpModulePath } from '@erp/erpPaths';
import { rowPlace } from '../decision-table/decidingRows';
import type { RuleProblem } from '../decision-table/ruleProblems';
import type { TableDraft } from '../decision-table/useTableDraft';
import type { DecisionTableRow } from '../lib/logicStudio';
import { tablesNotInUse } from '../lib/ruleBundle';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { isSwitchedOff } from '../lib/ruleStanding';
import type { Whose } from './LogicDecider';
import { LogicExamples } from './LogicExamples';
import { LogicHowItWorks } from './LogicHowItWorks';
import { LogicLeftoverTables } from './LogicLeftoverTables';
import { LogicRuleEditor, RULE_EDITOR, type EditedKind } from './LogicRuleEditor';
import {
  LogicRunningRule,
  LogicStoredDraft,
  RULE_DRAFT,
  RULE_RUNNING,
  RunningNow,
} from './LogicRunningRule';
import type { RuleActions } from './useLogicStudioActions';
import type { RuleReads } from './useLogicStudioReads';
import { isCurrent, type RuleTry, type TriedRule } from './useRuleTry';

const APPROVAL_ROUTE = 'approval.route';

/** An approval chain is asked before the routing rule: whoever changes the rule has to know. */
export function ChainsComeFirst({ mayOpen }: { readonly mayOpen: boolean }) {
  return (
    <Notice
      compact
      badge="Good to know"
      badgeTone="default"
      title="An approval chain comes before this rule"
      description="Where an approval chain covers a record, its steps say who approves, and this rule is not asked. It decides for the records no chain covers."
      actions={
        mayOpen && (
          <ButtonLink to={erpModulePath('workflow', 'approval-chains')} size="xs">
            See the approval chains
          </ButtonLink>
        )
      }
    />
  );
}

/** Whether the ERP asks the rule at all, for the few it can do without. */
function AskThisRule({
  reads: { asked, running },
  standing,
  maySwitch,
  settling,
  actions,
}: {
  readonly reads: RuleReads;
  readonly standing: Whose['standing'];
  readonly maySwitch: boolean;
  readonly settling: boolean;
  readonly actions: RuleActions;
}) {
  const said = isSwitchedOff(standing)
    ? 'Switched off: the ERP decides without it. What you wrote is kept.'
    : running?.example
      ? 'Your own version decides once you publish one.'
      : asked
        ? 'The version in use decides.'
        : 'The standard version is not asked. Your own version decides once you publish one.';
  return (
    <ErpSwitch
      label="Ask this rule"
      hint={maySwitch ? said : `${said} Somebody who may set up workflows can change this.`}
      checked={asked}
      busy={actions.running === 'switch' || settling}
      disabled={!maySwitch}
      onChange={(on) => void actions.switchRule(on)}
    />
  );
}

/** A table to write on from: its name and what it stores. */
export type WriteFrom = Pick<DecisionTableRow, 'name' | 'content'>;

/**
 * The rule itself, and how it works. Until somebody changes it, what runs now
 * is read out in words; from then on the company's version is edited here, with
 * what runs under it. Tables no step reads are shown as what they are.
 */
export function DecisionTablesTab({
  ruleKey,
  kind,
  when,
  reads,
  words,
  ruleWords,
  roles,
  draft,
  stored,
  rule,
  standing,
  mine,
  unpublished,
  mayEdit,
  maySwitch,
  mayOpenChains,
  found,
  blockers,
  showBlockers,
  goTo,
  lastTry,
  actions,
  onWrite,
  onGo,
  onArrived,
  onSave,
  onCheck,
  onDiscard,
}: Whose & {
  readonly ruleKey: string;
  readonly kind: EditedKind;
  readonly when: string;
  readonly reads: RuleReads;
  readonly words: RuleVocabulary;
  readonly ruleWords: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly draft: TableDraft;
  /** The company's table as it is on the server. */
  readonly stored: DecisionTableRow | undefined;
  /** The rule this page is about: what is written, or else what runs. Null when there is none. */
  readonly rule: TriedRule | null;
  readonly mayEdit: boolean;
  readonly maySwitch: boolean;
  readonly mayOpenChains: boolean;
  readonly found: readonly RuleProblem[];
  readonly blockers: readonly RuleProblem[];
  readonly showBlockers: boolean;
  readonly goTo: RuleProblem | null;
  readonly lastTry: RuleTry | null;
  readonly actions: RuleActions;
  /** Opens the editor on a copy of what runs, or on it as a tree; without one, on a new rule. */
  readonly onWrite: (from?: WriteFrom, shape?: 'tree') => void;
  readonly onGo: (problem: RuleProblem) => void;
  readonly onArrived: () => void;
  readonly onSave: () => void;
  readonly onCheck: () => void;
  readonly onDiscard: () => void;
}) {
  const leftovers = useRef<HTMLDivElement>(null);
  const bundle = reads.bundle.data ?? null;
  const { running, asked } = reads;
  const unused = bundle ? tablesNotInUse(bundle) : [];
  const nothing = !stored && (running?.from ?? 'nothing') === 'nothing';
  const settling = reads.bundle.loading;
  const last = lastTry && isCurrent(lastTry, rule) ? lastTry : null;
  /** What runs, for somebody who may make a version of their own of it. */
  const toChange = mayEdit && !draft.open && !stored ? running?.version?.tables[0] : undefined;

  useEffect(() => {
    if (!goTo?.leftovers) return;
    leftovers.current?.focus();
    onArrived();
  }, [goTo, onArrived]);

  const showTable = () => {
    if (toChange) onWrite(toChange);
    else {
      focusSectionHeading(
        draft.open ? RULE_EDITOR : stored && running?.from !== 'here' ? RULE_DRAFT : RULE_RUNNING,
      );
    }
  };
  const makeTree = () => {
    if (toChange) return onWrite(toChange, 'tree');
    draft.toTree();
    focusSectionHeading(RULE_EDITOR);
  };
  const mayBranch = rule !== null && !rule.graph && !rule.locked && (draft.open || toChange);

  let written: ReactNode;
  if (draft.open) {
    written = (
      <>
        <LogicRuleEditor
          title={kind === 'built-in' ? 'Your version' : 'The rule'}
          kind={kind}
          draft={draft}
          words={words}
          roles={roles}
          found={found}
          blockers={blockers}
          showBlockers={showBlockers}
          goTo={goTo}
          lastTry={lastTry}
          running={actions.running}
          onGo={onGo}
          onArrived={onArrived}
          onSave={onSave}
          onCheck={onCheck}
          onDiscard={onDiscard}
        />
        {running &&
          running.from !== 'nothing' &&
          (running.from !== 'here' || draft.id === '' || draft.unsaved) && (
            <RunningNow running={running} words={words} asked={asked} />
          )}
      </>
    );
  } else if (nothing || !running) {
    written = (
      <EmptyState
        className="py-10"
        icon={<Table2Icon />}
        title="This rule says nothing yet"
        hint={
          mayEdit
            ? 'Write down when it applies and what then happens. Nothing is decided until you publish it.'
            : 'Nobody has written it yet.'
        }
        action={
          mayEdit && (
            <Btn
              variant="primary"
              icon={<PencilIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => onWrite()}
            >
              Write the rule
            </Btn>
          )
        }
      />
    );
  } else {
    const apart = stored !== undefined && running.from !== 'here';
    written = (
      <>
        <LogicRunningRule
          running={running}
          words={words}
          asked={asked}
          note={
            toChange
              ? 'Change it to make a version of your own. It decides nothing until you publish it.'
              : undefined
          }
          onChange={toChange && (() => onWrite(toChange))}
          trace={apart ? undefined : last?.trace}
          goTo={apart ? null : goTo}
          onArrived={onArrived}
        />
        {apart && (
          <LogicStoredDraft
            content={stored.content}
            words={words}
            trace={last?.trace}
            goTo={goTo}
            onArrived={onArrived}
          />
        )}
      </>
    );
  }

  return (
    <ErpStack>
      {ruleKey === APPROVAL_ROUTE && <ChainsComeFirst mayOpen={mayOpenChains} />}
      {bundle?.switch && (
        <AskThisRule
          reads={reads}
          standing={standing}
          maySwitch={maySwitch}
          settling={settling}
          actions={actions}
        />
      )}
      <LogicHowItWorks
        when={when}
        kind={kind}
        standing={standing}
        mine={mine}
        unpublished={unpublished}
        bundle={bundle}
        rule={rule}
        runningSteps={
          running && !running.example && running.from !== 'here'
            ? running.version?.nodes
            : undefined
        }
        standard={reads.standard}
        words={words}
        ruleWords={ruleWords}
        last={last}
        settling={settling}
        mayEdit={mayEdit}
        way={draft.open ? 'go' : toChange ? 'change' : 'see'}
        actions={actions}
        onShow={showTable}
        onBranch={mayBranch ? makeTree : undefined}
        onShowRow={(row) => onGo(rowPlace(row))}
      />
      {written}
      <LogicLeftoverTables
        tables={unused}
        words={words}
        busy={actions.busy}
        sectionRef={leftovers}
        onDelete={mayEdit ? actions.removeTable : undefined}
      />
      {mayEdit && (
        <LogicExamples
          templates={reads.ruleTemplates}
          busy={actions.busy}
          another={running?.example ?? false}
          replaces={draft.open || stored !== undefined}
          onInstall={actions.installTemplate}
          onRename={actions.renameTemplate}
          onDelete={actions.removeTemplate}
        />
      )}
      {bundle && (
        <WhereUsedPanel kind="rule" id={ruleKey} title="Where this rule is used" compact />
      )}
    </ErpStack>
  );
}
