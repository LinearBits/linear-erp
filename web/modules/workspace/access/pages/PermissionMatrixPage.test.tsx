/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn(), list: vi.fn() }));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
  listEntities: mocks.list,
}));

import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import PermissionMatrixPage from './PermissionMatrixPage';

beforeEach(() => {
  resetErpResourcesForTests();
  mocks.list.mockResolvedValue({
    items: [
      { id: 'r-9', name: 'Night shift', base_role_type: 'cashier', is_system_role: false },
      { id: 'r-8', name: 'Head office', base_role_type: 'company_admin', is_system_role: false },
    ],
    total: 2,
  });
  mocks.call.mockImplementation(async (name: string, args: { role_id?: string }) => {
    if (name === 'listBuiltInRoles') {
      return [
        {
          role_type: 'company_admin',
          permissions: { '*': ['admin'], systemsetting: ['view', 'edit'] },
        },
      ];
    }
    if (args.role_id === 'r-8') {
      return {
        base_permissions: { '*': ['admin', 'view'], systemsetting: ['view', 'edit'] },
        permissions: [{ resource: 'invoice', action: 'delete', granted: false }],
        restrictions: [{ resource: '*', action: 'export' }],
      };
    }
    return {
      base_permissions: { sale: ['view', 'create'], customer: ['view'] },
      permissions: [
        { resource: 'product', action: 'view', granted: true },
        { resource: 'sale', action: 'create', granted: false },
      ],
      restrictions: [{ resource: 'customer', action: 'view' }],
    };
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const show = async () => {
  render(
    <MemoryRouter>
      <PermissionMatrixPage />
    </MemoryRouter>,
  );
  await screen.findByRole('columnheader', { name: /Night shift/ });
};

describe('Permission matrix', () => {
  it('shows what a custom role keeps from the role it is based on', async () => {
    await show();
    expect(screen.getByRole('img', { name: 'Night shift on Sales: view' })).toBeTruthy();
    expect(screen.getByRole('img', { name: 'Night shift on Products: view' })).toBeTruthy();
    expect(screen.getByRole('img', { name: 'Night shift on Customers: nothing' })).toBeTruthy();
  });

  it('takes away what a role with every area is refused', async () => {
    await show();
    const invoices = screen.getByRole('img', { name: /^Head office on Invoices: / });
    expect(invoices.getAttribute('aria-label')).toMatch(/edit/);
    expect(invoices.getAttribute('aria-label')).not.toMatch(/every action|delete|export/);
  });

  it('keeps the narrower rule an area has beside a rule for everything', async () => {
    await show();
    expect(screen.getByRole('img', { name: 'Admin on Settings: edit, view' })).toBeTruthy();
  });

  it('loads later roles and leaves refused grants unknown', async () => {
    mocks.list.mockResolvedValueOnce({ items: [{ id: 'r-8', name: 'Head office' }], total: 2 });
    mocks.list.mockResolvedValueOnce({ items: [{ id: 'r-9', name: 'Night shift' }], total: 2 });
    const load = mocks.call.getMockImplementation()!;
    mocks.call.mockImplementation(async (name, args) => {
      if (args?.role_id === 'r-8') throw new Error('Denied');
      return load(name, args);
    });
    await show();
    expect(mocks.list).toHaveBeenCalledWith('Role', expect.objectContaining({ page: 2 }));
    expect(screen.getByRole('img', { name: 'Head office on Products: unreadable' })).toBeTruthy();
    expect(screen.queryByRole('img', { name: 'Head office on Products: nothing' })).toBeNull();
    expect(screen.getByText(/Some permissions could not be read/)).toBeTruthy();
  });
});
