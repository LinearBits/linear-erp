// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import RoleTemplatesPage from './RoleTemplatesPage';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpRole: () => 'tenant_admin',
}));

const templates = [
  {
    id: 't1',
    name: 'Cash desk',
    base_role_type: 'cashier',
    permissions: { sale: ['view', 'edit'] },
  },
  { id: 't2', name: 'Shop floor', base_role_type: 'cashier', permissions: { sale: ['view'] } },
];
const show = (url = '/erp/access/role-templates?template=t1') =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <RoleTemplatesPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  resetErpResourcesForTests();
  vi.mocked(listEntities).mockResolvedValue({
    items: templates,
    total: 2,
    hasMore: false,
  } as never);
  vi.mocked(callErpFunction).mockImplementation(async (name: string) =>
    name === 'listBuiltInRoles' ? [{ role_type: 'cashier', permissions: { sale: ['view'] } }] : {},
  );
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Role template comparison', () => {
  it('finds templates by permission and compares their grants', async () => {
    show('/erp/access/role-templates');
    const search = screen.getByRole('searchbox', { name: 'Search templates' });
    await screen.findByText('Cash desk');
    fireEvent.change(search, { target: { value: 'edit' } });
    expect(screen.queryByText('Shop floor')).toBeNull();
    fireEvent.click(screen.getByText('Cash desk'));
    const dialog = within(await screen.findByRole('dialog', { name: 'Cash desk' }));
    fireEvent.change(dialog.getByLabelText('Compare template grants'), { target: { value: 't2' } });
    const table = dialog.getByRole('table', { name: 'Template grant differences' });
    expect(table.textContent).toContain('edit, view');
    fireEvent.change(dialog.getByRole('searchbox', { name: 'Find a permission' }), {
      target: { value: 'delete' },
    });
    expect(dialog.getByText('No matching permissions')).toBeTruthy();
  });

  it('blocks creation when the base read fails', async () => {
    vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('Offline'));
    show();
    expect(await screen.findByText(/Base role details could not load/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Create a role from this template' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('submits the reviewed template grants once', async () => {
    show();
    const create = await screen.findByRole('button', { name: 'Create a role from this template' });
    fireEvent.click(create);
    const form = screen.getByLabelText(/Role name/).closest('form')!;
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    const writes = vi
      .mocked(callErpFunction)
      .mock.calls.filter(([method]) => method === 'createCustomRole');
    expect(writes).toHaveLength(1);
    expect(writes[0]?.[1]).toMatchObject({
      name: 'Cash desk',
      base_role_type: 'cashier',
      permissions: expect.arrayContaining([{ resource: 'sale', action: 'edit', granted: true }]),
    });
  });
});
