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
  useErpCan: () => () => true,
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

  it('sends explicit tax flags and all rows regardless of the preview filters', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ created: 2 });
    await choose(
      'Employee,What for,Amount,Due from,Taxed,Effect on pay,Goes to\nE-1,Refund,100,2026-06-01,no,add,\nE-2,Fee,50,2026-06-01,yes,deduct,withheld',
    );
    expect(screen.getByText('Not taxed')).toBeTruthy();
    expect(screen.getByText('Before tax')).toBeTruthy();
    expect(screen.getByText('Paid over')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Search pay items'), { target: { value: 'E-1' } });
    expect(screen.getByText('1 of 2 shown · Import includes every row')).toBeTruthy();
    expect(screen.queryByText('E-2')).toBeNull();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Add 2 pay items' })));
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).toMatchObject({
      rows: [{ is_taxable: false }, { is_taxable: true, books_to: 'withheld' }],
    });
  });

  it('requires duplicate review and retries a lost response with the same import id', async () => {
    vi.mocked(callErpFunction)
      .mockRejectedValueOnce(new Error('Offline'))
      .mockResolvedValueOnce({ already_imported: true });
    await choose(
      'Employee,What for,Amount,Due from\nE-1,Bonus,10,2026-06-01\ne-1,Bonus,10,2026-06-01',
    );
    const submit = screen.getByRole('button', { name: 'Add 2 pay items' });
    expect(submit).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('checkbox', { name: /duplicate rows/ }));
    await act(async () => fireEvent.click(submit));
    expect(screen.getByText('Offline')).toBeTruthy();
    await act(async () => fireEvent.click(submit));
    expect(vi.mocked(callErpFunction).mock.calls[0]).toEqual(
      vi.mocked(callErpFunction).mock.calls[1],
    );
    expect(screen.getByText('2 pay items added as drafts')).toBeTruthy();
  });

  it('maps server refusals to physical lines after skipped rows and offers a report', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      created: 0,
      errors: [{ row: 2, message: 'Unknown employee' }],
    });
    await choose(FILE.replace('E-9', '\n\nE-9'));
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Add 2 pay items' })));
    expect(screen.getByRole('table', { name: 'Rows to fix' }).textContent).toContain(
      '5Unknown employee',
    );
    expect(screen.getByRole('button', { name: /Download errors/ })).toBeTruthy();
  });
});
