import { useMemo, useState } from 'react';
import {
  Controls,
  MarkerType,
  ReactFlow,
  type Connection,
  type Edge,
  type EdgeChange,
  type NodeChange,
} from '@xyflow/react';
import {
  BracesIcon,
  GitForkIcon,
  PlayIcon,
  SaveIcon,
  Table2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, Notice, TextArea, TextInput } from '@linearbits/sdk/ui';
import { CanvasDotBackground } from '@/lib/canvas/canvasDotGrid';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { countOf } from '@erp/kit/format';
import { scenarioInput } from '../decision-table/ScenarioTest';
import { JsonBlock } from '../components/JsonBlock';
import {
  graphProblems,
  graphToJdm,
  type DecisionGraph,
  type GraphNode,
  type GraphNodeKind,
} from './graph';
import { connect, newNode, removeBranch, removeNode, replaceNode } from './graphEdit';
import { STEP_NODE_TYPES, type StepCard } from './GraphNodes';
import { StepInspector } from './StepInspector';
import { EMPTY_PATH, readExplanation, tracePath, type DecisionExplanation } from './trace';
import { TraceSteps } from './TraceSteps';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const PRO_OPTIONS = { hideAttribution: true } as const;
const FIT_OPTIONS = { padding: 0.2, maxZoom: 1 } as const;
const DELETE_KEYS = ['Delete', 'Backspace'];
const ARROW = { type: MarkerType.ArrowClosed, width: 16, height: 16 } as const;

const ADDABLE: readonly {
  readonly kind: GraphNodeKind;
  readonly label: string;
  readonly icon: typeof Table2Icon;
}[] = [
  { kind: 'switch', label: 'Switch', icon: GitForkIcon },
  { kind: 'table', label: 'Table', icon: Table2Icon },
  { kind: 'expression', label: 'Expression', icon: BracesIcon },
];

/** Where a scenario run stands: the answer and the tree it was run on. */
interface ScenarioRun {
  readonly on: DecisionGraph;
  readonly answer: DecisionExplanation | null;
  readonly error: string | null;
}

/**
 * The decision tree editor: the tree's steps on a canvas (a switch sends the
 * request down a branch, tables and expressions answer it), the selected
 * step's settings, what keeps the tree from running, and a scenario that runs
 * the tree as drawn on the server and lights up the path it took: the steps
 * that ran, the branches followed and the rows that matched.
 */
export function DecisionGraphEditor({
  name,
  onNameChange,
  graph,
  onChange,
  readOnly,
  onSave,
  busy,
  saving,
  saveLabel,
  initialScenario,
  inputFields,
  outputFields,
  onEvaluate,
}: {
  readonly name: string;
  readonly onNameChange: (next: string) => void;
  readonly graph: DecisionGraph;
  readonly onChange: (next: DecisionGraph) => void;
  /** The caller may try the tree but not change what is stored. */
  readonly readOnly: boolean;
  readonly onSave?: (() => void) | undefined;
  readonly busy: boolean;
  readonly saving: boolean;
  readonly saveLabel: string;
  readonly initialScenario: Readonly<Record<string, unknown>>;
  readonly inputFields?: readonly string[] | undefined;
  readonly outputFields?: readonly string[] | undefined;
  /** Evaluates the document as drawn (unsaved) with the input, answering with its trace. */
  /** Decides a scenario on the tree as drawn; absent, scenarios cannot be run here. */
  readonly onEvaluate?:
    | ((content: unknown, input: Record<string, unknown>) => Promise<unknown>)
    | undefined;
}) {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [scenario, setScenario] = useState(() => JSON.stringify(initialScenario, null, 2));
  const [run, setRun] = useState<ScenarioRun | null>(null);
  const [testing, setTesting] = useState(false);

  const problems = useMemo(() => graphProblems(graph), [graph]);
  const writeError = useMemo(() => {
    try {
      graphToJdm(graph);
      return null;
    } catch (err) {
      return err instanceof Error ? err.message : String(err);
    }
  }, [graph]);
  const current = run && run.on === graph && run.answer ? run.answer : null;
  const path = useMemo(
    () => (current ? tracePath(graph, current.trace) : EMPTY_PATH),
    [current, graph],
  );
  const selected = graph.nodes.find((n) => n.id === selectedId) ?? null;
  const input = scenarioInput(scenario);

  // The canvas measures each card once; handing it back keeps the library from
  // hiding and measuring every card again whenever the nodes change (each drag).
  const [measured, setMeasured] = useState<Readonly<Record<string, Size>>>({});
  const nodes: StepCard[] = useMemo(() => {
    const problemOf = new Map(
      problems.filter((p) => p.nodeId).map((p) => [p.nodeId as string, p.message]),
    );
    return graph.nodes.map((step) => {
      const ranStep = current?.trace.find((s) => s.nodeId === step.id);
      return {
        id: step.id,
        type: 'step',
        position: step.position,
        selected: step.id === selectedId,
        deletable: !readOnly,
        ...(measured[step.id] ? { measured: measured[step.id] } : {}),
        data: {
          step,
          ran: current ? ranStep !== undefined : undefined,
          taken: ranStep?.branches,
          problem: problemOf.get(step.id),
        },
      };
    });
  }, [graph.nodes, problems, current, selectedId, readOnly, measured]);

  const edges: Edge[] = useMemo(
    () =>
      graph.edges.map((edge) => {
        const followed = path.edges.has(edge.id);
        return {
          id: edge.id,
          source: edge.source,
          target: edge.target,
          sourceHandle: edge.branch ?? null,
          deletable: !readOnly,
          animated: followed,
          markerEnd: ARROW,
          ...(followed ? { style: { stroke: 'var(--good)', strokeWidth: 2.5 } } : {}),
          ...(current && !followed ? { style: { opacity: 0.35 } } : {}),
        };
      }),
    [graph.edges, path, current, readOnly],
  );

  const onNodesChange = (changes: NodeChange<StepCard>[]) => {
    let next = graph;
    const sized: Record<string, Size> = {};
    for (const change of changes) {
      if (change.type === 'dimensions' && change.dimensions) {
        sized[change.id] = change.dimensions;
      } else if (change.type === 'select') {
        if (change.selected) setSelectedId(change.id);
        else if (change.id === selectedId) setSelectedId(null);
      } else if (change.type === 'position' && change.position && !readOnly) {
        const step = next.nodes.find((n) => n.id === change.id);
        if (step) next = replaceNode(next, { ...step, position: change.position });
      } else if (change.type === 'remove' && !readOnly) {
        next = removeNode(next, change.id);
        if (change.id === selectedId) setSelectedId(null);
      }
    }
    if (Object.keys(sized).length > 0) {
      setMeasured((was) => (sameSizes(was, sized) ? was : { ...was, ...sized }));
    }
    if (next !== graph) onChange(next);
  };

  const onEdgesChange = (changes: EdgeChange[]) => {
    if (readOnly) return;
    const removed = new Set(changes.filter((c) => c.type === 'remove').map((c) => c.id));
    if (removed.size > 0) {
      onChange({ ...graph, edges: graph.edges.filter((e) => !removed.has(e.id)) });
    }
  };

  const onConnect = (link: Connection) => {
    if (readOnly) return;
    onChange(connect(graph, link.source, link.target, link.sourceHandle));
  };

  const addStep = (kind: GraphNodeKind) => {
    const anchor = selected?.position ?? { x: 320, y: 200 };
    const step = newNode(kind, { x: anchor.x + 300, y: anchor.y + 40 });
    let next: DecisionGraph = { ...graph, nodes: [...graph.nodes, step] };
    // A new step joins after the selected one when that step's exit is free.
    if (selected && selected.kind !== 'response') {
      const freeBranch =
        selected.kind === 'switch'
          ? selected.branches.find(
              (b) => !graph.edges.some((e) => e.source === selected.id && e.branch === b.id),
            )
          : undefined;
      const exitFree =
        selected.kind === 'switch'
          ? freeBranch !== undefined
          : !graph.edges.some((e) => e.source === selected.id);
      if (exitFree) next = connect(next, selected.id, step.id, freeBranch?.id);
    }
    onChange(next);
    setSelectedId(step.id);
  };

  const deleteStep = (step: GraphNode) => {
    onChange(removeNode(graph, step.id));
    setSelectedId(null);
  };

  const runScenario = async () => {
    if (!input || !onEvaluate) return;
    const on = graph;
    setTesting(true);
    try {
      const answer = readExplanation(await onEvaluate(graphToJdm(on), input));
      setRun({ on, answer, error: null });
    } catch (err) {
      setRun({
        on,
        answer: null,
        error: err instanceof Error ? err.message : 'The scenario failed.',
      });
    } finally {
      setTesting(false);
    }
  };

  const blocked = problems.length > 0 || writeError !== null;

  return (
    <ErpStack tight>
      <ErpToolbar
        label="Decision tree"
        start={
          <Field label="Tree name" className="max-w-sm min-w-[min(14rem,100%)] flex-1" dense>
            <TextInput
              value={name}
              disabled={readOnly}
              placeholder="Discount by order size"
              onChange={(e) => onNameChange(e.target.value)}
            />
          </Field>
        }
        end={
          <>
            {!readOnly &&
              ADDABLE.map(({ kind, label, icon: Icon }) => (
                <Btn
                  key={kind}
                  size="xs"
                  variant="ghost"
                  icon={<Icon aria-hidden="true" className="size-3" />}
                  onClick={() => addStep(kind)}
                  title={
                    selected ? `Add a ${label.toLowerCase()} after ${selected.name}` : undefined
                  }
                >
                  {label}
                </Btn>
              ))}
            {blocked ? (
              <Chip tone="warn" icon={null}>
                {countOf(problems.length + (writeError ? 1 : 0), 'problem')}
              </Chip>
            ) : (
              <Chip tone="good" icon={null}>
                Complete
              </Chip>
            )}
            {onSave && !readOnly && (
              <Btn
                size="xs"
                variant="primary"
                icon={<SaveIcon aria-hidden="true" className="size-3" />}
                disabled={busy || blocked || !name.trim()}
                loading={saving}
                onClick={onSave}
                title={blocked ? 'Fix the problems listed under the tree first.' : undefined}
              >
                {saveLabel}
              </Btn>
            )}
          </>
        }
      />

      <div
        className="h-[28rem] overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2"
        data-testid="decision-tree-canvas"
      >
        <ReactFlow<StepCard, Edge>
          style={FLOW_STYLE}
          className="algo-canvas h-full w-full"
          nodes={nodes}
          edges={edges}
          nodeTypes={STEP_NODE_TYPES}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onConnect={onConnect}
          onPaneClick={() => setSelectedId(null)}
          fitView
          fitViewOptions={FIT_OPTIONS}
          minZoom={0.25}
          maxZoom={1.5}
          nodesDraggable={!readOnly}
          nodesConnectable={!readOnly}
          edgesReconnectable={false}
          deleteKeyCode={readOnly ? null : DELETE_KEYS}
          connectionRadius={36}
          nodeDragThreshold={2}
          zoomOnDoubleClick={false}
          proOptions={PRO_OPTIONS}
          aria-label="Decision tree canvas"
        >
          <CanvasDotBackground />
          <Controls showInteractive={false} position="bottom-left" />
        </ReactFlow>
      </div>

      {(problems.length > 0 || writeError) && (
        <div
          role="status"
          className="rounded-[var(--radius)] border border-warn/40 bg-warnbg px-3 py-2"
          aria-label="Tree problems"
        >
          <p className={cn(chromeText.xs, 'mb-1 flex items-center gap-1 font-semibold text-warn')}>
            <TriangleAlertIcon aria-hidden="true" className="size-3" />
            The tree cannot be saved yet
          </p>
          <ul className={cn(chromeText.xs, 'm-0 list-disc ps-5 text-ink2')}>
            {writeError && <li>{writeError}</li>}
            {problems.map((p, i) => (
              <li key={`${p.nodeId ?? 'tree'}-${i}`}>
                {p.nodeId ? (
                  <button
                    tabIndex={0}
                    type="button"
                    className="text-start underline decoration-dotted underline-offset-2"
                    onClick={() => setSelectedId(p.nodeId ?? null)}
                  >
                    {p.message}
                  </button>
                ) : (
                  p.message
                )}
              </li>
            ))}
          </ul>
        </div>
      )}

      <section
        aria-label="Selected step"
        className="rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]"
      >
        {selected ? (
          <StepInspector
            key={selected.id}
            step={selected}
            readOnly={readOnly}
            matchedRows={path.rows.get(selected.id) ?? new Set()}
            inputFields={inputFields}
            outputFields={outputFields}
            onChange={(step) => onChange(replaceNode(graph, step))}
            onRemoveBranch={(step, branchId) => onChange(removeBranch(graph, step, branchId))}
            onDelete={deleteStep}
          />
        ) : (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Select a step to change it.{' '}
            {readOnly
              ? ''
              : 'Drag from a dot on its right to the step that comes next; select a link and press Delete to remove it.'}
          </p>
        )}
      </section>

      <section
        aria-label="Scenario"
        className="grid gap-[var(--erp-gap,0.5rem)] rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)] lg:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)]"
      >
        <ErpStack tight>
          <Field
            label="Scenario request"
            hint="The facts to decide on, as JSON. The tree runs as drawn, saved or not."
            error={input ? null : 'Enter a JSON object.'}
            dense
          >
            <TextArea
              rows={7}
              spellCheck={false}
              value={scenario}
              onChange={(e) => setScenario(e.target.value)}
              className="font-mono text-xs"
            />
          </Field>
          {onEvaluate ? (
            <div>
              <Btn
                size="xs"
                variant="primary"
                icon={<PlayIcon aria-hidden="true" className="size-3" />}
                disabled={!input || writeError !== null}
                loading={testing}
                onClick={() => void runScenario()}
              >
                Run scenario
              </Btn>
            </div>
          ) : (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Only people who may edit the rule can try out a tree that is not saved.
            </p>
          )}
        </ErpStack>
        <div className="flex min-w-0 flex-col gap-2" aria-live="polite">
          {!run ? (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Run a scenario to see the answer and the path the decision took.
            </p>
          ) : run.error ? (
            <Notice
              badge="Failed"
              badgeTone="warning"
              title="The scenario did not run"
              description={run.error}
            />
          ) : run.answer ? (
            <>
              {run.on !== graph && (
                <p className={cn(chromeText.xs, 'text-warn')}>
                  The tree changed since this run. Run the scenario again to light up its path.
                </p>
              )}
              <JsonBlock label="Answer" value={run.answer.result} />
              <TraceSteps
                trace={run.answer.trace}
                graph={run.on}
                duration={run.answer.duration}
                onPick={run.on === graph ? setSelectedId : undefined}
              />
            </>
          ) : null}
        </div>
      </section>
    </ErpStack>
  );
}

type Size = { readonly width: number; readonly height: number };

function sameSizes(was: Readonly<Record<string, Size>>, sized: Readonly<Record<string, Size>>) {
  return Object.entries(sized).every(
    ([id, size]) => was[id]?.width === size.width && was[id]?.height === size.height,
  );
}
