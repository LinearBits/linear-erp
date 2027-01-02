/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createModuleStateStore } from './lib/persistence/moduleState';
import { StandaloneRoot } from './StandaloneRoot';

vi.mock('../apps/erp/ErpApp', async () => {
  const { Route, Routes } = await import('react-router-dom');
  return {
    ErpApp: () => (
      <Routes>
        <Route path="/erp/site" element={<h1>ERP overview</h1>} />
        <Route path="/erp/*" element={<div data-testid="erp-app-mounted">ERP App Ready</div>} />
      </Routes>
    ),
  };
});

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

  it('preserves the full public route for the ERP router', async () => {
    window.history.replaceState(null, '', '/erp/site');
    render(<StandaloneRoot />);
    expect(await screen.findByRole('heading', { name: 'ERP overview' })).toBeTruthy();
  });

  it('sends unrelated paths to the ERP entry point', async () => {
    window.history.replaceState(null, '', '/outside');
    render(<StandaloneRoot />);
    expect(await screen.findByTestId('erp-app-mounted')).toBeTruthy();
    expect(window.location.pathname).toBe('/erp');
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
