// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { TenantOnboardingPage } from './TenantOnboardingPage';

const api = vi.hoisted(() => ({
  check: vi.fn(),
  create: vi.fn(),
  reload: vi.fn(),
  error: null as string | null,
}));
vi.mock('./PublicSiteFrame', () => ({
  PublicSiteFrame: ({ children }: { children: ReactNode }) => children,
}));
vi.mock('../erpRuntime', () => ({
  useWorkspaceCreation: () => ({ selfServe: true, canCreate: true }),
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: 'example-account', loading: false }),
  useErpWorkspaces: () => ({
    data: api.error ? undefined : {},
    error: api.error,
    loading: false,
    reload: api.reload,
  }),
}));
vi.mock('@erp/platform/publicApi', () => ({ checkTenantHostAvailability: api.check }));
vi.mock('@erp/platform/bridgeApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/platform/bridgeApi')>()),
  provisionErpWorkspace: api.create,
}));

function setup() {
  render(
    <MemoryRouter>
      <TenantOnboardingPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Business / store name' }), {
    target: { value: 'Test store' },
  });
  return {
    host: screen.getByRole<HTMLInputElement>('textbox', { name: 'Workspace subdomain' }),
    check: screen.getByRole<HTMLButtonElement>('button', { name: 'Check availability' }),
    create: screen.getByRole<HTMLButtonElement>('button', { name: 'Create workspace' }),
  };
}

afterEach(() => {
  cleanup();
  api.error = null;
  vi.resetAllMocks();
});

it('offers email confirmation and a retry before a new account can create a workspace', () => {
  api.error = 'verify your email address before opening ERP workspaces';
  render(
    <MemoryRouter>
      <TenantOnboardingPage />
    </MemoryRouter>,
  );
  expect(screen.getByText('Confirm your email to open company workspaces')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Resend activation email' })).toBeTruthy();
  expect(screen.queryByText(/provisioning is currently disabled/)).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(api.reload).toHaveBeenCalledOnce();
});

it('ignores a late answer about the previous workspace and only submits the visible values', async () => {
  let finish: (result: { available: boolean }) => void;
  api.check.mockImplementationOnce(
    () =>
      new Promise<{ available: boolean }>((resolve) => {
        finish = resolve;
      }),
  );
  const { host, check, create } = setup();
  fireEvent.change(host, { target: { value: 'Original' } });
  fireEvent.click(check);
  const signal = api.check.mock.calls[0]?.[1] as AbortSignal;
  expect(create.disabled).toBe(true);
  fireEvent.change(host, { target: { value: 'New-Store' } });
  expect(signal.aborted).toBe(true);
  await act(async () => finish({ available: true }));
  expect(screen.queryByText('original is available')).toBeNull();
  api.check.mockResolvedValueOnce({ available: true });
  fireEvent.click(check);
  await screen.findByText('new-store is available');
  expect(host.value).toBe('new-store');
  api.create.mockResolvedValueOnce({ tenantId: 'local-test' });
  fireEvent.click(create);
  await screen.findByRole('link', { name: /Enter workspace/ });
  expect(api.create).toHaveBeenCalledWith(
    expect.objectContaining({ storeName: 'Test store', host: 'new-store' }),
  );
  expect(api.reload).toHaveBeenCalledOnce();
});

it('preserves invalid text and explains an unavailable workspace without creating it', async () => {
  const { host, check, create } = setup();
  fireEvent.change(host, { target: { value: 'bad value' } });
  expect(check.disabled).toBe(true);
  expect(host.getAttribute('aria-invalid')).toBe('true');
  expect(host.value).toBe('bad value');
  fireEvent.change(host, { target: { value: 'used' } });
  api.check.mockResolvedValueOnce({ available: false, reason: 'That name is taken.' });
  fireEvent.click(check);
  expect(await screen.findByText('That name is taken.')).toBeTruthy();
  expect(create.disabled).toBe(true);
  fireEvent.change(host, { target: { value: 'fresh' } });
  expect(create.disabled).toBe(false);
  expect(api.create).not.toHaveBeenCalled();
});
