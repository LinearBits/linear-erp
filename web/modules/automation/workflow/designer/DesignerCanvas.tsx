import { useState, type ComponentProps, type MouseEventHandler } from 'react';
import { Controls, Panel, ReactFlow, type Edge } from '@xyflow/react';
import { CanvasDotBackground } from '@erp/components/workflowCanvas/canvasDotGrid';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import type { WorkflowNode } from '../lib/types';
import { CanvasHint } from './CanvasHint';
import { CanvasPanels } from './CanvasPanels';
import { MIN_ZOOM, savedView, viewportOn } from './canvasHelpers';
import { StepFlagsContext, type StepFlag } from './stepFlags';
import { StepDensityContext, WORKFLOW_NODE_TYPES } from './StepNode';
import { TestRunPanel } from './TestRunPanel';
import { FIT_OPTIONS, type useDesignerGraph } from './useDesignerGraph';
import type { useTestRun } from './useTestRun';
import { WORKFLOW_EDGE_TYPES } from './WorkflowEdge';
import '@erp/components/canvas.css';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const DEFAULT_EDGE_OPTIONS = { type: 'workflow' } as const;
const DELETE_KEYS = ['Delete', 'Backspace'];
const SNAP_GRID: [number, number] = [16, 16];

/** The steps and their wires on a React Flow surface, with compact floating controls. */
export function DesignerCanvas({
  canvas,
  editable,
  view,
  openAt,
  flags,
  displayEdges,
  panels,
  testRun,
  leaveVia,
}: {
  readonly canvas: ReturnType<typeof useDesignerGraph>;
  readonly editable: boolean;
  readonly view: Record<string, unknown> | undefined;
  readonly openAt: string;
  readonly flags: ReadonlyMap<string, StepFlag>;
  readonly displayEdges: Edge[];
  readonly panels: Omit<ComponentProps<typeof CanvasPanels>, 'editable' | 'onTidy'>;
  readonly testRun: ReturnType<typeof useTestRun>;
  readonly leaveVia: (to: string) => MouseEventHandler<HTMLAnchorElement>;
}) {
  const { nodes } = canvas;
  const [asked] = useState(() => nodes.find((n) => n.id === openAt)?.id);
  const kept = asked ? undefined : savedView(view);
  const fitOptions = asked ? { nodes: [{ id: asked }], maxZoom: 1 } : FIT_OPTIONS;
  const steps = nodes.filter((n) => n.type !== 'note');
  const hasTrigger = steps.some((n) => n.type === 'trigger');
  const onlyTrigger = steps.length === 0 || (steps.length === 1 && hasTrigger);
  const interactive = editable && !panels.locked;
  return (
    <div
      ref={canvas.wrapperRef}
      tabIndex={-1}
      className="relative min-h-0 min-w-0 flex-1 outline-none"
      onDragOver={canvas.onDragOver}
      onDrop={canvas.onDrop}
    >
      <PanelBoundary what="the workflow canvas">
        <StepDensityContext.Provider value={panels.compactCards}>
          <StepFlagsContext.Provider value={flags}>
            <ReactFlow<WorkflowNode, Edge>
              style={FLOW_STYLE}
              className="erp-canvas h-full w-full"
              nodes={nodes}
              edges={displayEdges}
              nodeTypes={WORKFLOW_NODE_TYPES}
              edgeTypes={WORKFLOW_EDGE_TYPES}
              defaultEdgeOptions={DEFAULT_EDGE_OPTIONS}
              onNodesChange={canvas.onNodesChange}
              onEdgesChange={canvas.onEdgesChange}
              onConnect={canvas.onConnect}
              onConnectEnd={canvas.onConnectEnd}
              isValidConnection={canvas.isValidConnection}
              snapToGrid={panels.snapToGrid}
              snapGrid={SNAP_GRID}
              fitView={!kept}
              fitViewOptions={fitOptions}
              onInit={(flow) => {
                const size = canvas.wrapperRef.current?.getBoundingClientRect();
                if (kept && size) void flow.setViewport(viewportOn(size, kept));
              }}
              minZoom={MIN_ZOOM}
              maxZoom={1.75}
              nodesDraggable={interactive}
              nodesConnectable={interactive}
              edgesReconnectable={false}
              deleteKeyCode={interactive ? DELETE_KEYS : null}
              connectionRadius={36}
              nodeDragThreshold={2}
              zoomOnDoubleClick={false}
              elevateEdgesOnSelect
              aria-label="Workflow canvas"
            >
              <CanvasDotBackground />
              <Controls showInteractive={false} position="bottom-left" />
              <CanvasPanels
                {...panels}
                editable={editable}
                onTidy={() => canvas.tidy(panels.layoutDir)}
              />
              {onlyTrigger && (
                <Panel position="bottom-center" className="pointer-events-none !mb-16">
                  <CanvasHint
                    editable={editable}
                    hasTrigger={hasTrigger}
                    paletteShown={panels.showPalette}
                    onAddStep={panels.onAddStep}
                  />
                </Panel>
              )}
              {testRun.runId && (
                <Panel position="top-center" className="pointer-events-none !mt-14">
                  <TestRunPanel
                    run={testRun.run}
                    error={testRun.error}
                    loading={testRun.loading}
                    onRefresh={testRun.refresh}
                    visibleSteps={nodes.map((node) => node.id)}
                    now={testRun.now}
                    onShowStep={canvas.focusStep}
                    onClose={testRun.close}
                    leaveVia={leaveVia}
                  />
                </Panel>
              )}
            </ReactFlow>
          </StepFlagsContext.Provider>
        </StepDensityContext.Provider>
      </PanelBoundary>
    </div>
  );
}
