/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import {
  openAuthDialog,
  resetAuthDialogForTests,
} from '@linearbits/shell-kit/session/authDialogStore';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createModuleStateStore } from './lib/persistence/moduleState';
import { StandaloneRoot } from './StandaloneRoot';

vi.mock('../apps/erp/ErpApp', async () => {
  const { Route, Routes } = await import('react-router-dom');
  const { useAuth } = await import('@linearbits/shell-kit/session/authContext');
  function Workspace() {
    const auth = useAuth();
    return (
      <div data-testid="erp-app-mounted">{auth.loading ? 'Loading' : (auth.userId ?? 'Guest')}</div>
    );
  }
  return {
    ErpApp: () => (
      <Routes>
        <Route path="/erp/site" element={<h1>ERP overview</h1>} />
        <Route path="/erp/*" element={<Workspace />} />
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
    resetAuthDialogForTests();
    globalThis.fetch = origFetch;
  });

  function renderSignIn(me: () => Response, login: () => Response = () => Response.json({})) {
    let submitted = false;
    const base = globalThis.fetch;
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith('/api/auth/login')) {
        submitted = true;
        return login();
      }
      if (url.endsWith('/api/auth/me'))
        return submitted ? me() : new Response(null, { status: 204 });
      return base(input, init);
    });
    const onClose = vi.fn();
    render(<StandaloneRoot />);
    act(() => {
      openAuthDialog({ onClose });
    });
    fireEvent.change(screen.getByLabelText('Email or username'), {
      target: { value: 'test@example.test' },
    });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'test-password' } });
    return onClose;
  }

  it('accepts the flat ERP profile and submits only the supported login fields', async () => {
    const onClose = renderSignIn(() =>
      Response.json({ id: 'erp-1', display_name: 'Sam', is_anonymous: false }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByText('erp-1')).toBeTruthy();
    expect(globalThis.fetch).toHaveBeenCalledWith(
      '/api/auth/login',
      expect.objectContaining({
        credentials: 'include',
        body: JSON.stringify({ email: 'test@example.test', password: 'test-password' }),
      }),
    );
    expect(onClose).toHaveBeenCalledWith({ signedIn: true });
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it.each([
    ['no account', () => new Response(null, { status: 204 })],
    ['refused', () => new Response(null, { status: 401 })],
    ['anonymous', () => Response.json({ id: 'visitor', is_anonymous: true })],
    ['malformed', () => Response.json({ profile: { is_anonymous: false } })],
  ] as const)('keeps the dialog open on an unverified session (%s)', async (_, me) => {
    const onClose = renderSignIn(me);
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    expect((await screen.findByRole('alert')).textContent).toContain('could not be verified');
    expect(screen.getByText('Guest')).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('displays structured ERP failures and clears sensitive form state after dismissal', async () => {
    const onClose = renderSignIn(
      () => Response.json({}),
      () => Response.json({ error: { message: 'Check your credentials.' } }, { status: 401 }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    expect((await screen.findByRole('alert')).textContent).toBe('Check your credentials.');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledWith({ signedIn: false });
    act(() => {
      openAuthDialog();
    });
    expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('');
    expect(screen.queryByRole('alert')).toBeNull();
    fireEvent.keyDown(document, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('preserves the full public route for the ERP router', async () => {
    window.history.replaceState(null, '', '/erp/site');
    render(<StandaloneRoot />);
    expect(await screen.findByRole('heading', { name: 'ERP overview' })).toBeTruthy();
  });

  it('sends unrelated paths to the ERP entry point', async () => {
    window.history.replaceState(null, '', '/outside');
    render(<StandaloneRoot />);
    expect(await screen.findByText('acc-1')).toBeTruthy();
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
