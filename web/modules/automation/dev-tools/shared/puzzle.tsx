import { useEffect, useRef, useState, type ReactNode } from 'react';
import { getBezierPath, type EdgeProps } from '@xyflow/react';

export type JointSide = 'top' | 'right' | 'bottom' | 'left';
type JointKind = 'tab' | 'socket';
type JointState = 'locked' | 'open' | 'hot';

export type Joint = {
  side: JointSide;
  offset: number;
  kind: JointKind;
  accent: string;
  state: JointState;
};

// Jigsaw joint: two fillet arcs (radius F) pinch into a knob arc (radius KR)
// whose center sits YK from the edge. XF keeps the fillets tangent to both
// the edge line and the knob, so every seam is a smooth curve.
const F = 6;
const KR = 10;
const YK = 15;
const XF = Math.sqrt((F + KR) ** 2 - (YK - F) ** 2);
export const BLEED = 26;
const CORNER = 18;

type Pt = { x: number; y: number };

const fmt = (value: number) => Math.round(value * 100) / 100;
const pt = (point: Pt) => `${fmt(point.x)} ${fmt(point.y)}`;

function jointSegment(base: Pt, edge: Pt, normal: Pt, kind: JointKind) {
  const sign = kind === 'tab' ? 1 : -1;
  const enter = { x: base.x - edge.x * XF, y: base.y - edge.y * XF };
  const exit = { x: base.x + edge.x * XF, y: base.y + edge.y * XF };
  const knob = { x: base.x + normal.x * sign * YK, y: base.y + normal.y * sign * YK };
  const tangent = (filletCenter: Pt) => {
    const dx = knob.x - filletCenter.x;
    const dy = knob.y - filletCenter.y;
    const distance = Math.hypot(dx, dy);
    return { x: filletCenter.x + (dx / distance) * F, y: filletCenter.y + (dy / distance) * F };
  };
  const t1 = tangent({ x: enter.x + normal.x * sign * F, y: enter.y + normal.y * sign * F });
  const t2 = tangent({ x: exit.x + normal.x * sign * F, y: exit.y + normal.y * sign * F });
  const [filletSweep, knobSweep] = kind === 'tab' ? [0, 1] : [1, 0];
  return {
    enter,
    d: `A ${F} ${F} 0 0 ${filletSweep} ${pt(t1)} A ${KR} ${KR} 0 1 ${knobSweep} ${pt(t2)} A ${F} ${F} 0 0 ${filletSweep} ${pt(exit)}`,
  };
}

const SIDES: Record<
  JointSide,
  {
    edge: Pt;
    normal: Pt;
    base: (offset: number, w: number, h: number) => Pt;
  }
> = {
  top: { edge: { x: 1, y: 0 }, normal: { x: 0, y: -1 }, base: (o) => ({ x: o, y: 0 }) },
  right: { edge: { x: 0, y: 1 }, normal: { x: 1, y: 0 }, base: (o, w) => ({ x: w, y: o }) },
  bottom: { edge: { x: -1, y: 0 }, normal: { x: 0, y: 1 }, base: (o, _w, h) => ({ x: o, y: h }) },
  left: { edge: { x: 0, y: -1 }, normal: { x: -1, y: 0 }, base: (o) => ({ x: 0, y: o }) },
};

function puzzlePath(w: number, h: number, joints: Joint[]) {
  const onSide = (side: JointSide, reversed: boolean) =>
    joints
      .filter((joint) => joint.side === side)
      .sort((a, b) => (reversed ? b.offset - a.offset : a.offset - b.offset));
  const parts = [`M ${CORNER} 0`];
  const walk = (side: JointSide, reversed: boolean, end: Pt) => {
    const { edge, normal, base } = SIDES[side];
    for (const joint of onSide(side, reversed)) {
      const segment = jointSegment(base(joint.offset, w, h), edge, normal, joint.kind);
      parts.push(`L ${pt(segment.enter)}`, segment.d);
    }
    parts.push(`L ${pt(end)}`);
  };
  walk('top', false, { x: w - CORNER, y: 0 });
  parts.push(`A ${CORNER} ${CORNER} 0 0 1 ${w} ${CORNER}`);
  walk('right', false, { x: w, y: h - CORNER });
  parts.push(`A ${CORNER} ${CORNER} 0 0 1 ${w - CORNER} ${h}`);
  walk('bottom', true, { x: CORNER, y: h });
  parts.push(`A ${CORNER} ${CORNER} 0 0 1 0 ${h - CORNER}`);
  walk('left', true, { x: 0, y: CORNER });
  parts.push(`A ${CORNER} ${CORNER} 0 0 1 ${CORNER} 0`, 'Z');
  return parts.join(' ');
}

function rimPath(w: number, h: number, joint: Joint) {
  const { edge, normal, base } = SIDES[joint.side];
  const segment = jointSegment(base(joint.offset, w, h), edge, normal, joint.kind);
  return `M ${pt(segment.enter)} ${segment.d}`;
}

export function PuzzlePanel({
  width,
  joints,
  pulsing,
  children,
}: {
  width: number;
  joints: Joint[];
  pulsing: boolean;
  children: ReactNode;
}) {
  const contentRef = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState(0);

  useEffect(() => {
    const element = contentRef.current;
    if (!element) return;
    let frame = 0;
    let fallback = 0;
    // Deferring the measurement keeps the observer callback free of layout
    // work, which would otherwise trigger "ResizeObserver loop" warnings.
    // requestAnimationFrame alone can stall indefinitely for a backgrounded
    // tab (no compositor frame to align to), so a short timeout backs it up.
    const measure = () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(fallback);
      frame = requestAnimationFrame(() => setHeight(element.offsetHeight));
      fallback = window.setTimeout(() => setHeight(element.offsetHeight), 150);
    };
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    setHeight(element.offsetHeight);
    return () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(fallback);
      observer.disconnect();
    };
  }, []);

  const outerWidth = width + BLEED * 2;
  const outerHeight = (height || 40) + BLEED * 2;
  const d = height > 0 ? puzzlePath(width, height, joints) : '';

  return (
    <div
      className={`puzzle-wrap${pulsing ? ' is-pulsing' : ''}`}
      style={{ width: outerWidth, padding: BLEED }}
    >
      {height > 0 && (
        <svg
          className="puzzle-chrome"
          width={outerWidth}
          height={outerHeight}
          viewBox={`${-BLEED} ${-BLEED} ${outerWidth} ${outerHeight}`}
          aria-hidden="true"
        >
          <path className="puzzle-fill" d={d} />
          <path className="puzzle-stroke" d={d} />
          {joints.map((joint, index) => (
            <path
              key={index}
              className={`puzzle-rim is-${joint.state}`}
              d={rimPath(width, height, joint)}
              style={{ stroke: joint.accent, color: joint.accent }}
            />
          ))}
        </svg>
      )}
      <div
        className="puzzle-content"
        ref={contentRef}
        style={{ width, clipPath: d ? `path('${d}')` : undefined }}
      >
        {children}
      </div>
    </div>
  );
}

const MINI_PIECE = 'M -6 -5 h 8 v 3 a 2.5 2.5 0 1 1 0 4 v 3 h -8 z';

type PuzzleEdgeData = { accent: string; near?: boolean };

export function PuzzleEdge({
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  data,
}: EdgeProps) {
  const [path] = getBezierPath({
    sourceX,
    sourceY,
    targetX,
    targetY,
    sourcePosition,
    targetPosition,
    curvature: 0.4,
  });
  const edgeData = data as PuzzleEdgeData | undefined;
  const accent = edgeData?.accent ?? 'var(--accent)';
  return (
    <g className={`puzzle-edge${edgeData?.near ? ' is-near' : ''}`}>
      <path d={path} className="puzzle-edge-glow" style={{ stroke: accent }} />
      <path d={path} className="puzzle-edge-line" style={{ stroke: accent }} />
      <path d={MINI_PIECE} className="puzzle-edge-piece" style={{ fill: accent }}>
        <animateMotion dur="2.6s" repeatCount="indefinite" rotate="auto" path={path} />
      </path>
    </g>
  );
}
