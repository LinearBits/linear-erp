// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import OwnFieldsPage from './OwnFieldsPage';

const field = (over: Record<string, unknown>) => ({
  id: 'f1',
  company_id: 'c1',
  entity: 'Customer',
  key: 'area',
  label: 'Delivery area',
  type: 'text',
  options: [],
  help: '',
  required: false,
  in_list: false,
  position: 1,
  retired: false,
  ...over,
});

const state = vi.hoisted(() => ({ role: 'manager', companies: 1, fields: [] as unknown[] }));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({ data: { companies: Array(state.companies).fill({ id: 'c' }) } }),
  useErpCompany: () => ({ id: 'c1', name: 'Acme' }),
  useErpRole: () => state.role,
}));
vi.mock('@erp/components/ErpRegistry', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/ErpRegistry')>()),
  useRegisteredModules: () => [
    { entities: [{ entity: 'Customer' }, { entity: 'Product' }, { entity: 'Task' }] },
  ],
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));

beforeEach(() => {
  state.role = 'manager';
  state.companies = 1;
  state.fields = [
    field({ required: true, in_list: true }),
    field({ id: 'f2', key: 'route', label: 'Route', type: 'choice', options: ['East', 'West'] }),
    field({ id: 'f3', key: 'all', label: 'Tier', company_id: '' }),
    field({ id: 'f4', key: 'old', label: 'Old code', retired: true }),
  ];
  vi.mocked(callErpFunction).mockImplementation(async (name: string) =>
    name === 'listCustomFields' ? { fields: state.fields } : {},
  );
});
afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

const open = async () => {
  render(
    <MemoryRouter>
      <OwnFieldsPage />
    </MemoryRouter>,
  );
  return within(await screen.findByRole('list', { name: 'Customers' }));
};
const saved = (name: string) =>
  vi.mocked(callErpFunction).mock.calls.filter(([called]) => called === name);

describe('OwnFieldsPage', () => {
  it('finds active choices and retired keys, and prevents moving hidden fields', async () => {
    const list = await open();
    const search = screen.getByRole('searchbox', { name: 'Search fields' });
    fireEvent.change(search, { target: { value: 'West' } });
    expect(list.getAllByRole('listitem')).toHaveLength(1);
    expect(list.getByRole<HTMLButtonElement>('button', { name: 'Move Route up' }).disabled).toBe(
      true,
    );
    fireEvent.change(search, { target: { value: 'custom_fields.old' } });
    expect(screen.getByText('Old code')).toBeTruthy();
    expect(screen.queryByText('Route')).toBeNull();
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(screen.getByText('No matching fields')).toBeTruthy();
  });

  it('duplicates a choice field as a new field with an empty name', async () => {
    const list = await open();
    fireEvent.click(list.getByRole('button', { name: 'Duplicate Route' }));
    const dialog = within(screen.getByRole('dialog'));
    const name = dialog.getByRole<HTMLInputElement>('textbox', { name: /Name/ });
    expect(name.value).toBe('');
    fireEvent.change(name, { target: { value: 'Backup route' } });
    fireEvent.click(dialog.getByRole('button', { name: 'Add field' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(saved('saveCustomField')).toEqual([
      [
        'saveCustomField',
        {
          entity: 'Customer',
          type: 'choice',
          all_companies: false,
          label: 'Backup route',
          options: ['East', 'West'],
          help: '',
          required: false,
          in_list: false,
        },
      ],
    ]);
  });

  it('does not move a company field past a workspace field without owner access', async () => {
    const list = await open();
    expect(list.getByRole<HTMLButtonElement>('button', { name: 'Move Route down' }).disabled).toBe(
      true,
    );
  });

  it('flags duplicate choices and blank names before sending a change', async () => {
    const list = await open();
    fireEvent.click(list.getByRole('button', { name: 'Change Route' }));
    const dialog = within(screen.getByRole('dialog'));
    fireEvent.change(dialog.getByRole('textbox', { name: /Name/ }), { target: { value: '   ' } });
    fireEvent.change(dialog.getByRole('textbox', { name: /Choices/ }), {
      target: { value: 'East\n east ' },
    });
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }));
    expect(saved('saveCustomField')).toHaveLength(0);
    expect(dialog.getByText('Enter a field name.')).toBeTruthy();
    expect(dialog.getByText(/listed twice/)).toBeTruthy();
  });

  it('lists the fields of a record with what each holds, and the ones no longer in use apart', async () => {
    const list = await open();
    expect(list.getAllByRole('listitem')).toHaveLength(3);
    expect(list.getByText('One from a list: East, West')).toBeTruthy();
    expect(list.getByText('Has to be filled in')).toBeTruthy();
    expect(within(screen.getByRole('list', { name: 'No longer in use' })).getByText('Old code'));
    const records = screen.getByRole('combobox', { name: 'Fields on' });
    expect(
      within(records)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Customers (3)', 'Products']);
    fireEvent.change(records, { target: { value: 'Product' } });
    expect(await screen.findByText('No fields of your own yet')).toBeTruthy();
  });

  it('adds a list field to the chosen record', async () => {
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Add a field' }));
    const dialog = within(screen.getByRole('dialog'));
    fireEvent.change(dialog.getByRole('textbox', { name: /Name/ }), {
      target: { value: ' Size ' },
    });
    fireEvent.click(
      within(dialog.getByRole('radiogroup', { name: /Holds/ })).getByRole('radio', {
        name: 'One from a list',
      }),
    );
    fireEvent.change(dialog.getByRole('textbox', { name: /Choices/ }), {
      target: { value: 'Small\n\n Large ' },
    });
    fireEvent.click(dialog.getByRole('button', { name: /Next: Display & Rules/ }));
    fireEvent.click(dialog.getByRole('checkbox', { name: /column/ }));
    expect(dialog.queryByRole('checkbox', { name: /every company/ })).toBeNull();
    fireEvent.click(dialog.getByRole('button', { name: 'Add field' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(saved('saveCustomField')).toEqual([
      [
        'saveCustomField',
        {
          entity: 'Customer',
          type: 'choice',
          all_companies: false,
          label: 'Size',
          options: ['Small', 'Large'],
          help: '',
          required: false,
          in_list: true,
        },
      ],
    ]);
  });

  it('changes a field without offering another kind, and keeps the form on a refusal', async () => {
    const list = await open();
    fireEvent.click(list.getByRole('button', { name: 'Change Route' }));
    const dialog = within(screen.getByRole('dialog'));
    expect(dialog.queryByRole('combobox')).toBeNull();
    vi.mocked(callErpFunction).mockRejectedValueOnce(
      new Error('there is already a field called X'),
    );
    fireEvent.change(dialog.getByRole('textbox', { name: /Name/ }), { target: { value: 'X' } });
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }));
    expect((await dialog.findByRole('alert')).textContent).toContain('already a field called X');
    expect(saved('saveCustomField')[0]?.[1]).toMatchObject({
      id: 'f2',
      label: 'X',
      options: ['East', 'West'],
    });
  });

  it('puts fields in order, retires one after asking and brings one back', async () => {
    const list = await open();
    expect(
      list.getByRole<HTMLButtonElement>('button', { name: 'Move Delivery area up' }).disabled,
    ).toBe(true);
    fireEvent.click(list.getByRole('button', { name: 'Move Route up' }));
    await waitFor(() =>
      expect(saved('orderCustomFields')[0]?.[1]).toEqual({
        entity: 'Customer',
        ids: ['f2', 'f1', 'f3'],
      }),
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Stop using Delivery area' }));
    expect(saved('retireCustomField')).toHaveLength(0);
    fireEvent.click(await screen.findByRole('button', { name: 'Stop using it' }));
    await waitFor(() =>
      expect(saved('retireCustomField')[0]?.[1]).toEqual({ id: 'f1', retired: true }),
    );
    await waitFor(() => expect(screen.queryByText(/leaves the forms/)).toBeNull());
    fireEvent.click(screen.getByRole('button', { name: 'Bring back Old code' }));
    await waitFor(() =>
      expect(saved('retireCustomField')[1]?.[1]).toEqual({ id: 'f4', retired: false }),
    );
  });

  it('leaves a field of every company to the workspace owner, who may add one', async () => {
    const list = await open();
    expect(list.queryByRole('button', { name: 'Change Tier' })).toBeNull();
    expect(list.getByText('Only a workspace owner can change it.')).toBeTruthy();
    cleanup();
    state.role = 'owner';
    state.companies = 2;
    const owned = await open();
    expect(owned.getByRole('button', { name: 'Change Tier' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add a field' }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Display & Rules/ }));
    expect(screen.getByRole('checkbox', { name: /every company/ })).toBeTruthy();
  });

  it('says when the fields cannot be read and tries again', async () => {
    vi.mocked(callErpFunction).mockRejectedValueOnce(new Error('timed out'));
    render(
      <MemoryRouter>
        <OwnFieldsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Could not load the fields')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Try again|Retry/ }));
    expect(await screen.findByRole('list', { name: 'Customers' })).toBeTruthy();
  });
});
