import { useEffect, useMemo, useRef, useState } from 'react';
import { BracesIcon, GitForkIcon, Table2Icon } from 'lucide-react';
import {
  announce,
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
} from '@linearbits/sdk/ui';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { countOf } from '@erp/kit/format';
import { UndoLine } from '../decision-table/UndoLine';
import { firstField, firstTable } from '../lib/newRule';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import type { DecisionGraph, GraphNode, GraphNodeKind } from './graph';
import {
  connect,
  deletedBy,
  disconnect,
  linkFrom,
  newNode,
  removeBranch,
  removeNode,
  replaceNode,
  stepsInOrder,
} from './graphEdit';
import { StepInspector } from './StepInspector';
import { EMPTY_PATH, tracePath, type TraceStep } from './trace';
import { TreeCanvas } from './TreeCanvas';
import type { StepProblem } from './treeProblems';
import { treeWords } from './treeWords';

const ADDABLE: readonly {
  readonly kind: GraphNodeKind;
  readonly label: string;
  readonly icon: typeof Table2Icon;
}[] = [
  { kind: 'switch', label: 'Add a split', icon: GitForkIcon },
  { kind: 'table', label: 'Add a table', icon: Table2Icon },
  { kind: 'expression', label: 'Set values', icon: BracesIcon },
];

/** The last try: the tree it was made on, and the steps it went through. */
export interface TreeRun {
  readonly on: DecisionGraph;
  readonly trace: readonly TraceStep[];
}

const NO_PROBLEMS: readonly StepProblem[] = [];

/** The graph with `kind` added after `selected`, linked to it when its exit is free. */
function withStep(
  graph: DecisionGraph,
  kind: GraphNodeKind,
  selected: GraphNode | null,
  words: RuleVocabulary,
): { readonly graph: DecisionGraph; readonly step: GraphNode } {
  const anchor = selected?.position ?? { x: 320, y: 200 };
  const step = newNode(
    kind,
    { x: anchor.x + 300, y: anchor.y + 40 },
    {
      field: firstField(words)?.path ?? 'amount',
      answer: words.answers[0]?.path ?? 'result',
      table: firstTable(words),
    },
  );
  const next: DecisionGraph = { ...graph, nodes: [...graph.nodes, step] };
  if (!selected || selected.kind === 'response') return { graph: next, step };
  const free =
    selected.kind === 'switch'
      ? selected.branches.find((branch) => !linkFrom(graph, selected.id, branch.id))?.id
      : undefined;
  const open = selected.kind === 'switch' ? free !== undefined : !linkFrom(graph, selected.id);
  return { graph: open ? connect(next, selected.id, step.id, free) : next, step };
}

/**
 * The decision tree editor: the steps drawn as they follow each other, and the
 * chosen step's settings. The last try lights up the way it took.
 */
export function DecisionGraphEditor({
  graph,
  words,
  roles,
  problems = NO_PROBLEMS,
  run,
  goTo,
  onArrived,
  onChange,
}: {
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly problems?: readonly StepProblem[] | undefined;
  readonly run?: TreeRun | null | undefined;
  /** The problem to move to; `onArrived` clears it. */
  readonly goTo?: StepProblem | null | undefined;
  readonly onArrived?: (() => void) | undefined;
  readonly onChange: (next: DecisionGraph) => void;
}) {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // The tree before something was deleted, offered back until something else changes.
  const [deleted, setDeleted] = useState<{
    readonly before: DecisionGraph;
    readonly after: DecisionGraph;
    readonly text: string;
    readonly chosen: string | null;
  } | null>(null);
  const inspector = useRef<HTMLElement>(null);
  useFocusRescue(inspector);
  const known = useMemo(() => treeWords(graph, words), [graph, words]);
  const trace = run?.on === graph ? run.trace : null;
  const path = useMemo(() => (trace ? tracePath(graph, trace) : EMPTY_PATH), [graph, trace]);
  const selected = graph.nodes.find((node) => node.id === selectedId) ?? null;
  const change = (next: DecisionGraph) => {
    if (next === graph) return;
    const text = deletedBy(graph, next);
    if (text) {
      setDeleted({ before: graph, after: next, text, chosen: selectedId });
      announce(text);
    }
    onChange(next);
  };

  useEffect(() => {
    if (!goTo) return;
    if (goTo.nodeId) setSelectedId(goTo.nodeId);
    if (goTo.cell) return;
    inspector.current?.focus();
    onArrived?.();
  }, [goTo, onArrived]);

  const add = (kind: GraphNodeKind) => {
    const added = withStep(graph, kind, selected, words);
    change(added.graph);
    setSelectedId(added.step.id);
    announce(`${added.step.name} was added`);
  };

  return (
    <ErpStack tight>
      <ErpToolbar
        label="Steps of the tree"
        start={ADDABLE.map(({ kind, label, icon: Icon }) => (
          <Btn
            key={kind}
            size="xs"
            icon={<Icon aria-hidden="true" className="size-3" />}
            onClick={() => add(kind)}
            title={selected ? `After ${selected.name}` : undefined}
          >
            {label}
          </Btn>
        ))}
        end={
          problems.length > 0 ? (
            <Chip tone="warn" icon={null}>
              {countOf(problems.length, 'thing')} to finish
            </Chip>
          ) : (
            <Chip tone="good" icon={null}>
              Complete
            </Chip>
          )
        }
      />
      <TreeCanvas
        graph={graph}
        words={known}
        problems={problems}
        trace={trace}
        path={path}
        selectedId={selectedId}
        onSelect={setSelectedId}
        onChange={change}
      />
      <section
        ref={inspector}
        tabIndex={-1}
        aria-label="The chosen step"
        className={cn(
          focusRing,
          'space-y-3 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]',
        )}
      >
        {deleted?.after === graph && (
          <UndoLine
            text={deleted.text}
            onUndo={() => {
              onChange(deleted.before);
              setSelectedId(deleted.chosen);
            }}
          />
        )}
        <Field label="Step to change" className="max-w-xs" dense>
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={selected?.id ?? ''}
            onChange={(event) => setSelectedId(event.target.value || null)}
          >
            <option value="">Choose a step…</option>
            {stepsInOrder(graph).map((node) => (
              <option key={node.id} value={node.id}>
                {node.name}
              </option>
            ))}
          </select>
        </Field>
        {selected ? (
          <StepInspector
            key={selected.id}
            step={selected}
            graph={graph}
            words={known}
            roles={roles}
            matched={path.rows.get(selected.id)}
            problems={problems.flatMap((problem) =>
              problem.nodeId === selected.id && problem.cell ? [problem.cell] : [],
            )}
            goTo={goTo?.nodeId === selected.id ? goTo.cell : null}
            onArrived={onArrived}
            onChange={(step) => change(replaceNode(graph, step))}
            onLink={(source, branch, target) =>
              change(
                target ? connect(graph, source, target, branch) : disconnect(graph, source, branch),
              )
            }
            onRemoveBranch={(step, branchId) => change(removeBranch(graph, step, branchId))}
            onDelete={(step) => {
              change(removeNode(graph, step.id));
              setSelectedId(null);
            }}
          />
        ) : (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Choose a step here or in the picture. In the picture you can also draw a line from the
            dot on a step&apos;s right to the step that comes next.
          </p>
        )}
      </section>
    </ErpStack>
  );
}
