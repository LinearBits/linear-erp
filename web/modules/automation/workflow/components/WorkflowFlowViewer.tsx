import { useEffect, useMemo, useState } from 'react';
import { Controls, MiniMap, ReactFlow, ReactFlowProvider } from '@xyflow/react';
import { ArrowRightIcon, GitForkIcon, PlayCircleIcon, WorkflowIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ErpLoading } from '@erp/components/ErpLoading';
import { LoadFailed } from '@erp/components/HubParts';
import type { LogicFlowTarget } from '@erp/components/logicFlowContext';
import { Segments } from '@erp/components/Segments';
import { Timestamp } from '@erp/components/Timestamp';
import { CanvasDotBackground } from '@erp/components/workflowCanvas/canvasDotGrid';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ReadGate } from './ReadGate';
import { RunStatusChip } from './RunStatusChip';
import { JsonBlock } from './JsonBlock';
import { KIND_VISUALS, stepIcon, stepKindLabel } from './visuals';
import { readExplanation } from '../decision-graph/trace';
import { displayEdgesOf } from '../designer/canvasView';
import { buildStepFlags, StepFlagsContext } from '../designer/stepFlags';
import { WORKFLOW_NODE_TYPES } from '../designer/StepNode';
import { WORKFLOW_EDGE_TYPES } from '../designer/WorkflowEdge';
import { backendGraphToCanvas } from '../lib/graph';
import { buildRunSteps } from '../lib/runTimeline';
import { getRun, listRuns, runKey, runListKey, type WorkflowRun } from '../lib/runs';
import { stepSummary } from '../lib/stepWords';
import type { BackendEdge, BackendNode, WorkflowNode } from '../lib/types';
import { getWorkflow } from '../lib/workflowApi';
import { finiteNumber, record, text } from '../lib/value';
import '@xyflow/react/dist/style.css';
import '@erp/components/canvas.css';

type WorkflowTab = 'flow' | 'steps' | 'runs';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const FIT_OPTIONS = { padding: 0.2, maxZoom: 1 } as const;

interface LinkedDecision {
  readonly kind: 'rule' | 'table';
  readonly id: string;
  readonly label: string;
  readonly trace?: ReturnType<typeof readExplanation>['trace'] | undefined;
  readonly duration?: string | undefined;
}

/** Extracts the linked business rule or decision table (and any execution trace) from a workflow step. */
function linkedDecisionOf(
  node: WorkflowNode,
  runOutputs?: Readonly<Record<string, unknown>> | null,
): LinkedDecision | null {
  const out = record(runOutputs);
  const trace = record(out['trace']);
  const parsed = readExplanation({ trace: trace['steps'] });
  const duration = text(trace['duration']) || undefined;
  const actionType = node.data.actionType;
  const params = node.data.params ?? {};
  const ruleKey =
    (actionType === 'business_rule' ? text(params['ruleKey']) : '') || text(trace['ruleKey']);
  if (ruleKey) {
    return {
      kind: 'rule',
      id: ruleKey,
      label: 'View rule flow',
      trace: parsed.trace.length > 0 ? parsed.trace : undefined,
      duration,
    };
  }
  const tableId =
    (actionType === 'decision_table' ? text(params['tableId']) : '') || text(trace['tableId']);
  if (tableId) {
    return {
      kind: 'table',
      id: tableId,
      label: 'View decision tree',
      trace: parsed.trace.length > 0 ? parsed.trace : undefined,
      duration,
    };
  }
  return null;
}

function WorkflowRunPicker({
  workflowId,
  activeRunId,
  onPickRun,
}: {
  readonly workflowId: string;
  readonly activeRunId: string | undefined;
  readonly onPickRun: (runId: string) => void;
}) {
  const list = useErpResource(
    runListKey({
      status: '',
      workflowId,
      entityType: '',
      entityId: '',
      page: 1,
      size: 20,
      includeTest: true,
    }),
    (signal) =>
      listRuns(
        {
          status: '',
          workflowId,
          entityType: '',
          entityId: '',
          page: 1,
          size: 20,
          includeTest: true,
        },
        signal,
      ),
  );
  return (
    <div className="p-4">
      <ReadGate read={list} ready={list.data !== undefined} what="workflow runs">
        {list.data?.runs.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<PlayCircleIcon />}
            title="No runs yet"
            hint="Once this workflow runs, you can click any run here to see its path on the canvas."
          />
        ) : (
          <ul className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0">
            {list.data?.runs.map((run) => {
              const active = run.id === activeRunId;
              return (
                <li
                  key={run.id}
                  className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <RunStatusChip status={run.status} />
                      {run.entityName && (
                        <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                          {run.entityName}
                        </span>
                      )}
                      {active && <Chip tone="accent">Showing</Chip>}
                    </div>
                    <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
                      <Timestamp value={run.startedAt || run.createdAt} show="datetime" />
                      {run.mode === 'test' ? ' · Test run' : ''}
                    </p>
                  </div>
                  <Btn
                    size="xs"
                    variant={active ? 'primary' : 'ghost'}
                    onClick={() => onPickRun(run.id)}
                  >
                    {active ? 'Viewing on canvas' : 'View on canvas'}
                  </Btn>
                </li>
              );
            })}
          </ul>
        )}
      </ReadGate>
    </div>
  );
}

function WorkflowStepInspector({
  nodes,
  selectedId,
  run,
  onSelect,
  onPush,
}: {
  readonly nodes: readonly WorkflowNode[];
  readonly selectedId: string | null;
  readonly run: WorkflowRun | undefined;
  readonly onSelect: (id: string | null) => void;
  readonly onPush: (target: LogicFlowTarget) => void;
}) {
  const node = selectedId ? (nodes.find((n) => n.id === selectedId) ?? null) : null;
  const runSteps = useMemo(() => (run ? buildRunSteps(run) : []), [run]);

  if (!node) {
    return (
      <div className="flex flex-col gap-3 p-3.5">
        <div>
          <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Workflow steps</h3>
          <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
            Click any step on the canvas to inspect it, or drill directly into its rule or decision
            tree.
          </p>
        </div>
        <ol className="m-0 flex list-none flex-col gap-1.5 p-0">
          {nodes
            .filter((n) => n.type !== 'note')
            .map((step) => {
              const Icon = stepIcon(step.type ?? 'logic', step.data);
              const rec = run?.steps.find((s) => s.nodeId === step.id);
              const linked = linkedDecisionOf(step, rec?.outputs);
              return (
                <li
                  key={step.id}
                  className={cn(RADIUS_CTRL, 'border border-edge bg-panel px-2.5 py-2')}
                >
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => onSelect(step.id)}
                    className="flex w-full items-center gap-2 text-start"
                  >
                    <Icon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>
                        {step.data.title || stepKindLabel(step.type ?? 'logic', step.data)}
                      </span>
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        {stepSummary(step.type ?? 'logic', step.data)}
                      </span>
                    </span>
                    {rec && <RunStatusChip status={rec.status} step />}
                    <ArrowRightIcon
                      className="size-3.5 shrink-0 text-ink3 rtl:rotate-180"
                      aria-hidden="true"
                    />
                  </button>
                  {linked && (
                    <div className="mt-1.5 border-t border-edge pt-1.5">
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<GitForkIcon className="size-3" aria-hidden="true" />}
                        onClick={() =>
                          onPush({
                            kind: linked.kind,
                            id: linked.id,
                            title: step.data.title,
                            trace: linked.trace,
                            duration: linked.duration,
                          })
                        }
                      >
                        {linked.label}
                      </Btn>
                    </div>
                  )}
                </li>
              );
            })}
        </ol>
      </div>
    );
  }

  const kind = node.type ?? 'logic';
  const Icon = stepIcon(kind, node.data);
  const rec = run?.steps.find((s) => s.nodeId === node.id);
  const linked = linkedDecisionOf(node, rec?.outputs);
  const revision = finiteNumber(record(rec?.outputs)['revision']) ?? 0;

  return (
    <div className="flex flex-col gap-3 p-3.5">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            aria-hidden="true"
            className={cn(
              RADIUS_CTRL,
              'grid size-8 shrink-0 place-items-center',
              KIND_VISUALS[kind].tile,
            )}
          >
            <Icon className="size-4" />
          </span>
          <div className="min-w-0">
            <h3 className={cn(chromeText.sm, 'm-0 truncate font-semibold text-ink')}>
              {node.data.title || stepKindLabel(kind, node.data)}
            </h3>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{stepKindLabel(kind, node.data)}</p>
          </div>
        </div>
        <Btn size="xs" variant="quiet" onClick={() => onSelect(null)}>
          All steps
        </Btn>
      </div>

      <p className={cn(chromeText.xs, 'm-0 text-ink2')}>{stepSummary(kind, node.data)}</p>

      {rec && (
        <div className="flex flex-wrap items-center gap-2">
          <RunStatusChip status={rec.status} step />
          {revision > 0 && <Chip tone="default">Version {revision}</Chip>}
          {rec.error && <p className={cn(chromeText.xs, 'm-0 w-full text-bad')}>{rec.error}</p>}
        </div>
      )}

      {linked && (
        <div
          className={cn(
            RADIUS_CTRL,
            'space-y-1.5 border border-[var(--eh-line)] bg-[var(--eh-soft)] p-2.5',
          )}
        >
          <p className={cn(chromeText.xs, 'm-0 font-medium text-[var(--eh-ink)]')}>
            {linked.kind === 'table'
              ? 'This step evaluates a decision tree / table.'
              : 'This step evaluates a business rule.'}
          </p>
          <Btn
            size="xs"
            variant="primary"
            icon={<GitForkIcon className="size-3" aria-hidden="true" />}
            onClick={() =>
              onPush({
                kind: linked.kind,
                id: linked.id,
                title: node.data.title || linked.id,
                trace: linked.trace,
                duration: linked.duration,
              })
            }
          >
            {linked.label}
          </Btn>
        </div>
      )}

      {rec?.inputs && (
        <details>
          <summary className={cn(chromeText.xs, 'cursor-pointer font-medium text-ink2')}>
            Step inputs
          </summary>
          <div className="mt-1.5">
            <JsonBlock label={`${node.data.title} inputs`} value={rec.inputs} />
          </div>
        </details>
      )}
      {rec?.outputs && (
        <details open={Boolean(linked)}>
          <summary className={cn(chromeText.xs, 'cursor-pointer font-medium text-ink2')}>
            Step outputs
          </summary>
          <div className="mt-1.5">
            <JsonBlock label={`${node.data.title} outputs`} value={rec.outputs} />
          </div>
        </details>
      )}
      {!rec && run && runSteps.length > 0 && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Not reached in this run.</p>
      )}
    </div>
  );
}

/**
 * Read-only interactive workflow graph viewer rendered inside `LogicFlowDialog`.
 * Supports immutable run snapshots with live status flags and native drill-down
 * into any `business_rule` or `decision_table` step's decision tree canvas.
 */
export function WorkflowFlowViewer({
  target,
  onPush,
  onResolvedMeta,
}: {
  readonly target: LogicFlowTarget;
  readonly onPush: (next: LogicFlowTarget) => void;
  readonly onResolvedMeta?: (meta: { readonly title: string; readonly subtitle?: string }) => void;
}) {
  const [tab, setTab] = useState<WorkflowTab>(
    target.initialTab === 'runs' ? 'runs' : target.initialTab === 'details' ? 'steps' : 'flow',
  );
  const [selectedRunId, setSelectedRunId] = useState<string | undefined>(target.runId);
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const runRead = useErpResource(selectedRunId ? runKey(selectedRunId) : null, (signal) =>
    selectedRunId ? getRun(selectedRunId, signal) : Promise.resolve(undefined),
  );
  const workflowId = target.id || runRead.data?.workflowId || '';
  const needsDoc =
    !selectedRunId ||
    (runRead.data !== undefined && (runRead.data.definitionEdges?.length ?? 0) === 0);
  const docRead = useErpResource(
    workflowId && needsDoc ? `workflow:doc:${workflowId}` : null,
    (signal) => getWorkflow(workflowId, signal),
  );

  const run = runRead.data;
  const doc = docRead.data;

  useEffect(() => {
    const title = run?.workflowName || doc?.name || target.title;
    if (!title) return;
    const subtitle = run
      ? `Run · ${run.status}${run.entityName ? ` · ${run.entityName}` : ''}`
      : doc
        ? doc.enabled
          ? 'Workflow · Active'
          : 'Workflow · Off'
        : undefined;
    onResolvedMeta?.(subtitle ? { title, subtitle } : { title });
  }, [doc, onResolvedMeta, run, target.title]);

  const canvas = useMemo(() => {
    const nodes: readonly BackendNode[] =
      run && run.definition.length > 0 ? run.definition : (doc?.nodes ?? []);
    const edges: readonly BackendEdge[] =
      run && (run.definitionEdges?.length ?? 0) > 0 ? run.definitionEdges! : (doc?.edges ?? []);
    if (nodes.length === 0) return { nodes: [] as WorkflowNode[], edges: [] };
    try {
      const parsed = backendGraphToCanvas({
        nodes: [...nodes],
        edges: [...edges],
      });
      return {
        nodes: parsed.nodes,
        edges: displayEdgesOf(parsed.nodes, parsed.edges),
      };
    } catch {
      return { nodes: [] as WorkflowNode[], edges: [] };
    }
  }, [doc, run]);

  const flags = useMemo(() => buildStepFlags(doc?.issues ?? [], run, null), [doc?.issues, run]);

  const flowNodes = useMemo(
    () =>
      canvas.nodes.map((node) => ({
        ...node,
        selected: node.id === selectedId,
        draggable: false,
        deletable: false,
      })),
    [canvas.nodes, selectedId],
  );

  const error = runRead.error ?? docRead.error;
  if (!run && !doc && error) {
    return (
      <div className="p-6">
        <LoadFailed
          title="Could not open this workflow flow"
          error={error}
          onRetry={() => {
            if (selectedRunId) runRead.reload();
            if (workflowId) docRead.reload();
          }}
        />
      </div>
    );
  }
  if (!run && !doc) {
    return <ErpLoading label="Loading workflow flow…" />;
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel px-4 py-2">
        <Segments<WorkflowTab>
          label="Workflow view"
          value={tab}
          onChange={setTab}
          options={[
            { value: 'flow', label: 'Flow' },
            {
              value: 'steps',
              label: 'Steps',
              count: canvas.nodes.filter((n) => n.type !== 'note').length,
            },
            ...(workflowId ? [{ value: 'runs' as const, label: 'Runs' }] : []),
          ]}
        />
        {run && (
          <div className="flex items-center gap-2">
            <RunStatusChip status={run.status} />
            <Btn size="xs" variant="quiet" onClick={() => setSelectedRunId(undefined)}>
              Show latest definition
            </Btn>
          </div>
        )}
      </div>

      {tab === 'runs' && workflowId ? (
        <div className="min-h-0 flex-1 overflow-y-auto">
          <WorkflowRunPicker
            workflowId={workflowId}
            activeRunId={selectedRunId}
            onPickRun={(nextRunId) => {
              setSelectedRunId(nextRunId);
              setTab('flow');
            }}
          />
        </div>
      ) : tab === 'steps' ? (
        <div className="min-h-0 flex-1 overflow-y-auto p-3">
          <WorkflowStepInspector
            nodes={canvas.nodes}
            selectedId={null}
            run={run}
            onSelect={(id) => {
              setSelectedId(id);
              setTab('flow');
            }}
            onPush={onPush}
          />
        </div>
      ) : canvas.nodes.length === 0 ? (
        <EmptyState
          className="py-12"
          icon={<WorkflowIcon />}
          title="This workflow has no steps yet"
          hint="Open the workflow designer to add triggers, conditions, rules, and actions."
        />
      ) : (
        <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-edge lg:grid-cols-[minmax(0,1fr)_22rem] lg:divide-x lg:divide-y-0">
          <div className="relative flex min-h-[20rem] min-w-0 flex-1 flex-col p-2.5 lg:min-h-0">
            <div className="h-full min-h-[19rem] flex-1 overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2">
              <ReactFlowProvider>
                <StepFlagsContext.Provider value={flags}>
                  <ReactFlow
                    style={FLOW_STYLE}
                    className="erp-canvas h-full w-full"
                    nodes={flowNodes}
                    edges={canvas.edges}
                    nodeTypes={WORKFLOW_NODE_TYPES}
                    edgeTypes={WORKFLOW_EDGE_TYPES}
                    onNodeClick={(_event, node) => setSelectedId(node.id)}
                    onPaneClick={() => setSelectedId(null)}
                    fitView
                    fitViewOptions={FIT_OPTIONS}
                    minZoom={0.2}
                    maxZoom={1.5}
                    nodesDraggable={false}
                    nodesConnectable={false}
                    edgesReconnectable={false}
                    deleteKeyCode={null}
                    aria-label="Picture of the workflow"
                  >
                    <CanvasDotBackground />
                    <Controls showInteractive={false} position="bottom-left" />
                    {canvas.nodes.length > 4 && (
                      <MiniMap
                        position="bottom-right"
                        pannable
                        zoomable
                        className="!bg-panel !border !border-edge !rounded-[var(--radius)] max-sm:hidden"
                      />
                    )}
                  </ReactFlow>
                </StepFlagsContext.Provider>
              </ReactFlowProvider>
            </div>
          </div>
          <aside
            aria-label="Selected workflow step"
            className="min-h-0 overflow-y-auto bg-panel/60"
          >
            <WorkflowStepInspector
              nodes={canvas.nodes}
              selectedId={selectedId}
              run={run}
              onSelect={setSelectedId}
              onPush={onPush}
            />
          </aside>
        </div>
      )}
    </div>
  );
}
