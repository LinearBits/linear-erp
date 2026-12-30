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

  it('filters status after the server narrows the type and compares with the base role', async () => {
    await show(
      [
        { id: 'r-1', name: 'Night shift', base_role_type: 'cashier', is_active: false },
        { id: 'r-2', name: 'Day shift', base_role_type: 'cashier', is_active: true },
      ],
      '/?status=inactive&type=custom&q=shift',
    );
    expect(await screen.findByText('Night shift')).toBeTruthy();
    expect(screen.queryByText('Day shift')).toBeNull();
    expect(mocks.list).toHaveBeenCalledWith(
      'Role',
      expect.objectContaining({
        q: 'shift',
        searchFields: ['name', 'role_code', 'description'],
        filter: { is_system_role: false },
      }),
    );
    fireEvent.click(screen.getByText('Night shift'));
    expect(screen.getByRole('link', { name: 'Compare with base role' }).getAttribute('href')).toBe(
      '/erp/access/matrix?roles=cashier%2Cr-1&only=diff',
    );
  });

  it('paginates after filtering status across server pages', async () => {
    mocks.list.mockImplementation(async (_entity: string, { page }: { page: number }) => ({
      items:
        page === 1
          ? Array.from({ length: 100 }, (_, i) => ({
              id: String(i),
              name: 'Active role',
              is_active: true,
            }))
          : [{ id: '101', name: 'Archived shift', is_active: false }],
      total: 101,
    }));
    render(
      <MemoryRouter initialEntries={['/?status=inactive']}>
        <RolesPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Archived shift')).toBeTruthy();
    expect(screen.getByText('1 role')).toBeTruthy();
    expect(screen.queryByText('Active role')).toBeNull();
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

  it('finds active built-in roles even when the workspace stores no role records', async () => {
    await show([], '/?type=built-in&status=active&q=stock');
    expect(await screen.findByText('Stock clerk')).toBeTruthy();
    expect(screen.queryByText('No role matches that search')).toBeNull();
    expect(screen.queryByText('Cashier')).toBeNull();
  });

  it('hides unrelated built-in roles and avoids duplicates when records exist', async () => {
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
