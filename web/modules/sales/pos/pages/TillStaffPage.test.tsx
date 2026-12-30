// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import TillStaffPage from './TillStaffPage';

const SARA = {
  id: 'emp-sara',
  user_id: 'u-sara',
  full_name: 'Sara Mansour',
  employee_number: 'E-7',
  pos_role: 'cashier',
  till_only: true,
  has_pin: false,
  badge_id: 'BADGE-104',
  allowed_register_ids: ['reg-1'],
  allowed_warehouse_ids: [],
};
const KARIM = {
  id: 'emp-karim',
  user_id: 'u-karim',
  full_name: 'Karim Adel',
  pos_role: 'cashier',
  has_pin: true,
  pin_locked_until: '2999-01-01T10:00:00Z',
};
const MONA = {
  id: 'emp-mona',
  user_id: 'u-mona',
  full_name: 'Mona',
  pos_role: 'manager',
  has_pin: true,
  is_you: true,
};
const OMAR = {
  id: 'emp-omar',
  user_id: 'u-omar',
  full_name: 'Omar',
  pos_role: 'tenant_admin',
  has_pin: true,
};

const state = vi.hoisted(() => ({
  staff: [] as unknown[],
  reload: vi.fn(),
  call: vi.fn((): Promise<unknown> => Promise.resolve(null)),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data:
      key === 'pos:users'
        ? state.staff
        : key?.startsWith('entity:Register')
          ? {
              items: [
                { id: 'reg-1', name: 'Front till' },
                { id: 'reg-2', name: 'Back till' },
              ],
            }
          : { items: [{ id: 'wh-1', name: 'Shop' }] },
    error: null,
    loading: false,
    reload: state.reload,
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: state.call, listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpRole: () => 'manager',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    title: string;
    children: ReactNode;
    actions?: ReactNode;
  }) => (
    <main>
      <h1>{title}</h1>
      {actions}
      {children}
    </main>
  ),
}));

const show = (path = '/') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <TillStaffPage />
    </MemoryRouter>,
  );
const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  state.staff = [SARA, KARIM, MONA, OMAR];
  state.call.mockReset().mockResolvedValue(null);
  state.reload.mockReset();
});
afterEach(cleanup);

describe('Till staff', () => {
  it('filters explicit register assignments and till-only accounts, then resets both', () => {
    show('/?filter=till_only');
    const table = screen.getByRole('table', { name: 'Till staff' });
    expect(within(table).getByText('Sara Mansour')).toBeTruthy();
    expect(within(table).queryByText('Karim Adel')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Assigned place' }), {
      target: { value: 'reg-2' },
    });
    expect(screen.getByText('No one matches this filter')).toBeTruthy();
    press('Clear filters');
    expect(within(table).getByText('Karim Adel')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Assigned place' }), {
      target: { value: 'reg-1' },
    });
    expect(within(table).queryByText('Karim Adel')).toBeNull();
  });

  it('sorts staff using the name header and lists only staff with a PIN', () => {
    show('/?filter=pin_set');
    const table = screen.getByRole('table', { name: 'Till staff' });
    expect(within(table).queryByText('Sara Mansour')).toBeNull();
    fireEvent.click(within(table).getByRole('button', { name: /Name/ }));
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Karim Adel');
  });

  it('updates expired lockouts while the staff page stays open', () => {
    vi.useFakeTimers();
    try {
      state.staff = [{ ...KARIM, pin_locked_until: new Date(Date.now() + 1000).toISOString() }];
      show('/?filter=locked');
      expect(screen.getByText(/Locked until/)).toBeTruthy();
      act(() => vi.advanceTimersByTime(1001));
      expect(screen.getByText('No one matches this filter')).toBeTruthy();
      press('Clear filters');
      expect(screen.getByText('Set')).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it('lists who can open the till, their PIN and where they work', () => {
    show();
    const table = screen.getByRole('table', { name: 'Till staff' });
    const row = (name: RegExp) => within(table).getByRole('row', { name }).textContent;
    expect(row(/Sara Mansour/)).toMatch(/Cashier.*till only.*Not set.*BADGE-104.*Front till/);
    expect(row(/Karim Adel/)).toMatch(/Locked until.*Everywhere/);
    expect(row(/Mona/)).toMatch(/\(you\).*Manager.*Set/);
    expect(screen.getByText(/1 without a PIN/)).toBeTruthy();
  });

  it('sets a first PIN only once it is typed twice the same', async () => {
    show('/?person=emp-sara');
    type(/^PIN/, '12a');
    expect(screen.getByLabelText<HTMLInputElement>(/^PIN/).value).toBe('12');
    type(/^PIN/, '4821');
    type(/Repeat the PIN/, '4822');
    expect(screen.getByText('The two PINs differ.')).toBeTruthy();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Set PIN' }).disabled).toBe(true);
    type(/Repeat the PIN/, '4821');
    press('Set PIN');
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('changeEmployeePIN', {
        employee_id: 'emp-sara',
        new_pin: '4821',
      }),
    );
    await waitFor(() => expect(state.reload).toHaveBeenCalled());
  });

  it('offers a manager the roles below their own for a till-only account', async () => {
    show('/?person=emp-sara');
    const role = screen.getByLabelText<HTMLSelectElement>(/Role at the till/);
    expect([...role.options].map((o) => o.value)).toEqual(['cashier', 'supervisor']);
    fireEvent.change(role, { target: { value: 'supervisor' } });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Back till' }));
    press('Save');
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('updatePosStaff', {
        employee_id: 'emp-sara',
        pos_role: 'supervisor',
        allowed_register_ids: ['reg-1', 'reg-2'],
        allowed_warehouse_ids: [],
      }),
    );
  });

  it('names every role an ERP account holds, not only the one the till uses', () => {
    state.staff = [
      {
        ...KARIM,
        roles: [
          { role_type: 'supervisor', role_id: '', warehouse_ids: [] },
          { role_type: 'accountant', role_id: '', warehouse_ids: ['wh-1'] },
          { role_type: 'cashier', role_id: 'r-1', role_name: 'Night till' },
        ],
      },
    ];
    show('/?person=emp-karim');
    const names = 'Supervisor, Accountant, 1 branch, Night till';
    expect(screen.getByRole('row', { name: /Karim Adel/ }).textContent).toContain(names);
    expect(screen.getByRole('dialog').textContent).toContain(names);
  });

  it('sends an ERP account to People for its roles, and says a new PIN ends a lockout', () => {
    show('/?person=emp-karim');
    expect(screen.queryByLabelText(/Role at the till/)).toBeNull();
    expect(screen.getByRole('link', { name: 'Add or change roles' }).getAttribute('href')).toBe(
      '/erp/access/person/u-karim',
    );
    expect(screen.getByText(/A new one lets them in at once/)).toBeTruthy();
  });

  it.each([
    ['emp-mona', /This is you/],
    ['emp-omar', /higher role/],
  ])('leaves %s alone', (id, why) => {
    show(`/?person=${id}`);
    expect(screen.getByRole('dialog').textContent).toMatch(why);
    expect(screen.queryByRole('button', { name: /Save|Set a new PIN|Remove/ })).toBeNull();
  });

  it('asks before taking the till away, and keeps the sheet open when refused', async () => {
    state.call.mockRejectedValueOnce(new Error('Close their till first'));
    show('/?person=emp-karim');
    press('Remove from the till');
    expect(state.call).not.toHaveBeenCalled();
    const confirm = screen.getByRole('alertdialog');
    expect(confirm.textContent).toMatch(/stay on the staff list/);
    fireEvent.click(within(confirm).getByRole('button', { name: 'Remove from the till' }));
    expect(await screen.findByText('Close their till first')).toBeTruthy();
    expect(state.call).toHaveBeenCalledWith('removePosStaff', { employee_id: 'emp-karim' });
    expect(state.reload).not.toHaveBeenCalled();
  });

  it('adds somebody new, or gives an employee already on the list the till', async () => {
    show();
    press(/Add till staff/);
    type(/Full name/, 'Nour');
    type(/^PIN/, '7788');
    type(/Repeat the PIN/, '7788');
    press('Add to the till');
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('createPosStaff', {
        full_name: 'Nour',
        pin: '7788',
        pos_role: 'cashier',
      }),
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    press(/Add till staff/);
    press('On the staff list');
    type(/^Employee/, 'emp-9');
    type(/^PIN/, '7799');
    type(/Repeat the PIN/, '7799');
    press('Add to the till');
    await waitFor(() =>
      expect(state.call).toHaveBeenLastCalledWith('createPosStaff', {
        employee_id: 'emp-9',
        pin: '7799',
        pos_role: 'cashier',
      }),
    );
  });

  it('starts adding the employee it was opened for, when they have no till access yet', async () => {
    show('/?person=emp-9');
    expect(screen.getByRole('dialog', { name: 'Add till staff' })).toBeTruthy();
    expect(screen.getByLabelText<HTMLInputElement>(/^Employee/).value).toBe('emp-9');
    type(/^PIN/, '7799');
    type(/Repeat the PIN/, '7799');
    press('Add to the till');
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('createPosStaff', {
        employee_id: 'emp-9',
        pin: '7799',
        pos_role: 'cashier',
      }),
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});
