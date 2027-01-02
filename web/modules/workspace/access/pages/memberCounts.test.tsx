/**
 * @vitest-environment happy-dom
 */
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

const mocks = vi.hoisted(() => ({
  fixtures: {} as Record<string, unknown>,
  requested: [] as string[],
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({
      data: {
        enabledModules: new Set<string>(),
        companies: [
          { id: 'c-1', name: 'Acme', isDefault: true },
          { id: 'c-2', name: 'Branch', isDefault: false },
        ],
        permissions: null,
        role: 'tenant_admin',
        authMode: 'standalone',
      },
      loading: false,
      error: null,
      errorStatus: null,
      reload: vi.fn(),
    }),
    useErpCan: () => () => true,
    useErpRole: () => 'tenant_admin',
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key !== null) mocks.requested.push(key);
    return {
      data: key === null ? undefined : mocks.fixtures[key],
      loading: false,
      error: null,
      errorStatus: null,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({ open: vi.fn() }),
  useErpCurrentWorkspace: () => undefined,
}));

import { CompanyDetail } from './CompanyDetail';
import UsagePage from './UsagePage';

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.requested = [];
  mocks.fixtures = { 'access:usage:members': 4, 'access:company-members:c-1': 3 };
});

// The server lists users in the open company only, so another company's
// member count is never asked for (it would be refused) and nothing claims to
// count the whole workspace.
describe('member counts', () => {
  it('counts the open company on Usage and says the others are counted when opened', () => {
    render(
      <MemoryRouter>
        <UsagePage />
      </MemoryRouter>,
    );
    expect(mocks.requested.some((k) => k.startsWith('access:usage:per-company'))).toBe(false);
    expect(screen.getByLabelText('Usage at a glance').textContent).toContain(
      'With access to this company',
    );
    const rows = screen.getByRole('list', { name: 'Members per company' });
    expect(rows.textContent).toContain('Acme');
    expect(rows.textContent).not.toContain('Branch');
    expect(screen.getByText('Other companies are counted when you open them.')).toBeTruthy();
  });

  it('counts members of the open company only on its detail', () => {
    const props = { isDefault: false, canSwitch: true, onSwitch: vi.fn() };
    const { unmount } = render(
      <MemoryRouter>
        <CompanyDetail company={{ id: 'c-1', name: 'Acme' }} current {...props} />
      </MemoryRouter>,
    );
    expect(screen.getAllByText('3').length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('Team members with access').parentElement?.textContent).toContain('3');
    unmount();
    render(
      <MemoryRouter>
        <CompanyDetail company={{ id: 'c-2', name: 'Branch' }} current={false} {...props} />
      </MemoryRouter>,
    );
    expect(mocks.requested).not.toContain('access:company-members:c-2');
    expect(screen.getByText('Counted when this company is open')).toBeTruthy();
  });
});
