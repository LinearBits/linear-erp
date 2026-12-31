import { useEffect, useMemo } from 'react';
import { Controls, MiniMap, Panel, ReactFlow, useReactFlow, type Edge } from '@xyflow/react';
import { cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { FIT_VIEW_DURATION_MS } from '@linearbits/design/canvasMetrics';
import { CanvasDotBackground } from '@erp/components/workflowCanvas/canvasDotGrid';
import '@erp/components/canvas.css';
import {
  layoutOrgForest,
  ORG_LAYOUT,
  orgNodeLabel,
  orgSearchText,
  pathTo,
  type OrgNode,
} from '../lib/orgChart';
import type { Person } from '../lib/people';
import { ORG_NODE_TYPES, type OrgFlowNode } from './OrgNodes';
import { SelectedCard } from './SelectedCard';

const FLOW_STYLE = { width: '100%', height: '100%' } as const;
const PRO_OPTIONS = { hideAttribution: true } as const;
const FIT_OPTIONS = { padding: 0.15, maxZoom: 1 } as const;

/** The read-only React Flow canvas: the laid-out forest, the selected path, and search hits. */
export function OrgCanvas({
  forest,
  selectedId,
  reports,
  unresolvedManager,
  focusTick,
  query,
  showMap,
  byId,
  departmentName,
  onSelect,
}: {
  readonly forest: readonly OrgNode[];
  readonly selectedId: string | null;
  readonly reports: ReadonlyMap<string, number>;
  readonly unresolvedManager: boolean;
  readonly focusTick: number;
  readonly query: string;
  /** Shows the overview map in the corner (wide screens only). */
  readonly showMap: boolean;
  readonly byId: ReadonlyMap<string, Person>;
  readonly departmentName: (id: string) => string;
  readonly onSelect: (id: string | null, focus?: boolean) => void;
}) {
  const flow = useReactFlow<OrgFlowNode, Edge>();
  const layout = useMemo(() => layoutOrgForest(forest), [forest]);
  const path = useMemo(
    () => new Set(selectedId ? pathTo(forest, selectedId) : []),
    [forest, selectedId],
  );
  const needle = query.trim().toLowerCase();
  const nodes = useMemo<OrgFlowNode[]>(
    () =>
      layout.nodes.map((placed) => {
        const match = needle !== '' && orgSearchText(placed.node).includes(needle);
        const managerId = placed.node.department?.managerId ?? '';
        return {
          id: placed.id,
          type: placed.node.kind === 'person' ? 'orgPerson' : 'orgDepartment',
          position: { x: placed.x, y: placed.y },
          // The overview map draws only cards whose size it is told.
          initialWidth: ORG_LAYOUT.width,
          initialHeight: ORG_LAYOUT.height,
          selected: placed.id === selectedId,
          draggable: false,
          connectable: false,
          ariaLabel: `${orgNodeLabel(placed.node)}${placed.node.person?.title ? `, ${placed.node.person.title}` : ''}`,
          data: {
            node: placed.node,
            reports: reports.get(placed.id) ?? 0,
            onPath: path.has(placed.id),
            match,
            dimmed: needle !== '' && !match,
            managerName: managerId ? byId.get(managerId)?.name : undefined,
          },
        };
      }),
    [layout, selectedId, path, needle, byId, reports],
  );
  const edges = useMemo<Edge[]>(
    () =>
      layout.edges.map((edge) => {
        const hot = path.has(edge.source) && path.has(edge.target);
        return {
          id: edge.id,
          source: edge.source,
          target: edge.target,
          sourceHandle: edge.stacked ? 'stack' : 'bottom',
          targetHandle: edge.stacked ? 'stack-in' : 'top',
          type: 'smoothstep',
          selectable: false,
          focusable: false,
          zIndex: hot ? 1 : 0,
          style: { stroke: hot ? 'var(--eh)' : 'var(--eh-line)', strokeWidth: hot ? 2 : 1.25 },
        };
      }),
    [layout, path],
  );

  useEffect(() => {
    if (!selectedId || focusTick === 0) return;
    const frame = requestAnimationFrame(() => {
      void flow.fitView({
        nodes: [{ id: selectedId }],
        duration: FIT_VIEW_DURATION_MS,
        maxZoom: 1.1,
        minZoom: 0.5,
      });
    });
    return () => cancelAnimationFrame(frame);
    // Focus moves only when asked (a search pick, a manager link), not on every render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusTick]);

  const selected = selectedId ? layout.nodes.find((n) => n.id === selectedId)?.node : undefined;

  return (
    <ReactFlow<OrgFlowNode, Edge>
      style={FLOW_STYLE}
      className="erp-canvas h-full w-full"
      nodes={nodes}
      edges={edges}
      nodeTypes={ORG_NODE_TYPES}
      fitView
      fitViewOptions={FIT_OPTIONS}
      minZoom={0.1}
      maxZoom={1.75}
      nodesDraggable={false}
      nodesConnectable={false}
      edgesFocusable={false}
      elementsSelectable
      zoomOnDoubleClick={false}
      onNodeClick={(_, node) => onSelect(node.id)}
      onPaneClick={() => onSelect(null)}
      proOptions={PRO_OPTIONS}
      aria-label="Org chart"
    >
      <CanvasDotBackground />
      <Controls showInteractive={false} position="bottom-left" />
      {showMap && (
        <MiniMap
          pannable
          zoomable
          position="bottom-right"
          ariaLabel="Org chart overview"
          nodeColor="var(--eh-line)"
          nodeBorderRadius={4}
          maskColor="color-mix(in srgb, var(--bg) 62%, transparent)"
          bgColor="var(--surface)"
          className={cn(RADIUS_CTRL, '!m-2 hidden overflow-hidden border border-edge lg:block')}
        />
      )}
      {selected && (
        <Panel position="top-right">
          <SelectedCard
            node={selected}
            reports={reports.get(selected.id) ?? 0}
            manager={
              !unresolvedManager && selected.person?.managerId
                ? byId.get(selected.person.managerId)
                : undefined
            }
            departmentName={departmentName}
            onSelect={(id) => onSelect(id, true)}
          />
        </Panel>
      )}
    </ReactFlow>
  );
}
