/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { ErpApiError } from '@erp-platform/api/http';

const mocks = vi.hoisted(() => ({ call: vi.fn(), toast: vi.fn() }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpRole: () => 'tenant_admin',
}));

import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ErpRegistryContext } from '@erp/components/registryContext';
import { RoleDetail } from './RoleDetail';

const stored = {
  base_role_type: 'manager',
  base_permissions: { product: ['view', 'edit'], customer: ['view'] },
  permissions: [{ resource: 'customer', action: 'delete', granted: true }],
  data_scope: { type: 'company' },
  field_rules: [],
  restrictions: [],
};

const modules = [
  {
    id: 'crm',
    entities: [
      {
        entity: 'Customer',
        resource: 'customers',
        fields: [
          { key: 'id', label: 'Id', type: 'text' },
          { key: 'loyalty_tier', label: 'Loyalty tier', type: 'text' },
        ],
      },
    ],
  },
] as unknown as readonly PlatformModule[];

const saved = () =>
  mocks.call.mock.calls.find(([name]) => name === 'updateCustomRolePermissions')?.[1] as Record<
    string,
    unknown
  >;

async function open(role: Record<string, unknown> = {}, onDirtyChange = vi.fn()) {
  render(
    <MemoryRouter>
      <ErpRegistryContext.Provider value={{ modules, enabledModules: undefined, can: () => true }}>
        <RoleDetail
          role={{ id: 'r-9', name: 'Night shift', base_role_type: 'manager', ...role }}
          onDeleted={vi.fn()}
          onUpdated={vi.fn()}
          onDirtyChange={onDirtyChange}
        />
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
  await screen.findByText(/Everything else works as it does for Manager|It allows what/);
}

const press = async (name: string | RegExp) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }));
  });
};
const choose = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByRole('combobox', { name: label }), { target: { value } });
const tab = (name: RegExp) => {
  const strip = screen.getByRole('group', { name: 'What to edit' });
  fireEvent.click(within(strip).getByRole('button', { name }));
};

beforeEach(() => {
  resetErpResourcesForTests();
  mocks.toast.mockReset();
  mocks.call.mockReset().mockImplementation(async () => stored);
});
afterEach(cleanup);

describe('the role editor', () => {
  it('allows less than the built-in role, from a list of areas by name', async () => {
    const onDirtyChange = vi.fn();
    await open({}, onDirtyChange);
    await press('Edit the role');
    expect(onDirtyChange).toHaveBeenLastCalledWith(false);
    choose('Area', 'product');
    const edit = screen.getByRole('checkbox', { name: /^Edit/ });
    expect(edit).toHaveProperty('checked', true);
    fireEvent.click(edit);
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    const list = screen.getByRole('list', { name: 'Set for this role' });
    expect(within(list).getByText('Does not allow edit')).toBeTruthy();
    await press('Save the role');
    expect(saved()).toEqual({
      role_id: 'r-9',
      permissions: [
        { resource: 'customer', action: 'delete', granted: true },
        { resource: 'product', action: 'edit', granted: false },
      ],
      data_scope: { type: 'company' },
      field_rules: [],
      restrictions: [],
    });
  });

  it('puts an area back to the built-in role and keeps focus in the form', async () => {
    await open();
    await press('Edit the role');
    const remove = screen.getByRole('button', { name: 'Remove Customers' });
    remove.focus();
    fireEvent.click(remove);
    expect(screen.getByText('Nothing yet. It allows what Manager allows.')).toBeTruthy();
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Area' })),
    );
  });

  it('holds a role to its own records and the further ones ticked', async () => {
    await open();
    await press('Edit the role');
    tab(/^Records/);
    expect(screen.queryByRole('checkbox', { name: 'Customers' })).toBeNull();
    fireEvent.click(screen.getByRole('radio', { name: /Only their own records/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Customers' }));
    await press('Save the role');
    expect(saved()['data_scope']).toEqual({ type: 'own', records: ['customer'] });
  });

  it('hides what products cost in one step, and any one field besides', async () => {
    await open();
    await press('Edit the role');
    tab(/^Fields/);
    choose('What products cost', 'hidden');
    choose('Record', 'customer');
    expect(screen.queryByRole('option', { name: 'Id' })).toBeNull();
    choose('Field', 'loyalty_tier');
    choose('For this role it is', 'read_only');
    await press('Add');
    expect(screen.getByText('Loyalty tier on customers')).toBeTruthy();
    await press('Save the role');
    const rules = saved()['field_rules'] as { resource: string; field: string; access: string }[];
    expect(rules).toContainEqual({ resource: 'product', field: 'cost_price', access: 'hidden' });
    expect(rules).toContainEqual({
      resource: 'productvariant',
      field: 'cost_price',
      access: 'hidden',
    });
    expect(rules).toContainEqual({
      resource: 'customer',
      field: 'loyalty_tier',
      access: 'read_only',
    });
  });

  it('rules an action out everywhere, once', async () => {
    await open();
    await press('Edit the role');
    tab(/^Never allow/);
    await press('Add');
    await press('Add');
    expect(screen.getAllByText('Delete anything')).toHaveLength(1);
    await press('Save the role');
    expect(saved()['restrictions']).toEqual([{ resource: '*', action: 'delete' }]);
  });

  it('keeps the draft when somebody saved the role first, and shows theirs on Cancel', async () => {
    let current = { ...stored, updated_at: '2026-12-26T10:00:00.123456Z' };
    mocks.call.mockImplementation(async (name: string) => {
      if (name !== 'updateCustomRolePermissions') return current;
      current = {
        ...current,
        updated_at: '2026-12-26T10:05:00Z',
        restrictions: [{ resource: 'sale', action: 'void' }] as never[],
      };
      throw new ErpApiError('this role was changed by someone else', 412, 'precondition_failed');
    });
    await open();
    await press('Edit the role');
    tab(/^Never allow/);
    await press('Add');
    await press('Save the role');
    expect(saved()['updated_at']).toBe('2026-12-26T10:00:00.123456Z');
    expect(screen.getByRole('alert').textContent).toContain('changed by someone else');
    expect(screen.getByText('Delete anything')).toBeTruthy();
    await press('Cancel');
    expect(await screen.findByText(/^Void sale/)).toBeTruthy();
  });

  it('shows a refused setting on its own tab and keeps the draft', async () => {
    mocks.call.mockImplementation(async (name: string) => {
      if (name !== 'updateCustomRolePermissions') return stored;
      throw new ErpApiError(
        'Choose the branches of the people who hold this role first (2 without one).',
        409,
        'conflict',
        { field: 'data_scope', count: 2 },
      );
    });
    await open();
    await press('Edit the role');
    tab(/^Records/);
    fireEvent.click(screen.getByRole('radio', { name: /Only chosen branches/ }));
    tab(/^Never allow/);
    await press('Save the role');
    expect(screen.getByRole('alert').textContent).toContain('2 without one');
    expect(screen.getByRole('radio', { name: /Only chosen branches/ })).toHaveProperty(
      'checked',
      true,
    );
  });
});

it('says in words what a role reaches, hides and never allows', async () => {
  mocks.call.mockImplementation(async () => ({
    ...stored,
    permissions: [
      { resource: 'customer', action: 'delete', granted: true },
      { resource: 'product', action: 'edit', granted: false },
    ],
    data_scope: { type: 'locations' },
    field_rules: [{ resource: 'customer', field: 'loyalty_tier', access: 'hidden' }],
    restrictions: [{ resource: 'sale', action: 'void' }],
  }));
  await open();
  expect(screen.getByText('Only the branches chosen for each person who holds it.')).toBeTruthy();
  expect(screen.getByText('Hides loyalty tier on customers.')).toBeTruthy();
  expect(screen.getByText('Void sales')).toBeTruthy();
  const out = screen.getByRole('list', { name: 'What it leaves out' });
  expect(within(out).getByText('Products')).toBeTruthy();
});
