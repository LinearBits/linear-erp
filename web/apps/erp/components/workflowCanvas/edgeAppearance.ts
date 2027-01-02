import { MarkerType, type Edge, type EdgeMarker } from '@xyflow/react';

const DASH_PATTERNS: Record<string, string> = {
  dashed: '7 5',
  dotted: '0.5 5',
};

const ARROW_MARKER: EdgeMarker = {
  type: MarkerType.ArrowClosed,
  width: 16,
  height: 16,
};

/**
 * Applies ERP workflow wire styling (`stroke`, `dash`, `arrow`) from `edge.data`
 * directly onto a React Flow `Edge` without external studio dependencies.
 */
export function applyEdgeAppearance(edge: Edge): Edge {
  const data = (edge.data ?? {}) as Record<string, unknown>;
  const stroke =
    typeof data['stroke'] === 'string' && data['stroke'].trim() ? data['stroke'].trim() : undefined;
  const dash = typeof data['dash'] === 'string' ? DASH_PATTERNS[data['dash']] : undefined;
  const arrow = typeof data['arrow'] === 'string' ? data['arrow'] : undefined;

  const marker: EdgeMarker | undefined = stroke ? { ...ARROW_MARKER, color: stroke } : ARROW_MARKER;
  const markerEnd = arrow === 'end' || arrow === 'both' ? marker : edge.markerEnd;
  const markerStart = arrow === 'both' ? marker : edge.markerStart;

  const style =
    stroke || dash
      ? {
          ...edge.style,
          ...(stroke ? { stroke } : {}),
          ...(dash ? { strokeDasharray: dash } : {}),
        }
      : edge.style;

  return {
    ...edge,
    ...(style ? { style } : {}),
    ...(markerEnd !== undefined ? { markerEnd } : {}),
    ...(markerStart !== undefined ? { markerStart } : {}),
  };
}
