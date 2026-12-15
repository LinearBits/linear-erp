import { useCallback, useEffect, useMemo } from 'react';
import {
  ReactFlow,
  ReactFlowProvider,
  useEdgesState,
  useNodesState,
  useReactFlow,
  type Node,
} from '@xyflow/react';
import {
  buildGraph,
  PAD,
  type ExpressionCanvasProps,
  type FieldNodeData,
} from './expression-graph';
import { nodeTypes } from './expression-nodes';

function Canvas(props: CanvasProps) {
  const { onHeight, onWidth, stageW, stageH, onPickField, ...graphProps } = props;
  const {
    expression,
    parsed,
    caretToken,
    caret,
    errorFields,
    meaning,
    stale,
    invalid,
    copied,
    io,
  } = graphProps;

  const graph = useMemo(
    () =>
      buildGraph(
        {
          expression,
          parsed,
          caretToken,
          caret,
          errorFields,
          meaning,
          stale,
          invalid,
          copied,
          io,
          onPickField,
        },
        // Lay out against the real stage, minus the centring gutter.
        stageW - PAD * 2,
      ),
    [
      expression,
      parsed,
      caretToken,
      caret,
      errorFields,
      meaning,
      stale,
      invalid,
      copied,
      io,
      onPickField,
      stageW,
    ],
  );
  const { columnW, contentH } = graph;

  // React Flow needs the controlled `nodes` + `onNodesChange` pair: without the
  // handler it never adopts positions or records measurements, so every node
  // renders at 0,0. (The same defect made the original graph's drag dead.)
  // Positions are still derived — the graph is re-seeded on every edit below.
  const [nodes, setNodes, onNodesChange] = useNodesState(graph.nodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(graph.edges);

  useEffect(() => setNodes(graph.nodes), [graph.nodes, setNodes]);
  useEffect(() => setEdges(graph.edges), [graph.edges, setEdges]);

  const onNodeClick = useCallback(
    (_: React.MouseEvent, node: Node) => {
      if (node.type === 'field') onPickField((node.data as unknown as FieldNodeData).id);
    },
    [onPickField],
  );

  const { setViewport } = useReactFlow();

  // Top-align the graph — vertical centering left empty air above the sentence.
  // Zoom caps at 1 — natural size, never blown up, shrunk only if forced.
  useEffect(() => {
    if (!stageW) return;
    const zoom = Math.min(1, (stageW - PAD * 2) / columnW);
    void setViewport({ x: (stageW - columnW * zoom) / 2, y: PAD, zoom });
  }, [stageW, stageH, columnW, contentH, setViewport]);

  useEffect(() => onHeight(contentH + PAD * 2), [contentH, onHeight]);
  // Stage is 20% wider than the graph column so the pane has breathing room.
  useEffect(() => onWidth(Math.ceil((columnW + PAD * 2) * 1.2)), [columnW, onWidth]);

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
      onNodesChange={onNodesChange}
      onEdgesChange={onEdgesChange}
      // Also load-bearing for pointer events: React Flow only sets
      // `pointer-events: all` on a node when it is selectable, draggable, or has
      // a click handler. Without this, nothing inside a node is clickable.
      onNodeClick={onNodeClick}
      nodeTypes={nodeTypes}
      minZoom={0.4}
      maxZoom={1.6}
      nodesDraggable={false}
      nodesConnectable={false}
      nodesFocusable={false}
      edgesFocusable={false}
      elementsSelectable={false}
      // The layout always fits (rows wrap, the stage grows), so the canvas is
      // static: no pan, no zoom, no way to lose the graph — and dragging inside
      // the input selects text instead of moving the world.
      panOnDrag={false}
      zoomOnScroll={false}
      zoomOnPinch={false}
      panOnScroll={false}
      preventScrolling={false}
      zoomOnDoubleClick={false}
      proOptions={{ hideAttribution: true }}
    />
  );
}

/**
 * Loaded only via a dynamic import from `expression-canvas-slot`, never on the
 * server: React Flow measures the DOM, and pulling it into the SSR graph loads a
 * second copy of React that breaks every other hook on the page.
 */
export type CanvasProps = ExpressionCanvasProps & {
  onHeight: (h: number) => void;
  onWidth: (w: number) => void;
  stageW: number;
  stageH: number;
};

export default function ExpressionCanvas(props: CanvasProps) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  );
}
