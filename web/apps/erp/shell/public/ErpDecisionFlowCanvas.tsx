import { memo, useCallback, useEffect, useMemo, useRef, useState, type RefObject } from 'react';
import {
  Background,
  BackgroundVariant,
  BaseEdge,
  getBezierPath,
  Handle,
  Panel,
  Position,
  ReactFlow,
  ReactFlowProvider,
  useNodesState,
  useReactFlow,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeProps,
} from '@xyflow/react';
import {
  BoxesIcon,
  FileSpreadsheetIcon,
  GitBranchIcon,
  RotateCcwIcon,
  ScaleIcon,
  ShieldAlertIcon,
  ShoppingBagIcon,
  UserCheckIcon,
} from 'lucide-react';

export type ErpHeroTrackId = 'ledger' | 'approval' | 'block';

type ErpNodeTone = 'emerald' | 'amber' | 'coral' | 'neutral';

type ErpEventNodeData = {
  readonly code: string;
  readonly title: string;
  readonly metric: string;
  readonly icon: 'po' | 'pos' | 'stock';
  readonly track: ErpHeroTrackId;
  readonly active: boolean;
  readonly tone: ErpNodeTone;
  readonly onSelect: (track: ErpHeroTrackId) => void;
};

type ErpPrismNodeData = {
  readonly activeTrack: ErpHeroTrackId;
  readonly verdict: string;
  readonly hookName: string;
  readonly onCycle: () => void;
};

type ErpOutcomeNodeData = {
  readonly title: string;
  readonly detail: string;
  readonly badge: string;
  readonly tone: 'emerald' | 'amber' | 'coral';
  readonly track: ErpHeroTrackId;
  readonly active: boolean;
  readonly onSelect: (track: ErpHeroTrackId) => void;
};

type ErpSignalEdgeData = {
  readonly tone: 'emerald' | 'amber' | 'coral';
  readonly active: boolean;
};

type ErpHeroNode =
  | Node<ErpEventNodeData, 'erpEvent'>
  | Node<ErpPrismNodeData, 'erpPrism'>
  | Node<ErpOutcomeNodeData, 'erpOutcome'>;

type ErpHeroEdge = Edge<ErpSignalEdgeData, 'erpSignal'>;

const PRISM_META: Record<
  ErpHeroTrackId,
  {
    readonly verdict: string;
    readonly hookName: string;
    readonly tone: 'emerald' | 'amber' | 'coral';
  }
> = {
  ledger: {
    verdict: 'Auto-fill & Post ✓',
    hookName: 'stock.move.post',
    tone: 'emerald',
  },
  approval: {
    verdict: '2-Person Gate',
    hookName: 'purchase_order.create',
    tone: 'amber',
  },
  block: {
    verdict: '422 Atomic Stop',
    hookName: 'pos.apply_discount',
    tone: 'coral',
  },
};

const ErpEventNode = memo(function ErpEventNode({ data }: NodeProps<Node<ErpEventNodeData>>) {
  const Icon =
    data.icon === 'po' ? FileSpreadsheetIcon : data.icon === 'pos' ? ShoppingBagIcon : BoxesIcon;

  return (
    <div
      role="button"
      tabIndex={0}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          data.onSelect(data.track);
        }
      }}
      data-tone={data.tone}
      data-active={data.active ? 'true' : 'false'}
      className="erp-flow-node erp-flow-node--event"
      aria-pressed={data.active}
    >
      <span className="erp-flow-node__head">
        <span className="erp-flow-node__icon" aria-hidden="true">
          <Icon className="size-3.5" />
        </span>
        <span className="erp-flow-node__code">{data.code}</span>
      </span>
      <span className="erp-flow-node__title">{data.title}</span>
      <span className="erp-flow-node__metric">{data.metric}</span>
      <Handle
        type="source"
        position={Position.Right}
        className="erp-flow-handle"
        isConnectable={false}
      />
    </div>
  );
});

const ErpPrismNode = memo(function ErpPrismNode({ data }: NodeProps<Node<ErpPrismNodeData>>) {
  const meta = PRISM_META[data.activeTrack];
  return (
    <div
      role="button"
      tabIndex={0}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          data.onCycle();
        }
      }}
      data-tone={meta.tone}
      className="erp-flow-prism"
      aria-label={`Decision Engine prism (${data.verdict}). Activate to switch rule track.`}
    >
      <Handle
        type="target"
        position={Position.Left}
        className="erp-flow-handle"
        isConnectable={false}
      />
      <span className="erp-flow-prism__ring" aria-hidden="true" />
      <span className="erp-flow-prism__core" aria-hidden="true">
        <GitBranchIcon className="size-5" />
      </span>
      <span className="erp-flow-prism__label">Decision Prism</span>
      <span className="erp-flow-prism__verdict">{data.verdict}</span>
      <span className="erp-flow-prism__hook">{data.hookName}</span>
      <Handle
        type="source"
        position={Position.Right}
        className="erp-flow-handle"
        isConnectable={false}
      />
    </div>
  );
});

const ErpOutcomeNode = memo(function ErpOutcomeNode({ data }: NodeProps<Node<ErpOutcomeNodeData>>) {
  const Icon =
    data.tone === 'emerald' ? ScaleIcon : data.tone === 'amber' ? UserCheckIcon : ShieldAlertIcon;

  return (
    <div
      role="button"
      tabIndex={0}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          data.onSelect(data.track);
        }
      }}
      data-tone={data.tone}
      data-active={data.active ? 'true' : 'false'}
      className="erp-flow-node erp-flow-node--outcome"
      aria-pressed={data.active}
    >
      <Handle
        type="target"
        position={Position.Left}
        className="erp-flow-handle"
        isConnectable={false}
      />
      <span className="erp-flow-node__head">
        <span className="erp-flow-node__icon" aria-hidden="true">
          <Icon className="size-3.5" />
        </span>
        <span className="erp-flow-node__badge">{data.badge}</span>
      </span>
      <span className="erp-flow-node__title">{data.title}</span>
      <span className="erp-flow-node__metric">{data.detail}</span>
    </div>
  );
});

function ErpSignalEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  data,
}: EdgeProps<ErpHeroEdge>) {
  const [edgePath] = getBezierPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
    curvature: 0.34,
  });
  const active = Boolean(data?.active);
  const tone = data?.tone ?? 'emerald';

  return (
    <g className="erp-flow-edge-group" data-tone={tone} data-active={active ? 'true' : 'false'}>
      {active ? <path d={edgePath} className="erp-flow-edge__glow" fill="none" /> : null}
      <BaseEdge id={id} path={edgePath} className="erp-flow-edge__wire" />
      {active ? (
        <circle r="4" className="erp-flow-edge__pulse">
          <animateMotion dur="2.1s" repeatCount="indefinite" path={edgePath} />
        </circle>
      ) : null}
    </g>
  );
}

const NODE_TYPES = {
  erpEvent: ErpEventNode,
  erpPrism: ErpPrismNode,
  erpOutcome: ErpOutcomeNode,
};

const EDGE_TYPES = {
  erpSignal: ErpSignalEdge,
};

const TRACK_ORDER: readonly ErpHeroTrackId[] = ['ledger', 'approval', 'block'];

const BASE_POSITIONS: Record<string, { readonly x: number; readonly y: number }> = {
  'evt-stock': { x: 8, y: 12 },
  'evt-po': { x: 8, y: 118 },
  'evt-pos': { x: 8, y: 224 },
  prism: { x: 234, y: 92 },
  'out-ledger': { x: 458, y: 12 },
  'out-approval': { x: 458, y: 118 },
  'out-block': { x: 458, y: 224 },
};

function buildInitialNodes(
  activeTrack: ErpHeroTrackId,
  onSelectTrack: (track: ErpHeroTrackId) => void,
  onCycleTrack: () => void,
): ErpHeroNode[] {
  const meta = PRISM_META[activeTrack];
  return [
    {
      id: 'evt-stock',
      type: 'erpEvent',
      position: { ...BASE_POSITIONS['evt-stock']! },
      data: {
        code: 'STK #T-904',
        title: 'Stock Transfer',
        metric: '+48 SKU · Costed',
        icon: 'stock',
        track: 'ledger',
        active: activeTrack === 'ledger',
        tone: 'emerald',
        onSelect: onSelectTrack,
      },
    },
    {
      id: 'evt-po',
      type: 'erpEvent',
      position: { ...BASE_POSITIONS['evt-po']! },
      data: {
        code: 'PO #4108',
        title: 'Purchase Order',
        metric: '$7,800 · Over $5k',
        icon: 'po',
        track: 'approval',
        active: activeTrack === 'approval',
        tone: 'amber',
        onSelect: onSelectTrack,
      },
    },
    {
      id: 'evt-pos',
      type: 'erpEvent',
      position: { ...BASE_POSITIONS['evt-pos']! },
      data: {
        code: 'POS #892',
        title: 'Till Discount',
        metric: '32% off · Floor 20%',
        icon: 'pos',
        track: 'block',
        active: activeTrack === 'block',
        tone: 'coral',
        onSelect: onSelectTrack,
      },
    },
    {
      id: 'prism',
      type: 'erpPrism',
      position: { ...BASE_POSITIONS.prism! },
      data: {
        activeTrack,
        verdict: meta.verdict,
        hookName: meta.hookName,
        onCycle: onCycleTrack,
      },
    },
    {
      id: 'out-ledger',
      type: 'erpOutcome',
      position: { ...BASE_POSITIONS['out-ledger']! },
      data: {
        title: 'General Ledger',
        detail: 'DR 1200 · CR 2000',
        badge: 'Balanced',
        tone: 'emerald',
        track: 'ledger',
        active: activeTrack === 'ledger',
        onSelect: onSelectTrack,
      },
    },
    {
      id: 'out-approval',
      type: 'erpOutcome',
      position: { ...BASE_POSITIONS['out-approval']! },
      data: {
        title: 'Approval Gate',
        detail: 'Finance Dir · Stand-in',
        badge: '2-Person',
        tone: 'amber',
        track: 'approval',
        active: activeTrack === 'approval',
        onSelect: onSelectTrack,
      },
    },
    {
      id: 'out-block',
      type: 'erpOutcome',
      position: { ...BASE_POSITIONS['out-block']! },
      data: {
        title: 'Policy Shield',
        detail: '0 partial writes',
        badge: 'HTTP 422',
        tone: 'coral',
        track: 'block',
        active: activeTrack === 'block',
        onSelect: onSelectTrack,
      },
    },
  ];
}

function ErpDecisionFlowInner({
  activeTrack,
  onSelectTrack,
  stageRef,
}: {
  readonly activeTrack: ErpHeroTrackId;
  readonly onSelectTrack: (track: ErpHeroTrackId) => void;
  readonly stageRef: RefObject<HTMLDivElement | null>;
}) {
  const { fitView } = useReactFlow();
  const [hasDragged, setHasDragged] = useState(false);

  // Keep the 3-column architectural flow crisply centered across desktop & mobile resizes
  useEffect(() => {
    const el = stageRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => {
      window.requestAnimationFrame(() => {
        void fitView({ padding: 0.08, duration: 0 });
      });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [fitView, stageRef]);

  const onCycleTrack = useCallback(() => {
    const idx = TRACK_ORDER.indexOf(activeTrack);
    onSelectTrack(TRACK_ORDER[(idx + 1) % TRACK_ORDER.length]!);
  }, [activeTrack, onSelectTrack]);

  const [nodes, setNodes, onNodesChange] = useNodesState<ErpHeroNode>(
    buildInitialNodes(activeTrack, onSelectTrack, onCycleTrack),
  );

  // Sync active highlight state into existing node positions (preserving user drags)
  useEffect(() => {
    const meta = PRISM_META[activeTrack];
    setNodes((current) =>
      current.map((node) => {
        if (node.type === 'erpPrism') {
          return {
            ...node,
            data: {
              ...node.data,
              activeTrack,
              verdict: meta.verdict,
              hookName: meta.hookName,
              onCycle: onCycleTrack,
            },
          };
        }
        if (node.type === 'erpEvent') {
          return {
            ...node,
            data: {
              ...node.data,
              active: node.data.track === activeTrack,
              onSelect: onSelectTrack,
            },
          };
        }
        return {
          ...node,
          data: {
            ...node.data,
            active: node.data.track === activeTrack,
            onSelect: onSelectTrack,
          },
        };
      }),
    );
  }, [activeTrack, onCycleTrack, onSelectTrack, setNodes]);

  const edges = useMemo<ErpHeroEdge[]>(
    () => [
      {
        id: 'e-stock-prism',
        source: 'evt-stock',
        target: 'prism',
        type: 'erpSignal',
        data: { tone: 'emerald', active: activeTrack === 'ledger' },
      },
      {
        id: 'e-po-prism',
        source: 'evt-po',
        target: 'prism',
        type: 'erpSignal',
        data: { tone: 'amber', active: activeTrack === 'approval' },
      },
      {
        id: 'e-pos-prism',
        source: 'evt-pos',
        target: 'prism',
        type: 'erpSignal',
        data: { tone: 'coral', active: activeTrack === 'block' },
      },
      {
        id: 'e-prism-ledger',
        source: 'prism',
        target: 'out-ledger',
        type: 'erpSignal',
        data: { tone: 'emerald', active: activeTrack === 'ledger' },
      },
      {
        id: 'e-prism-approval',
        source: 'prism',
        target: 'out-approval',
        type: 'erpSignal',
        data: { tone: 'amber', active: activeTrack === 'approval' },
      },
      {
        id: 'e-prism-block',
        source: 'prism',
        target: 'out-block',
        type: 'erpSignal',
        data: { tone: 'coral', active: activeTrack === 'block' },
      },
    ],
    [activeTrack],
  );

  const resetLayout = useCallback(() => {
    setNodes((current) =>
      current.map((node) => ({
        ...node,
        position: { ...(BASE_POSITIONS[node.id] ?? node.position) },
      })),
    );
    setHasDragged(false);
    window.requestAnimationFrame(() => {
      void fitView({ padding: 0.08, duration: 260 });
    });
  }, [fitView, setNodes]);

  const handleNodeClick = useCallback(
    (_event: unknown, node: ErpHeroNode) => {
      if (node.type === 'erpPrism') {
        onCycleTrack();
      } else {
        onSelectTrack(node.data.track);
      }
    },
    [onCycleTrack, onSelectTrack],
  );

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      edgeTypes={EDGE_TYPES}
      onNodesChange={onNodesChange}
      onNodeClick={handleNodeClick}
      onNodeDragStart={() => setHasDragged(true)}
      fitView
      fitViewOptions={{ padding: 0.08 }}
      minZoom={0.4}
      maxZoom={1.25}
      nodesDraggable
      nodesConnectable={false}
      elementsSelectable={false}
      zoomOnScroll={false}
      zoomOnPinch={false}
      zoomOnDoubleClick={false}
      panOnScroll={false}
      panOnDrag={false}
      preventScrolling={false}
      proOptions={{ hideAttribution: true }}
      className="erp-flow-canvas"
    >
      <Background variant={BackgroundVariant.Dots} gap={18} size={1.2} className="erp-flow-dots" />
      <Panel position="top-left" className="erp-flow-lanes" aria-hidden="true">
        <span>01 · Events</span>
        <span>03 · Atomic Sync</span>
      </Panel>
      <Panel position="bottom-left" className="erp-flow-hud">
        <span className="erp-flow-hud__pill">Interactive canvas · Drag or click a track</span>
        {hasDragged ? (
          <button
            type="button"
            tabIndex={0}
            onClick={resetLayout}
            className="erp-flow-hud__reset"
            aria-label="Reset Decision Engine canvas layout"
          >
            <RotateCcwIcon className="size-3.5" aria-hidden="true" />
            <span>Reset</span>
          </button>
        ) : null}
      </Panel>
    </ReactFlow>
  );
}

export function ErpDecisionFlowCanvas({
  activeTrack,
  onSelectTrack,
}: {
  readonly activeTrack: ErpHeroTrackId;
  readonly onSelectTrack: (track: ErpHeroTrackId) => void;
}) {
  const stageRef = useRef<HTMLDivElement>(null);

  return (
    <div
      ref={stageRef}
      className="erp-flow-stage"
      data-active-track={activeTrack}
      data-testid="erp-decision-flow-canvas"
      role="region"
      aria-label="Interactive Linear ERP Decision Engine React Flow canvas"
    >
      <div className="erp-flow-stage__aura" aria-hidden="true" />
      <ReactFlowProvider>
        <ErpDecisionFlowInner
          activeTrack={activeTrack}
          onSelectTrack={onSelectTrack}
          stageRef={stageRef}
        />
      </ReactFlowProvider>
    </div>
  );
}
