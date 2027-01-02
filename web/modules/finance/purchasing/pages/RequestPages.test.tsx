/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ComponentType, ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { addDays, localIsoDay, setCompanyTimeZone } from '@erp/kit/days';
import NewRequestPage from './NewRequestPage';
import RequestPage from './RequestPage';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  createEntity: vi.fn(),
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
const session = vi.hoisted(() => ({ can: (_permission: string) => true }));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Linear', currency: 'USD' }),
  useErpCan: () => session.can,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    title: string;
    actions?: ReactNode;
    children: ReactNode;
  }) => (
    <main>
      <h1>{title}</h1>
      {actions}
      {children}
    </main>
  ),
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

const REQUEST = {
  id: 'r1',
  request_number: 'PR-000001',
  status: 'submitted',
  warehouse_id: 'north',
  needed_by: '2027-01-15',
  created_at: '2026-12-20T10:00:00Z',
  updated_at: '1',
  notes: 'For the new shelf',
  items: [
    { product_id: 'p1', description: 'Cola', quantity: 30 },
    { product_id: 'p2', description: 'Till rolls', quantity: 5 },
    {
      product_id: 'p3',
      description: 'Cups',
      quantity: 1,
      purchase_order_id: 'o9',
      order_number: 'PO-9',
    },
  ],
};

function show(Page: ComponentType, url = '/') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Page />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  resetErpResourcesForTests();
  setCompanyTimeZone(undefined);
  session.can = () => true;
});

function serve(request: Record<string, unknown> = REQUEST) {
  api.getEntity.mockImplementation((entity: string) =>
    Promise.resolve(entity === 'Warehouse' ? { id: 'north', name: 'North' } : request),
  );
  api.fetchEntitiesById.mockResolvedValue([{ id: 'p1', supplier_id: 's1' }, { id: 'p2' }]);
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
}

describe('RequestPage', () => {
  it('preserves buyer choices on a header refresh and resets them for changed lines', async () => {
    serve();
    show(RequestPage, '/request?id=r1');
    const quantity = () => screen.getByRole('spinbutton', { name: 'Quantity of Cola' });
    await screen.findByText('For the new shelf');
    fireEvent.change(quantity(), { target: { value: '12' } });
    serve({ ...REQUEST, notes: 'Updated notes', updated_at: '2' });
    act(() => invalidateErpResources('entity:PurchaseRequest:'));
    await screen.findByText('Updated notes');
    expect(quantity()).toHaveProperty('value', '12');

    serve({ ...REQUEST, notes: 'Updated lines', items: [{ ...REQUEST.items[0], quantity: 6 }] });
    act(() => invalidateErpResources('entity:PurchaseRequest:'));
    await screen.findByText('Updated lines');
    expect(quantity()).toHaveProperty('value', '6');
  });

  it('keeps one submission in flight when a refresh replaces the editable lines', async () => {
    const initial = { ...REQUEST, items: [REQUEST.items[0]] };
    serve(initial);
    let finish!: (result: unknown) => void;
    api.callErpFunction.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    show(RequestPage, '/request?id=r1');
    const draft = () => screen.getByRole('button', { name: 'Draft purchase order' });
    await screen.findByText('For the new shelf');
    await waitFor(() => expect(draft()).toHaveProperty('disabled', false));
    fireEvent.click(draft());
    serve({
      ...initial,
      updated_at: '2',
      notes: 'Changed during submission',
      items: [{ ...REQUEST.items[0], quantity: 20 }],
    });
    act(() => invalidateErpResources('entity:PurchaseRequest:'));
    await screen.findByText('Changed during submission');
    expect(draft()).toHaveProperty('disabled', true);
    fireEvent.click(draft());
    expect(api.callErpFunction).toHaveBeenCalledOnce();
    await act(async () =>
      finish({ status: 'ordered', orders: [{ id: 'o1', order_number: 'PO-1' }] }),
    );
    expect(await screen.findByRole('link', { name: 'PO-1' })).toBeTruthy();
  });

  it('applies one vendor to selected waiting lines when the product lookup fails', async () => {
    serve();
    api.fetchEntitiesById.mockRejectedValue(new Error('Product lookup failed'));
    api.callErpFunction.mockResolvedValue({
      status: 'submitted',
      orders: [{ id: 'o1', order_number: 'PO-1' }],
    });
    show(RequestPage, '/request?id=r1');
    await screen.findByText(/Product lookup failed/);
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Select all waiting' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Order Cola' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Supplier for selected lines' }), {
      target: { value: 's2' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Apply to selected' }));
    expect(screen.getByRole('textbox', { name: 'Supplier of Cola' })).toHaveProperty('value', '');
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() =>
      expect(api.callErpFunction).toHaveBeenCalledWith('orderPurchaseRequest', {
        purchase_request_id: 'r1',
        lines: [{ line: 1, supplier_id: 's2', quantity: 5 }],
      }),
    );
  });

  it('keeps saved orders visible and cannot order stale lines after refresh fails', async () => {
    const initial = { ...REQUEST, items: [REQUEST.items[0]] };
    serve(initial);
    api.callErpFunction.mockResolvedValue({
      status: 'ordered',
      orders: [{ id: 'o1', order_number: 'PO-1' }],
    });
    show(RequestPage, '/request?id=r1');
    const draft = await screen.findByRole('button', { name: 'Draft purchase order' });
    await waitFor(() => expect(draft).toHaveProperty('disabled', false));
    api.getEntity.mockRejectedValue(new Error('Network unavailable'));
    fireEvent.click(draft);
    expect(await screen.findByRole('link', { name: 'PO-1' })).toBeTruthy();
    expect(await screen.findByText(/Network unavailable/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Draft purchase order' })).toBeNull();
    serve({
      ...initial,
      status: 'ordered',
      updated_at: '2',
      items: [{ ...REQUEST.items[0], purchase_order_id: 'o1', order_number: 'PO-1' }],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(screen.queryByText(/Waiting for the updated request/)).toBeNull());
    expect(screen.getByRole('link', { name: 'PO-1' })).toBeTruthy();
    expect(api.callErpFunction).toHaveBeenCalledOnce();
  });

  it('orders the ticked lines from the usual supplier or the one chosen', async () => {
    serve();
    api.callErpFunction.mockResolvedValue({
      status: 'ordered',
      orders: [
        { id: 'o1', order_number: 'PO-1' },
        { id: 'o2', order_number: 'PO-2' },
      ],
    });
    show(RequestPage, '/request?id=r1');
    expect(await screen.findByRole('heading', { name: 'PR-000001' })).toBeTruthy();
    expect(await screen.findByText('North')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'PO-9' })).toBeTruthy();
    await waitFor(() =>
      expect(screen.getByRole('textbox', { name: 'Supplier of Cola' })).toHaveProperty(
        'value',
        's1',
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    expect(screen.getByRole('alert').textContent).toBe('Choose a supplier for Till rolls.');
    expect(api.callErpFunction).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('textbox', { name: 'Supplier of Till rolls' }), {
      target: { value: 's2' },
    });
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Cola' }), {
      target: { value: '36' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Draft 2 orders' }));
    await waitFor(() =>
      expect(api.callErpFunction).toHaveBeenCalledWith('orderPurchaseRequest', {
        purchase_request_id: 'r1',
        lines: [
          { line: 0, supplier_id: 's1', quantity: 36 },
          { line: 1, supplier_id: 's2', quantity: 5 },
        ],
      }),
    );
  });

  it('shows the lines without ordering to someone who only asks', async () => {
    serve();
    session.can = (permission) => permission.startsWith('purchaserequest:');
    show(RequestPage, '/request?id=r1');
    expect(await screen.findByRole('table', { name: 'Requested items' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Draft/ })).toBeNull();
    expect(screen.queryByRole('checkbox')).toBeNull();
    expect(screen.queryByRole('link', { name: 'PO-9' })).toBeNull();
    expect(screen.getByText('PO-9')).toBeTruthy();
  });

  it('says why a request was declined and offers nothing to order', async () => {
    serve({ ...REQUEST, status: 'declined', decision_reason: 'Enough in stock' });
    show(RequestPage, '/request?id=r1');
    expect(await screen.findByText('Enough in stock')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Draft/ })).toBeNull();
  });

  it('keeps the lines and says why when the order fails', async () => {
    serve({ ...REQUEST, items: [REQUEST.items[0]] });
    api.callErpFunction.mockRejectedValue(new Error('The supplier is suspended'));
    show(RequestPage, '/request?id=r1');
    const draft = await screen.findByRole('button', { name: 'Draft purchase order' });
    await waitFor(() => expect(draft).toHaveProperty('disabled', false));
    fireEvent.click(draft);
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe('The supplier is suspended'),
    );
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Cola' })).toBeTruthy();
  });
});

it('validates quantities and combines duplicate products before sending a request', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'r1' });
  show(NewRequestPage);
  const send = screen.getByRole('button', { name: 'Send request' });
  const today = localIsoDay();
  const deadline = screen.getByLabelText<HTMLInputElement>('Needed by');
  fireEvent.click(screen.getByRole('button', { name: 'Tomorrow' }));
  expect(deadline.value).toBe(addDays(today, 1));
  fireEvent.change(deadline, { target: { value: addDays(today, -1) } });
  expect(screen.getByText('This date has already passed.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'In 7 days' }));
  fireEvent.click(screen.getByRole('button', { name: 'Add line' }));
  const products = screen.getAllByRole('textbox', { name: 'Product' });
  const quantities = screen.getAllByRole('spinbutton', { name: 'Quantity' });
  for (const product of products) fireEvent.change(product, { target: { value: 'p1' } });
  fireEvent.change(quantities[0]!, { target: { value: '0.1' } });
  fireEvent.change(quantities[1]!, { target: { value: '0.20001' } });
  expect(send).toHaveProperty('disabled', true);
  expect(screen.getByText(/up to four decimal places/)).toBeTruthy();
  fireEvent.change(quantities[1]!, { target: { value: '0.2' } });
  const merge = await screen.findByRole('button', { name: 'Combine quantities' });
  fireEvent.click(merge);
  expect(screen.getByText('1 of 1 line ready')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Undo combine' }));
  expect(
    screen
      .getAllByRole('spinbutton', { name: 'Quantity' })
      .map((input) => (input as HTMLInputElement).value),
  ).toEqual(['0.1', '0.2']);
  fireEvent.click(screen.getByRole('button', { name: 'Combine quantities' }));
  fireEvent.submit(send.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledOnce());
  expect(api.createEntity.mock.calls[0]).toMatchObject([
    'PurchaseRequest',
    { needed_by: addDays(today, 7), items: [{ product_id: 'p1', quantity: 0.3 }] },
  ]);
});

it('uses the company day for the deadline shortcut', () => {
  setCompanyTimeZone('Asia/Tokyo');
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2027-01-02T20:00:00Z'));
  try {
    show(NewRequestPage);
    fireEvent.click(screen.getByRole('button', { name: 'Today' }));
    expect(screen.getByLabelText('Needed by')).toHaveProperty('value', '2027-01-03');
    expect(screen.getByText('Needed today')).toBeTruthy();
  } finally {
    vi.useRealTimers();
  }
});

it('sends a new request with its lines, warehouse and day', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'r1', request_number: 'PR-000001' });
  show(NewRequestPage);
  const send = screen.getByRole('button', { name: 'Send request' });
  expect(send).toHaveProperty('disabled', true);
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), { target: { value: 'p1' } });
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '30' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'For warehouse' }), {
    target: { value: 'north' },
  });
  fireEvent.change(screen.getByLabelText('Needed by'), { target: { value: '2027-01-15' } });
  await waitFor(() => expect(send).toHaveProperty('disabled', false));
  fireEvent.submit(send.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
  expect(api.createEntity.mock.calls[0]).toMatchObject([
    'PurchaseRequest',
    {
      warehouse_id: 'north',
      needed_by: '2027-01-15',
      items: [{ product_id: 'p1', quantity: 30 }],
    },
  ]);
});

it('ignores a second synchronous submit in the same tick', async () => {
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  let resolve!: (v: unknown) => void;
  api.createEntity.mockImplementationOnce(() => new Promise((r) => (resolve = r)));
  show(NewRequestPage);
  const send = screen.getByRole('button', { name: 'Send request' });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), { target: { value: 'p1' } });
  await waitFor(() => expect(send).toHaveProperty('disabled', false));
  const form = send.closest('form')!;
  fireEvent.submit(form);
  fireEvent.submit(form);
  expect(api.createEntity).toHaveBeenCalledTimes(1);
  resolve({ id: 'r1', request_number: 'PR-1' });
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
});
