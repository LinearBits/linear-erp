import { describe, it, expect } from 'vitest';
import type { Frame } from '../types';
import {
  alignFrames,
  clampGroupTranslation,
  constrainToAxis,
  frameBounds,
  isAspectLocked,
  moveGroupWithModifiers,
  moveWithModifiers,
  normaliseAngle,
  resizeFrame,
  resizeFrameFromCentre,
  resizeGuides,
  resizeWithModifiers,
  RESIZE_HANDLES,
  rotatedHandle,
  rotationFromDrag,
  rotationFromPointer,
  snapMove,
  snapResizeDelta,
  snapTargets,
  snapThresholdMm,
} from './snapping';
import { MM_TO_PX } from './units';

const frame = (xMm: number, yMm: number, wMm: number, hMm: number): Frame => ({
  xMm,
  yMm,
  wMm,
  hMm,
});

const turned = (base: Frame, rotationDeg: number): Frame => ({
  ...base,
  rotationDeg,
});

/**
 * Where a frame-relative point (u, v in 0..1) lands on screen once the render
 * has rotated the frame about its own centre.
 */
const screenPoint = (f: Frame, u: number, v: number) => {
  const theta = ((f.rotationDeg ?? 0) * Math.PI) / 180;
  const cx = f.xMm + f.wMm / 2;
  const cy = f.yMm + f.hMm / 2;
  const px = f.xMm + u * f.wMm - cx;
  const py = f.yMm + v * f.hMm - cy;
  return {
    xMm: cx + px * Math.cos(theta) - py * Math.sin(theta),
    yMm: cy + px * Math.sin(theta) + py * Math.cos(theta),
  };
};

/** Point at `bearingDeg` (0 = straight up, growing clockwise) around a centre. */
const bearingPoint = (
  centre: { xMm: number; yMm: number },
  bearingDeg: number,
  radiusMm: number,
) => ({
  xMm: centre.xMm + radiusMm * Math.sin((bearingDeg * Math.PI) / 180),
  yMm: centre.yMm - radiusMm * Math.cos((bearingDeg * Math.PI) / 180),
});

const signedAngle = (deg: number) => (deg > 180 ? deg - 360 : deg);

describe('normaliseAngle', () => {
  it('wraps into 0..360 with 360 folding back to 0', () => {
    expect(normaliseAngle(0)).toBe(0);
    expect(normaliseAngle(360)).toBe(0);
    expect(normaliseAngle(720)).toBe(0);
    expect(normaliseAngle(-90)).toBe(270);
    expect(normaliseAngle(-370)).toBe(350);
    expect(normaliseAngle(410)).toBe(50);
  });
});

describe('rotatedHandle', () => {
  it('leaves handles alone on an upright frame', () => {
    for (const handle of RESIZE_HANDLES) expect(rotatedHandle(handle, 0)).toBe(handle);
  });

  it('turns handles clockwise with the frame, to the nearest 45°', () => {
    expect(rotatedHandle('n', 90)).toBe('e');
    expect(rotatedHandle('e', 90)).toBe('s');
    expect(rotatedHandle('nw', 90)).toBe('ne');
    expect(rotatedHandle('w', 180)).toBe('e');
    expect(rotatedHandle('n', 45)).toBe('ne');
    expect(rotatedHandle('n', 22)).toBe('n');
    expect(rotatedHandle('n', 23)).toBe('ne');
    expect(rotatedHandle('se', 270)).toBe('ne');
  });

  it('wraps negative, full-turn and invalid angles', () => {
    expect(rotatedHandle('n', -90)).toBe('w');
    expect(rotatedHandle('sw', -30)).toBe('s');
    expect(rotatedHandle('n', 359)).toBe('n');
    expect(rotatedHandle('e', 720)).toBe('e');
    expect(rotatedHandle('s', Number.NaN)).toBe('s');
  });
});

describe('rotationFromPointer', () => {
  const centre = { xMm: 20, yMm: 10 };

  it('measures 0 straight up and grows clockwise', () => {
    expect(rotationFromPointer(centre, { xMm: 20, yMm: 0 }, 0)).toBeCloseTo(0);
    expect(rotationFromPointer(centre, { xMm: 30, yMm: 10 }, 0)).toBeCloseTo(90);
    expect(rotationFromPointer(centre, { xMm: 20, yMm: 25 }, 0)).toBeCloseTo(180);
    expect(rotationFromPointer(centre, { xMm: 5, yMm: 10 }, 0)).toBeCloseTo(270);
  });

  it('normalises the counter-clockwise half into 0..360', () => {
    expect(rotationFromPointer(centre, { xMm: 10, yMm: 0 }, 0)).toBeCloseTo(315);
    expect(rotationFromPointer(centre, { xMm: 10, yMm: 20 }, 0)).toBeCloseTo(225);
  });

  it('keeps the starting angle when the pointer sits on the centre', () => {
    expect(rotationFromPointer(centre, { xMm: 20, yMm: 10 }, 42)).toBe(42);
    expect(rotationFromPointer(centre, { xMm: 20, yMm: 10 }, -30)).toBe(330);
  });

  it('snaps to the nearest multiple when asked', () => {
    const near100 = { xMm: 30, yMm: 11.7632698 };
    expect(rotationFromPointer(centre, near100, 0)).toBeCloseTo(100);
    expect(rotationFromPointer(centre, near100, 0, { snapDeg: 15 })).toBe(105);
    const near48 = { xMm: 29, yMm: 1.9 };
    expect(rotationFromPointer(centre, near48, 0)).toBeCloseTo(48, 1);
    expect(rotationFromPointer(centre, near48, 0, { snapDeg: 15 })).toBe(45);
  });

  it('wraps a snap that rounds up to a full turn back to 0', () => {
    const justShyOfUp = { xMm: 19.2, yMm: 0 };
    expect(rotationFromPointer(centre, justShyOfUp, 0)).toBeGreaterThan(350);
    expect(rotationFromPointer(centre, justShyOfUp, 0, { snapDeg: 15 })).toBe(0);
  });

  it('ignores a zero or negative snap step', () => {
    expect(rotationFromPointer(centre, { xMm: 30, yMm: 10 }, 0, { snapDeg: 0 })).toBeCloseTo(90);
  });
});

describe('resizeFrame', () => {
  const base = frame(10, 10, 60, 20);

  it('grows the dragged edge and pins the opposite one when unrotated', () => {
    expect(resizeFrame(base, 'e', 10, 0)).toEqual(frame(10, 10, 70, 20));
    expect(resizeFrame(base, 'w', -10, 0)).toEqual(frame(0, 10, 70, 20));
    expect(resizeFrame(base, 's', 0, 5)).toEqual(frame(10, 10, 60, 25));
    expect(resizeFrame(base, 'n', 0, -5)).toEqual(frame(10, 5, 60, 25));
  });

  it('holds the minimum size and keeps the anchored edge there', () => {
    expect(resizeFrame(base, 'e', -100, 0)).toEqual(frame(10, 10, 2, 20));
    expect(resizeFrame(base, 'w', 100, 0)).toEqual(frame(68, 10, 2, 20));
  });

  it('treats an explicit zero rotation exactly like no rotation', () => {
    expect(resizeFrame(turned(base, 0), 'se', 8, 4)).toEqual(turned(frame(10, 10, 68, 24), 0));
  });

  it('resizes a quarter-turned element along the axis its handle now points', () => {
    const next = resizeFrame(turned(base, 90), 'e', 0, 10);

    expect(next.wMm).toBeCloseTo(70, 9);
    expect(next.hMm).toBeCloseTo(20, 9);
    expect(next.xMm).toBeCloseTo(5, 9);
    expect(next.yMm).toBeCloseTo(15, 9);
  });

  it('moves only the dragged screen edge of a quarter-turned element', () => {
    const rotated = turned(base, 90);
    const next = resizeFrame(rotated, 'e', 0, 10);

    // At 90deg the pinned local west edge renders as the top of the screen box
    // and the dragged east edge as the bottom, so only the latter may travel.
    for (const [u, v, shiftYMm] of [
      [0, 0, 0],
      [0, 1, 0],
      [1, 0, 10],
      [1, 1, 10],
    ] as const) {
      const before = screenPoint(rotated, u, v);
      const after = screenPoint(next, u, v);
      expect(after.xMm).toBeCloseTo(before.xMm, 9);
      expect(after.yMm - before.yMm).toBeCloseTo(shiftYMm, 9);
    }
  });

  it('ignores a drag perpendicular to the handle on a quarter-turned element', () => {
    const rotated = turned(base, 90);
    const next = resizeFrame(rotated, 'e', 10, 0);

    expect(next.xMm).toBeCloseTo(rotated.xMm, 9);
    expect(next.yMm).toBeCloseTo(rotated.yMm, 9);
    expect(next.wMm).toBeCloseTo(rotated.wMm, 9);
    expect(next.hMm).toBeCloseTo(rotated.hMm, 9);
  });

  it('pins the opposite screen edge on an off-axis rotation', () => {
    const rotated = turned(base, 45);
    const normal = Math.SQRT1_2 * 10;
    const next = resizeFrame(rotated, 'n', normal, -normal);

    expect(next.hMm).toBeCloseTo(30, 9);
    expect(next.wMm).toBeCloseTo(60, 9);

    const pinnedBefore = screenPoint(rotated, 0.5, 1);
    const pinnedAfter = screenPoint(next, 0.5, 1);
    expect(pinnedAfter.xMm).toBeCloseTo(pinnedBefore.xMm, 9);
    expect(pinnedAfter.yMm).toBeCloseTo(pinnedBefore.yMm, 9);

    const draggedBefore = screenPoint(rotated, 0.5, 0);
    const draggedAfter = screenPoint(next, 0.5, 0);
    expect(draggedAfter.xMm - draggedBefore.xMm).toBeCloseTo(normal, 9);
    expect(draggedAfter.yMm - draggedBefore.yMm).toBeCloseTo(-normal, 9);
  });

  it('pins the anchored corner of a rotated aspect-locked resize', () => {
    const rotated = turned(frame(10, 10, 40, 20), 30);
    const next = resizeFrame(rotated, 'se', 6, 2, { lockAspect: true });

    expect(next.wMm / next.hMm).toBeCloseTo(rotated.wMm / rotated.hMm, 9);
    const before = screenPoint(rotated, 0, 0);
    const after = screenPoint(next, 0, 0);
    expect(after.xMm).toBeCloseTo(before.xMm, 9);
    expect(after.yMm).toBeCloseTo(before.yMm, 9);
  });

  it('keeps an aspect-locked edge drag proportional about the cross axis', () => {
    const square = frame(10, 10, 20, 20);

    expect(resizeFrame(square, 'e', 10, 0, { lockAspect: true })).toEqual(frame(10, 5, 30, 30));
    expect(resizeFrame(square, 'w', 10, 0, { lockAspect: true })).toEqual(frame(20, 15, 10, 10));
    expect(resizeFrame(frame(10, 10, 40, 20), 's', 0, 10, { lockAspect: true })).toEqual(
      frame(0, 10, 60, 30),
    );
    expect(resizeFrame(frame(10, 10, 40, 20), 'n', 0, 10, { lockAspect: true })).toEqual(
      frame(20, 20, 20, 10),
    );
  });

  it('pins the opposite edge midpoint of a rotated aspect-locked edge drag', () => {
    const rotated = turned(frame(10, 10, 40, 20), 30);
    const next = resizeFrame(rotated, 'e', 6, 2, { lockAspect: true });

    expect(next.wMm / next.hMm).toBeCloseTo(2, 9);
    const before = screenPoint(rotated, 0, 0.5);
    const after = screenPoint(next, 0, 0.5);
    expect(after.xMm).toBeCloseTo(before.xMm, 9);
    expect(after.yMm).toBeCloseTo(before.yMm, 9);
  });
});

describe('snapping thresholds', () => {
  it('holds the snap reach at a constant on-screen distance', () => {
    for (const zoom of [0.3, 1, 8]) {
      expect(snapThresholdMm(zoom) * MM_TO_PX * zoom).toBeCloseTo(6, 9);
    }
  });

  it('snaps from afar when zoomed out and only up close when zoomed in', () => {
    const targets = snapTargets([frame(40, 40, 10, 10)], 100, 100);
    const moving = frame(10, 70, 10, 10);

    expect(snapMove(moving, 28, 0, targets, snapThresholdMm(0.3)).dxMm).toBe(30);
    expect(snapMove(moving, 28, 0, targets, snapThresholdMm(8)).dxMm).toBe(28);
  });
});

describe('rotationFromDrag', () => {
  const centre = { xMm: 20, yMm: 10 };

  it('applies only the bearing travelled since the grab', () => {
    const grab = bearingPoint(centre, 200, 7);
    const pointer = bearingPoint(centre, 230, 7);
    expect(rotationFromDrag(centre, grab, pointer, 12)).toBeCloseTo(42, 9);
  });

  it('does not jump when the handle is grabbed off its centre', () => {
    const grab = { xMm: 17.2, yMm: 3.7 };
    const pointer = { xMm: grab.xMm + 0.02, yMm: grab.yMm };

    expect(Math.abs(signedAngle(rotationFromDrag(centre, grab, pointer, 0)))).toBeLessThan(0.5);
    expect(Math.abs(signedAngle(rotationFromPointer(centre, pointer, 0)))).toBeGreaterThan(20);
  });

  it('nudges an existing rotation instead of discarding it', () => {
    const grab = { xMm: 17.2, yMm: 3.7 };
    const pointer = bearingPoint(centre, 340, 7);
    const start = 12;

    const nudged = rotationFromDrag(centre, grab, pointer, start);
    expect(Math.abs(signedAngle(nudged) - start)).toBeLessThan(10);
    expect(
      Math.abs(signedAngle(rotationFromPointer(centre, pointer, start)) - start),
    ).toBeGreaterThan(20);
  });

  it('matches the absolute bearing for a grab dead on the handle', () => {
    const grab = bearingPoint(centre, 0, 7);
    const pointer = { xMm: 33, yMm: 4 };
    expect(rotationFromDrag(centre, grab, pointer, 0)).toBeCloseTo(
      rotationFromPointer(centre, pointer, 0),
      9,
    );
  });

  it('snaps the turned angle rather than the pointer bearing', () => {
    const grab = bearingPoint(centre, 200, 7);
    const pointer = bearingPoint(centre, 217, 7);

    expect(rotationFromDrag(centre, grab, pointer, 0, { snapDeg: 15 })).toBe(15);
    expect(rotationFromPointer(centre, pointer, 0, { snapDeg: 15 })).toBe(210);
  });

  it('wraps a turn through zero', () => {
    const grab = bearingPoint(centre, 100, 7);
    const pointer = bearingPoint(centre, 120, 7);
    expect(rotationFromDrag(centre, grab, pointer, 350)).toBeCloseTo(10, 9);
  });

  it('keeps the starting angle while the pointer has not moved', () => {
    const grab = { xMm: 17.2, yMm: 3.7 };
    expect(rotationFromDrag(centre, grab, grab, 137)).toBeCloseTo(137, 9);
  });
});

describe('clampGroupTranslation', () => {
  const LABEL_W = 210;
  const LABEL_H = 297;

  it('moves every member of a clamped group by the same delta', () => {
    const headline = frame(23.1, 20, 163.8, 24);
    const badge = frame(150, 120, 40, 40);
    const gapBefore = badge.xMm - (headline.xMm + headline.wMm);

    const delta = clampGroupTranslation([headline, badge], -30, 0, LABEL_W, LABEL_H);

    expect(delta.dxMm).toBeCloseTo(-25.1, 10);
    expect(delta.dyMm).toBe(0);

    const movedHeadline = { ...headline, xMm: headline.xMm + delta.dxMm };
    const movedBadge = { ...badge, xMm: badge.xMm + delta.dxMm };
    expect(movedBadge.xMm - (movedHeadline.xMm + movedHeadline.wMm)).toBeCloseTo(gapBefore, 10);
    expect(movedHeadline.xMm).toBeCloseTo(-2, 10);
  });

  it('clamps both axes against the union box, not the primary frame', () => {
    const frames = [frame(10, 10, 20, 20), frame(180, 260, 25, 30)];

    const delta = clampGroupTranslation(frames, 40, 40, LABEL_W, LABEL_H);

    expect(delta.dxMm).toBeCloseTo(7, 10);
    expect(delta.dyMm).toBeCloseTo(9, 10);
  });

  it('keeps a single dragged element inside the label plus bleed', () => {
    const single = frame(5, 5, 30, 20);
    for (const [dxMm, dyMm, xMm, yMm] of [
      [-20, -20, -2, -2],
      [400, 400, 182, 279],
      [3, 4, 8, 9],
    ]) {
      const delta = clampGroupTranslation([single], dxMm!, dyMm!, LABEL_W, LABEL_H);
      expect(single.xMm + delta.dxMm).toBeCloseTo(xMm!, 10);
      expect(single.yMm + delta.dyMm).toBeCloseTo(yMm!, 10);
    }
  });

  it('lets an overhanging group move back in but never further out', () => {
    const overhanging = [frame(-5, 290, 30, 20)];

    expect(clampGroupTranslation(overhanging, -4, 3, LABEL_W, LABEL_H)).toEqual({
      dxMm: 0,
      dyMm: 0,
    });
    expect(clampGroupTranslation(overhanging, 4, -3, LABEL_W, LABEL_H)).toEqual({
      dxMm: 4,
      dyMm: -3,
    });
  });

  it('leaves a group larger than the label plus bleed free to move', () => {
    const oversized = [frame(-30, -30, 300, 400)];

    const delta = clampGroupTranslation(oversized, 12, -8, LABEL_W, LABEL_H);

    expect(delta).toEqual({ dxMm: 12, dyMm: -8 });
  });

  it('returns the delta untouched when nothing is moving', () => {
    expect(clampGroupTranslation([], 9, -3, LABEL_W, LABEL_H)).toEqual({
      dxMm: 9,
      dyMm: -3,
    });
  });
});

const centreOf = (f: Frame) => ({
  xMm: f.xMm + f.wMm / 2,
  yMm: f.yMm + f.hMm / 2,
});

describe('constrainToAxis', () => {
  it('keeps the axis the pointer travelled further along', () => {
    expect(constrainToAxis(8, -3)).toEqual({ dxMm: 8, dyMm: 0 });
    expect(constrainToAxis(-2, 5)).toEqual({ dxMm: 0, dyMm: 5 });
  });

  it('prefers horizontal on an exact diagonal and leaves no motion alone', () => {
    expect(constrainToAxis(4, -4)).toEqual({ dxMm: 4, dyMm: 0 });
    expect(constrainToAxis(0, 0)).toEqual({ dxMm: 0, dyMm: 0 });
  });
});

describe('moveWithModifiers', () => {
  const targets = snapTargets([frame(40, 40, 10, 10)], 100, 100);
  const snap = { targets, thresholdMm: 1 };
  const moving = frame(10, 10, 10, 10);

  it('snaps both axes and reports their guides by default', () => {
    const result = moveWithModifiers(moving, 29.6, 29.5, { snap });

    expect(result.dxMm).toBeCloseTo(30, 9);
    expect(result.dyMm).toBeCloseTo(30, 9);
    expect(result.guides.map((guide) => guide.orientation).sort()).toEqual([
      'horizontal',
      'vertical',
    ]);
  });

  it('moves along the dominant axis and never snaps the locked one back in', () => {
    const nearTargets = snapTargets([frame(40, 10.8, 10, 10)], 100, 100);
    expect(
      snapMove(moving, 29.6, 0, nearTargets, 1).guides.map((guide) => guide.orientation),
    ).toContain('horizontal');

    const result = moveWithModifiers(moving, 29.6, 2, {
      axisLock: true,
      snap: {
        targets: snapTargets([frame(40, 10.8, 10, 10)], 100, 100),
        thresholdMm: 1,
      },
    });

    expect(result.dxMm).toBeCloseTo(30, 9);
    expect(result.dyMm).toBe(0);
    expect(result.guides).toEqual([{ orientation: 'vertical', positionMm: 40 }]);
  });

  it('locks a mostly vertical drag to the y axis', () => {
    const result = moveWithModifiers(moving, 3, 29.7, { axisLock: true, snap });

    expect(result.dxMm).toBe(0);
    expect(result.dyMm).toBeCloseTo(30, 9);
    expect(result.guides.every((guide) => guide.orientation === 'horizontal')).toBe(true);
  });

  it('passes the pointer delta straight through without snapping or guides', () => {
    expect(moveWithModifiers(moving, 29.6, 29.5, { snap: null })).toEqual({
      dxMm: 29.6,
      dyMm: 29.5,
      guides: [],
    });
    expect(moveWithModifiers(moving, 29.6, 2, { axisLock: true, snap: null })).toEqual({
      dxMm: 29.6,
      dyMm: 0,
      guides: [],
    });
  });
});

describe('moveGroupWithModifiers', () => {
  const original = frame(4, 4, 10, 10);
  const zoom = 1.6;
  const px = (value: number) => value / (MM_TO_PX * zoom);
  const snap = {
    targets: snapTargets([original, frame(30, 20, 8, 8)], 60, 40),
    thresholdMm: snapThresholdMm(zoom),
  };

  it('snaps an Alt-drag copy released inside the reach back to exactly zero', () => {
    for (const [dx, dy] of [
      [5, 0],
      [0, -5],
      [4, 3],
      [-5.9, 0],
    ])
      expect(
        moveGroupWithModifiers([original], original, px(dx!), px(dy!), { snap }, 60, 40),
      ).toMatchObject({ dxMm: 0, dyMm: 0 });
  });

  it('moves once the pointer leaves the reach or snapping is bypassed', () => {
    expect(
      moveGroupWithModifiers([original], original, px(20), 0, { snap }, 60, 40).dxMm,
    ).toBeCloseTo(px(20), 9);
    expect(moveGroupWithModifiers([original], original, px(5), 0, { snap: null }, 60, 40)).toEqual({
      dxMm: px(5),
      dyMm: 0,
      guides: [],
    });
  });

  it("clamps the whole group rigidly and keeps the primary's guides", () => {
    const partner = frame(40, 4, 10, 10);
    const result = moveGroupWithModifiers(
      [original, partner],
      original,
      30,
      0,
      { snap: null },
      60,
      40,
    );
    expect(result.dxMm).toBeCloseTo(12, 9);

    const guided = moveGroupWithModifiers([original], original, 26 - px(2), 0, { snap }, 60, 40);
    expect(guided.dxMm).toBeCloseTo(26, 9);
    expect(guided.guides).toContainEqual({
      orientation: 'vertical',
      positionMm: 30,
    });
  });
});

describe('frameBounds', () => {
  it('returns the union box shared by clamping and alignment', () => {
    const frames = [frame(4, 10, 6, 2), frame(-2, 3, 5, 20), frame(9, 5, 3, 3)];
    expect(frameBounds(frames)).toEqual({
      minX: -2,
      maxX: 12,
      minY: 3,
      maxY: 23,
    });
    expect(
      alignFrames(
        frames.map((entry, index) => ({ id: String(index), frame: entry })),
        'right',
        60,
        40,
      ).map((entry) => entry.frame.xMm + entry.frame.wMm),
    ).toEqual([12, 12, 12]);
  });

  it('gives inverted infinite bounds for no frames', () => {
    expect(frameBounds([])).toEqual({
      minX: Infinity,
      maxX: -Infinity,
      minY: Infinity,
      maxY: -Infinity,
    });
  });
});

describe('resizeFrameFromCentre', () => {
  const base = frame(10, 10, 60, 20);

  it('mirrors the dragged edge so the centre stays put', () => {
    expect(resizeFrameFromCentre(base, 'e', 5, 0)).toEqual(frame(5, 10, 70, 20));
    expect(resizeFrameFromCentre(base, 'w', -5, 0)).toEqual(frame(5, 10, 70, 20));
    expect(resizeFrameFromCentre(base, 'n', 0, 2)).toEqual(frame(10, 12, 60, 16));
    expect(resizeFrameFromCentre(base, 'se', 5, 5)).toEqual(frame(5, 5, 70, 30));
  });

  it('holds the minimum size about the centre', () => {
    const next = resizeFrameFromCentre(base, 'se', -100, -100, {
      minWMm: 2,
      minHMm: 3,
    });

    expect(next).toEqual(frame(39, 18.5, 2, 3));
    expect(centreOf(next)).toEqual(centreOf(base));
  });

  it('keeps the aspect ratio on corners and edges when locked', () => {
    const corner = resizeFrameFromCentre(base, 'se', 6, 0, {
      lockAspect: true,
    });
    const edge = resizeFrameFromCentre(base, 's', 0, 2, { lockAspect: true });

    expect(corner.wMm / corner.hMm).toBeCloseTo(3, 9);
    expect(corner.wMm).toBeCloseTo(72, 9);
    expect(edge).toEqual(frame(4, 8, 72, 24));
    expect(centreOf(corner)).toEqual(centreOf(base));
    expect(centreOf(edge)).toEqual(centreOf(base));
  });

  it('grows a quarter-turned element along the axis its handle now points', () => {
    const quarter = turned(base, 90);
    // The local east edge faces screen south after a clockwise quarter turn.
    const next = resizeFrameFromCentre(quarter, 'e', 0, 5);

    expect(next.wMm).toBeCloseTo(70, 9);
    expect(next.hMm).toBeCloseTo(20, 9);
    expect(next.rotationDeg).toBe(90);
    expect(centreOf(next).xMm).toBeCloseTo(centreOf(quarter).xMm, 9);
    expect(centreOf(next).yMm).toBeCloseTo(centreOf(quarter).yMm, 9);
  });

  it('moves both screen edges symmetrically on an off-axis rotation', () => {
    const rotated = turned(frame(10, 10, 40, 20), 30);
    const next = resizeFrameFromCentre(rotated, 'e', 6, 2);

    const eastBefore = screenPoint(rotated, 1, 0.5);
    const eastAfter = screenPoint(next, 1, 0.5);
    const westBefore = screenPoint(rotated, 0, 0.5);
    const westAfter = screenPoint(next, 0, 0.5);
    expect(eastAfter.xMm - eastBefore.xMm).toBeCloseTo(westBefore.xMm - westAfter.xMm, 9);
    expect(eastAfter.yMm - eastBefore.yMm).toBeCloseTo(westBefore.yMm - westAfter.yMm, 9);
    expect(next.hMm).toBeCloseTo(20, 9);
  });
});

describe('snapResizeDelta', () => {
  const targets = snapTargets([frame(50, 50, 10, 10)], 100, 100);
  const snap = { targets, thresholdMm: 1 };
  const base = frame(10, 10, 30, 20);
  const expectDelta = (actual: { dxMm: number; dyMm: number }, dxMm: number, dyMm: number) => {
    expect(actual.dxMm).toBeCloseTo(dxMm, 9);
    expect(actual.dyMm).toBeCloseTo(dyMm, 9);
  };

  it('pulls the dragged edge onto a nearby target', () => {
    expectDelta(snapResizeDelta(base, 'e', 9.4, 0, snap), 10, 0);
    expectDelta(snapResizeDelta(base, 'se', 9.4, 30.6, snap), 10, 30);
    expectDelta(snapResizeDelta(base, 'w', -9.5, 0, snap), -10, 0);
    expectDelta(snapResizeDelta(base, 'n', 0, -9.3, snap), 0, -10);
  });

  it('leaves the axis a handle does not move alone', () => {
    expectDelta(snapResizeDelta(base, 'e', 9.4, 0.6, snap), 10, 0.6);
    expectDelta(snapResizeDelta(base, 's', 0.6, 0, snap), 0.6, 0);
  });

  it('snaps the mirrored edge of a centre resize against the drag', () => {
    // The west edge sits at 10 - dx, so it reaches the label edge at dx 10.
    const result = snapResizeDelta(frame(10, 10, 20, 20), 'e', 9.4, 0, snap, true);

    expect(result.dxMm).toBeCloseTo(10, 9);
    expect(snapResizeDelta(frame(10, 10, 20, 20), 'e', 9.4, 0, snap, false).dxMm).toBe(9.4);
  });

  it('lets rotated frames resize without snapping', () => {
    expect(snapResizeDelta(turned(base, 30), 'e', 9.4, 0, snap)).toEqual({
      dxMm: 9.4,
      dyMm: 0,
    });
  });
});

describe('resizeGuides', () => {
  const targets = snapTargets([], 100, 50);

  it('shows a guide only for moved edges that sit on a target', () => {
    expect(resizeGuides(frame(10, 10, 30, 20), frame(10, 10, 40, 18), targets)).toEqual([
      { orientation: 'vertical', positionMm: 50 },
    ]);
  });

  it('ignores edges that already sat on a target and did not move', () => {
    expect(resizeGuides(frame(0, 0, 30, 20), frame(0, 0, 35, 20), targets)).toEqual([]);
  });

  it('draws nothing for a rotated frame', () => {
    expect(
      resizeGuides(turned(frame(10, 10, 30, 20), 45), turned(frame(10, 10, 40, 20), 45), targets),
    ).toEqual([]);
  });
});

describe('resizeWithModifiers', () => {
  const targets = snapTargets([frame(60, 60, 10, 10)], 100, 100);
  const snap = { targets, thresholdMm: 1 };
  const base = frame(10, 10, 40, 20);

  it('snaps the dragged edge and reports its guide', () => {
    const result = resizeWithModifiers(base, 'e', 9.3, 0, { snap });

    expect(result.frame).toEqual(frame(10, 10, 50, 20));
    expect(result.guides).toEqual([{ orientation: 'vertical', positionMm: 60 }]);
  });

  it('follows the pointer exactly with no guides while snapping is bypassed', () => {
    expect(resizeWithModifiers(base, 'e', 9.3, 0, { snap: null })).toEqual({
      frame: resizeFrame(base, 'e', 9.3, 0),
      guides: [],
    });
  });

  it('combines a centre resize with the aspect lock and minimum size', () => {
    const result = resizeWithModifiers(base, 's', 0, -50, {
      fromCentre: true,
      lockAspect: true,
      minWMm: 2,
      minHMm: 2,
    });

    expect(result.frame.hMm).toBe(2);
    expect(result.frame.wMm).toBeCloseTo(4, 9);
    expect(centreOf(result.frame)).toEqual(centreOf(base));
  });
});

describe('isAspectLocked', () => {
  it('locks images and QR codes by default and nothing else', () => {
    expect(isAspectLocked({ type: 'image' })).toBe(true);
    expect(isAspectLocked({ type: 'qrcode' })).toBe(true);
    expect(isAspectLocked({ type: 'shape' })).toBe(false);
    expect(isAspectLocked({ type: 'text' })).toBe(false);
  });

  it('lets the stored flag override the type default either way', () => {
    expect(isAspectLocked({ type: 'image', lockAspect: false })).toBe(false);
    expect(isAspectLocked({ type: 'shape', lockAspect: true })).toBe(true);
  });
});
