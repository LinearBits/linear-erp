import { useEffect, useRef, type ReactNode } from 'react';
import { PencilIcon, Table2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Notice } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { WhereUsedPanel } from '@erp/components/WhereUsedPanel';
import { erpModulePath } from '@erp/erpPaths';
import { RuleInWords } from '../decision-table/RuleInWords';
import type { RuleProblem } from '../decision-table/ruleProblems';
import type { TableDraft } from '../decision-table/useTableDraft';
import type { LogicTemplate } from '../lib/logicCatalog';
import type { DecisionTableRow } from '../lib/logicStudio';
import { tablesInUse, tablesNotInUse, type RuleBundle, type RuleStep } from '../lib/ruleBundle';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { LogicExamples } from './LogicExamples';
import { LogicLeftoverTables } from './LogicLeftoverTables';
import { LogicRuleEditor, type EditedKind } from './LogicRuleEditor';
import { LogicRunningRule, RunningNow } from './LogicRunningRule';
import type { RuleActions } from './useLogicStudioActions';
import type { RunningRule } from './useLogicStudioReads';
import type { RuleTry } from './useRuleTry';

const APPROVAL_ROUTE = 'approval.route';
const EDGES: ReadonlySet<string> = new Set(['logic-input', 'logic-output']);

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

/** The steps of a rule the ERP works through, with the one the table decides. */
function Steps({ steps }: { readonly steps: readonly RuleStep[] }) {
  const shown = steps.filter((step) => !EDGES.has(step.type));
  if (shown.length < 2) return null;
  return (
    <div className="space-y-1.5">
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        The ERP works through these steps. The marked one is decided by the table here.
      </p>
      <ol aria-label="Steps of the rule" className="m-0 flex list-none flex-wrap gap-1.5 p-0">
        {shown.map((step, index) => (
          <li key={step.id}>
            <Chip tone={step.type === 'decision-table' ? 'accent' : 'default'} icon={null}>
              {index + 1}. {step.name}
            </Chip>
          </li>
        ))}
      </ol>
    </div>
  );
}

/**
 * The rule itself. Until somebody changes it, what runs now is read out in
 * words; from then on the company's version is edited here, with what runs
 * under it. Tables no step reads are shown as what they are.
 */
export function DecisionTablesTab({
  ruleKey,
  kind,
  bundle,
  running,
  words,
  roles,
  draft,
  asked,
  mayEdit,
  maySwitch,
  mayOpenChains,
  templates,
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
}: {
  readonly ruleKey: string;
  readonly kind: EditedKind;
  /** Null for a rule of the company's own nobody saved yet. */
  readonly bundle: RuleBundle | null;
  readonly running: RunningRule | null;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly draft: TableDraft;
  /** Whether the company has the rule asked; undefined when it cannot be switched or is not known. */
  readonly asked: boolean | undefined;
  readonly mayEdit: boolean;
  readonly maySwitch: boolean;
  readonly mayOpenChains: boolean;
  readonly templates: readonly LogicTemplate[];
  readonly found: readonly RuleProblem[];
  readonly blockers: readonly RuleProblem[];
  readonly showBlockers: boolean;
  readonly goTo: RuleProblem | null;
  readonly lastTry: RuleTry | null;
  readonly actions: RuleActions;
  /** Opens the editor on a copy of what runs; without one, on a new rule. */
  readonly onWrite: (from?: { readonly name: string; readonly content: unknown }) => void;
  readonly onGo: (problem: RuleProblem) => void;
  readonly onArrived: () => void;
  readonly onSave: () => void;
  readonly onCheck: () => void;
  readonly onDiscard: () => void;
}) {
  const leftovers = useRef<HTMLDivElement>(null);
  const unused = bundle ? tablesNotInUse(bundle) : [];
  const stored: DecisionTableRow | undefined =
    bundle?.source === 'company' ? tablesInUse(bundle)[0] : undefined;
  const nothing = !stored && (running?.from ?? 'nothing') === 'nothing';

  useEffect(() => {
    if (!goTo?.leftovers) return;
    leftovers.current?.focus();
    onArrived();
  }, [goTo, onArrived]);

  let rule: ReactNode;
  if (draft.open) {
    rule = (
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
    rule = (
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
    rule = (
      <>
        <LogicRunningRule
          running={running}
          words={words}
          asked={asked}
          note={
            mayEdit
              ? stored
                ? undefined
                : 'Change it to make a version of your own. It decides nothing until you publish it.'
              : undefined
          }
          onChange={mayEdit && !stored ? (name, content) => onWrite({ name, content }) : undefined}
        />
        {stored && running.from !== 'here' && (
          <ErpSection
            id="rule-draft"
            title="A draft that decides nothing yet"
            collapsible={false}
            landmark
            padded
          >
            <RuleInWords content={stored.content} words={words} label="The draft in words" />
          </ErpSection>
        )}
      </>
    );
  }

  return (
    <ErpStack>
      {ruleKey === APPROVAL_ROUTE && <ChainsComeFirst mayOpen={mayOpenChains} />}
      {asked !== undefined && (
        <ErpSwitch
          label="Ask this rule"
          hint={
            !asked
              ? 'Switched off: the ERP decides without it. What you wrote is kept.'
              : running?.example
                ? 'Your own version decides once you publish one.'
                : 'The version in use decides.'
          }
          checked={asked}
          busy={actions.running === 'switch'}
          disabled={!maySwitch}
          onChange={(on) => void actions.switchRule(on)}
        />
      )}
      {bundle && <Steps steps={bundle.steps} />}
      {rule}
      <LogicLeftoverTables
        tables={unused}
        words={words}
        busy={actions.busy}
        sectionRef={leftovers}
        onDelete={mayEdit ? actions.removeTable : undefined}
      />
      {mayEdit && (
        <LogicExamples
          templates={templates}
          busy={actions.busy}
          another={running?.example ?? false}
          replaces={draft.open || stored !== undefined}
          onInstall={actions.installTemplate}
        />
      )}
      {bundle && (
        <WhereUsedPanel kind="rule" id={ruleKey} title="Where this rule is used" compact />
      )}
    </ErpStack>
  );
}
