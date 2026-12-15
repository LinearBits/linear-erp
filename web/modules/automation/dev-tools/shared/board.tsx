import type { CSSProperties, ReactNode } from 'react';
import {
  Handle,
  Position,
  type EdgeTypes,
  type Node,
  type NodeProps,
  type NodeTypes,
} from '@xyflow/react';
import { Check, Copy } from 'lucide-react';
import { BLEED, PuzzleEdge, PuzzlePanel, type Joint, type JointSide } from './puzzle';

/** Card chrome shared by the epoch and UUID puzzle boards. */
export const PANEL =
  'relative min-w-0 overflow-hidden rounded-[18px] before:pointer-events-none before:absolute before:inset-x-0 before:top-0 before:h-0.5 before:bg-gradient-to-r before:to-transparent';
export const CARD_HEADING = 'flex items-start justify-between gap-3';
export const EYEBROW =
  'inline-flex items-center gap-1.5 whitespace-nowrap text-[8px] font-extrabold uppercase tracking-[.11em]';
export const STEP_BADGE =
  'grid size-5 shrink-0 place-items-center rounded-full border border-current bg-current/5 font-mono text-[7px] tracking-tight';
export const ACTION_BADGE =
  'rounded-full bg-current/10 px-1.5 py-0.5 text-[7px] not-italic tracking-[.08em]';
const SMALL_BUTTON_SHAPE =
  'inline-flex min-h-7 items-center justify-center gap-1 whitespace-nowrap rounded-lg border bg-panel px-2.5 text-[9px] font-semibold transition hover:-translate-y-px hover:border-[var(--eh)] hover:text-[var(--eh-ink)]';
const SMALL_BUTTON_IDLE = 'border-edge text-ink3';
export const SMALL_BUTTON = `${SMALL_BUTTON_SHAPE} ${SMALL_BUTTON_IDLE}`;

/** A small button whose chosen state swaps the idle border and text for `onTone`. */
export function smallButton(on: boolean, onTone: string): string {
  return `${SMALL_BUTTON_SHAPE} ${on ? onTone : SMALL_BUTTON_IDLE}`;
}
export const QUICK_BUTTON =
  'inline-flex min-h-9 items-center justify-center gap-1 whitespace-nowrap rounded-xl border border-edge bg-panel px-2.5 font-sans text-[12px] font-normal text-ink2 transition hover:-translate-y-px hover:border-[var(--eh)] hover:text-[var(--eh-ink)]';
export const COPY_BUTTON =
  'grid size-7 shrink-0 place-items-center rounded-lg border border-edge bg-panel2 text-ink3 transition hover:-translate-y-px hover:border-[var(--eh)] hover:text-[var(--eh-ink)]';
export const APP_SHELL =
  'relative flex min-h-0 flex-1 flex-col overflow-y-auto overflow-x-hidden bg-bg text-ink transition-colors';

// Width reserved on desktop so the fixed-position sidebar never overlaps the
// board's leftmost card: just the icon rail (left-3 + ~54px) when collapsed,
// or the rail plus its 320px flyout panel (+ 8px gap) once one is open.
export const SIDEBAR_RAIL_SPACE = 84;
export const SIDEBAR_PANEL_SPACE = 412;

const ANCHOR_CARD_WIDTH = 820;
const CARD_WIDTH = 410;
const COMPACT_CARD_WIDTH = 350;
const FALLBACK_ACCENT = '#7c3aed';

type Point = { x: number; y: number };

export type PuzzleConnection = {
  id: string;
  source: string;
  target: string;
  sourceSide: JointSide;
  sourceOffset: number;
  targetSide: JointSide;
  targetOffset: number;
  accent: string;
};

type PanelHandle = {
  id: string;
  type: 'source' | 'target';
  position: Position;
  style: CSSProperties;
};

type FlowNodeData = {
  label: string;
  accent: string;
  width?: number;
  joints?: Joint[];
  handles?: PanelHandle[];
  pulsing?: boolean;
  content?: ReactNode;
};

export type BoardNode = Node<FlowNodeData, 'panel'>;

const POSITION_BY_SIDE: Record<JointSide, Position> = {
  top: Position.Top,
  right: Position.Right,
  bottom: Position.Bottom,
  left: Position.Left,
};

function FlowPanelNode({ data }: NodeProps<BoardNode>) {
  return (
    <div className="flow-panel">
      <PuzzlePanel
        width={data.width ?? 280}
        joints={data.joints ?? []}
        pulsing={Boolean(data.pulsing)}
      >
        {data.content}
      </PuzzlePanel>
      {data.handles?.map((handle) => (
        <Handle
          key={`${handle.id}-${handle.type}`}
          id={handle.id}
          className="puzzle-handle"
          type={handle.type}
          position={handle.position}
          style={handle.style}
          isConnectable={false}
        />
      ))}
    </div>
  );
}

export const FLOW_NODE_TYPES = { panel: FlowPanelNode } satisfies NodeTypes;
export const FLOW_EDGE_TYPES = { puzzle: PuzzleEdge } satisfies EdgeTypes;

/** Piece ids in assembly order: the wide anchor, then four 410px cards. */
export type BoardOrder = readonly [string, string, string, string, string];

export interface BoardSpec {
  readonly order: BoardOrder;
  readonly labels: Readonly<Record<string, string>>;
  readonly accents: Readonly<Record<string, string>>;
  /** Card heights assumed until a piece has been measured. */
  readonly heights: Readonly<Record<string, number>>;
}

const DESKTOP_POSITIONS: readonly Point[] = [
  { x: 20, y: 20 },
  { x: 660, y: 100 },
  { x: -50, y: 450 },
  { x: 330, y: 530 },
  { x: 700, y: 440 },
];
const COMPACT_POSITIONS: readonly Point[] = [
  { x: 20, y: 20 },
  { x: 62, y: 470 },
  { x: -22, y: 900 },
  { x: 58, y: 1330 },
  { x: -10, y: 1760 },
];
const DESKTOP_SCATTER: readonly Point[] = [
  { x: -40, y: -10 },
  { x: 90, y: 50 },
  { x: -70, y: 80 },
  { x: 20, y: 130 },
  { x: 110, y: 70 },
];
const COMPACT_SCATTER: readonly Point[] = [
  { x: 0, y: 0 },
  { x: 40, y: 60 },
  { x: -40, y: 120 },
  { x: 40, y: 180 },
  { x: -40, y: 240 },
];

function byOrder(order: BoardOrder, points: readonly Point[]): Record<string, Point> {
  return Object.fromEntries(order.map((id, index) => [id, points[index] ?? { x: 0, y: 0 }]));
}

/**
 * The five-piece puzzle board both tools assemble. On desktop the anchor sits
 * top-left, the second piece plugs into its right edge, the third hangs off its
 * bottom, and the last two chain rightward from the third. The compact board
 * is one vertical strip, each piece plugging into the one above.
 */
export function defineBoard({ order, labels, accents, heights }: BoardSpec) {
  const [anchor, beside, below, next, last] = order;
  const joint = (
    source: string,
    target: string,
    side: 'right' | 'bottom',
    offset: number,
  ): PuzzleConnection => ({
    id: target,
    source,
    target,
    sourceSide: side,
    sourceOffset: offset,
    targetSide: side === 'right' ? 'left' : 'top',
    targetOffset: offset,
    accent: accents[target] ?? FALLBACK_ACCENT,
  });
  const desktopConnections: readonly PuzzleConnection[] = [
    joint(anchor, beside, 'right', 110),
    joint(anchor, below, 'bottom', 140),
    joint(below, next, 'right', 150),
    joint(next, last, 'right', 150),
  ];
  const compactConnections: readonly PuzzleConnection[] = [
    joint(anchor, beside, 'bottom', 175),
    joint(beside, below, 'bottom', 175),
    joint(below, next, 'bottom', 175),
    joint(next, last, 'bottom', 175),
  ];
  const desktopScatter = byOrder(order, DESKTOP_SCATTER);
  const compactScatter = byOrder(order, COMPACT_SCATTER);

  const cardWidth = (id: string, compact: boolean) =>
    compact ? COMPACT_CARD_WIDTH : id === anchor ? ANCHOR_CARD_WIDTH : CARD_WIDTH;

  // Where the child piece sits, relative to its anchor, when the two are flush
  // and the tab exactly fills the socket. Node positions include the BLEED
  // margin around each card, so card edges meet when positions differ by the
  // card size alone.
  const dockDelta = (
    connection: PuzzleConnection,
    compact: boolean,
    anchorMeasuredHeight: number | undefined,
  ) => {
    if (connection.sourceSide === 'right') {
      return {
        dx: cardWidth(connection.source, compact),
        dy: connection.sourceOffset - connection.targetOffset,
      };
    }
    const anchorCardHeight =
      (anchorMeasuredHeight ?? (heights[connection.source] ?? 0) + BLEED * 2) - BLEED * 2;
    return { dx: connection.sourceOffset - connection.targetOffset, dy: anchorCardHeight };
  };

  const chromeFor = (
    nodeId: string,
    connections: readonly PuzzleConnection[],
    docked: Record<string, boolean>,
    nearId: string | null,
    compact: boolean,
  ) => {
    const joints: Joint[] = [];
    const handles: PanelHandle[] = [];
    for (const connection of connections) {
      const role =
        connection.source === nodeId ? 'source' : connection.target === nodeId ? 'target' : null;
      if (!role) continue;
      const side = role === 'source' ? connection.sourceSide : connection.targetSide;
      const offset = role === 'source' ? connection.sourceOffset : connection.targetOffset;
      joints.push({
        side,
        offset,
        kind: role === 'source' ? 'tab' : 'socket',
        accent: connection.accent,
        state: nearId === connection.id ? 'hot' : docked[connection.id] ? 'locked' : 'open',
      });
      const width = cardWidth(nodeId, compact);
      const style: CSSProperties =
        side === 'right'
          ? { left: BLEED + width, top: BLEED + offset }
          : side === 'left'
            ? { left: BLEED, top: BLEED + offset }
            : side === 'bottom'
              ? { left: BLEED + offset, top: `calc(100% - ${BLEED}px)` }
              : { left: BLEED + offset, top: BLEED };
      handles.push({ id: connection.id, type: role, position: POSITION_BY_SIDE[side], style });
    }
    return { joints, handles };
  };

  const createFlowNodes = (compact: boolean): BoardNode[] => {
    const positions = compact ? COMPACT_POSITIONS : DESKTOP_POSITIONS;
    return order.map((id, index) => ({
      id,
      type: 'panel' as const,
      position: positions[index] ?? { x: 0, y: 0 },
      dragHandle: '.drag-handle',
      data: { label: labels[id] ?? id, accent: accents[id] ?? FALLBACK_ACCENT },
    }));
  };

  return {
    order,
    labels,
    heights,
    connections: (compact: boolean) => (compact ? compactConnections : desktopConnections),
    scatter: (compact: boolean) => (compact ? compactScatter : desktopScatter),
    cardWidth,
    dockDelta,
    chromeFor,
    createFlowNodes,
  };
}

export type Board = ReturnType<typeof defineBoard>;

/** A card's icon-only copy button; it shows a tick while its value is on the clipboard. */
export function CopyAction({
  value,
  id,
  label,
  copied,
  onCopy,
}: {
  value: string;
  id: string;
  label: string;
  copied: string | null;
  onCopy: (value: string, id: string) => void;
}) {
  const active = copied === id;
  return (
    <button
      className={`copy-action nodrag ${COPY_BUTTON}`}
      type="button"
      onClick={() => onCopy(value, id)}
      aria-label={active ? `${label} copied` : `Copy ${label}`}
      title={active ? 'Copied' : `Copy ${label}`}
    >
      {active ? <Check size={14} /> : <Copy size={14} />}
    </button>
  );
}
