import type {
  Frame,
  ImageElement,
  LineElement,
  Mm,
  Product,
  ResolvedPrimitive,
  ShapeElement,
} from '../../types';
import { sanitizePathVertices } from '../shapePath';
import { visibleShadow } from './textPrimitives';

function starburstPoints(frame: Frame, points: number): Array<{ xMm: Mm; yMm: Mm }> {
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  const rx = frame.wMm / 2;
  const ry = frame.hMm / 2;
  const inner = 0.62;
  const total = Math.max(5, points) * 2;
  const result: Array<{ xMm: Mm; yMm: Mm }> = [];
  for (let i = 0; i < total; i += 1) {
    const angle = (Math.PI * 2 * i) / total - Math.PI / 2;
    const scale = i % 2 === 0 ? 1 : inner;
    result.push({
      xMm: cx + Math.cos(angle) * rx * scale,
      yMm: cy + Math.sin(angle) * ry * scale,
    });
  }
  return result;
}

function ribbonPoints(frame: Frame): Array<{ xMm: Mm; yMm: Mm }> {
  const notch = Math.min(frame.wMm * 0.12, frame.hMm / 2);
  const { xMm: x, yMm: y, wMm: w, hMm: h } = frame;
  return [
    { xMm: x, yMm: y },
    { xMm: x + w, yMm: y },
    { xMm: x + w - notch, yMm: y + h / 2 },
    { xMm: x + w, yMm: y + h },
    { xMm: x, yMm: y + h },
    { xMm: x + notch, yMm: y + h / 2 },
  ];
}

/**
 * The outline a polygon shape draws, in label millimetres before rotation;
 * null for shapes drawn as an ellipse or a rectangle.
 */
export function shapeOutlinePoints(element: ShapeElement): Array<{ xMm: Mm; yMm: Mm }> | null {
  const { frame } = element;
  const { xMm: x, yMm: y, wMm: w, hMm: h } = frame;
  switch (element.shape) {
    case 'path': {
      const vertices = sanitizePathVertices(element.vertices);
      if (!vertices) return null;
      return vertices.map((vertex) => ({
        xMm: frame.xMm + vertex.x * frame.wMm,
        yMm: frame.yMm + vertex.y * frame.hMm,
      }));
    }
    case 'starburst':
      return starburstPoints(frame, element.points ?? 12);
    case 'ribbon':
      return ribbonPoints(frame);
    case 'triangle':
      return [
        { xMm: x + w / 2, yMm: y },
        { xMm: x + w, yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    case 'hexagon':
      return [
        { xMm: x + w * 0.25, yMm: y },
        { xMm: x + w * 0.75, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.75, yMm: y + h },
        { xMm: x + w * 0.25, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'octagon':
      return [
        { xMm: x + w * 0.3, yMm: y },
        { xMm: x + w * 0.7, yMm: y },
        { xMm: x + w, yMm: y + h * 0.3 },
        { xMm: x + w, yMm: y + h * 0.7 },
        { xMm: x + w * 0.7, yMm: y + h },
        { xMm: x + w * 0.3, yMm: y + h },
        { xMm: x, yMm: y + h * 0.7 },
        { xMm: x, yMm: y + h * 0.3 },
      ];
    case 'pentagon':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.4 },
        { xMm: x + w * 0.8, yMm: y + h },
        { xMm: x + w * 0.2, yMm: y + h },
        { xMm: x, yMm: y + h * 0.4 },
      ];
    case 'chevron':
      return [
        { xMm: x, yMm: y },
        { xMm: x + w * 0.75, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.75, yMm: y + h },
        { xMm: x, yMm: y + h },
        { xMm: x + w * 0.25, yMm: y + h * 0.5 },
      ];
    case 'star':
      return starburstPoints(frame, 5);
    case 'diamond':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'rhombus':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.5 },
      ];
    case 'kite':
      return [
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.35 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.35 },
      ];
    case 'cross': {
      const arm = 0.3;
      return [
        { xMm: x + w * arm, yMm: y },
        { xMm: x + w * (1 - arm), yMm: y },
        { xMm: x + w * (1 - arm), yMm: y + h * arm },
        { xMm: x + w, yMm: y + h * arm },
        { xMm: x + w, yMm: y + h * (1 - arm) },
        { xMm: x + w * (1 - arm), yMm: y + h * (1 - arm) },
        { xMm: x + w * (1 - arm), yMm: y + h },
        { xMm: x + w * arm, yMm: y + h },
        { xMm: x + w * arm, yMm: y + h * (1 - arm) },
        { xMm: x, yMm: y + h * (1 - arm) },
        { xMm: x, yMm: y + h * arm },
        { xMm: x + w * arm, yMm: y + h * arm },
      ];
    }
    case 'arrow-right': {
      const shaft = 0.25;
      return [
        { xMm: x, yMm: y + h * shaft },
        { xMm: x + w * 0.6, yMm: y + h * shaft },
        { xMm: x + w * 0.6, yMm: y },
        { xMm: x + w, yMm: y + h * 0.5 },
        { xMm: x + w * 0.6, yMm: y + h },
        { xMm: x + w * 0.6, yMm: y + h * (1 - shaft) },
        { xMm: x, yMm: y + h * (1 - shaft) },
      ];
    }
    case 'arrow-left': {
      const shaft = 0.25;
      return [
        { xMm: x + w, yMm: y + h * shaft },
        { xMm: x + w * 0.4, yMm: y + h * shaft },
        { xMm: x + w * 0.4, yMm: y },
        { xMm: x, yMm: y + h * 0.5 },
        { xMm: x + w * 0.4, yMm: y + h },
        { xMm: x + w * 0.4, yMm: y + h * (1 - shaft) },
        { xMm: x + w, yMm: y + h * (1 - shaft) },
      ];
    }
    case 'arrow-up': {
      const shaft = 0.25;
      return [
        { xMm: x + w * shaft, yMm: y + h },
        { xMm: x + w * shaft, yMm: y + h * 0.4 },
        { xMm: x, yMm: y + h * 0.4 },
        { xMm: x + w * 0.5, yMm: y },
        { xMm: x + w, yMm: y + h * 0.4 },
        { xMm: x + w * (1 - shaft), yMm: y + h * 0.4 },
        { xMm: x + w * (1 - shaft), yMm: y + h },
      ];
    }
    case 'arrow-down': {
      const shaft = 0.25;
      return [
        { xMm: x + w * shaft, yMm: y },
        { xMm: x + w * (1 - shaft), yMm: y },
        { xMm: x + w * (1 - shaft), yMm: y + h * 0.6 },
        { xMm: x + w, yMm: y + h * 0.6 },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x, yMm: y + h * 0.6 },
        { xMm: x + w * shaft, yMm: y + h * 0.6 },
      ];
    }
    case 'parallelogram': {
      const skew = 0.2;
      return [
        { xMm: x + w * skew, yMm: y },
        { xMm: x + w, yMm: y },
        { xMm: x + w * (1 - skew), yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    }
    case 'trapezoid': {
      const inset = 0.2;
      return [
        { xMm: x + w * inset, yMm: y },
        { xMm: x + w * (1 - inset), yMm: y },
        { xMm: x + w, yMm: y + h },
        { xMm: x, yMm: y + h },
      ];
    }
    case 'heart': {
      // Heart drawn as 28-point polygon approximating Bézier curves
      const cx = x + w / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      const steps = 28;
      for (let i = 0; i <= steps; i++) {
        const t = (i / steps) * Math.PI * 2;
        // Parametric heart curve scaled to frame
        const hx = 16 * Math.sin(t) ** 3;
        const hy = -(
          13 * Math.cos(t) -
          5 * Math.cos(2 * t) -
          2 * Math.cos(3 * t) -
          Math.cos(4 * t)
        );
        pts.push({
          xMm: cx + (hx / 17) * (w / 2),
          yMm: y + h * 0.08 + ((hy + 14) / 30) * h * 0.88,
        });
      }
      return pts;
    }
    case 'cloud': {
      // Cloud approximated by scalloped polygon (20 pts)
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      // Bottom flat
      pts.push({ xMm: x + w * 0.2, yMm: y + h * 0.82 });
      pts.push({ xMm: x + w * 0.8, yMm: y + h * 0.82 });
      // Right bumps
      pts.push({ xMm: x + w * 0.92, yMm: y + h * 0.78 });
      pts.push({ xMm: x + w * 0.98, yMm: y + h * 0.65 });
      pts.push({ xMm: x + w * 0.95, yMm: y + h * 0.52 });
      pts.push({ xMm: x + w * 0.88, yMm: y + h * 0.42 });
      // Top bumps
      pts.push({ xMm: x + w * 0.88, yMm: y + h * 0.33 });
      pts.push({ xMm: x + w * 0.82, yMm: y + h * 0.22 });
      pts.push({ xMm: x + w * 0.72, yMm: y + h * 0.16 });
      pts.push({ xMm: x + w * 0.6, yMm: y + h * 0.18 });
      pts.push({ xMm: x + w * 0.5, yMm: y + h * 0.14 });
      pts.push({ xMm: x + w * 0.4, yMm: y + h * 0.18 });
      pts.push({ xMm: x + w * 0.28, yMm: y + h * 0.16 });
      pts.push({ xMm: x + w * 0.18, yMm: y + h * 0.22 });
      // Left bumps
      pts.push({ xMm: x + w * 0.12, yMm: y + h * 0.33 });
      pts.push({ xMm: x + w * 0.08, yMm: y + h * 0.44 });
      pts.push({ xMm: x + w * 0.05, yMm: y + h * 0.56 });
      pts.push({ xMm: x + w * 0.08, yMm: y + h * 0.68 });
      pts.push({ xMm: x + w * 0.12, yMm: y + h * 0.76 });
      return pts;
    }
    case 'speech-bubble': {
      // Rounded rectangle with a tail pointing down-left
      const r = Math.min(w, h) * 0.12;
      const tailW = w * 0.12;
      const tailX = x + w * 0.2;
      const bodyH = h * 0.78;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      // Top edge (left to right)
      pts.push({ xMm: x + r, yMm: y });
      pts.push({ xMm: x + w - r, yMm: y });
      // Top-right corner
      pts.push({ xMm: x + w, yMm: y + r });
      // Right edge
      pts.push({ xMm: x + w, yMm: y + bodyH - r });
      // Bottom-right corner
      pts.push({ xMm: x + w - r, yMm: y + bodyH });
      // Bottom edge to tail
      pts.push({ xMm: tailX + tailW, yMm: y + bodyH });
      // Tail
      pts.push({ xMm: tailX - w * 0.05, yMm: y + h });
      pts.push({ xMm: tailX, yMm: y + bodyH });
      // Bottom-left
      pts.push({ xMm: x + r, yMm: y + bodyH });
      pts.push({ xMm: x, yMm: y + bodyH - r });
      // Left edge
      pts.push({ xMm: x, yMm: y + r });
      // Top-left corner
      pts.push({ xMm: x + r, yMm: y });
      return pts;
    }
    case 'callout': {
      // Rectangular callout with bottom-centre pointer
      const ptrW = w * 0.1;
      const ptrH = h * 0.2;
      const bodyH = h - ptrH;
      return [
        { xMm: x, yMm: y },
        { xMm: x + w, yMm: y },
        { xMm: x + w, yMm: y + bodyH },
        { xMm: x + w * 0.55, yMm: y + bodyH },
        { xMm: x + w * 0.5, yMm: y + h },
        { xMm: x + w * 0.5 - ptrW, yMm: y + bodyH },
        { xMm: x, yMm: y + bodyH },
      ];
    }
    case 'semicircle': {
      // Top semicircle approximated with 20 polygon points
      const cx = x + w / 2;
      const cy = y + h;
      const rx = w / 2;
      const ry = h;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      const segments = 20;
      for (let i = 0; i <= segments; i++) {
        const angle = Math.PI + (Math.PI * i) / segments;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    case 'decagon': {
      const cx = x + w / 2;
      const cy = y + h / 2;
      const rx = w / 2;
      const ry = h / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      for (let i = 0; i < 10; i++) {
        const angle = (Math.PI * 2 * i) / 10 - Math.PI / 2;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    case 'heptagon': {
      const cx = x + w / 2;
      const cy = y + h / 2;
      const rx = w / 2;
      const ry = h / 2;
      const pts: Array<{ xMm: Mm; yMm: Mm }> = [];
      for (let i = 0; i < 7; i++) {
        const angle = (Math.PI * 2 * i) / 7 - Math.PI / 2;
        pts.push({
          xMm: cx + Math.cos(angle) * rx,
          yMm: cy + Math.sin(angle) * ry,
        });
      }
      return pts;
    }
    default:
      return null;
  }
}

export function resolveShapeElement(element: ShapeElement): ResolvedPrimitive[] {
  const opacity = element.opacity ?? 1;
  const paint = {
    fill: element.fill,
    gradient: element.gradient,
    stroke: element.stroke,
    shadow: visibleShadow(element.shadow),
    opacity,
  };
  // Pill: a fully rounded rectangle (capsule)
  if (element.shape === 'pill') {
    return [
      {
        kind: 'rect',
        elementId: element.id,
        frame: element.frame,
        radiusMm: Math.min(element.frame.wMm, element.frame.hMm) / 2,
        ...paint,
      },
    ];
  }
  // Ring: an ellipse drawn as stroke only (fill transparent)
  if (element.shape === 'ring') {
    return [
      {
        kind: 'ellipse',
        elementId: element.id,
        frame: element.frame,
        ...paint,
        fill: undefined,
        stroke: element.stroke ?? {
          color: element.fill,
          widthMm: Math.min(element.frame.wMm, element.frame.hMm) * 0.1,
          dash: 'solid',
        },
      },
    ];
  }
  const points = shapeOutlinePoints(element);
  if (points) {
    return [
      {
        kind: 'polygon',
        elementId: element.id,
        frame: element.frame,
        points,
        ...paint,
      },
    ];
  }
  if (element.shape === 'ellipse') {
    return [
      {
        kind: 'ellipse',
        elementId: element.id,
        frame: element.frame,
        ...paint,
      },
    ];
  }
  return [
    {
      kind: 'rect',
      elementId: element.id,
      frame: element.frame,
      radiusMm: element.radiusMm ?? 0,
      ...paint,
    },
  ];
}

export function resolveLineElement(element: LineElement): ResolvedPrimitive[] {
  const { xMm, yMm, wMm, hMm } = element.frame;
  const horizontal = element.orientation === 'horizontal';
  return [
    {
      kind: 'line',
      elementId: element.id,
      frame: element.frame,
      x1Mm: horizontal ? xMm : xMm + wMm / 2,
      y1Mm: horizontal ? yMm + hMm / 2 : yMm,
      x2Mm: horizontal ? xMm + wMm : xMm + wMm / 2,
      y2Mm: horizontal ? yMm + hMm / 2 : yMm + hMm,
      stroke: element.stroke,
      opacity: element.opacity ?? 1,
    },
  ];
}

export function resolveImageElement(
  element: ImageElement,
  product: Product | null,
): ResolvedPrimitive[] {
  return [
    {
      kind: 'image',
      elementId: element.id,
      frame: element.frame,
      src: element.src || product?.imageSrc || '',
      fit: element.fit,
      radiusMm: element.radiusMm ?? 0,
      opacity: element.opacity ?? 1,
      adjust: element.adjust,
    },
  ];
}
