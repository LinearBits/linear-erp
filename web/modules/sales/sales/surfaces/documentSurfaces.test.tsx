// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { ShoppingCartIcon } from 'lucide-react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { hueForCategory } from '@linearbits/sdk';
import { ModuleScreenScope } from '@linearbits/sdk/ui';
import { EntityTablePage } from '@erp/components/EntityTablePage';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney } from '@erp/kit/format';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { DOCUMENT_SURFACES } from './documentSurfaces';

const fixtures = [
  { id: '001', order_number: 'SO-001', customer_name: 'River', status: 'confirmed', total: 55 },
  { id: '002', order_number: 'SO-002', customer_name: 'Brook', status: 'pending', total: 140 },
];

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(async () => ({ items: fixtures, page: 1, size: 25, total: 2 })),
  getEntity: vi.fn(async (_entity: string, id: string) => ({
    ...fixtures.find((row) => row.id === id),
    currency: 'EUR',
    items:
      id === '001'
        ? [{ product_name: 'Apron', quantity: 2, unit_price: 25 }]
        : { items: [{ product_name: 'Desk', quantity: 3, unit_price: 50, subtotal: 125 }] },
  })),
  callErpFunction: vi.fn(async () => []),
}));

function Where() {
  const location = useLocation();
  return <output>{location.pathname + location.search}</output>;
}

function renderOrders() {
  const surface = DOCUMENT_SURFACES.find((candidate) => candidate.id === 'orders');
  if (!surface) throw new Error('Missing orders surface');
  const path = erpModulePath('sales', 'orders');
  return render(
    <MemoryRouter initialEntries={[`${path}?view=review`]}>
      <ModuleScreenScope
        screen={{
          moduleId: 'sales',
          moduleTitle: 'Sales',
          icon: ShoppingCartIcon,
          category: 'Sales',
          hue: hueForCategory('Sales'),
          path,
          modulePath: erpModulePath('sales'),
        }}
      >
        <EntityTablePage surface={surface} moduleTitle="Sales" icon={ShoppingCartIcon} />
      </ModuleScreenScope>
      <Where />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

describe('Sales order review', () => {
  it('scrolls the status strip to reveal the selected filter without scrolling the page', async () => {
    renderOrders();
    const status = await screen.findByRole('group', { name: /sales order status/i });
    const strip = status.closest<HTMLElement>('[data-slot="scroll-fade"]');
    if (!strip) throw new Error('Missing status strip');
    const invoiced = within(status).getByRole('button', { name: /^Invoiced/ });
    strip.getBoundingClientRect = () => new DOMRect(16, 0, 320, 44);
    invoiced.getBoundingClientRect = () => new DOMRect(460, 0, 110, 44);
    strip.scrollTo = vi.fn();
    fireEvent.click(invoiced);
    await waitFor(() => expect(invoiced.getAttribute('aria-pressed')).toBe('true'));
    await waitFor(() =>
      expect(strip.scrollTo).toHaveBeenCalledWith(expect.objectContaining({ left: 258 })),
    );
  });

  it('loads line items only for the active order, uses document amounts, and retains full document navigation', async () => {
    renderOrders();
    const first = await screen.findByRole('region', { name: 'SO-001' });
    expect(await within(first).findByText('Apron')).toBeTruthy();
    expect(vi.mocked(getEntity).mock.calls.map((call) => call[1])).toEqual(['001']);
    expect(
      vi.mocked(listEntities).mock.calls.some((call) => call[1]?.fields?.includes('items')),
    ).toBe(false);
    const queue = screen.getByRole('list', { name: 'Sales orders' });
    fireEvent.click(within(queue).getByRole('button', { name: /SO-002/ }));
    const second = await screen.findByRole('region', { name: 'SO-002' });
    expect(await within(second).findByText('Desk')).toBeTruthy();
    expect(within(second).getByRole('table').textContent).toContain(formatMoney(125, 'EUR'));
    expect(within(second).queryByText('Apron')).toBeNull();
    fireEvent.click(within(second).getByRole('button', { name: /Open sales order/i }));
    expect(screen.getByText(`${erpModulePath('sales', 'order')}?id=002`)).toBeTruthy();
  });

  it('refreshes the selected record and hides actions for its old status', async () => {
    renderOrders();
    const first = await screen.findByRole('region', { name: 'SO-001' });
    expect(await within(first).findByRole('button', { name: 'Start processing' })).toBeTruthy();
    vi.mocked(getEntity).mockResolvedValueOnce({ ...fixtures[0], status: 'processing' });
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await within(first).findByText('Processing')).toBeTruthy();
    expect(within(first).queryByRole('button', { name: 'Start processing' })).toBeNull();
  });

  it('clears previously visible details and actions after access is withdrawn', async () => {
    renderOrders();
    const detail = await screen.findByRole('region', { name: 'SO-001' });
    expect(await within(detail).findByText('Apron')).toBeTruthy();
    vi.mocked(getEntity).mockRejectedValueOnce(
      Object.assign(new Error('Access revoked'), { status: 403 }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await within(detail).findByText('Access revoked')).toBeTruthy();
    expect(within(detail).queryByText('Apron')).toBeNull();
    expect(within(detail).queryByRole('button', { name: 'Start processing' })).toBeNull();
    vi.mocked(getEntity).mockRejectedValueOnce(new Error('Offline'));
    fireEvent.click(within(detail).getByRole('button', { name: 'Try again' }));
    expect(await within(detail).findByText('Offline')).toBeTruthy();
    expect(within(detail).queryByText('Apron')).toBeNull();
    fireEvent.click(within(detail).getByRole('button', { name: 'Try again' }));
    expect(await within(detail).findByText('Apron')).toBeTruthy();
  });

  it('keeps actions unavailable when the full read fails and offers a retry', async () => {
    vi.mocked(getEntity).mockRejectedValueOnce(new Error('Access denied'));
    renderOrders();
    const detail = await screen.findByRole('region', { name: 'SO-001' });
    expect(await within(detail).findByText('Access denied')).toBeTruthy();
    expect(within(detail).queryByRole('button', { name: 'Start processing' })).toBeNull();
    fireEvent.click(within(detail).getByRole('button', { name: 'Try again' }));
    expect(await within(detail).findByText('Apron')).toBeTruthy();
  });
});
