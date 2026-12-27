// @vitest-environment happy-dom

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import type { PlatformModule } from '@linearbits/sdk';

const reload = vi.fn();
const canCheck = vi.fn<(permission?: string) => boolean>(() => true);
const bootstrap = vi.fn(() => ({
  data: undefined as { enabledModules: Set<string> } | undefined,
  error: 'The server is unavailable' as string | null,
  errorStatus: 503 as number | null,
  loading: false,
  reload,
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useErpSession: () => ({ status: 'ready', epoch: 1 }),
  useErpBootstrap: () => bootstrap(),
  useErpCan: () => (perm?: string) => canCheck(perm),
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({ canViewModule: () => true, canViewPage: () => true }),
}));

import { AccessGuard } from './ErpRoutes';

describe('AccessGuard', () => {
  it('offers a route back to included apps when a company module is disabled', () => {
    bootstrap.mockReturnValue({
      data: { enabledModules: new Set(['sales']) },
      error: null,
      errorStatus: null,
      loading: false,
      reload,
    });
    const module = {
      id: 'tips',
      title: 'Tips',
      backendModules: ['tips'],
    } as unknown as PlatformModule;
    try {
      render(
        <MemoryRouter>
          <AccessGuard module={module} backendModules={['tips']}>
            <p>Unavailable content</p>
          </AccessGuard>
        </MemoryRouter>,
      );
      expect(screen.queryByText('Unavailable content')).toBeNull();
      expect(screen.getByText(/which apps your plan includes/)).toBeTruthy();
      expect(screen.getByRole('link', { name: 'Browse available apps' }).getAttribute('href')).toBe(
        '/erp/apps',
      );
    } finally {
      bootstrap.mockReset();
    }
  });

  it('says the workspace failed to load instead of opening the page ungated', () => {
    const module = { id: 'hr', title: 'HR' } as unknown as PlatformModule;
    render(
      <MemoryRouter>
        <AccessGuard module={module} permission="employee:view">
          <p>secret page</p>
        </AccessGuard>
      </MemoryRouter>,
    );
    expect(screen.queryByText('secret page')).toBeNull();
    expect(
      screen.getByRole('heading', { level: 1, name: 'This workspace could not be loaded' }),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('renders NoPermission with the missing permission code when access is denied', () => {
    bootstrap.mockReturnValueOnce({
      data: { enabledModules: new Set(['hr']) },
      error: null,
      errorStatus: null,
      loading: false,
      reload,
    });
    canCheck.mockReturnValueOnce(false);
    const module = { id: 'hr', title: 'HR' } as unknown as PlatformModule;
    render(
      <MemoryRouter>
        <AccessGuard module={module} permission="employee:manage">
          <p>restricted page</p>
        </AccessGuard>
      </MemoryRouter>,
    );
    expect(screen.queryByText('restricted page')).toBeNull();
    expect(screen.getByRole('heading', { level: 1 })).toBeTruthy();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('access HR');
    expect(alert.textContent).toContain('employee:manage');
  });
});
