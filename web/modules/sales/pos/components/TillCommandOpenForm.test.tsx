/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TillCommandOpenForm } from './TillCommandOpenForm';

const h = vi.hoisted(() => ({
  canAdmin: false,
  staff: [] as Record<string, unknown>[],
  openTill: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (perm?: string) => (perm === 'pos:admin' ? h.canAdmin : true),
  useErpCurrency: () => 'EGP',
  useErpRole: () => (h.canAdmin ? 'tenant_admin' : 'cashier'),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: key === 'pos:users' ? h.staff : null,
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('../lib/usePos', () => ({
  invalidateTills: vi.fn(),
  useAttemptKey: () => ({ keyFor: () => 'open-cmd-key-1', done: vi.fn() }),
}));
vi.mock('../lib/posApi', () => ({ openTill: h.openTill }));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const registers = [{ id: 'reg-noor', name: 'Noor Shop Register', status: 'closed' }];

function renderForm() {
  const onOpened = vi.fn();
  render(
    <>
      <TillCommandOpenForm
        formId="open-form"
        registers={registers}
        registersError={null}
        initialRegisterId="reg-noor"
        onOpened={onOpened}
        onBusyChange={vi.fn()}
        onApprovalChange={vi.fn()}
      />
      <button tabIndex={0} type="submit" form="open-form">
        Open till &amp; start selling
      </button>
    </>,
  );
  return { onOpened };
}

beforeEach(() => {
  h.canAdmin = false;
  h.staff = [];
  h.openTill.mockReset().mockResolvedValue({ id: 'sess-1' });
});
afterEach(cleanup);

describe('TillCommandOpenForm', () => {
  it('lets an unlinked manager pick an active cashier and passes cashier_id', async () => {
    h.canAdmin = true;
    h.staff = [
      { id: 'emp-1', full_name: 'Alaa Alfiky', employee_number: 'EMP-002', is_you: false },
      { id: 'emp-2', full_name: 'Mai Mahmoud', employee_number: 'EMP-004', is_you: false },
    ];
    const { onOpened } = renderForm();

    // Submitting without choosing a cashier prompts to pick one instead of failing server-side.
    fireEvent.click(screen.getByRole('button', { name: /Open till & start selling/ }));
    expect(screen.getByText(/Choose the cashier working this till/i)).toBeTruthy();
    expect(h.openTill).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText(/Cashier/i), { target: { value: 'emp-2' } });
    fireEvent.click(screen.getByRole('button', { name: /Open till & start selling/ }));

    await waitFor(() =>
      expect(h.openTill).toHaveBeenCalledWith(
        'reg-noor',
        0,
        '',
        undefined,
        'open-cmd-key-1',
        'emp-2',
      ),
    );
    expect(onOpened).toHaveBeenCalledWith({ id: 'sess-1' });
  });

  it('defaults to the linked manager and keeps one-click self opening', async () => {
    h.canAdmin = true;
    h.staff = [
      { id: 'emp-self', full_name: 'Ahmed Amer Samir', is_you: true },
      { id: 'emp-2', full_name: 'Mai Mahmoud', is_you: false },
    ];
    renderForm();

    expect(screen.getByRole('option', { name: 'Ahmed Amer Samir (You)' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Open till & start selling/ }));

    await waitFor(() =>
      expect(h.openTill).toHaveBeenCalledWith('reg-noor', 0, '', undefined, 'open-cmd-key-1'),
    );
  });

  it('appends HR linking guidance when a non-admin cashier is not linked to an employee', async () => {
    h.openTill.mockRejectedValue(
      new Error('Your user is not linked to an employee of this company'),
    );
    renderForm();

    fireEvent.click(screen.getByRole('button', { name: /Open till & start selling/ }));
    await waitFor(() =>
      expect(
        screen.getByText(/Link your account to an active employee in HR → Employees/i),
      ).toBeTruthy(),
    );
  });
});
