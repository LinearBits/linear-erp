// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';

const callErpFunction = vi.fn();
const listEntities = vi.fn();
const fetchEntitiesById = vi.fn();
const denied = new Set<string>();
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => !denied.has(permission),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  listEntities: (...args: unknown[]) => listEntities(...args),
  fetchEntitiesById: (...args: unknown[]) => fetchEntitiesById(...args),
}));

import BatchTracePage from './BatchTracePage';

const move = (over: Record<string, unknown>) => ({
  movement_id: 'm1',
  moved_at: '2026-12-01T10:00:00Z',
  movement_type: 'goods_receipt',
  quantity: 5,
  warehouse_id: 'w1',
  warehouse_name: 'Main',
  variant_id: '',
  item_name: 'Milk',
  reference_type: 'goods_receipt',
  reference_id: 'gr1',
  reference_number: 'GR-1',
  supplier_id: 'v1',
  supplier_name: 'Dairy Co',
  ...over,
});

const trace = {
  batch: {
    id: 'b1',
    batch_number: 'L-1',
    product_id: 'p1',
    expiry_date: '2030-01-31',
    status: 'on_hold',
    hold_reason: 'Recalled',
    quantity: 5,
    created_at: '2026-12-01T10:00:00Z',
  },
  places: [
    { batch_id: 'b1', warehouse_id: 'w1', warehouse_name: 'Main', variant_id: '', quantity: 2 },
    { batch_id: 'b1', warehouse_id: 'w1', warehouse_name: 'Main', variant_id: 'v', quantity: 1 },
  ],
  in_transit: 2,
  unrecorded: 1,
  more: false,
  movements: [
    move({}),
    move({
      movement_id: 'm2',
      movement_type: 'sale',
      quantity: -2,
      reference_type: 'sale',
      reference_id: 's1',
      reference_number: 'S-1',
      supplier_name: '',
    }),
    move({
      movement_id: 'm3',
      movement_type: 'sale',
      quantity: -1,
      reference_type: 'invoice',
      reference_id: 'i1',
      reference_number: 'INV-1',
      supplier_name: '',
    }),
  ],
};

beforeEach(() => {
  denied.clear();
  resetErpResourcesForTests();
  callErpFunction.mockReset().mockResolvedValue(trace);
  listEntities.mockReset().mockImplementation((entity: string) =>
    Promise.resolve({
      items:
        entity === 'Product'
          ? [{ id: 'p1', name: 'Milk' }]
          : [{ id: 'b1', batch_number: 'L-1', product_id: 'p1', expiry_date: '2030-01-31' }],
      total: 1,
      hasMore: false,
    }),
  );
  fetchEntitiesById
    .mockReset()
    .mockImplementation((entity: string) =>
      Promise.resolve([
        entity === 'Sale'
          ? { id: 's1', customer_name: 'Amal' }
          : { id: 'i1', customer_name: 'Corner Shop' },
      ]),
    );
});
afterEach(cleanup);

const show = (url: string) =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <BatchTracePage />
    </MemoryRouter>,
  );

describe('BatchTracePage', () => {
  it('follows a batch from its supplier to the customers who received it', async () => {
    show('/erp/inventory/batch-trace?batch=L-1');
    const table = await screen.findByRole('table', { name: 'Movements of this batch' });
    expect(listEntities).toHaveBeenCalledWith(
      'Batch',
      expect.objectContaining({ filter: { batch_number: 'L-1' } }),
    );
    expect(callErpFunction).toHaveBeenCalledWith(
      'getBatchTrace',
      { batch_id: 'b1' },
      expect.anything(),
    );
    expect(within(table).getByText('Dairy Co')).toBeTruthy();
    expect(within(table).getByText('Amal')).toBeTruthy();
    expect(within(table).getByRole('link', { name: 'INV-1' }).getAttribute('href')).toBe(
      '/erp/sales/invoice?id=i1',
    );
    expect(screen.getByText(/Held: Recalled/)).toBeTruthy();
    expect(screen.getByText('Main', { selector: 'dt' }).closest('div')?.textContent).toBe('Main3');
    expect(screen.getByText('Between warehouses').closest('div')?.textContent).toContain('2');
    expect(screen.getByText(/1 unit in stock from before/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Customers' }));
    await waitFor(() => expect(within(table).queryByText('Dairy Co')).toBeNull());
    expect(within(table).getByText('Corner Shop')).toBeTruthy();
  });

  it('combines movement type with party and document search', async () => {
    show('/erp/inventory/batch-trace?id=b1');
    const table = await screen.findByRole('table', { name: 'Movements of this batch' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Movement type' }), {
      target: { value: 'sale' },
    });
    expect(within(table).queryByText('Dairy Co')).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Search movements' });
    fireEvent.change(search, { target: { value: 'amal' } });
    expect(within(table).getByText('S-1')).toBeTruthy();
    expect(within(table).queryByText('INV-1')).toBeNull();
    fireEvent.change(search, { target: { value: 'inv-1' } });
    expect(within(table).getByText('Corner Shop')).toBeTruthy();
    expect(within(table).queryByText('Amal')).toBeNull();
  });

  it('still lists the movements when the customers cannot be read', async () => {
    fetchEntitiesById.mockRejectedValue(new Error('Forbidden'));
    show('/erp/inventory/batch-trace?id=b1');
    const table = await screen.findByRole('table', { name: 'Movements of this batch' });
    expect(within(table).getByText('S-1')).toBeTruthy();
    expect(screen.getByText(/Customer names could not be read/)).toBeTruthy();
  });

  it('says so when no batch has the number, and lists recent ones to start', async () => {
    listEntities.mockResolvedValue({ items: [], total: 0, hasMore: false });
    show('/erp/inventory/batch-trace?batch=NOPE');
    expect(await screen.findByText('No batch has the number NOPE')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(await screen.findByText('No batches yet')).toBeTruthy();
  });

  it('shows the error with a retry when the trace fails', async () => {
    callErpFunction.mockRejectedValueOnce(new Error('Down'));
    show('/erp/inventory/batch-trace?id=b1');
    expect(await screen.findByText('Could not trace the batch')).toBeTruthy();
  });

  it('requires a choice even with one match on a page and lets the operator page through lots', async () => {
    listEntities.mockImplementation((entity: string, options: { page: number }) =>
      Promise.resolve(
        entity === 'Product'
          ? { items: [{ id: 'p1', name: 'Milk', sku: 'M-1' }] }
          : {
              items: [{ ...trace.batch, id: options.page === 1 ? 'b2' : 'b1' }],
              total: 51,
              hasMore: options.page === 1,
            },
      ),
    );
    show('/erp/inventory/batch-trace?batch=L-1');
    expect(await screen.findByText(/Milk · M-1 · 5 on hand/)).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: /Next/i }));
    await waitFor(() =>
      expect(listEntities).toHaveBeenCalledWith(
        'Batch',
        expect.objectContaining({ page: 2, size: 50 }),
      ),
    );
    fireEvent.click(await screen.findByRole('button', { name: /Milk · M-1/ }));
    expect(await screen.findByText(/Held: Recalled/)).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledWith(
      'getBatchTrace',
      { batch_id: 'b1' },
      expect.anything(),
    );
  });

  it('shows only outbound customer shipments and recalculates units after filtering', async () => {
    callErpFunction.mockResolvedValue({
      ...trace,
      movements: [
        ...trace.movements,
        move({
          movement_id: 'm4',
          reference_type: 'void_reversal',
          reference_id: 's1',
          reference_number: 'VOID-1',
          quantity: 2,
          supplier_name: '',
        }),
      ],
    });
    show('/erp/inventory/batch-trace?id=b1&show=sent');
    const table = await screen.findByRole('table', { name: 'Movements of this batch' });
    expect(within(table).queryByText('VOID-1')).toBeNull();
    expect(screen.getByText(/3 units sent in 2 shown movements/)).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search movements' }), {
      target: { value: 'Amal' },
    });
    expect(screen.getByText(/2 units sent in 1 shown movement/)).toBeTruthy();
  });

  it('copies an exact batch link and refreshes restricted traces without product or edit links', async () => {
    denied.add('product:view');
    denied.add('batch:edit');
    show('/erp/inventory/batch-trace?id=b1&show=sent');
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      fireEvent.click(await screen.findByRole('button', { name: 'Copy batch trace link' }));
      await waitFor(() =>
        expect(copy).toHaveBeenCalledWith(
          `${window.location.origin}/erp/inventory/batch-trace?id=b1`,
        ),
      );
    } finally {
      copy.mockRestore();
    }
    expect(listEntities).not.toHaveBeenCalled();
    expect(screen.queryByRole('link', { name: 'p1' })).toBeNull();
    expect(screen.queryByText(/Hold it or change/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => expect(callErpFunction).toHaveBeenCalledTimes(2));
  });

  it('keeps history available when the product lookup fails and warns for missing documents', async () => {
    listEntities.mockRejectedValue(new Error('Forbidden'));
    fetchEntitiesById.mockResolvedValue([]);
    show('/erp/inventory/batch-trace?id=b1');
    expect(await screen.findByText('S-1')).toBeTruthy();
    expect(screen.getByText(/Customer names could not be read/)).toBeTruthy();
  });

  it('rejects a mismatched batch on refresh and hides old customer data', async () => {
    show('/erp/inventory/batch-trace?id=b1');
    expect(await screen.findByText('Amal')).toBeTruthy();
    callErpFunction.mockResolvedValue({ ...trace, batch: { ...trace.batch, id: 'b2' } });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByText('Could not trace the batch')).toBeTruthy();
    expect(screen.queryByText('Amal')).toBeNull();
  });
});
