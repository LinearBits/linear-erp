// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ base: '' }));

vi.mock('@linearbits/shared/api/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@linearbits/shared/api/request')>();
  return { ...actual, apiUrl: (path: string) => `${api.base}${path}` };
});

import {
  connectErpWebSocket,
  apiWebSocketUrl,
  parseErpWsFrames,
  type ErpWsEvent,
} from './wsClient';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

class FakeSocket {
  static urls: string[] = [];
  static instances: FakeSocket[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((msg: { data: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  constructor(url: string) {
    FakeSocket.urls.push(url);
    FakeSocket.instances.push(this);
  }
  close() {}
}

beforeEach(() => {
  api.base = '';
  FakeSocket.urls = [];
  FakeSocket.instances = [];
  resetErpSessionForTests();
  vi.stubGlobal('WebSocket', FakeSocket);
});

afterEach(() => {
  vi.unstubAllGlobals();
  resetErpSessionForTests();
});

describe('ERP realtime socket URL', () => {
  it('dials the same API base the REST client calls', () => {
    api.base = 'https://api.example.test';
    expect(apiWebSocketUrl('/api/v1/ws?tenant_id=t')).toBe(
      'wss://api.example.test/api/v1/ws?tenant_id=t',
    );
    api.base = 'http://localhost:8070';
    expect(apiWebSocketUrl('/api/v1/ws')).toBe('ws://localhost:8070/api/v1/ws');
  });

  it('falls back to the page host when the API is same-origin', () => {
    expect(apiWebSocketUrl('/api/v1/ws')).toBe(`ws://${window.location.host}/api/v1/ws`);
  });

  it('opens the workspace socket on the API base with the open tenant and company', () => {
    api.base = 'http://localhost:8070';
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const sub = connectErpWebSocket(() => undefined);
    expect(FakeSocket.urls).toEqual(['ws://localhost:8070/api/v1/ws?tenant_id=t-1&company_id=c-1']);
    sub.close();
  });

  it('splits newline-batched frames and normalizes data.entity_name onto entity', () => {
    const events: ErpWsEvent[] = [];
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const sub = connectErpWebSocket((ev) => events.push(ev));
    const sock = FakeSocket.instances[0]!;
    sock.onmessage?.({
      data: [
        JSON.stringify({
          type: 'entity_change',
          data: { entity_name: 'PlatformAnnouncement', action: 'update' },
        }),
        'not-json-keepalive',
        JSON.stringify({
          type: 'entity_change',
          data: { entity_name: 'Product', action: 'created', entity_id: 'p1' },
        }),
        JSON.stringify({ type: 'permission_changed' }),
      ].join('\n'),
    });
    expect(events).toHaveLength(3);
    expect(events[0]?.entity).toBe('PlatformAnnouncement');
    expect(events[1]?.entity).toBe('Product');
    expect(events[1]?.data?.entity_id).toBe('p1');
    expect(events[2]?.type).toBe('permission_changed');
    expect(events[2]?.entity).toBeUndefined();
    sub.close();
  });

  it('preserves top-level entity when present and ignores empty lines', () => {
    const parsed = parseErpWsFrames(
      `\n${JSON.stringify({ type: 'entity_change', entity: 'Invoice', data: { entity_name: 'Other' } })}\n\n`,
    );
    expect(parsed).toHaveLength(1);
    expect(parsed[0]?.entity).toBe('Invoice');
  });

  it('pauses reconnect attempts while offline or hidden and resumes on online/visible', () => {
    vi.useFakeTimers();
    try {
      connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
      const sub = connectErpWebSocket(() => undefined);
      expect(FakeSocket.instances).toHaveLength(1);

      Object.defineProperty(navigator, 'onLine', { value: false, configurable: true });
      FakeSocket.instances[0]!.onclose?.();
      vi.advanceTimersByTime(60_000);
      expect(FakeSocket.instances).toHaveLength(1);

      Object.defineProperty(navigator, 'onLine', { value: true, configurable: true });
      window.dispatchEvent(new Event('online'));
      expect(FakeSocket.instances).toHaveLength(2);

      Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true });
      FakeSocket.instances[1]!.onclose?.();
      vi.advanceTimersByTime(60_000);
      expect(FakeSocket.instances).toHaveLength(2);

      Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
      expect(FakeSocket.instances).toHaveLength(3);
      sub.close();
    } finally {
      Object.defineProperty(navigator, 'onLine', { value: true, configurable: true });
      Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true });
      vi.useRealTimers();
    }
  });

  it('does not report disconnected when onclose fires after intentional sub.close()', () => {
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    const statuses: boolean[] = [];
    const sub = connectErpWebSocket(
      () => undefined,
      (connected) => statuses.push(connected),
    );
    const sock = FakeSocket.instances[0]!;
    sock.onopen?.();
    sub.close();
    sock.onclose?.();
    expect(statuses).toEqual([true]);
  });
});
