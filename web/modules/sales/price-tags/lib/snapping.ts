import type { Frame, LabelElement, Mm } from '../types';
import { MM_TO_PX } from './units';

/** How close, in screen pixels, an edge must come before it snaps. */
const SNAP_THRESHOLD_PX = 6;

export interface SnapGuide {
  orientation: 'vertical' | 'horizontal';
  positionMm: Mm;
}

export interface SnapResult {
  dxMm: Mm;
  dyMm: Mm;
  guides: SnapGuide[];
}

export interface SnapTargets {
  vertical: number[];
  horizontal: number[];
}

export interface GestureSnap {
  targets: SnapTargets;
  thresholdMm: Mm;
}

export interface FrameBounds {
  minX: Mm;
  maxX: Mm;
  minY: Mm;
  maxY: Mm;
}

/** Union box of unrotated frames; no frames give inverted infinite bounds. */
export function frameBounds(frames: readonly Frame[]): FrameBounds {
  const bounds = {
    minX: Infinity,
    maxX: -Infinity,
    minY: Infinity,
    maxY: -Infinity,
  };
  for (const frame of frames) {
    bounds.minX = Math.min(bounds.minX, frame.xMm);
    bounds.maxX = Math.max(bounds.maxX, frame.xMm + frame.wMm);
    bounds.minY = Math.min(bounds.minY, frame.yMm);
    bounds.maxY = Math.max(bounds.maxY, frame.yMm + frame.hMm);
  }
  return bounds;
}

/**
 * Clamps one translation against the union box of the moving frames, so a group
 * drag or nudge stays rigid instead of each member stopping at the edge on its
 * own.
 */
export function clampGroupTranslation(
  frames: readonly Frame[],
  dxMm: Mm,
  dyMm: Mm,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
  overhangMm: Mm = 2,
): { dxMm: Mm; dyMm: Mm } {
  if (frames.length === 0) return { dxMm, dyMm };
  const { minX, maxX, minY, maxY } = frameBounds(frames);

  const clampAxis = (delta: Mm, min: Mm, max: Mm, labelSize: Mm): Mm => {
    const lo = -overhangMm - min;
    const hi = labelSize + overhangMm - max;
    // A group larger than label + bleed has inverted bounds; leave it free.
    if (hi < lo) return delta;
    // A group already past an edge never moves further out, nor jumps back in.
    return Math.min(Math.max(delta, Math.min(lo, 0)), Math.max(hi, 0));
  };

  return {
    dxMm: clampAxis(dxMm, minX, maxX, labelWidthMm),
    dyMm: clampAxis(dyMm, minY, maxY, labelHeightMm),
  };
}

/** Label-space snap reach that renders as `thresholdPx` at the given zoom. */
export function snapThresholdMm(zoom: number, thresholdPx: number = SNAP_THRESHOLD_PX): Mm {
  return thresholdPx / (MM_TO_PX * Math.max(zoom, 0.01));
}

export function snapTargets(
  others: readonly Frame[],
  labelWidthMm: Mm,
  labelHeightMm: Mm,
): SnapTargets {
  const vertical = new Set<number>([0, labelWidthMm / 2, labelWidthMm]);
  const horizontal = new Set<number>([0, labelHeightMm / 2, labelHeightMm]);
  for (const frame of others) {
    vertical.add(frame.xMm);
    vertical.add(frame.xMm + frame.wMm / 2);
    vertical.add(frame.xMm + frame.wMm);
    horizontal.add(frame.yMm);
    horizontal.add(frame.yMm + frame.hMm / 2);
    horizontal.add(frame.yMm + frame.hMm);
  }
  return { vertical: [...vertical], horizontal: [...horizontal] };
}

function bestSnap(
  edges: number[],
  targets: number[],
  threshold: Mm,
): { delta: Mm; target: Mm } | null {
  let best: { delta: Mm; target: Mm } | null = null;
  for (const edge of edges) {
    for (const target of targets) {
      const delta = target - edge;
      if (Math.abs(delta) <= threshold && (!best || Math.abs(delta) < Math.abs(best.delta))) {
        best = { delta, target };
      }
    }
  }
  return best;
}

/** Adjusts a proposed move so edges/centres lock onto neighbours and the label. */
export function snapMove(
  frame: Frame,
  proposedDx: Mm,
  proposedDy: Mm,
  targets: SnapTargets,
  threshold: Mm,
): SnapResult {
  const xEdges = [
    frame.xMm + proposedDx,
    frame.xMm + frame.wMm / 2 + proposedDx,
    frame.xMm + frame.wMm + proposedDx,
  ];
  const yEdges = [
    frame.yMm + proposedDy,
    frame.yMm + frame.hMm / 2 + proposedDy,
    frame.yMm + frame.hMm + proposedDy,
  ];

  const snapX = bestSnap(xEdges, targets.vertical, threshold);
  const snapY = bestSnap(yEdges, targets.horizontal, threshold);

  const guides: SnapGuide[] = [];
  if (snapX) guides.push({ orientation: 'vertical', positionMm: snapX.target });
  if (snapY) guides.push({ orientation: 'horizontal', positionMm: snapY.target });

  return {
    dxMm: proposedDx + (snapX?.delta ?? 0),
    dyMm: proposedDy + (snapY?.delta ?? 0),
    guides,
  };
}

/** Keeps only the axis the pointer has travelled further along. */
export function constrainToAxis(dxMm: Mm, dyMm: Mm): { dxMm: Mm; dyMm: Mm } {
  return Math.abs(dxMm) >= Math.abs(dyMm) ? { dxMm, dyMm: 0 } : { dxMm: 0, dyMm };
}

export interface MoveModifiers {
  /** Shift: move along the dominant axis only. */
  axisLock?: boolean | undefined;
  /** Null while Cmd/Ctrl is held: no snapping and no guides. */
  snap?: GestureSnap | null | undefined;
}

/** The translation a move drag applies once Shift and Cmd/Ctrl are honoured. */
export function moveWithModifiers(
  frame: Frame,
  dxMm: Mm,
  dyMm: Mm,
  { axisLock = false, snap = null }: MoveModifiers = {},
): SnapResult {
  const moved = axisLock ? constrainToAxis(dxMm, dyMm) : { dxMm, dyMm };
  if (!snap) return { ...moved, guides: [] };
  const snapped = snapMove(frame, moved.dxMm, moved.dyMm, snap.targets, snap.thresholdMm);
  if (!axisLock) return snapped;
  const alongX = moved.dyMm === 0;
  return {
    dxMm: alongX ? snapped.dxMm : 0,
    dyMm: alongX ? 0 : snapped.dyMm,
    guides: snapped.guides.filter((guide) => (guide.orientation === 'vertical') === alongX),
  };
}

/** Below this a translation is rounding noise from snapping back to the start. */
const NO_MOVE_MM = 1e-9;

/**
 * One move-drag step for a group: Shift and Cmd/Ctrl apply to the primary
 * frame, then the translation is clamped rigidly against the whole group. A
 * step that snaps back onto the start comes out as exactly zero.
 */
export function moveGroupWithModifiers(
  frames: readonly Frame[],
  primary: Frame,
  dxMm: Mm,
  dyMm: Mm,
  modifiers: MoveModifiers,
  labelWidthMm: Mm,
  labelHeightMm: Mm,
): SnapResult {
  const moved = moveWithModifiers(primary, dxMm, dyMm, modifiers);
  const clamped = clampGroupTranslation(
    frames,
    moved.dxMm,
    moved.dyMm,
    labelWidthMm,
    labelHeightMm,
  );
  const settle = (delta: Mm): Mm => (Math.abs(delta) < NO_MOVE_MM ? 0 : delta);
  return {
    dxMm: settle(clamped.dxMm),
    dyMm: settle(clamped.dyMm),
    guides: moved.guides,
  };
}

/** Wraps any angle into 0..360 (360 itself becomes 0). */
export function normaliseAngle(deg: number): number {
  const wrapped = deg % 360;
  if (wrapped < 0) return wrapped + 360;
  return wrapped === 0 ? 0 : wrapped;
}

export interface RotationOptions {
  snapDeg?: number | undefined;
}

/**
 * Bearing of the pointer around a frame centre, measured like a CSS rotation:
 * 0 is straight up and the angle grows clockwise on a y-down canvas.
 * `startAngleDeg` is the answer for a pointer sitting exactly on the centre,
 * where no bearing exists.
 */
export function rotationFromPointer(
  centre: { xMm: Mm; yMm: Mm },
  pointer: { xMm: Mm; yMm: Mm },
  startAngleDeg: number,
  opts: RotationOptions = {},
): number {
  const dx = pointer.xMm - centre.xMm;
  const dy = pointer.yMm - centre.yMm;
  const degenerate = Math.abs(dx) < 1e-9 && Math.abs(dy) < 1e-9;
  const raw = degenerate ? startAngleDeg : (Math.atan2(dy, dx) * 180) / Math.PI + 90;
  const snapDeg = opts.snapDeg ?? 0;
  return normaliseAngle(snapDeg > 0 ? Math.round(raw / snapDeg) * snapDeg : raw);
}

/**
 * Turns a rotate drag into an angle by applying only the bearing the pointer
 * travelled since the grab, so grabbing the handle off its centre does not
 * teleport the element onto the grab bearing. Any snap applies to the result,
 * not to the raw pointer bearing; 360 is a multiple of the 15 degree step, so
 * the wrap in `raw - grabAngle` survives it.
 */
export function rotationFromDrag(
  centre: { xMm: Mm; yMm: Mm },
  grab: { xMm: Mm; yMm: Mm },
  pointer: { xMm: Mm; yMm: Mm },
  startAngleDeg: number,
  opts: RotationOptions = {},
): number {
  const grabAngle = rotationFromPointer(centre, grab, startAngleDeg);
  const raw = rotationFromPointer(centre, pointer, grabAngle);
  const turned = startAngleDeg + (raw - grabAngle);
  const snapDeg = opts.snapDeg ?? 0;
  return normaliseAngle(snapDeg > 0 ? Math.round(turned / snapDeg) * snapDeg : turned);
}

export type ResizeHandle = 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw';

export const RESIZE_HANDLES: readonly ResizeHandle[] = ['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w'];

/**
 * The compass point a handle faces on screen once its frame is rotated, to
 * the nearest 45°, so its resize cursor points the way the drag stretches.
 */
export function rotatedHandle(handle: ResizeHandle, rotationDeg: number): ResizeHandle {
  const steps = Math.round(normaliseAngle(rotationDeg) / 45) || 0;
  const index = RESIZE_HANDLES.indexOf(handle);
  return RESIZE_HANDLES[(index + steps) % RESIZE_HANDLES.length]!;
}

export interface ResizeConstraints {
  minWMm?: Mm | undefined;
  minHMm?: Mm | undefined;
  lockAspect?: boolean | undefined;
}

/**
 * Applies a screen-space drag delta to one handle of a frame, keeping the
 * opposite edge pinned on screen.
 *
 * The delta arrives in canvas axes but width/height live in the element's own
 * unrotated axes, so it is rotated by -rotationDeg first. The render then
 * pivots about the frame centre (LabelCanvas, svgExport, pdfExport all do), and
 * resizing moves that centre, so the origin is finally shifted by
 * (R(theta) - I) * centreDelta to cancel the swing the moved pivot introduces.
 * Both steps are exact no-ops at rotationDeg 0.
 */
export function resizeFrame(
  frame: Frame,
  handle: ResizeHandle,
  dxMm: Mm,
  dyMm: Mm,
  constraints: ResizeConstraints = {},
): Frame {
  const minW = constraints.minWMm ?? 2;
  const minH = constraints.minHMm ?? 2;

  const theta = ((frame.rotationDeg ?? 0) * Math.PI) / 180;
  const cos = Math.cos(theta);
  const sin = Math.sin(theta);
  const dx = dxMm * cos + dyMm * sin;
  const dy = -dxMm * sin + dyMm * cos;

  let { xMm, yMm, wMm, hMm } = frame;

  if (handle.includes('e')) wMm = Math.max(minW, frame.wMm + dx);
  if (handle.includes('s')) hMm = Math.max(minH, frame.hMm + dy);
  if (handle.includes('w')) {
    const width = Math.max(minW, frame.wMm - dx);
    xMm = frame.xMm + (frame.wMm - width);
    wMm = width;
  }
  if (handle.includes('n')) {
    const height = Math.max(minH, frame.hMm - dy);
    yMm = frame.yMm + (frame.hMm - height);
    hMm = height;
  }

  if (constraints.lockAspect && frame.wMm > 0 && frame.hMm > 0) {
    const aspect = frame.wMm / frame.hMm;
    const corner = handle.length === 2;
    const drivesWidth = handle === 'e' || handle === 'w';
    if (
      drivesWidth ||
      (corner && Math.abs(wMm - frame.wMm) >= Math.abs(hMm - frame.hMm) * aspect)
    ) {
      const height = Math.max(minH, wMm / aspect);
      if (handle.includes('n')) yMm = frame.yMm + frame.hMm - height;
      else if (!corner) yMm = frame.yMm + (frame.hMm - height) / 2;
      hMm = height;
    } else {
      const width = Math.max(minW, hMm * aspect);
      if (handle.includes('w')) xMm = frame.xMm + frame.wMm - width;
      else if (!corner) xMm = frame.xMm + (frame.wMm - width) / 2;
      wMm = width;
    }
  }

  const dCx = xMm + wMm / 2 - (frame.xMm + frame.wMm / 2);
  const dCy = yMm + hMm / 2 - (frame.yMm + frame.hMm / 2);

  return {
    ...frame,
    xMm: xMm + dCx * (cos - 1) - dCy * sin,
    yMm: yMm + dCx * sin + dCy * (cos - 1),
    wMm,
    hMm,
  };
}

/**
 * resizeFrame about the frame centre: the far edge mirrors the dragged one, so
 * the local size change doubles and the centre (the render pivot) never moves,
 * which also makes it exact for rotated frames.
 */
export function resizeFrameFromCentre(
  frame: Frame,
  handle: ResizeHandle,
  dxMm: Mm,
  dyMm: Mm,
  constraints: ResizeConstraints = {},
): Frame {
  const theta = ((frame.rotationDeg ?? 0) * Math.PI) / 180;
  const cos = Math.cos(theta);
  const sin = Math.sin(theta);
  const sized = resizeFrame(
    { ...frame, rotationDeg: 0 },
    handle,
    2 * (dxMm * cos + dyMm * sin),
    2 * (-dxMm * sin + dyMm * cos),
    constraints,
  );
  return {
    ...frame,
    xMm: frame.xMm + (frame.wMm - sized.wMm) / 2,
    yMm: frame.yMm + (frame.hMm - sized.hMm) / 2,
    wMm: sized.wMm,
    hMm: sized.hMm,
  };
}

/** Images and QR codes keep their proportions unless the element opts out. */
export function isAspectLocked(element: Pick<LabelElement, 'type' | 'lockAspect'>): boolean {
  return element.lockAspect ?? (element.type === 'image' || element.type === 'qrcode');
}

interface SnapEdge {
  edge: Mm;
  /** -1 for the mirrored edge of a centre resize, which moves against the drag. */
  sign: 1 | -1;
}

function snapEdges(edges: readonly SnapEdge[], targets: readonly number[], threshold: Mm): Mm {
  let best: { delta: Mm; sign: 1 | -1 } | null = null;
  for (const { edge, sign } of edges) {
    for (const target of targets) {
      const delta = target - edge;
      if (Math.abs(delta) <= threshold && (!best || Math.abs(delta) < Math.abs(best.delta)))
        best = { delta, sign };
    }
  }
  return best ? best.delta * best.sign : 0;
}

/**
 * Nudges a resize drag so the edges it moves land on snap targets. Rotated
 * frames have no axis-aligned edges to compare, so they resize freely.
 */
export function snapResizeDelta(
  frame: Frame,
  handle: ResizeHandle,
  dxMm: Mm,
  dyMm: Mm,
  snap: GestureSnap,
  fromCentre = false,
): { dxMm: Mm; dyMm: Mm } {
  if (normaliseAngle(frame.rotationDeg ?? 0) !== 0) return { dxMm, dyMm };
  const right = frame.xMm + frame.wMm;
  const bottom = frame.yMm + frame.hMm;
  const xEdges: SnapEdge[] = [];
  const yEdges: SnapEdge[] = [];
  if (handle.includes('e')) {
    xEdges.push({ edge: right + dxMm, sign: 1 });
    if (fromCentre) xEdges.push({ edge: frame.xMm - dxMm, sign: -1 });
  }
  if (handle.includes('w')) {
    xEdges.push({ edge: frame.xMm + dxMm, sign: 1 });
    if (fromCentre) xEdges.push({ edge: right - dxMm, sign: -1 });
  }
  if (handle.includes('s')) {
    yEdges.push({ edge: bottom + dyMm, sign: 1 });
    if (fromCentre) yEdges.push({ edge: frame.yMm - dyMm, sign: -1 });
  }
  if (handle.includes('n')) {
    yEdges.push({ edge: frame.yMm + dyMm, sign: 1 });
    if (fromCentre) yEdges.push({ edge: bottom - dyMm, sign: -1 });
  }
  return {
    dxMm: dxMm + snapEdges(xEdges, snap.targets.vertical, snap.thresholdMm),
    dyMm: dyMm + snapEdges(yEdges, snap.targets.horizontal, snap.thresholdMm),
  };
}

/** Guides for the edges a resize moved that now sit exactly on a target. */
export function resizeGuides(
  before: Frame,
  after: Frame,
  targets: SnapTargets,
  epsilonMm: Mm = 1e-6,
): SnapGuide[] {
  if (normaliseAngle(after.rotationDeg ?? 0) !== 0) return [];
  const guides: SnapGuide[] = [];
  const check = (
    orientation: SnapGuide['orientation'],
    was: Mm,
    now: Mm,
    candidates: readonly number[],
  ) => {
    if (Math.abs(now - was) <= epsilonMm) return;
    const target = candidates.find((entry) => Math.abs(entry - now) <= epsilonMm);
    if (
      target !== undefined &&
      !guides.some((guide) => guide.orientation === orientation && guide.positionMm === target)
    )
      guides.push({ orientation, positionMm: target });
  };
  check('vertical', before.xMm, after.xMm, targets.vertical);
  check('vertical', before.xMm + before.wMm, after.xMm + after.wMm, targets.vertical);
  check('horizontal', before.yMm, after.yMm, targets.horizontal);
  check('horizontal', before.yMm + before.hMm, after.yMm + after.hMm, targets.horizontal);
  return guides;
}

export interface ResizeModifiers extends ResizeConstraints {
  /** Alt: keep the centre fixed. */
  fromCentre?: boolean | undefined;
  snap?: GestureSnap | null | undefined;
}

/** One resize drag step with aspect lock, centre resize and snapping applied. */
export function resizeWithModifiers(
  frame: Frame,
  handle: ResizeHandle,
  dxMm: Mm,
  dyMm: Mm,
  { fromCentre = false, snap = null, ...constraints }: ResizeModifiers = {},
): { frame: Frame; guides: SnapGuide[] } {
  const delta = snap
    ? snapResizeDelta(frame, handle, dxMm, dyMm, snap, fromCentre)
    : { dxMm, dyMm };
  const resize = fromCentre ? resizeFrameFromCentre : resizeFrame;
  const next = resize(frame, handle, delta.dxMm, delta.dyMm, constraints);
  return {
    frame: next,
    guides: snap ? resizeGuides(frame, next, snap.targets) : [],
  };
}

export function alignFrames(
  frames: ReadonlyArray<{ id: string; frame: Frame }>,
  mode: 'left' | 'centerX' | 'right' | 'top' | 'centerY' | 'bottom',
  labelWidthMm: Mm,
  labelHeightMm: Mm,
): Array<{ id: string; frame: Frame }> {
  if (frames.length === 0) return [];

  const bounds =
    frames.length === 1
      ? { minX: 0, maxX: labelWidthMm, minY: 0, maxY: labelHeightMm }
      : frameBounds(frames.map((entry) => entry.frame));

  return frames.map(({ id, frame }) => {
    const next = { ...frame };
    switch (mode) {
      case 'left':
        next.xMm = bounds.minX;
        break;
      case 'right':
        next.xMm = bounds.maxX - frame.wMm;
        break;
      case 'centerX':
        next.xMm = bounds.minX + (bounds.maxX - bounds.minX - frame.wMm) / 2;
        break;
      case 'top':
        next.yMm = bounds.minY;
        break;
      case 'bottom':
        next.yMm = bounds.maxY - frame.hMm;
        break;
      case 'centerY':
        next.yMm = bounds.minY + (bounds.maxY - bounds.minY - frame.hMm) / 2;
        break;
    }
    return { id, frame: next };
  });
}
