/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import NewRfqPage from './NewRfqPage';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  createEntity: vi.fn(),
  fetchEntitiesById: vi.fn().mockResolvedValue([]),
  toast: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: api.toast }),
}));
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
  resetErpResourcesForTests();
  vi.resetAllMocks();
  api.fetchEntitiesById.mockResolvedValue([]);
});

async function newRfq() {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), { target: { value: 'Paper' } });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  await screen.findByText('1 of 1');
}

it('offers active product suppliers and keeps the suppliers already chosen', async () => {
  api.fetchEntitiesById.mockImplementation(async (entity: string) =>
    entity === 'Product'
      ? [
          { id: 'paper', supplier_id: 's1' },
          { id: 'ink', supplier_id: 's2' },
        ]
      : [
          { id: 's1', status: 'active' },
          { id: 's2', status: 'suspended' },
        ],
  );
  await newRfq();
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'manual' },
  });
  fireEvent.click(await screen.findByRole('button', { name: 'Add 1 product supplier' }));
  expect(
    screen
      .getAllByRole<HTMLInputElement>('textbox', { name: 'Supplier' })
      .map((input) => input.value),
  ).toEqual(['manual', 's1']);
  expect(screen.queryByRole('button', { name: /product supplier/ })).toBeNull();
});

it('shows a past deadline and applies company-day shortcuts to the saved RFQ', async () => {
  api.createEntity.mockResolvedValue({ id: 'rfq-1', status: 'draft' });
  await newRfq();
  const due = screen.getByLabelText<HTMLInputElement>('Responses due');
  fireEvent.change(due, { target: { value: addDays(localIsoDay(), -1) } });
  expect(screen.getByText(/deadline has already passed/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'In 7 days' }));
  expect(due.value).toBe(addDays(localIsoDay(), 7));
  const save = screen.getByRole('button', { name: 'Save draft RFQ' });
  expect(save).toHaveProperty('disabled', false);
  fireEvent.submit(save.closest('form')!);
  await waitFor(() =>
    expect(api.createEntity).toHaveBeenCalledWith(
      'RFQ',
      expect.objectContaining({
        due_date: due.value,
        status: 'draft',
      }),
    ),
  );
});

it('blocks duplicate product lines until combined and allows undo', async () => {
  await newRfq();
  fireEvent.click(screen.getByRole('button', { name: 'Add line' }));
  fireEvent.change(screen.getAllByRole('textbox', { name: 'Product' })[1]!, {
    target: { value: 'paper' },
  });
  const submit = screen.getByRole('button', { name: 'Save draft RFQ' });
  expect(submit).toHaveProperty('disabled', true);
  fireEvent.click(await screen.findByRole('button', { name: 'Combine quantities' }));
  expect(screen.getByRole('spinbutton', { name: 'Quantity' })).toHaveProperty('value', '2');
  expect(submit).toHaveProperty('disabled', false);
  fireEvent.click(screen.getByRole('button', { name: 'Undo combine' }));
  expect(submit).toHaveProperty('disabled', true);
});

it('reports the actual state of an RFQ recovered after a dropped response', async () => {
  api.createEntity.mockRejectedValue(new TypeError('Network down'));
  api.getEntity.mockImplementation(async (_entity: string, id: string) => ({
    id,
    status: 'draft',
    rfq_number: 'RFQ-42',
  }));
  await newRfq();
  fireEvent.click(screen.getByRole('button', { name: 'Save and mark sent' }));
  await waitFor(() =>
    expect(api.toast).toHaveBeenCalledWith(expect.stringContaining('status “draft”'), 'info'),
  );
  expect(api.createEntity).toHaveBeenCalledOnce();
  expect(api.getEntity).toHaveBeenCalledWith('RFQ', api.createEntity.mock.calls[0]?.[1].id);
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
  fireEvent.click(screen.getByRole('button', { name: 'Remove duplicates' }));
  expect(screen.getAllByRole('textbox', { name: 'Supplier' })).toHaveLength(1);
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

it('ignores a second synchronous submit in the same tick', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  let resolve!: (v: unknown) => void;
  api.createEntity.mockImplementationOnce(() => new Promise((r) => (resolve = r)));
  render(
    <MemoryRouter>
      <NewRfqPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), {
    target: { value: 'Restock' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  await screen.findByText('1 of 1');
  const form = screen.getByRole('textbox', { name: 'Title' }).closest('form')!;
  fireEvent.submit(form);
  fireEvent.submit(form);
  expect(api.createEntity).toHaveBeenCalledTimes(1);
  resolve({ id: 'rfq-1', rfq_number: 'RFQ-1', status: 'draft' });
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
});
