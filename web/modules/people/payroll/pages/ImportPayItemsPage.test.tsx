// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import ImportPayItemsPage from './ImportPayItemsPage';

vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'EGP',
  useErpCompanyId: () => 'co-1',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(() => {
  cleanup();
  vi.mocked(callErpFunction).mockReset();
});

const choose = async (content: BlobPart) => {
  render(
    <MemoryRouter>
      <ImportPayItemsPage />
    </MemoryRouter>,
  );
  const file = new File([content], 'june.csv', { type: 'text/csv' });
  await act(async () => {
    fireEvent.change(screen.getByLabelText(/^CSV file/), { target: { files: [file] } });
  });
};
const FILE = 'Employee,What for,Amount,Due from\nE-1,Bonus,100,2026-06-01\nE-9,Bonus,50,2026-06-01';

describe('ImportPayItemsPage', () => {
  it('shows the rows, then adds them once as drafts', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ created: 2 });
    await choose(FILE);
    expect(screen.getByRole('table', { name: 'Pay items in the file' })).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Add 2 pay items' }));
    });
    const [name, input] = vi.mocked(callErpFunction).mock.calls[0] ?? [];
    expect(name).toBe('importPayrollPayItems');
    expect((input as { rows: unknown[] }).rows).toHaveLength(2);
    expect((input as { import_id: string }).import_id).toMatch(/^[0-9a-f-]{36}$/);
    expect(screen.getByText('2 pay items added as drafts')).toBeTruthy();
  });

  it('reads the names of a file Excel saved in the Windows code page', async () => {
    const latin1 = Uint8Array.from(
      'Employee,What for,Amount,Due from\nJosé Núñez,Bonus,100,2026-06-01',
      (c) => c.charCodeAt(0),
    );
    await choose(latin1);
    expect(screen.getByText('José Núñez')).toBeTruthy();
  });

  it('shows the rows the server refused by their number in the file', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      created: 0,
      errors: [{ row: 2, message: 'no employee has the number, email or name "E-9"' }],
    });
    await choose(FILE);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Add 2 pay items' }));
    });
    const table = screen.getByRole('table', { name: 'Rows to fix' });
    expect(table.textContent).toContain('3');
    expect(table.textContent).toContain('no employee has the number');
    expect(screen.queryByRole('table', { name: 'Pay items in the file' })).toBeNull();
  });
});
