/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { WarehouseLevelsPanel } from './WarehouseLevelsPanel';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
const session = vi.hoisted(() => ({ canEdit: true }));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => session.canEdit,
  useErpCurrency: () => 'USD',
}));

const PRODUCT = { id: 'p1', name: 'Cola', reorder_level: 20 };
const LEVELS: Record<string, unknown>[] = [];

beforeEach(() => {
  LEVELS.splice(0, LEVELS.length, {
    id: 'l1',
    warehouse_id: 'main',
    product_id: 'p1',
    reorder_level: 10,
    bin_location: 'A-3',
  });
  api.listEntities.mockImplementation((entity: string) =>
    Promise.resolve({
      items:
        entity === 'Warehouse'
          ? [
              { id: 'main', name: 'Main' },
              { id: 'north', name: 'North' },
              { id: 'old', name: 'Old', archived: true },
            ]
          : entity === 'ProductVariant'
            ? [{ id: 'v1', name: 'Diet' }]
            : LEVELS.map((row) => ({ ...row })),
      total: 0,
      hasMore: false,
    }),
  );
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  resetErpResourcesForTests();
  session.canEdit = true;
});

const field = (name: string) => screen.getByLabelText<HTMLInputElement>(name);
const show = () =>
  render(
    <MemoryRouter>
      <WarehouseLevelsPanel product={PRODUCT} />
    </MemoryRouter>,
  );

it('saves only the warehouses that changed', async () => {
  api.callErpFunction.mockResolvedValue({ saved: 1 });
  show();
  await waitFor(() => expect(field('Main: reorder at').value).toBe('10'));
  expect(field('Main: shelf or bin').value).toBe('A-3');
  expect(screen.queryByText('Old')).toBeNull();
  expect(screen.queryByRole('button', { name: 'Save levels' })).toBeNull();
  fireEvent.change(field('North: reorder at'), { target: { value: '5' } });
  fireEvent.change(field('North: fill up to'), { target: { value: '3' } });
  fireEvent.click(screen.getByRole('button', { name: 'Save levels' }));
  expect(screen.getByRole('alert').textContent).toContain('North: the maximum must be at least');
  expect(api.callErpFunction).not.toHaveBeenCalled();
  fireEvent.change(field('North: fill up to'), { target: { value: '15' } });
  LEVELS.push({ id: 'l2', warehouse_id: 'north', reorder_level: 5, max_stock_level: 15 });
  fireEvent.click(screen.getByRole('button', { name: 'Save levels' }));
  await waitFor(() =>
    expect(api.callErpFunction).toHaveBeenCalledWith('saveWarehouseLevels', {
      product_id: 'p1',
      levels: [{ warehouse_id: 'north', reorder_level: 5, max_stock_level: 15 }],
    }),
  );
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Save levels' })).toBeNull());
  expect(field('North: fill up to').value).toBe('15');
});

it('shows a variant what it follows until it has levels of its own', async () => {
  show();
  await waitFor(() => expect(field('Main: reorder at').value).toBe('10'));
  fireEvent.change(await screen.findByRole('combobox', { name: 'Levels of' }), {
    target: { value: 'v1' },
  });
  expect(field('Main: reorder at').value).toBe('');
  expect(field('Main: reorder at').placeholder).toBe('10');
  expect(field('Main: shelf or bin').placeholder).toBe('A-3');
});

it('is read only without the right to change stock', async () => {
  session.canEdit = false;
  show();
  await waitFor(() => expect(field('Main: reorder at').disabled).toBe(true));
  expect(screen.queryByRole('button', { name: 'Save levels' })).toBeNull();
});
