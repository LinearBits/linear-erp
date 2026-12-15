import { useCallback, useEffect, useRef, useState } from 'react';
import { interviewCanvasWsUrl } from '@erp/platform/publicApi';
import { parseRoomMessage, peersAfter, type CanvasPatch, type RoomPeer } from '../lib/interviews';

export type RoomSocketState = 'connecting' | 'connected' | 'offline';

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
    let closed = false;
    setState('connecting');
    setPeers([]);
    try {
      const ws = new WebSocket(interviewCanvasWsUrl(token));
      socket.current = ws;
      ws.onopen = () => {
        if (closed) return;
        setState('connected');
        ws.send(JSON.stringify({ type: 'join', name }));
      };
      ws.onmessage = (message) => {
        if (closed) return;
        const event = parseRoomMessage(message.data);
        if (!event) return;
        if (event.type === 'canvas') onCanvasRef.current(event.patch);
        else setPeers((current) => peersAfter(current, event));
      };
      ws.onerror = () => {
        if (!closed) setState('offline');
      };
      ws.onclose = () => {
        if (!closed) setState('offline');
      };
    } catch {
      setState('offline');
    }
    return () => {
      closed = true;
      socket.current?.close();
      socket.current = null;
    };
  }, [token, live, name]);

  const broadcast = useCallback((op: Record<string, unknown>) => {
    const ws = socket.current;
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'op', op }));
  }, []);

  return { state, peers, broadcast };
}
