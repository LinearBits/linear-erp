// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RecentShiftSalesDrawer } from './RecentShiftSalesDrawer';

import { listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { writeTextToClipboard } from '@erp/components/CopyButton';

vi.mock('@erp-platform/api/client', async (actual) => ({
  ...(await actual<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));
vi.mock('@erp/components/CopyButton', async (actual) => ({
  ...(await actual<typeof import('@erp/components/CopyButton')>()),
  writeTextToClipboard: vi.fn(),
}));
const push = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (actual) => ({
  ...(await actual<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));
const sale = {
  id: 'sale-1',
  invoice_number: 'INV-101',
  customer_name: 'Mona',
  total: 42,
  status: 'completed',
  payment_method: 'cash',
  created_at: '2026-11-18T10:00:00Z',
};
const line = { id: 'line-1', product_name: 'Milk', quantity: 1, total: 42 };
const list = vi.mocked(listEntities);
const copy = vi.mocked(writeTextToClipboard);
const page = <T extends { id: string }>(items: T[], total = items.length) => ({
  items,
  total,
  page: 1,
  size: 50,
  hasMore: total > items.length,
});

beforeEach(() => {
  resetErpResourcesForTests();
  list.mockReset();
  copy.mockReset().mockResolvedValue(true);
  push.mockClear();
});

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'c1', name: 'Noor Shop' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('./PrintedReceipt', () => ({
  PrintedReceipt: ({ saleId }: { saleId: string }) => (
    <div data-testid="printed-receipt-preview">Preview {saleId}</div>
  ),
}));

afterEach(cleanup);

describe('RecentShiftSalesDrawer', () => {
  async function selectSale() {
    render(
      <RecentShiftSalesDrawer
        session={{ id: 'sess-1', register_name: 'Main Till' }}
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    fireEvent.click(await screen.findByRole('button', { name: /INV-101/ }));
  }

  it('shows the selected receipt without another read when the sale includes items', async () => {
    list.mockResolvedValueOnce(page([{ ...sale, items: [line] }]));
    await selectSale();
    expect(list).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: /Gift receipt/ })).toBeTruthy();
    const preview = screen.getByRole('region', { name: 'Print preview' });
    expect(preview.textContent).toContain('Preview sale-1');
  });

  it('shares every receipt line once and writes on the click', async () => {
    const first = Array.from({ length: 50 }, (_, i) => ({ ...line, id: String(i) }));
    const last = { ...line, id: 'last', product_name: 'Yogurt' };
    list
      .mockResolvedValueOnce(page([sale]))
      .mockResolvedValueOnce(page(first, 51))
      .mockResolvedValueOnce(page([last], 51));
    await selectSale();
    const button = screen.getByRole('button', { name: 'Copy text' });
    await waitFor(() => expect(button.hasAttribute('disabled')).toBe(false));
    fireEvent.click(button);
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('Yogurt'));
    await waitFor(() => expect(push).toHaveBeenCalledWith(expect.any(String), 'success'));
    fireEvent.click(button);
    expect(copy).toHaveBeenCalledTimes(2);
    await waitFor(() => expect(push).toHaveBeenCalledTimes(2));
    expect(list.mock.calls.map(([entity, params]) => [entity, params?.page])).toEqual([
      ['Sale', undefined],
      ['SaleItem', 1],
      ['SaleItem', 2],
    ]);
  });

  it('keeps incomplete items out of a receipt and retries the lookup', async () => {
    list
      .mockResolvedValueOnce(page([sale]))
      .mockResolvedValueOnce(page([line], 2))
      .mockResolvedValueOnce(page([], 2))
      .mockResolvedValueOnce(page([line, { ...line, id: 'second', product_name: 'Bread' }]));
    await selectSale();
    const retry = await screen.findByRole('button', { name: 'Retry receipt items' });
    const button = screen.getByRole('button', { name: 'Copy text' });
    expect(button.hasAttribute('disabled')).toBe(true);
    fireEvent.click(retry);
    await waitFor(() => expect(button.hasAttribute('disabled')).toBe(false));
    fireEvent.click(button);
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('Bread'));
    await waitFor(() => expect(push).toHaveBeenCalledTimes(1));
  });

  it('reports clipboard refusal without a success message', async () => {
    list.mockResolvedValueOnce(page([{ ...sale, items: [line] }]));
    copy.mockResolvedValueOnce(false);
    await selectSale();
    fireEvent.click(screen.getByRole('button', { name: 'Copy text' }));
    await waitFor(() => expect(push).toHaveBeenCalledWith('Could not copy receipt text.', 'warn'));
    expect(push).toHaveBeenCalledTimes(1);
  });
});
