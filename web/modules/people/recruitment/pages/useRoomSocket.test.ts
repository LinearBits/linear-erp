// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchInterviewWsTicket } from '../lib/data';
import { useRoomSocket } from './useRoomSocket';

vi.mock('@erp/platform/publicApi', () => ({
  interviewCanvasWsUrl: (token: string) => `ws://test/${token}`,
}));

vi.mock('../lib/data', () => ({
  INTERVIEW_WS_SUBPROTOCOL: 'linearbits.interview.v1',
  fetchInterviewWsTicket: vi.fn(async () => 'ws-ticket-1'),
}));

class FakeSocket {
  static readonly OPEN = 1;
  static opened: FakeSocket[] = [];
  readonly url: string;
  readonly protocols: string | string[] | undefined;
  readyState = 0;
  onopen: (() => void) | null = null;
  onmessage: ((message: { data: string }) => void) | null = null;
  onerror: (() => void) | null = null;
  onclose: ((event: { code: number }) => void) | null = null;
  readonly sent: string[] = [];

  constructor(url: string, protocols?: string | string[]) {
    this.url = url;
    this.protocols = protocols;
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
  vi.mocked(fetchInterviewWsTicket).mockReset().mockResolvedValue('ws-ticket-1');
  vi.stubGlobal('WebSocket', FakeSocket);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('useRoomSocket', () => {
  it('rejoins with a fresh ticket after an established connection expires', async () => {
    const { result } = renderHook(() =>
      useRoomSocket({ token: 'tok', live: true, name: 'Lee', onCanvas: () => undefined }),
    );
    await waitFor(() => expect(FakeSocket.opened).toHaveLength(1));
    const first = FakeSocket.opened[0];
    vi.mocked(fetchInterviewWsTicket).mockResolvedValueOnce('ws-ticket-2');
    act(() => {
      first?.onopen?.();
      first?.onmessage?.({
        data: JSON.stringify({ type: 'room_state', peers: [{ id: 'c1', name: 'Ada' }] }),
      });
      first?.onclose?.({ code: 1006 });
    });
    expect(result.current.peers).toEqual([]);
    await waitFor(() => expect(FakeSocket.opened).toHaveLength(2));
    const second = FakeSocket.opened[1];
    expect(second?.protocols).toEqual(['linearbits.interview.v1', 'ws-ticket-2']);
    act(() => second?.onopen?.());
    expect(result.current.state).toBe('connected');
    expect(second?.sent).toEqual([JSON.stringify({ type: 'join', name: 'Lee' })]);
  });

  it('stops reconnecting when the new ticket is refused', async () => {
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() =>
        useRoomSocket({ token: 'tok', live: true, name: 'Lee', onCanvas: () => undefined }),
      );
      await act(async () => vi.advanceTimersByTimeAsync(0));
      vi.mocked(fetchInterviewWsTicket).mockRejectedValueOnce(new Error('403'));
      await act(async () => {
        FakeSocket.opened[0]?.onopen?.();
        FakeSocket.opened[0]?.onclose?.({ code: 1006 });
        await vi.advanceTimersByTimeAsync(5000);
      });
      expect(fetchInterviewWsTicket).toHaveBeenCalledTimes(2);
      expect(FakeSocket.opened).toHaveLength(1);
      expect(result.current.state).toBe('offline');
    } finally {
      vi.useRealTimers();
    }
  });

  it('starts a rotated token with an empty room instead of the old link’s peers', async () => {
    const { result, rerender } = renderHook(
      ({ token }) => useRoomSocket({ token, live: true, name: 'Lee', onCanvas: () => undefined }),
      { initialProps: { token: 'old' } },
    );
    await waitFor(() => expect(FakeSocket.opened).toHaveLength(1));
    const first = FakeSocket.opened[0];
    expect(first?.protocols).toEqual(['linearbits.interview.v1', 'ws-ticket-1']);
    act(() => {
      first?.onopen?.();
      first?.onmessage?.({
        data: JSON.stringify({ type: 'room_state', peers: [{ id: 'c1', name: 'Ada' }] }),
      });
    });
    expect(result.current.state).toBe('connected');
    expect(result.current.peers).toEqual([{ id: 'c1', name: 'Ada' }]);

    rerender({ token: 'new' });
    await waitFor(() => expect(FakeSocket.opened).toHaveLength(2));

    expect(FakeSocket.opened.map((ws) => ws.url)).toEqual(['ws://test/old', 'ws://test/new']);
    expect(first?.readyState).toBe(3);
    expect(result.current.state).toBe('connecting');
    expect(result.current.peers).toEqual([]);
  });

  it('stays offline without opening a WebSocket when fetching a ticket fails', async () => {
    vi.mocked(fetchInterviewWsTicket).mockRejectedValueOnce(new Error('403'));
    const { result } = renderHook(() =>
      useRoomSocket({ token: 'tok', live: true, name: 'Lee', onCanvas: () => undefined }),
    );
    await waitFor(() => expect(result.current.state).toBe('offline'));
    expect(FakeSocket.opened).toHaveLength(0);
  });
});
