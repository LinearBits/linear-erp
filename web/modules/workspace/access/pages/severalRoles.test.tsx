/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  toast: vi.fn(),
  createInvitation: vi.fn(),
  updateEntity: vi.fn(),
  resources: {} as Record<string, unknown>,
  roles: undefined as unknown,
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));
vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  createInvitation: mocks.createInvitation,
}));
vi.mock('../lib/assignmentActions', () => ({
  refreshAssignments: vi.fn(),
  updateAssignments: mocks.updateEntity,
}));
vi.mock('@erp-platform/api/useErpResource', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/useErpResource')>()),
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key === null ? undefined : mocks.resources[key],
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp/components/PlaceList', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/PlaceList')>()),
  useCompanyLocations: () => ({
    locations: [
      { id: 'w-1', name: 'Downtown' },
      { id: 'w-2', name: 'Harbour' },
    ],
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpRole: () => 'tenant_admin',
  useErpBootstrap: () => ({
    data: {
      enabledModules: new Set<string>(),
      companies: [],
      permissions: null,
      authMode: 'standalone',
      roles: mocks.roles,
    },
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
  }),
}));

import type { AssignmentRow } from '../lib/assignments';
import { AssignmentEditor } from './AssignmentEditor';
import { AssignRoleSheet } from './AssignRoleSheet';
import { InviteSheet } from './InviteSheet';
import { CompanyAccessList, PersonRolesSection } from './PersonPanels';

const row = (patch: Partial<AssignmentRow>): AssignmentRow => ({
  key: 'a-1',
  ids: ['a-1'],
  userId: 'u-1',
  name: 'Ana Lima',
  email: 'ana@acme.io',
  roleType: 'cashier',
  roleId: '',
  roleName: '',
  companyId: 'c-1',
  companyName: 'Acme',
  status: 'active',
  isActive: true,
  effective: true,
  validFrom: '2026-01-05',
  expiresAt: '',
  note: '',
  warehouseIds: [],
  ...patch,
});

const press = async (name: string | RegExp) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }));
  });
};
const tick = (name: string | RegExp) => fireEvent.click(screen.getByRole('checkbox', { name }));

beforeEach(() => {
  mocks.call.mockReset().mockResolvedValue({ user: { id: 'u-9' }, setup_email_sent: true });
  mocks.toast.mockReset();
  mocks.createInvitation.mockReset().mockResolvedValue({ email: 'grace@shop.example' });
  mocks.updateEntity.mockReset().mockResolvedValue(undefined);
  mocks.roles = [{ role: 'tenant_admin', name: '', warehouseIds: [] }];
  mocks.resources = {
    'access:assignments:custom-roles': [
      {
        key: 'id:r-7',
        label: 'Night shift',
        hint: 'A custom role, on Cashier.',
        roleType: 'cashier',
        roleId: 'r-7',
        needsBranches: true,
      },
    ],
  };
});
afterEach(cleanup);

describe('inviting somebody with several jobs', () => {
  const show = () =>
    render(
      <MemoryRouter>
        <InviteSheet
          state={{ kind: 'form' }}
          callerRole="tenant_admin"
          companyId="c-1"
          canInvite
          onClose={vi.fn()}
          onInvited={vi.fn()}
        />
      </MemoryRouter>,
    );

  it('sends every ticked role, with the branches they cover', async () => {
    show();
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'grace@shop.example' } });
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    tick(/^Cashier/);
    tick(/^Accountant/);
    tick(/^Night shift/);
    tick('Harbour');
    await press('Add person');
    const [, body] = mocks.call.mock.calls.find(([fn]) => fn === 'createUserWithDetails') ?? [];
    expect(body.roles).toEqual([
      { role_type: 'cashier', warehouse_ids: ['w-2'] },
      { role_type: 'accountant', warehouse_ids: ['w-2'] },
      { role_type: 'cashier', role_id: 'r-7', warehouse_ids: ['w-2'] },
    ]);
    expect(body).not.toHaveProperty('role');
  });

  it('starts with no role ticked and asks for one before sending anything', async () => {
    show();
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'grace@shop.example' } });
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    const ticked = screen.getAllByRole<HTMLInputElement>('checkbox').filter((box) => box.checked);
    expect(ticked).toEqual([]);
    await press('Add person');
    expect(screen.getByRole('alert').textContent).toBe('Tick at least one role.');
    expect(mocks.call).not.toHaveBeenCalled();
  });
});

describe('giving a person another role', () => {
  const show = () =>
    render(
      <MemoryRouter>
        <AssignRoleSheet
          open
          onClose={vi.fn()}
          companyId="c-1"
          forPerson={{ id: 'u-1', email: 'ana@acme.io', full_name: 'Ana Lima' }}
        />
      </MemoryRouter>,
    );

  it('adds it beside the ones they have, for the branches ticked', async () => {
    show();
    const sheet = screen.getByRole('dialog', { name: 'Add a role' });
    expect(within(sheet).getByText(/beside the roles they already have/)).toBeTruthy();
    fireEvent.change(within(sheet).getByRole('combobox'), { target: { value: 'type:accountant' } });
    tick('Downtown');
    await press('Give the role');
    expect(mocks.call).toHaveBeenCalledWith('assignUserRole', {
      user_id: 'u-1',
      role_type: 'accountant',
      company_id: 'c-1',
      warehouse_ids: ['w-1'],
    });
  });

  it('starts within the branches of a caller who has only some', async () => {
    mocks.roles = [{ role: 'manager', name: '', warehouseIds: ['w-2'] }];
    show();
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Harbour' }).checked).toBe(true);
    expect(screen.getByText(/You can only give your own/)).toBeTruthy();
  });
});

describe('changing one of several roles', () => {
  it('changes the branches of that role and nothing else', async () => {
    render(
      <MemoryRouter>
        <AssignmentEditor row={row({ warehouseIds: ['w-1'] })} onClose={vi.fn()} />
      </MemoryRouter>,
    );
    tick('Harbour');
    await press(/^Save/);
    await press('Apply access changes');
    expect(mocks.updateEntity).toHaveBeenCalledWith(['a-1'], { warehouse_ids: ['w-1', 'w-2'] });
  });

  it('swaps a custom role for a built-in one without keeping the custom id', async () => {
    render(
      <MemoryRouter>
        <AssignmentEditor row={row({ roleId: 'r-7', roleName: 'Night shift' })} onClose={vi.fn()} />
      </MemoryRouter>,
    );
    const role = screen.getByRole<HTMLSelectElement>('combobox', { name: /Role/ });
    expect(role.value).toBe('id:r-7');
    fireEvent.change(role, { target: { value: 'type:accountant' } });
    await press(/^Save/);
    await press('Apply access changes');
    expect(mocks.updateEntity).toHaveBeenCalledWith(['a-1'], {
      role_id: '',
      role_type: 'accountant',
    });
  });

  it('takes one role away and says the others stay', async () => {
    const onClose = vi.fn();
    render(
      <MemoryRouter>
        <AssignmentEditor row={row({})} onClose={onClose} />
      </MemoryRouter>,
    );
    await press(/^Remove/);
    const ask = screen.getByRole('alertdialog', { name: 'Remove this role?' });
    expect(ask.textContent).toMatch(/keeps their other roles/);
    await act(async () => {
      fireEvent.click(within(ask).getByRole('button', { name: 'Remove' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('revokeUserRoles', { assignment_ids: ['a-1'] });
    expect(onClose).toHaveBeenCalled();
  });
});

describe('a person with several roles', () => {
  const loaded = (rows: readonly AssignmentRow[]) => ({
    rows,
    loaded: true,
    loading: false,
    error: null,
    reload: vi.fn(),
  });

  it('lists each one and opens the one pressed', () => {
    const onOpen = vi.fn();
    const onAdd = vi.fn();
    const accountant = row({ key: 'a-2', ids: ['a-2'], roleType: 'accountant' });
    render(
      <MemoryRouter>
        <PersonRolesSection data={loaded([row({}), accountant])} onOpen={onOpen} onAdd={onAdd} />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Accountant'));
    expect(onOpen).toHaveBeenCalledWith(accountant);
    fireEvent.click(screen.getByRole('button', { name: 'Add a role' }));
    expect(onAdd).toHaveBeenCalled();
  });

  it('keeps them on screen when a refresh fails, and offers a retry', () => {
    const data = { ...loaded([row({ roleType: 'accountant' })]), error: 'Offline' };
    render(
      <MemoryRouter>
        <PersonRolesSection data={data} onOpen={vi.fn()} />
      </MemoryRouter>,
    );
    expect(screen.getByText('Accountant')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(data.reload).toHaveBeenCalled();
  });

  it('names all of them under the company, and none that is off or elsewhere', () => {
    render(
      <MemoryRouter>
        <CompanyAccessList
          rows={[{ company_id: 'c-1', company_name: 'Acme', role: 'accountant' }] as never}
          roles={[
            row({}),
            row({ key: 'a-2', roleType: 'accountant' }),
            row({ key: 'a-3', roleType: 'manager', effective: false }),
            row({ key: 'a-4', roleType: 'hr_manager', companyId: 'c-2' }),
          ]}
          loading={false}
          error={null}
          errorStatus={null}
          onRetry={vi.fn()}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText('Cashier')).toBeTruthy();
    expect(screen.getByText('Accountant')).toBeTruthy();
    expect(screen.queryByText('Manager')).toBeNull();
    expect(screen.queryByText(/HR/)).toBeNull();
  });
});

describe('a role that works only in chosen branches', () => {
  it('is not given, changed to or sent in an invitation without one', async () => {
    const { unmount } = render(
      <MemoryRouter>
        <AssignRoleSheet
          open
          onClose={vi.fn()}
          companyId="c-1"
          forPerson={{ id: 'u-1', email: 'ana@acme.io' }}
        />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'id:r-7' } });
    expect(screen.getByText('This role works only in the branches you tick.')).toBeTruthy();
    await press('Give the role');
    expect(screen.getByRole('alert').textContent).toMatch(/Night shift works only in the branches/);
    expect(mocks.call).not.toHaveBeenCalled();
    tick('Harbour');
    await press('Give the role');
    expect(mocks.call).toHaveBeenCalledWith(
      'assignUserRole',
      expect.objectContaining({ role_id: 'r-7', warehouse_ids: ['w-2'] }),
    );
    unmount();

    const edit = render(
      <MemoryRouter>
        <AssignmentEditor row={row({})} onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('combobox', { name: /Role/ }), {
      target: { value: 'id:r-7' },
    });
    await press(/^Save/);
    expect(screen.getByRole('alert').textContent).toMatch(/Tick at least one/);
    expect(screen.queryByRole('button', { name: 'Apply access changes' })).toBeNull();
    edit.unmount();

    mocks.call.mockClear();
    render(
      <MemoryRouter>
        <InviteSheet
          state={{ kind: 'form' }}
          callerRole="tenant_admin"
          companyId="c-1"
          canInvite
          onClose={vi.fn()}
          onInvited={vi.fn()}
        />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'grace@shop.example' } });
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    tick(/^Night shift/);
    await press('Add person');
    expect(screen.getByRole('alert').textContent).toMatch(/Tick at least one/);
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('closes the review modal when saving an assignment fails so the form error is visible', async () => {
    mocks.updateEntity.mockRejectedValueOnce(new Error('Role conflict'));
    render(
      <MemoryRouter>
        <AssignmentEditor row={row({ warehouseIds: ['w-1'] })} onClose={vi.fn()} />
      </MemoryRouter>,
    );
    tick('Harbour');
    await press(/^Save/);
    expect(screen.getByRole('button', { name: 'Apply access changes' })).toBeTruthy();
    await press('Apply access changes');
    expect(screen.queryByRole('button', { name: 'Apply access changes' })).toBeNull();
    expect(screen.getByText('Role conflict')).toBeTruthy();
  });

  it('clears the active preset highlight when the role checklist changes and guards duplicate submits', async () => {
    let resolveInvite!: (value: unknown) => void;
    mocks.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveInvite = resolve;
        }),
    );
    render(
      <MemoryRouter>
        <InviteSheet
          state={{ kind: 'form' }}
          callerRole="tenant_admin"
          companyId="c-1"
          canInvite
          onClose={vi.fn()}
          onInvited={vi.fn()}
        />
      </MemoryRouter>,
    );
    const cashierTemplate = screen.getAllByRole('button', { name: /Cashier/i })[0]!;
    fireEvent.click(cashierTemplate);
    expect(cashierTemplate.getAttribute('aria-pressed')).toBe('true');

    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'grace@shop.example' } });
    fireEvent.click(screen.getByRole('tab', { name: /Roles & Sign-in/i }));
    tick(/^Accountant/);
    expect(cashierTemplate.getAttribute('aria-pressed')).not.toBe('true');

    const submitBtn = screen.getByRole<HTMLButtonElement>('button', { name: /Add person/i });
    await press('Add person');
    expect(submitBtn.disabled).toBe(true);
    expect(
      (screen.getByLabelText(/Initial password/).closest('fieldset') as HTMLFieldSetElement)
        .disabled,
    ).toBe(true);
    await act(async () => {
      fireEvent.submit(screen.getByLabelText(/Initial password/).closest('form')!);
    });
    expect(mocks.call).toHaveBeenCalledTimes(1);

    await act(async () => {
      resolveInvite({ user: { id: 'u-9' }, setup_email_sent: true });
    });
  });
});
