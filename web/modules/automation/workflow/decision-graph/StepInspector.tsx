import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Notice, TextInput } from '@linearbits/sdk/ui';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { DecisionTableGrid } from '../decision-table/DecisionTableGrid';
import type { TableProblem } from '../decision-table/problems';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import type { DecisionGraph, GraphNode, SwitchNode, TableNode } from './graph';
import { canRemove } from './graphEdit';
import { NextStep, type LinkStep } from './NextStep';
import { SplitFields } from './SplitFields';
import { ValueRows } from './ValueRows';

const ABOUT: Readonly<Record<GraphNode['kind'], string>> = {
  request: 'What the rule is told comes in here and goes to the first step.',
  response: 'Whatever arrives here is the answer of the rule.',
  switch: 'Sends the rule one way or another. The ways are read from the top.',
  table: 'Answers with the row that fits.',
  expression: 'Sets values: answers of the rule, or something worked out for the steps after it.',
};

interface Problems {
  readonly problems: readonly TableProblem[];
  readonly goTo?: TableProblem | null | undefined;
  readonly onArrived?: (() => void) | undefined;
}

function TableStep({
  step,
  words,
  roles,
  matched,
  problems,
  goTo,
  onArrived,
  onChange,
}: Problems & {
  readonly step: TableNode;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly matched: ReadonlySet<string> | undefined;
  readonly onChange: (step: TableNode) => void;
}) {
  if (!step.table) {
    return (
      <Notice
        badge="Read only"
        badgeTone="warning"
        title="This table stays as it is stored"
        description={`It works, but this page has no way to show it: ${step.reason ?? 'its cells are computed'}. The steps around it can be changed.`}
      />
    );
  }
  return (
    <>
      <DecisionTableGrid
        doc={step.table}
        words={words}
        roles={roles}
        matched={matched}
        problems={problems}
        goTo={goTo}
        onArrived={onArrived}
        onChange={(table) => onChange({ ...step, table })}
      />
      <ErpSwitch
        label="Pass on what came in"
        hint="On: the next step can also read everything this table was given. Off: only its answers go on."
        checked={step.passThrough}
        onChange={(passThrough) => onChange({ ...step, passThrough })}
      />
    </>
  );
}

/**
 * The chosen step of a decision tree, ready to change: its name, the step that
 * comes next, and by kind the ways of a split, the values it sets or the rows
 * of its table. Every change goes to `onChange` as the whole step.
 */
export function StepInspector({
  step,
  graph,
  words,
  roles,
  matched,
  onChange,
  onLink,
  onRemoveBranch,
  onDelete,
  ...problems
}: Problems & {
  readonly step: GraphNode;
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  /** Rows of this table that decided in the last try. */
  readonly matched?: ReadonlySet<string> | undefined;
  readonly onChange: (step: GraphNode) => void;
  readonly onLink: LinkStep;
  readonly onRemoveBranch: (step: SwitchNode, branchId: string) => void;
  readonly onDelete: (step: GraphNode) => void;
}) {
  return (
    <ErpStack tight>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{ABOUT[step.kind]}</p>
      <div className="flex flex-wrap items-end gap-2">
        <Field label="Name of the step" className="min-w-[min(12rem,100%)] flex-1" dense>
          <TextInput
            value={step.name}
            onChange={(event) => onChange({ ...step, name: event.target.value })}
          />
        </Field>
        {step.kind !== 'switch' && step.kind !== 'response' && (
          <div className="min-w-[min(12rem,100%)] flex-1">
            <NextStep graph={graph} source={step.id} label="Then go to" onLink={onLink} />
          </div>
        )}
        {canRemove(graph, step) && (
          <Btn
            size="sm"
            variant="quiet"
            aria-label={`Delete ${step.name}`}
            title="Delete the step"
            icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => onDelete(step)}
          />
        )}
      </div>
      {step.kind === 'switch' && (
        <SplitFields
          step={step}
          graph={graph}
          words={words}
          roles={roles}
          onChange={onChange}
          onRemoveBranch={onRemoveBranch}
          onLink={onLink}
        />
      )}
      {step.kind === 'expression' && (
        <ValueRows step={step} words={words} roles={roles} onChange={onChange} />
      )}
      {step.kind === 'table' && (
        <TableStep
          {...problems}
          step={step}
          words={words}
          roles={roles}
          matched={matched}
          onChange={onChange}
        />
      )}
    </ErpStack>
  );
}
