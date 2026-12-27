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
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Linear', currency: 'USD' }),
}));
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

it('counts unique suppliers, reports incomplete lines and never shows a price on an RFQ', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), {
    target: { value: 'Office paper' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Add supplier' }));
  for (const picker of screen.getAllByRole('textbox', { name: 'Supplier' })) {
    fireEvent.change(picker, { target: { value: 'same' } });
  }
  expect(screen.getByText('Suppliers').nextElementSibling?.textContent).toBe('1');
  expect(screen.queryByText('Items subtotal')).toBeNull();
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  await screen.findByText('1 of 1');
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '0' },
  });
  expect(screen.getByText('0 of 1')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Save and mark sent' })).toHaveProperty(
    'disabled',
    true,
  );
  expect(api.createEntity).not.toHaveBeenCalled();
});

it('starts from a template and keeps the title that was typed', () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  const title = () => screen.getByRole<HTMLInputElement>('textbox', { name: 'Title' });
  fireEvent.click(screen.getByRole('button', { name: 'Urgent quote' }));
  expect(title().value).toBe('Urgent: quote needed this week');
  fireEvent.change(title(), { target: { value: 'Paper for Monday' } });
  fireEvent.click(screen.getByRole('button', { name: 'Compare prices' }));
  expect(title().value).toBe('Paper for Monday');
  expect(screen.getByText(/Kept what you typed in Title/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Use the template’s instead' }));
  expect(title().value).toMatch(/^Price comparison, \w+ \d{4}$/);
});
