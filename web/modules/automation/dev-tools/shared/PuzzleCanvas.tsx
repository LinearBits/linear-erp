import type { ReactNode } from 'react';
import { Background, BackgroundVariant, Controls, ReactFlow } from '@xyflow/react';
import { XIcon } from 'lucide-react';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { FLOW_EDGE_TYPES, FLOW_NODE_TYPES, type BoardNode } from './board';
import type { PuzzleBoard } from './usePuzzleBoard';

/** The board's canvas: every card as a puzzle piece, plus the exit chip while one is focused. */
export function PuzzleCanvas({
  puzzle,
  label,
  renderCard,
}: {
  readonly puzzle: PuzzleBoard;
  readonly label: string;
  readonly renderCard: (id: string) => ReactNode;
}) {
  const {
    board,
    compactFlow,
    flowNodes,
    connections,
    dockedMap,
    nearId,
    pulseIds,
    focusedId,
    exitFocus,
  } = puzzle;
  return (
    <section
      ref={puzzle.canvasRef}
      className={`flow-canvas relative z-10 min-h-[620px] w-full flex-1 max-[620px]:overflow-y-auto ${puzzle.draggingPiece ? 'is-piece-dragging' : ''}`}
      id="top"
      aria-label={label}
    >
      <div
        className="h-full w-full"
        style={puzzle.compactCanvasHeight ? { height: puzzle.compactCanvasHeight } : undefined}
      >
        <PanelBoundary what="the board">
          <ReactFlow
            key={compactFlow ? 'compact-flow' : 'desktop-flow'}
            nodes={flowNodes.map((node): BoardNode => ({
              ...node,
              data: {
                ...node.data,
                ...board.chromeFor(node.id, connections, dockedMap, nearId, compactFlow),
                width: board.cardWidth(node.id, compactFlow),
                pulsing: pulseIds.has(node.id),
                content: <PanelBoundary what="this card">{renderCard(node.id)}</PanelBoundary>,
              },
            }))}
            edges={puzzle.flowEdges}
            nodeTypes={FLOW_NODE_TYPES}
            edgeTypes={FLOW_EDGE_TYPES}
            onNodesChange={puzzle.onFlowNodesChange}
            onNodeDragStart={puzzle.handleNodeDragStart}
            onNodeDrag={puzzle.handleNodeDrag}
            onNodeDragStop={puzzle.handleNodeDragStop}
            onInit={(instance) => {
              puzzle.flowInstance.current = instance;
            }}
            fitView={!compactFlow}
            fitViewOptions={{ padding: 0.035, minZoom: 0.72, maxZoom: 1.25 }}
            defaultViewport={compactFlow ? { x: 8, y: 10, zoom: 0.92 } : { x: 0, y: 0, zoom: 1 }}
            minZoom={0.48}
            maxZoom={1.4}
            nodesConnectable={false}
            nodesFocusable={false}
            deleteKeyCode={null}
            selectionOnDrag={false}
            panOnDrag={!compactFlow}
            panOnScroll={!compactFlow}
            zoomOnPinch={!compactFlow}
            zoomOnScroll={!compactFlow}
            zoomOnDoubleClick={!compactFlow}
            preventScrolling={!compactFlow}
            proOptions={{ hideAttribution: true }}
          >
            <Background
              variant={BackgroundVariant.Dots}
              gap={22}
              size={1.2}
              color="color-mix(in srgb, var(--text-3) 30%, transparent)"
            />
            <Controls position="bottom-right" showInteractive={false} />
          </ReactFlow>
        </PanelBoundary>
      </div>
      {focusedId && (
        <button
          tabIndex={0}
          className="focus-exit-chip nodrag absolute end-4 top-4 z-20 inline-flex h-9 items-center gap-1.5 rounded-full border border-edge bg-panel/95 px-3.5 text-[12px] font-bold text-ink2 shadow-lg backdrop-blur-xl transition hover:-translate-y-px"
          type="button"
          onClick={exitFocus}
        >
          <XIcon size={13} /> Exit focus{' '}
          <kbd className="ms-1 rounded border border-edge px-1 text-[12px]">Esc</kbd>
        </button>
      )}
    </section>
  );
}
