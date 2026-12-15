import { describe, expect, it } from 'vitest';
import type { Frame } from '../types';
import { cssGradient, gradientVector } from './gradient';

const frame: Frame = { xMm: 10, yMm: 20, wMm: 40, hMm: 30 };

describe('cssGradient', () => {
  it('rotates our right-facing zero into the CSS up-facing zero', () => {
    expect(cssGradient({ from: '#fff', to: '#000', angleDeg: 0 })).toBe(
      'linear-gradient(90deg, #fff, #000)',
    );
    expect(cssGradient({ from: '#fff', to: '#000', angleDeg: 90 })).toBe(
      'linear-gradient(180deg, #fff, #000)',
    );
  });

  it('keeps the stop colours verbatim', () => {
    expect(cssGradient({ from: 'rgba(0,0,0,0.5)', to: '#ff0044', angleDeg: -45 })).toBe(
      'linear-gradient(45deg, rgba(0,0,0,0.5), #ff0044)',
    );
  });
});

describe('gradientVector', () => {
  it('spans the frame left to right at 0deg', () => {
    expect(gradientVector({ from: 'a', to: 'b', angleDeg: 0 }, frame)).toEqual({
      x1: 10,
      y1: 35,
      x2: 50,
      y2: 35,
    });
  });

  it('spans the frame top to bottom at 90deg', () => {
    const v = gradientVector({ from: 'a', to: 'b', angleDeg: 90 }, frame);
    expect(v.x1).toBeCloseTo(30, 9);
    expect(v.x2).toBeCloseTo(30, 9);
    expect(v.y1).toBeCloseTo(20, 9);
    expect(v.y2).toBeCloseTo(50, 9);
  });

  it('reverses the axis at 180deg', () => {
    const v = gradientVector({ from: 'a', to: 'b', angleDeg: 180 }, frame);
    expect(v.x1).toBeCloseTo(50, 9);
    expect(v.x2).toBeCloseTo(10, 9);
  });

  it('runs corner to corner on a square at 45deg', () => {
    const square: Frame = { xMm: 0, yMm: 0, wMm: 100, hMm: 100 };
    const v = gradientVector({ from: 'a', to: 'b', angleDeg: 45 }, square);
    expect(v.x1).toBeCloseTo(0, 6);
    expect(v.y1).toBeCloseTo(0, 6);
    expect(v.x2).toBeCloseTo(100, 6);
    expect(v.y2).toBeCloseTo(100, 6);
  });

  it('covers every corner of the frame for an arbitrary angle', () => {
    const angleDeg = 33;
    const v = gradientVector({ from: 'a', to: 'b', angleDeg }, frame);
    const dx = v.x2 - v.x1;
    const dy = v.y2 - v.y1;
    const lengthSq = dx * dx + dy * dy;
    const corners = [
      [frame.xMm, frame.yMm],
      [frame.xMm + frame.wMm, frame.yMm],
      [frame.xMm, frame.yMm + frame.hMm],
      [frame.xMm + frame.wMm, frame.yMm + frame.hMm],
    ];
    for (const [x, y] of corners) {
      const t = ((x! - v.x1) * dx + (y! - v.y1) * dy) / lengthSq;
      expect(t).toBeGreaterThanOrEqual(-1e-9);
      expect(t).toBeLessThanOrEqual(1 + 1e-9);
    }
  });

  it('treats a non-finite angle as zero', () => {
    const v = gradientVector({ from: 'a', to: 'b', angleDeg: NaN }, frame);
    expect(v).toEqual({ x1: 10, y1: 35, x2: 50, y2: 35 });
  });
});
