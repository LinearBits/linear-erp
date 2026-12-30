/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ list: vi.fn() }));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: mocks.list,
}));

import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import RolesPage from './RolesPage';

const show = async (items: readonly Record<string, unknown>[], url = '/') => {
  mocks.list.mockResolvedValue({ items, total: items.length });
  render(
    <MemoryRouter initialEntries={[url]}>
      <RolesPage />
    </MemoryRouter>,
  );
};

describe('the roles page', () => {
  beforeEach(() => resetErpResourcesForTests());
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it('applies status and type filters on the server and compares with the base role', async () => {
    await show(
      [{ id: 'r-1', name: 'Night shift', base_role_type: 'cashier', is_active: false }],
      '/?status=inactive&type=custom&q=shift',
    );
    expect(await screen.findByText('Night shift')).toBeTruthy();
    expect(mocks.list).toHaveBeenCalledWith(
      'Role',
      expect.objectContaining({
        q: 'shift',
        searchFields: ['name', 'role_code', 'description'],
        filter: { is_active: false, is_system_role: false },
      }),
    );
    fireEvent.click(screen.getByText('Night shift'));
    expect(screen.getByRole('link', { name: 'Compare with base role' }).getAttribute('href')).toBe(
      '/erp/access/matrix?roles=cashier%2Cr-1&only=diff',
    );
  });

  it('shows a new shop its built-in roles and where to start its own', async () => {
    await show([]);
    expect(await screen.findByText('Create your first custom role')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Start from a template' }).getAttribute('href')).toBe(
      '/erp/access/role-templates',
    );
    const builtIn = screen.getByRole('region', { name: /Built-in roles/ });
    expect(within(builtIn).getByText('Cashier')).toBeTruthy();
    expect(within(builtIn).getByText('Sells at the till, takes returns.')).toBeTruthy();
  });

  it('does not call a role the first once custom roles were made and deleted', async () => {
    mocks.list.mockImplementation(
      async (_entity: string, options: { filter?: Record<string, unknown> }) =>
        options.filter?.['include_archived']
          ? { items: [{ id: 'r9' }], total: 1 }
          : { items: [], total: 0 },
    );
    render(
      <MemoryRouter>
        <RolesPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('No custom roles now')).toBeTruthy();
    expect(screen.getByText(/The custom roles made here were deleted\./)).toBeTruthy();
    expect(screen.queryByText('Create your first custom role')).toBeNull();
    expect(screen.getByRole('link', { name: 'Start from a template' })).toBeTruthy();
    expect(mocks.list).toHaveBeenCalledWith(
      'Role',
      expect.objectContaining({ filter: { include_archived: true }, size: 1 }),
    );
  });

  it('keeps the built-in roles out of a search and out of a list that has them', async () => {
    await show([], '/?q=night');
    expect(await screen.findByText('No role matches that search')).toBeTruthy();
    expect(screen.queryByText('Stock clerk')).toBeNull();
    cleanup();
    resetErpResourcesForTests();
    await show([{ id: 'r1', name: 'Cashier', is_system_role: true, base_role_type: 'cashier' }]);
    expect((await screen.findAllByText('Built in')).length).toBe(1);
    expect(screen.queryByText('Stock clerk')).toBeNull();
  });
});
