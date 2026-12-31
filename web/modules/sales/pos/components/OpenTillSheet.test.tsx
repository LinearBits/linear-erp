/**
 * @vitest-environment happy-dom
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { OpenTillSheet } from './TillSheets';

const h = vi.hoisted(() => ({ rows: [] as Record<string, unknown>[], openTill: vi.fn() }));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'EGP',
  useErpRole: () => 'cashier',
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: null, loading: false, error: null, reload: vi.fn() }),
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
