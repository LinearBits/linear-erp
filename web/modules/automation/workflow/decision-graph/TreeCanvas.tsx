import { useMemo, useState } from 'react';
import {
  Controls,
  MarkerType,
  ReactFlow,
  type Edge,
  type EdgeChange,
  type NodeChange,
} from '@xyflow/react';
import { CanvasDotBackground } from '@erp/components/workflowCanvas/canvasDotGrid';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { DecisionGraph } from './graph';
import { canRemove, connect, removeNode, replaceNode } from './graphEdit';
import { STEP_NODE_TYPES, type StepCard } from './GraphNodes';
import { EMPTY_PATH, type TracePath, type TraceStep } from './trace';
import type { StepProblem } from './treeProblems';
import '@erp/components/canvas.css';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const PRO_OPTIONS = { hideAttribution: true } as const;
const FIT_OPTIONS = { padding: 0.2, maxZoom: 1 } as const;
const DELETE_KEYS = ['Delete', 'Backspace'];
const ARROW = { type: MarkerType.ArrowClosed, width: 16, height: 16 } as const;

const NO_PROBLEMS: readonly StepProblem[] = [];

type Size = { readonly width: number; readonly height: number };
type Sizes = Readonly<Record<string, Size>>;

const sameSizes = (was: Sizes, sized: Sizes) =>
  Object.entries(sized).every(
    ([id, size]) => was[id]?.width === size.width && was[id]?.height === size.height,
  );

/** The tree as a picture whose steps can be moved, linked and taken away. */
export function TreeCanvas({
  graph,
  words,
  problems = NO_PROBLEMS,
  trace = null,
  path = EMPTY_PATH,
  selectedId = null,
  onSelect,
  onChange,
}: {
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  readonly problems?: readonly StepProblem[] | undefined;
  /** The steps the last try went through; null when nothing was tried on this tree. */
  readonly trace?: readonly TraceStep[] | null | undefined;
  readonly path?: TracePath | undefined;
  readonly selectedId?: string | null | undefined;
  readonly onSelect?: ((id: string | null) => void) | undefined;
  /** Absent where the picture is only looked at. */
  readonly onChange?: ((next: DecisionGraph) => void) | undefined;
}) {
  const editable = onChange !== undefined;
  // The canvas measures each card once; handing it back keeps the library from
  // hiding and measuring every card again whenever the nodes change (each drag).
  const [measured, setMeasured] = useState<Sizes>({});
  const nodes: StepCard[] = useMemo(() => {
    const flagged = new Map(
      problems.flatMap((problem) => (problem.nodeId ? [[problem.nodeId, problem.message]] : [])),
    );
    return graph.nodes.map((step) => {
      const ran = trace?.find((other) => other.nodeId === step.id);
      return {
        id: step.id,
        type: 'step',
        position: step.position,
        selected: step.id === selectedId,
        deletable: editable && canRemove(graph, step),
        ...(measured[step.id] ? { measured: measured[step.id] } : {}),
        data: {
          step,
          words,
          ran: trace ? ran !== undefined : undefined,
          taken: ran?.branches,
          problem: flagged.get(step.id),
        },
      };
    });
  }, [graph, words, problems, trace, selectedId, editable, measured]);

  const edges: Edge[] = useMemo(
    () =>
      graph.edges.map((edge) => {
        const followed = path.edges.has(edge.id);
        return {
          id: edge.id,
          source: edge.source,
          target: edge.target,
          sourceHandle: edge.branch ?? null,
          deletable: editable,
          animated: followed,
          markerEnd: ARROW,
          ...(followed ? { style: { stroke: 'var(--good)', strokeWidth: 2.5 } } : {}),
          ...(trace && !followed ? { style: { opacity: 0.35 } } : {}),
        };
      }),
    [graph.edges, path, trace, editable],
  );

  const onNodesChange = (changes: NodeChange<StepCard>[]) => {
    let next = graph;
    let chosen = selectedId;
    const sized: Record<string, Size> = {};
    for (const change of changes) {
      if (change.type === 'dimensions' && change.dimensions) {
        sized[change.id] = change.dimensions;
      } else if (change.type === 'select') {
        // The step left can be named after the one chosen instead of it.
        if (change.selected) chosen = change.id;
        else if (change.id === chosen) chosen = null;
      } else if (change.type === 'position' && change.position) {
        const step = next.nodes.find((node) => node.id === change.id);
        if (step) next = replaceNode(next, { ...step, position: change.position });
      } else if (change.type === 'remove') {
        next = removeNode(next, change.id);
        if (change.id === chosen) chosen = null;
      }
    }
    if (Object.keys(sized).length > 0) {
      setMeasured((was) => (sameSizes(was, sized) ? was : { ...was, ...sized }));
    }
    if (chosen !== selectedId) onSelect?.(chosen);
    if (next !== graph) onChange?.(next);
  };

  const onEdgesChange = (changes: EdgeChange[]) => {
    const removed = new Set(changes.filter((c) => c.type === 'remove').map((c) => c.id));
    if (removed.size === 0) return;
    onChange?.({ ...graph, edges: graph.edges.filter((edge) => !removed.has(edge.id)) });
  };

  return (
    <div
      className="h-[28rem] overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2"
      data-testid="decision-tree-canvas"
    >
      <ReactFlow<StepCard, Edge>
        style={FLOW_STYLE}
        className="erp-canvas h-full w-full"
        nodes={nodes}
        edges={edges}
        nodeTypes={STEP_NODE_TYPES}
        onNodesChange={onNodesChange}
        onEdgesChange={onEdgesChange}
        onConnect={(link) =>
          onChange?.(connect(graph, link.source, link.target, link.sourceHandle))
        }
        onPaneClick={() => onSelect?.(null)}
        fitView
        fitViewOptions={FIT_OPTIONS}
        minZoom={0.25}
        maxZoom={1.5}
        nodesDraggable={editable}
        nodesConnectable={editable}
        edgesReconnectable={false}
        deleteKeyCode={editable ? DELETE_KEYS : null}
        connectionRadius={36}
        nodeDragThreshold={2}
        zoomOnDoubleClick={false}
        proOptions={PRO_OPTIONS}
        aria-label="Picture of the decision tree"
      >
        <CanvasDotBackground />
        <Controls showInteractive={false} position="bottom-left" />
      </ReactFlow>
    </div>
  );
}
