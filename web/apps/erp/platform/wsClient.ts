import { apiUrl } from '@linearbits/shared/api/request';
import { currentSelection } from '@erp-platform/api/session';

export interface ErpWsEventData {
  readonly entity_name?: string | undefined;
  readonly action?: string | undefined;
  readonly entity_id?: string | undefined;
  readonly company_id?: string | undefined;
  readonly [key: string]: unknown;
}

export interface ErpWsEvent {
  readonly type: string;
  readonly entity?: string | undefined;
  readonly data?: ErpWsEventData | undefined;
  readonly payload?: unknown;
  readonly timestamp?: string | undefined;
}

/**
 * Parses one WebSocket TextMessage frame that may contain one or more
 * newline-delimited JSON messages (matching the backend writePump batching).
 */
export function parseErpWsFrames(raw: unknown): ErpWsEvent[] {
  const events: ErpWsEvent[] = [];
  for (const line of String(raw).split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    try {
      const parsed = JSON.parse(trimmed) as Record<string, unknown> | null;
      if (!parsed || typeof parsed !== 'object' || typeof parsed['type'] !== 'string') {
        continue;
      }
      const rawData = parsed['data'];
      const data =
        rawData && typeof rawData === 'object' && !Array.isArray(rawData)
          ? (rawData as ErpWsEventData)
          : undefined;
      const topEntity = typeof parsed['entity'] === 'string' ? parsed['entity'].trim() : '';
      const nestedEntity = typeof data?.entity_name === 'string' ? data.entity_name.trim() : '';
      const entity = topEntity || nestedEntity || undefined;
      events.push({
        ...(parsed as unknown as ErpWsEvent),
        ...(entity !== undefined ? { entity } : {}),
        ...(data !== undefined ? { data } : {}),
      });
    } catch {
      // Ignore non-JSON keepalive lines while still processing valid lines in the batch.
    }
  }
  return events;
}

interface ErpWsSubscription {
  close: () => void;
}

/**
 * `ws(s)://` URL for an API path on the same base the REST client calls, so
 * local dev dials the API server rather than the page's own host.
 */
export function apiWebSocketUrl(path: string): string {
  const httpUrl = apiUrl(path);
  if (/^https?:\/\//i.test(httpUrl)) return httpUrl.replace(/^http/i, 'ws');
  const proto =
    typeof window !== 'undefined' && window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const host = typeof window !== 'undefined' ? window.location.host : 'localhost';
  return `${proto}//${host}${httpUrl}`;
}

/**
 * Opens a workspace-scoped WebSocket to `/api/v1/ws` authenticated directly via
 * the LinearBits session cookie (no query/subprotocol JWT needed).
 */
export function connectErpWebSocket(
  onEvent: (event: ErpWsEvent) => void,
  onStatus?: (connected: boolean) => void,
): ErpWsSubscription {
  if (typeof window === 'undefined' || typeof WebSocket === 'undefined') {
    return { close: () => {} };
  }
  const selection = currentSelection();
  if (!selection) return { close: () => {} };

  let closed = false;
  let socket: WebSocket | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  let attempt = 0;

  const isOffline = () => typeof navigator !== 'undefined' && navigator.onLine === false;
  const isHidden = () => typeof document !== 'undefined' && document.visibilityState === 'hidden';

  const clearRetry = () => {
    if (retryTimer) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
  };

  const buildUrl = () => {
    const params = new URLSearchParams({ tenant_id: selection.tenantId });
    if (selection.companyId) params.set('company_id', selection.companyId);
    return apiWebSocketUrl(`/api/v1/ws?${params.toString()}`);
  };

  const scheduleReconnect = () => {
    clearRetry();
    if (closed || isOffline() || isHidden()) return;
    const delayMs = Math.min(30_000, 1000 * 2 ** Math.min(attempt, 5));
    attempt += 1;
    retryTimer = setTimeout(() => {
      retryTimer = null;
      openSocket();
    }, delayMs);
  };

  const openSocket = () => {
    if (closed || isOffline() || isHidden()) return;
    if (
      socket &&
      (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)
    ) {
      return;
    }
    const current = new WebSocket(buildUrl());
    socket = current;
    current.onopen = () => {
      if (closed) return;
      attempt = 0;
      onStatus?.(true);
    };
    current.onmessage = (msg) => {
      if (closed) return;
      for (const event of parseErpWsFrames(msg.data)) {
        onEvent(event);
      }
    };
    current.onclose = () => {
      if (socket === current) socket = null;
      if (closed) return;
      onStatus?.(false);
      scheduleReconnect();
    };
  };

  const onOnline = () => {
    if (closed) return;
    attempt = 0;
    clearRetry();
    openSocket();
  };
  const onOffline = () => {
    if (closed) return;
    clearRetry();
    onStatus?.(false);
  };
  const onVisibilityChange = () => {
    if (closed || isHidden() || isOffline()) return;
    clearRetry();
    openSocket();
  };

  window.addEventListener('online', onOnline);
  window.addEventListener('offline', onOffline);
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange);
  }

  openSocket();

  return {
    close: () => {
      closed = true;
      clearRetry();
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
      if (typeof document !== 'undefined') {
        document.removeEventListener('visibilitychange', onVisibilityChange);
      }
      socket?.close();
    },
  };
}
