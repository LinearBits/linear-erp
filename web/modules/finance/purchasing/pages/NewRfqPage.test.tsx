/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import NewRfqPage from './NewRfqPage';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  createEntity: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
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

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('sends a new RFQ with its suppliers and lines, as sent when asked', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'rfq-1', rfq_number: 'RFQ-1' });
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), {
    target: { value: 'Paper for Q1' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Add supplier' }));
  const pickers = screen.getAllByRole('textbox', { name: 'Supplier' });
  fireEvent.change(pickers[0]!, { target: { value: 's1' } });
  fireEvent.change(pickers[1]!, { target: { value: 's1' } });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '40' },
  });
  const send = screen.getByRole('button', { name: 'Save and mark sent' });
  await waitFor(() => expect(send).toHaveProperty('disabled', false));
  fireEvent.click(send);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
  const [entity, body] = api.createEntity.mock.calls[0]!;
  expect(entity).toBe('RFQ');
  expect(body).toMatchObject({
    title: 'Paper for Q1',
    status: 'sent',
    supplier_ids: ['s1'],
    items: [{ product_id: 'paper', quantity: 40 }],
  });
});

it('cannot be saved without a title', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'card' },
  });
  await waitFor(() => expect(api.listEntities).toHaveBeenCalled());
  expect(screen.getByRole('button', { name: 'Save draft RFQ' })).toHaveProperty('disabled', true);
});
