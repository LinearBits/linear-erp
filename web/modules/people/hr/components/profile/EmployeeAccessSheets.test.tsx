// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { posPinProblem } from '@erp/kit/posPin';
import { EmployeeAccessActions } from './EmployeeAccessSheets';

const { callErpFunction } = vi.hoisted(() => ({
  callErpFunction: vi.fn<(name: string, body: Record<string, unknown>) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    value,
    onChange,
    label,
  }: {
    value: string;
    onChange: (id: string) => void;
    label: string;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
});

describe('posPinProblem', () => {
  it('takes 4 to 8 digits entered twice', () => {
    expect(posPinProblem('4821', '4821')).toBe('');
    expect(posPinProblem('12', '12')).toMatch(/4 to 8/);
    expect(posPinProblem('12ab', '12ab')).toMatch(/4 to 8/);
    expect(posPinProblem('123456789', '123456789')).toMatch(/4 to 8/);
    expect(posPinProblem('4821', '4822')).toMatch(/differ/);
  });
});

describe('EmployeeAccessActions', () => {
  const record = { id: 'emp-1', user_id: '' };

  it('asks before a half-typed PIN is lost', () => {
    render(
      <EmployeeAccessActions
        record={record}
        name="Ana"
        canSetPin
        canManageTill={false}
        canLinkLogin={false}
        onChanged={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /set pos pin/i }));
    fireEvent.change(screen.getByLabelText(/^new pin/i), { target: { value: '48' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(screen.getByLabelText(/^new pin/i)).toHaveProperty('value', '48');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByLabelText(/^new pin/i)).toBeNull();
  });

  it('sets the employee their POS PIN', async () => {
    callErpFunction.mockResolvedValue({ status: 'ok' });
    render(
      <EmployeeAccessActions
        record={record}
        name="Ana"
        canSetPin
        canManageTill={false}
        canLinkLogin={false}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.queryByRole('button', { name: /link login/i })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /set pos pin/i }));
    fireEvent.change(screen.getByLabelText(/^new pin/i), { target: { value: '4821' } });
    fireEvent.change(screen.getByLabelText(/repeat the pin/i), { target: { value: '4821' } });
    fireEvent.click(screen.getByRole('button', { name: /^set pin$/i }));
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('changeEmployeePIN', {
        employee_id: 'emp-1',
        new_pin: '4821',
      }),
    );
  });

  it('sends whoever runs the till to the till’s own staff page', () => {
    render(
      <MemoryRouter>
        <EmployeeAccessActions
          record={record}
          name="Ana"
          canSetPin
          canManageTill
          canLinkLogin={false}
          onChanged={vi.fn()}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'Till access' }).getAttribute('href')).toBe(
      '/erp/pos/staff?person=emp-1',
    );
    expect(screen.queryByRole('button', { name: /set pos pin/i })).toBeNull();
  });

  it('links a login to the employee', async () => {
    callErpFunction.mockResolvedValue({ user: {} });
    const onChanged = vi.fn();
    render(
      <EmployeeAccessActions
        record={record}
        name="Ana"
        canSetPin={false}
        canManageTill={false}
        canLinkLogin
        onChanged={onChanged}
      />,
    );
    expect(screen.queryByRole('button', { name: /set pos pin/i })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /link login/i }));
    fireEvent.change(screen.getByLabelText('Login'), { target: { value: 'user-9' } });
    fireEvent.click(screen.getAllByRole('button', { name: /^link login$/i }).at(-1)!);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('updateUser', {
        user_id: 'user-9',
        employee_id: 'emp-1',
      }),
    );
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
  });

  it('shows nothing without either right', () => {
    const { container } = render(
      <EmployeeAccessActions
        record={record}
        name="Ana"
        canSetPin={false}
        canManageTill={false}
        canLinkLogin={false}
        onChanged={vi.fn()}
      />,
    );
    expect(container.textContent).toBe('');
  });

  it('prevents duplicate PIN submissions and disables inputs while busy', async () => {
    let finish!: () => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({ status: 'ok' });
        }),
    );
    render(
      <EmployeeAccessActions
        record={record}
        name="Ana"
        canSetPin
        canManageTill={false}
        canLinkLogin={false}
        onChanged={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /set pos pin/i }));
    const pinInput = screen.getByLabelText(/^new pin/i) as HTMLInputElement;
    const repeatInput = screen.getByLabelText(/repeat the pin/i) as HTMLInputElement;
    fireEvent.change(pinInput, { target: { value: '4821' } });
    fireEvent.change(repeatInput, { target: { value: '4821' } });
    const form = pinInput.closest('form')!;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(pinInput.disabled).toBe(true);
    expect(repeatInput.disabled).toBe(true);
    finish();
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});
