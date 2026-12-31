/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createModuleStateStore } from './lib/persistence/moduleState';
import { StandaloneRoot } from './StandaloneRoot';

vi.mock('../apps/erp/ErpApp', () => ({
  ErpApp: () => <div data-testid="erp-app-mounted">ERP App Ready</div>,
}));

describe('StandaloneRoot', () => {
  const origFetch = globalThis.fetch;

  beforeEach(() => {
    window.history.replaceState(null, '', '/erp/workspace');
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/config/site')) {
        return new Response(JSON.stringify({ featureFlags: { erp: true } }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url.endsWith('/api/auth/me')) {
        return new Response(
          JSON.stringify({
            user_id: 'acc-1',
            profile: { id: 'acc-1', display_name: 'Maya' },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response('{}', { status: 200 });
    }) as typeof fetch;
  });

  afterEach(() => {
    cleanup();
    globalThis.fetch = origFetch;
  });

  it('mounts ErpApp and configures custom-domain local extension storage on non-core hosts', async () => {
    render(<StandaloneRoot />);
    expect(await screen.findByTestId('erp-app-mounted')).toBeTruthy();

    await waitFor(async () => {
      const store = createModuleStateStore('erp-test', {
        signedIn: true,
        fetchImpl: globalThis.fetch,
      });
      await store.readCloud('k1');
      expect(globalThis.fetch).toHaveBeenCalledWith(
        '/api/extension-storage/erp-test/k1',
        expect.anything(),
      );
    });
  });
});
