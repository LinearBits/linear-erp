import { beforeEach, describe, expect, it } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import type { ShapeElement } from '../types';
import { createElement } from './elementFactory';
import {
  copyElementsToClipboard,
  hasElementsOnClipboard,
  pasteElementsFromClipboard,
  pasteElementsFromClipboardAt,
} from './elementClipboard';

let runtime: AppRuntime;

beforeEach(() => {
  runtime = createAppRuntime();
  copyElementsToClipboard([], runtime);
});

describe('elementClipboard', () => {
  it('pastes snapshots with fresh ids and a progressive offset', () => {
    const text = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const shape = createElement('shape', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    if (text.type !== 'text') throw new Error('Expected text element');
    const originalX = text.frame.xMm;
    const originalColor = text.style.color;

    expect(copyElementsToClipboard([text, shape], runtime)).toBe(2);
    text.frame.xMm = 99;
    text.style.color = '#ffffff';

    const first = pasteElementsFromClipboard(runtime);
    const second = pasteElementsFromClipboard(runtime);
    expect(first.map((element) => element.type)).toEqual(['text', 'shape']);
    expect(first[0]!.id).not.toBe(text.id);
    expect(second[0]!.id).not.toBe(first[0]!.id);
    expect(first[0]!.frame.xMm).toBe(originalX + 3);
    expect(second[0]!.frame.xMm).toBe(originalX + 6);
    expect(first[0]!.type === 'text' && first[0]!.style.color).toBe(originalColor);
  });

  it('resets the offset when the clipboard is replaced', () => {
    const element = createElement('image', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    copyElementsToClipboard([element], runtime);
    pasteElementsFromClipboard(runtime);
    copyElementsToClipboard([element], runtime);

    expect(pasteElementsFromClipboard(runtime)[0]!.frame.xMm).toBe(element.frame.xMm + 3);
  });

  it('stays empty until elements are copied', () => {
    expect(hasElementsOnClipboard(runtime)).toBe(false);
    expect(pasteElementsFromClipboard(runtime)).toEqual([]);
  });
});

describe('pasteElementsFromClipboardAt', () => {
  const shapeAt = (xMm: number, yMm: number, wMm: number, hMm: number): ShapeElement => ({
    id: `shape-${xMm}-${yMm}`,
    type: 'shape',
    shape: 'rect',
    fill: '#ff0000',
    frame: { xMm, yMm, wMm, hMm },
  });

  it('centres the pasted group on the requested point', () => {
    copyElementsToClipboard([shapeAt(2, 2, 10, 4), shapeAt(14, 8, 6, 6)], runtime);

    const pasted = pasteElementsFromClipboardAt({ xMm: 30, yMm: 15 }, 60, 30, runtime);

    expect(pasted.map((element) => element.frame)).toEqual([
      { xMm: 21, yMm: 9, wMm: 10, hMm: 4 },
      { xMm: 33, yMm: 15, wMm: 6, hMm: 6 },
    ]);
    expect(pasted[0]!.id).not.toBe('shape-2-2');
  });

  it('pulls a group that fits back inside the label near an edge', () => {
    copyElementsToClipboard([shapeAt(2, 2, 10, 4)], runtime);

    const [pasted] = pasteElementsFromClipboardAt({ xMm: 58, yMm: 1 }, 60, 30, runtime);

    expect(pasted!.frame).toEqual({ xMm: 50, yMm: 0, wMm: 10, hMm: 4 });
  });

  it('centres a group larger than the label without clamping it', () => {
    copyElementsToClipboard([shapeAt(0, 0, 80, 4)], runtime);

    const [pasted] = pasteElementsFromClipboardAt({ xMm: 30, yMm: 15 }, 60, 30, runtime);

    expect(pasted!.frame.xMm).toBe(-10);
  });

  it('leaves the keyboard paste cascade where it was', () => {
    const shape = shapeAt(2, 2, 10, 4);
    copyElementsToClipboard([shape], runtime);
    pasteElementsFromClipboardAt({ xMm: 30, yMm: 15 }, 60, 30, runtime);

    expect(pasteElementsFromClipboard(runtime)[0]!.frame.xMm).toBe(5);
  });

  it('returns nothing while the clipboard is empty', () => {
    expect(pasteElementsFromClipboardAt({ xMm: 1, yMm: 1 }, 60, 30, runtime)).toEqual([]);
  });
});

describe('path shapes on the clipboard', () => {
  it('snapshots the outline so later edits do not leak into pastes', () => {
    const wedge: ShapeElement = {
      id: 'wedge',
      type: 'shape',
      shape: 'path',
      fill: '#ff0000',
      gradient: { from: '#ff0000', to: '#990000', angleDeg: 90 },
      frame: { xMm: 2, yMm: 2, wMm: 20, hMm: 10, rotationDeg: 12 },
      vertices: [
        { x: 0, y: 0 },
        { x: 1, y: 0 },
        { x: 0, y: 1 },
      ],
    };
    copyElementsToClipboard([wedge], runtime);
    wedge.vertices?.splice(0, 1, { x: 0.5, y: 0.5 });
    if (wedge.vertices) wedge.vertices[1]!.x = 0.25;
    if (wedge.gradient) wedge.gradient.from = '#000000';

    const [pasted] = pasteElementsFromClipboard(runtime);
    expect(pasted!.id).not.toBe('wedge');
    expect(pasted).toMatchObject({
      shape: 'path',
      frame: { xMm: 5, yMm: 5, rotationDeg: 12 },
      gradient: { from: '#ff0000' },
      vertices: [
        { x: 0, y: 0 },
        { x: 1, y: 0 },
        { x: 0, y: 1 },
      ],
    });
  });

  it('keeps the showWhen rule on pasted copies without sharing it', () => {
    const shape = {
      ...createElement('shape', { labelWidthMm: 60, labelHeightMm: 30 }),
      showWhen: { when: 'has', field: 'multiBuy' },
    } as ShapeElement;
    copyElementsToClipboard([shape], runtime);
    const [pasted] = pasteElementsFromClipboard(runtime);
    expect(pasted!.showWhen).toEqual({ when: 'has', field: 'multiBuy' });
    expect(pasted!.showWhen).not.toBe(shape.showWhen);
  });
});
