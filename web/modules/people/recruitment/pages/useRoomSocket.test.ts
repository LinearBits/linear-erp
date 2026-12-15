// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useRoomSocket } from './useRoomSocket';

vi.mock('@erp/platform/publicApi', () => ({
  interviewCanvasWsUrl: (token: string) => `ws://test/${token}`,
}));

class FakeSocket {
  static readonly OPEN = 1;
  static opened: FakeSocket[] = [];
  readonly url: string;
  readyState = 0;
  onopen: (() => void) | null = null;
  onmessage: ((message: { data: string }) => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: (() => void) | null = null;
  readonly sent: string[] = [];

  constructor(url: string) {
    this.url = url;
    FakeSocket.opened.push(this);
  }

  send(data: string) {
    this.sent.push(data);
  }

  close() {
    this.readyState = 3;
  }
}

beforeEach(() => {
  FakeSocket.opened = [];
  vi.stubGlobal('WebSocket', FakeSocket);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('useRoomSocket', () => {
  it('starts a rotated token with an empty room instead of the old link’s peers', () => {
    const { result, rerender } = renderHook(
      ({ token }) => useRoomSocket({ token, live: true, name: 'Lee', onCanvas: () => undefined }),
      { initialProps: { token: 'old' } },
    );
    const first = FakeSocket.opened[0];
    act(() => {
      first?.onopen?.();
      first?.onmessage?.({
        data: JSON.stringify({ type: 'room_state', peers: [{ id: 'c1', name: 'Ada' }] }),
      });
    });
    expect(result.current.state).toBe('connected');
    expect(result.current.peers).toEqual([{ id: 'c1', name: 'Ada' }]);

    rerender({ token: 'new' });

    expect(FakeSocket.opened.map((ws) => ws.url)).toEqual(['ws://test/old', 'ws://test/new']);
    expect(first?.readyState).toBe(3);
    expect(result.current.state).toBe('connecting');
    expect(result.current.peers).toEqual([]);
  });
});
