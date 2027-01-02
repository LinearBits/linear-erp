import { useCallback, useEffect, useRef, useState } from 'react';
import { interviewCanvasWsUrl } from '@erp/platform/publicApi';
import { fetchInterviewWsTicket, INTERVIEW_WS_SUBPROTOCOL } from '../lib/data';
import { parseRoomMessage, peersAfter, type CanvasPatch, type RoomPeer } from '../lib/interviews';

export type RoomSocketState = 'connecting' | 'connected' | 'offline';

function openRoomConnection({
  token,
  name,
  socketRef,
  onConnected,
  onEvent,
  onOffline,
}: {
  token: string;
  name: string;
  socketRef: { current: WebSocket | null };
  onConnected: () => void;
  onEvent: (event: NonNullable<ReturnType<typeof parseRoomMessage>>) => void;
  onOffline: () => void;
}): () => void {
  let active = true;
  const controller = new AbortController();

  void (async () => {
    try {
      const ticket = await fetchInterviewWsTicket(controller.signal);
      if (!active || controller.signal.aborted) return;
      if (!ticket) {
        onOffline();
        return;
      }
      const ws = new WebSocket(interviewCanvasWsUrl(token), [INTERVIEW_WS_SUBPROTOCOL, ticket]);
      socketRef.current = ws;
      ws.onopen = () => {
        if (!active) return;
        onConnected();
        ws.send(JSON.stringify({ type: 'join', name }));
      };
      ws.onmessage = (message) => {
        if (!active) return;
        const event = parseRoomMessage(message.data);
        if (event) onEvent(event);
      };
      ws.onerror = () => {
        if (active) onOffline();
      };
      ws.onclose = () => {
        if (active) onOffline();
      };
    } catch {
      if (active) onOffline();
    }
  })();

  return () => {
    active = false;
    controller.abort();
    socketRef.current?.close();
    socketRef.current = null;
  };
}

/**
 * The interviewer's realtime link to a live room: who is in it, and the
 * candidate's canvas edits (handed to `onCanvas`). Offline while the room has
 * no guest token or has ended; `broadcast` sends a canvas op when connected.
 */
export function useRoomSocket({
  token,
  live,
  name,
  onCanvas,
}: {
  readonly token: string;
  readonly live: boolean;
  readonly name: string;
  readonly onCanvas: (patch: CanvasPatch) => void;
}): {
  readonly state: RoomSocketState;
  readonly peers: readonly RoomPeer[];
  readonly broadcast: (op: Record<string, unknown>) => void;
} {
  const [state, setState] = useState<RoomSocketState>('offline');
  const [peers, setPeers] = useState<readonly RoomPeer[]>([]);
  const socket = useRef<WebSocket | null>(null);
  const onCanvasRef = useRef(onCanvas);
  useEffect(() => {
    onCanvasRef.current = onCanvas;
  });

  useEffect(() => {
    if (!token || !live) {
      setState('offline');
      setPeers([]);
      return undefined;
    }
    setState('connecting');
    setPeers([]);
    return openRoomConnection({
      token,
      name,
      socketRef: socket,
      onConnected: () => setState('connected'),
      onEvent: (event) => {
        if (event.type === 'canvas') onCanvasRef.current(event.patch);
        else setPeers((current) => peersAfter(current, event));
      },
      onOffline: () => setState('offline'),
    });
  }, [token, live, name]);

  const broadcast = useCallback((op: Record<string, unknown>) => {
    const ws = socket.current;
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'op', op }));
  }, []);

  return { state, peers, broadcast };
}
