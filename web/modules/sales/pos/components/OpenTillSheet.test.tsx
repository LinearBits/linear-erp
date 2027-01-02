/**
 * @vitest-environment happy-dom
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { OpenTillSheet } from './TillSheets';

const h = vi.hoisted(() => ({
  rows: [] as Record<string, unknown>[],
  staff: [] as Record<string, unknown>[],
  canAdmin: false,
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
  useAttemptKey: () => ({ keyFor: () => 'open-key-1', done: vi.fn() }),
  useRegisters: () => ({ data: { items: h.rows }, loading: false, error: null }),
}));
vi.mock('../lib/posApi', () => ({ openTill: h.openTill, recordDrawerCash: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

beforeEach(() => {
  h.openTill.mockReset().mockResolvedValue({ id: 's1' });
  h.canAdmin = false;
  h.staff = [];
  h.rows = [
    { id: 'r1', name: 'Front', status: 'closed' },
    { id: 'r2', name: 'Back', status: 'closed' },
  ];
});

it("opens a paired terminal's own register without asking which", async () => {
  render(<OpenTillSheet onClose={vi.fn()} terminalRegisterId="r2" />);
  expect(screen.queryByRole('option', { name: 'Front' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Open till' }));
  await waitFor(() =>
    expect(h.openTill).toHaveBeenCalledWith('r2', 0, '', undefined, 'open-key-1'),
  );
});

it('says who must close a register that is already open', () => {
  h.rows = [{ id: 'r2', name: 'Back', status: 'open' }];
  render(<OpenTillSheet onClose={vi.fn()} terminalRegisterId="r2" />);
  expect(screen.getByText(/already has this register open/)).toBeTruthy();
});

it('lets an unlinked pos:admin pick an active cashier to open a till', async () => {
  h.canAdmin = true;
  h.rows = [{ id: 'r1', name: 'Noor Shop Register', status: 'closed' }];
  h.staff = [
    { id: 'emp-1', full_name: 'Alaa Alfiky', employee_number: 'EMP-002', is_you: false },
    { id: 'emp-2', full_name: 'Mai Mahmoud', employee_number: 'EMP-004', is_you: false },
  ];
  render(<OpenTillSheet onClose={vi.fn()} />);
  const cashierSelect = screen.getByLabelText(/Cashier/i);
  fireEvent.change(cashierSelect, { target: { value: 'emp-1' } });
  fireEvent.click(screen.getByRole('button', { name: 'Open till' }));
  await waitFor(() =>
    expect(h.openTill).toHaveBeenCalledWith('r1', 0, '', undefined, 'open-key-1', 'emp-1'),
  );
});
