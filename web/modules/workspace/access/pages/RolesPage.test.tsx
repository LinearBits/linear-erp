/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen, within } from '@testing-library/react';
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
