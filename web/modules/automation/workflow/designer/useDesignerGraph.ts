import { useCallback, useRef, useState, type DragEvent } from 'react';
import {
  applyEdgeChanges,
  applyNodeChanges,
  useReactFlow,
  type Connection,
  type Edge,
  type EdgeChange,
  type FinalConnectionState,
  type NodeChange,
} from '@xyflow/react';
import { announce, useToast } from '@linearbits/sdk/ui';
import { focusLanding } from '@erp/components/focusRescue';
import { FIT_VIEW_DURATION_MS } from '@linearbits/design/canvasMetrics';
import { layoutIdeaGraph } from '@erp/components/workflowCanvas/graphLayout';
import { defaultActionParams, getAction } from '../lib/actions';
import { createWorkflowNode, KIND_TITLES } from '../lib/graph';
import { connectionRejection, exitToContinue, pointExit } from '../lib/graphConnections';
import type { WorkflowEdge, WorkflowGraph, WorkflowNode, WorkflowNodeData } from '../lib/types';
import {
  STEP_SIZE,
  freeSpot,
  nextEdgeId,
  prunedEdges,
  removalMessage,
  replacedByAction,
  stepTitle,
  type Removal,
  type SavedView,
} from './canvasHelpers';
import { PALETTE_MIME, type PaletteItem } from './Palette';
import { useGraphHistory } from './useGraphHistory';

export const FIT_OPTIONS = { padding: 0.2, maxZoom: 1 } as const;
/** Inspector edits of one field closer together than this are one undo step. */
const EDIT_PAUSE_MS = 1000;

/**
 * The canvas being edited: its steps and wires, whether they changed since the
 * last save, undo and redo, the Undo toast after a delete, and every way the
 * viewer edits them (wiring, dropping from the palette, the inspector, tidying).
 */
export function useDesignerGraph(initial: WorkflowGraph) {
  const toast = useToast();
  const flow = useReactFlow<WorkflowNode, WorkflowEdge>();
  const [nodes, setNodes] = useState<WorkflowNode[]>(initial.nodes);
  const [edges, setEdges] = useState<WorkflowEdge[]>(initial.edges);
  const [dirty, setDirty] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);
  const removalRef = useRef<Removal | null>(null);
  const graphRef = useRef({ nodes, edges });
  graphRef.current = { nodes, edges };
  const editRef = useRef<{ readonly field: string; readonly at: number } | null>(null);
  const draggingRef = useRef(false);

  const restoreSnapshot = useCallback(
    (snapshot: { readonly nodes: WorkflowNode[]; readonly edges: WorkflowEdge[] }) => {
      editRef.current = null;
      setNodes(snapshot.nodes);
      setEdges(snapshot.edges);
      setDirty(true);
    },
    [],
  );
  const history = useGraphHistory(graphRef, restoreSnapshot);
  const { push, undo, undoes } = history;
  const pushHistory = useCallback(() => {
    editRef.current = null;
    push();
  }, [push]);

  const restore = useCallback((removal: Removal) => {
    setNodes((current) => {
      const ids = new Set(current.map((n) => n.id));
      return [
        ...current.map((n) => (n.selected ? { ...n, selected: false } : n)),
        ...removal.nodes.filter((n) => !ids.has(n.id)),
      ];
    });
    setEdges((current) => {
      const ids = new Set(current.map((e) => e.id));
      return [...current, ...removal.edges.filter((e) => !ids.has(e.id))];
    });
    setDirty(true);
  }, []);

  /**
   * The Undo of a delete's toast. With nothing done since the delete it is the
   * history's own undo of it, so Undo next reaches the change before the
   * delete and Redo deletes again. After other changes it puts the deleted
   * steps back as a change of its own, which Undo takes away again.
   */
  const undoRemoval = useCallback(
    (removal: Removal) => {
      if (undoes(removal)) {
        undo();
        return;
      }
      pushHistory();
      restore(removal);
    },
    [pushHistory, restore, undo, undoes],
  );

  const noteRemoval = useCallback(
    (removed: { steps: number; notes: number; links: number }) => {
      const pending = removalRef.current;
      if (pending) {
        pending.steps += removed.steps;
        pending.notes += removed.notes;
        pending.links += removed.links;
        return;
      }
      pushHistory();
      removalRef.current = { ...graphRef.current, ...removed };
      window.setTimeout(() => {
        const done = removalRef.current;
        removalRef.current = null;
        if (!done) return;
        if (wrapperRef.current) focusLanding(wrapperRef.current, { preventScroll: true });
        toast.push(removalMessage(done), 'info', {
          label: 'Undo',
          onClick: () => undoRemoval(done),
        });
      }, 0);
    },
    [pushHistory, toast, undoRemoval],
  );

  const onNodesChange = useCallback(
    (changes: NodeChange<WorkflowNode>[]) => {
      const removed = new Set(changes.flatMap((c) => (c.type === 'remove' ? [c.id] : [])));
      if (removed.size > 0) {
        const gone = graphRef.current.nodes.filter((n) => removed.has(n.id));
        const notes = gone.filter((n) => n.type === 'note').length;
        noteRemoval({ steps: gone.length - notes, notes, links: 0 });
      }
      const dragged = changes.some((c) => c.type === 'position' && c.dragging);
      if (dragged && !draggingRef.current) pushHistory();
      if (changes.some((c) => c.type === 'position')) draggingRef.current = dragged;
      setNodes((current) => applyNodeChanges(changes, current));
      if (removed.size > 0 || dragged || changes.some((c) => c.type === 'add')) setDirty(true);
    },
    [noteRemoval, pushHistory],
  );

  const onEdgesChange = useCallback(
    (changes: EdgeChange[]) => {
      const links = changes.filter((c) => c.type === 'remove').length;
      if (links > 0) noteRemoval({ steps: 0, notes: 0, links });
      setEdges((current) => applyEdgeChanges(changes as EdgeChange<WorkflowEdge>[], current));
      if (links > 0 || changes.some((c) => c.type === 'add')) setDirty(true);
    },
    [noteRemoval],
  );

  const isValidConnection = useCallback(
    (c: Connection | Edge) =>
      connectionRejection(c, graphRef.current.nodes, graphRef.current.edges) === null,
    [],
  );

  const onConnect = useCallback(
    (c: Connection) => {
      const { nodes: currentNodes, edges: currentEdges } = graphRef.current;
      if (connectionRejection(c, currentNodes, currentEdges) !== null) return;
      pushHistory();
      const edge: WorkflowEdge = {
        id: nextEdgeId(),
        source: c.source,
        target: c.target,
        type: 'workflow',
        sourceHandle: c.sourceHandle ?? null,
        targetHandle: null,
      };
      setEdges((current) => [...current, edge]);
      setDirty(true);
    },
    [pushHistory],
  );

  const onConnectEnd = useCallback(
    (_event: MouseEvent | TouchEvent, state: FinalConnectionState) => {
      if (!state.fromNode || !state.toNode || state.isValid !== false) return;
      const reason = connectionRejection(
        {
          source: state.fromNode.id,
          target: state.toNode.id,
          sourceHandle: state.fromHandle?.id ?? null,
        },
        graphRef.current.nodes,
        graphRef.current.edges,
      );
      if (reason) toast.push(`${reason}.`, 'info');
    },
    [toast],
  );

  const select = useCallback((id: string | null) => {
    setNodes((current) =>
      current.map((n) =>
        Boolean(n.selected) === (n.id === id) ? n : { ...n, selected: n.id === id },
      ),
    );
  }, []);

  const updateNode = useCallback(
    (id: string, patch: Partial<WorkflowNodeData>) => {
      const current = graphRef.current.nodes.find((n) => n.id === id);
      if (!current) return;
      const field = `${id}:${Object.keys(patch).join(',')}`;
      const last = editRef.current;
      const now = Date.now();
      if (!last || last.field !== field || now - last.at > EDIT_PAUSE_MS) pushHistory();
      editRef.current = { field, at: now };
      const node = { ...current, data: { ...current.data, ...patch } };
      setNodes((list) =>
        list.map((n) => (n.id === id ? { ...n, data: { ...n.data, ...patch } } : n)),
      );
      setEdges((list) => prunedEdges(list, node));
      setDirty(true);
    },
    [pushHistory],
  );

  const replaceStep = useCallback(
    (id: string) => {
      pushHistory();
      const { nodes: current, edges: links } = graphRef.current;
      const next = replacedByAction(current, links, id);
      setNodes(next.nodes);
      setEdges(next.edges);
      setDirty(true);
      announce('An action is in its place now.');
    },
    [pushHistory],
  );

  const pointNodeExit = useCallback(
    (source: string, port: string | null, target: string | null) => {
      const { nodes: currentNodes, edges: currentEdges } = graphRef.current;
      const result = pointExit(currentNodes, currentEdges, { source, port, target }, nextEdgeId());
      if (result.rejection) {
        toast.push(`${result.rejection}.`, 'info');
        return;
      }
      pushHistory();
      setEdges(result.edges);
      setDirty(true);
    },
    [pushHistory, toast],
  );

  const focusStep = useCallback(
    (id: string) => {
      select(id);
      void flow.fitView({ nodes: [{ id }], maxZoom: 1, duration: FIT_VIEW_DURATION_MS });
    },
    [flow, select],
  );

  const deleteNode = useCallback(
    (id: string) => void flow.deleteElements({ nodes: [{ id }] }),
    [flow],
  );

  const duplicateNode = useCallback(
    (id: string) => {
      const source = graphRef.current.nodes.find((n) => n.id === id);
      if (!source || source.type === 'trigger') return;
      pushHistory();
      const copy = createWorkflowNode(
        source.type,
        { x: source.position.x + 48, y: source.position.y + 48 },
        {
          ...source.data,
          title: source.data.title ? `${source.data.title} (Copy)` : '',
        },
      );
      setNodes((current) => [
        ...current.map((n) => (n.selected ? { ...n, selected: false } : n)),
        { ...copy, selected: true },
      ]);
      setDirty(true);
      announce(`Duplicated ${stepTitle(source)}.`);
    },
    [pushHistory],
  );

  const replaceGraph = useCallback(
    (nextNodes: WorkflowNode[], nextEdges: WorkflowEdge[]) => {
      pushHistory();
      setNodes(nextNodes);
      setEdges(nextEdges);
      setDirty(true);
      window.requestAnimationFrame(
        () => void flow.fitView({ ...FIT_OPTIONS, duration: FIT_VIEW_DURATION_MS }),
      );
    },
    [flow, pushHistory],
  );

  const addStep = useCallback(
    (item: PaletteItem, at?: { x: number; y: number }) => {
      if (item.kind === 'trigger' && graphRef.current.nodes.some((n) => n.type === 'trigger'))
        return;
      pushHistory();
      const { nodes: before, edges: links } = graphRef.current;
      const from =
        at || item.kind === 'trigger' || item.kind === 'note'
          ? null
          : exitToContinue(before, links);
      const box = wrapperRef.current?.getBoundingClientRect();
      const center = box
        ? flow.screenToFlowPosition({ x: box.left + box.width / 2, y: box.top + box.height / 2 })
        : { x: 0, y: 0 };
      const position =
        at ??
        freeSpot(
          from
            ? {
                x: from.source.position.x + (from.source.measured?.width ?? STEP_SIZE.width) + 80,
                y: from.source.position.y,
              }
            : { x: center.x - STEP_SIZE.width / 2, y: center.y - STEP_SIZE.height / 2 },
          STEP_SIZE,
          graphRef.current.nodes.map((n) => ({
            ...n.position,
            width: n.measured?.width ?? STEP_SIZE.width,
            height: n.measured?.height ?? STEP_SIZE.height,
          })),
        );
      const action = item.actionId ? getAction(item.actionId) : undefined;
      const node = createWorkflowNode(
        item.kind,
        position,
        action
          ? { title: action.label, actionType: action.id, params: defaultActionParams(action) }
          : {},
      );
      setNodes((current) => [
        ...current.map((n) => (n.selected ? { ...n, selected: false } : n)),
        { ...node, selected: true },
      ]);
      if (from)
        setEdges(
          pointExit(
            [...before, node],
            links,
            { source: from.source.id, port: from.port, target: node.id },
            nextEdgeId(),
          ).edges,
        );
      setDirty(true);
      announce(
        `${action?.label ?? KIND_TITLES[item.kind]} added ${
          from ? `after ${stepTitle(from.source)}` : 'to the canvas'
        }.`,
      );
      if (from)
        void flow.fitView({
          nodes: [{ id: from.source.id }, { id: node.id }],
          maxZoom: Math.min(1, flow.getZoom()),
          duration: FIT_VIEW_DURATION_MS,
        });
    },
    [flow, pushHistory],
  );

  const onDragOver = useCallback((event: DragEvent) => {
    if (!event.dataTransfer.types.includes(PALETTE_MIME)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'copy';
  }, []);

  const onDrop = useCallback(
    (event: DragEvent) => {
      const raw = event.dataTransfer.getData(PALETTE_MIME);
      if (!raw) return;
      event.preventDefault();
      try {
        const item = JSON.parse(raw) as PaletteItem;
        const point = flow.screenToFlowPosition({ x: event.clientX, y: event.clientY });
        addStep(item, { x: point.x - STEP_SIZE.width / 2, y: point.y - 28 });
      } catch {
        // Not one of our palette items.
      }
    },
    [addStep, flow],
  );

  /** What is in sight, to come back to. */
  const currentView = useCallback((): SavedView | undefined => {
    const box = wrapperRef.current?.getBoundingClientRect();
    return (
      box && { viewport: flow.getViewport(), canvas: { width: box.width, height: box.height } }
    );
  }, [flow]);

  const fit = useCallback(
    () => void flow.fitView({ ...FIT_OPTIONS, duration: FIT_VIEW_DURATION_MS }),
    [flow],
  );

  const autoLayout = useCallback(
    async (direction: 'LR' | 'TB' = 'LR') => {
      const { nodes: current, edges: links } = graphRef.current;
      const layoutSteps = current.filter((n) => n.type !== 'note');
      const positions = await layoutIdeaGraph(
        layoutSteps.map((n) => ({
          id: n.id,
          rect: {
            ...n.position,
            width: n.measured?.width ?? STEP_SIZE.width,
            height: n.measured?.height ?? STEP_SIZE.height,
          },
        })),
        links,
        direction,
      );
      if (positions.size === 0) return;
      setNodes((latest) =>
        latest.map((n) => ({ ...n, position: positions.get(n.id) ?? n.position })),
      );
      setDirty(true);
      announce('Steps tidied up.');
      window.requestAnimationFrame(fit);
    },
    [fit],
  );

  const tidy = useCallback(
    (direction: 'LR' | 'TB' = 'LR') => {
      pushHistory();
      void autoLayout(direction);
    },
    [autoLayout, pushHistory],
  );

  return {
    nodes,
    edges,
    setNodes,
    setEdges,
    dirty,
    setDirty,
    graphRef,
    wrapperRef,
    history,
    onNodesChange,
    onEdgesChange,
    isValidConnection,
    onConnect,
    onConnectEnd,
    select,
    updateNode,
    replaceStep,
    pointNodeExit,
    focusStep,
    deleteNode,
    duplicateNode,
    replaceGraph,
    addStep,
    onDragOver,
    onDrop,
    currentView,
    fit,
    tidy,
  } as const;
}
