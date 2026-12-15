import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  requestCanvasCommand,
  requestCanvasFocus,
  subscribeCanvasCommand,
  subscribeCanvasFocus,
} from './canvasFocus';

const cleanups: Array<() => void> = [];

afterEach(() => {
  while (cleanups.length > 0) cleanups.pop()?.();
});

function subscribe(listener: Parameters<typeof subscribeCanvasFocus>[0]) {
  cleanups.push(subscribeCanvasFocus(listener));
}

describe('canvas focus requests', () => {
  it('delivers requests to a mounted canvas', () => {
    const listener = vi.fn();
    subscribe(listener);
    requestCanvasFocus({ nodeId: 'a', elementId: 'e' });
    expect(listener).toHaveBeenCalledWith({ nodeId: 'a', elementId: 'e' });
  });

  it('holds the latest request until a canvas mounts', () => {
    requestCanvasFocus({ nodeId: 'old' });
    requestCanvasFocus({ nodeId: 'new', elementId: 'e' });
    const listener = vi.fn();
    subscribe(listener);
    expect(listener).toHaveBeenCalledTimes(1);
    expect(listener).toHaveBeenCalledWith({ nodeId: 'new', elementId: 'e' });

    const later = vi.fn();
    subscribe(later);
    expect(later).not.toHaveBeenCalled();
  });

  it('stops delivering after unsubscribing', () => {
    const listener = vi.fn();
    const unsubscribe = subscribeCanvasFocus(listener);
    unsubscribe();
    requestCanvasFocus({ nodeId: 'a' });
    expect(listener).not.toHaveBeenCalled();
    const next = vi.fn();
    subscribe(next);
    expect(next).toHaveBeenCalledWith({ nodeId: 'a' });
  });
});

describe('canvas view commands', () => {
  it('runs a command on the mounted canvas', () => {
    const listener = vi.fn();
    cleanups.push(subscribeCanvasCommand(listener));
    requestCanvasCommand('zoom-100');
    expect(listener).toHaveBeenCalledWith('zoom-100');
  });

  it('holds the latest command for a canvas that mounts later, once', () => {
    requestCanvasCommand('fit-all');
    requestCanvasCommand('zoom-selected');
    const listener = vi.fn();
    cleanups.push(subscribeCanvasCommand(listener));
    expect(listener.mock.calls).toEqual([['zoom-selected']]);

    const unsubscribe = subscribeCanvasCommand(vi.fn());
    unsubscribe();
    const later = vi.fn();
    cleanups.push(subscribeCanvasCommand(later));
    expect(later).not.toHaveBeenCalled();
  });

  it('keeps commands and focus requests apart', () => {
    const focus = vi.fn();
    cleanups.push(subscribeCanvasFocus(focus));
    requestCanvasCommand('fit-all');
    expect(focus).not.toHaveBeenCalled();
    cleanups.pop()?.();

    const command = vi.fn();
    cleanups.push(subscribeCanvasCommand(command));
    expect(command).toHaveBeenCalledWith('fit-all');
  });
});
