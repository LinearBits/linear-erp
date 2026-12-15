/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Suggestion } from '../lib/reorder';
import ReorderPage from './ReorderPage';

const mocks = vi.hoisted(() => ({
  createEntity: vi.fn(),
  currency: 'USD' as string | undefined,
  reload: vi.fn(),
  error: null as string | null,
  withCovered: false,
}));

const MUG: Suggestion = {
  key: 'p1|',
  productId: 'p1',
  variantId: '',
  name: 'Mug',
  variantName: '',
  sku: 'MUG-1',
  onHand: 2,
  threshold: 10,
  onOrder: 0,
  quantity: 18,
  unitCost: 3,
  supplierId: 's1',
  leadTimeDays: 0,
};

/** Low, but open orders already bring enough of it. */
const CUP: Suggestion = {
  ...MUG,
  key: 'p2|',
  productId: 'p2',
  name: 'Cup',
  sku: 'CUP-1',
  onOrder: 30,
  quantity: 0,
};

vi.mock('@erp-platform/api/client', () => ({ createEntity: mocks.createEntity }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      count: 1,
      suggestions: mocks.withCovered ? [MUG, CUP] : [MUG],
      vendors: new Map([
        ['s1', { id: 's1', name: 'Acme Supplies', status: 'active', currency: 'EUR' }],
      ]),
    },
    error: mocks.error,
    loading: false,
    reload: mocks.reload,
    updatedAt: Date.now() - 60_000,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ currency: mocks.currency, timezone: 'Africa/Cairo' }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

function renderPage() {
  render(
    <MemoryRouter>
      <ReorderPage />
    </MemoryRouter>,
  );
}

function leaving(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.error = null;
  mocks.currency = 'USD';
  mocks.withCovered = false;
});

describe('ReorderPage', () => {
  it('lists what to order from each supplier and when it was worked out', () => {
    renderPage();
    expect(screen.getByRole('table', { name: 'Items to order from Acme Supplies' })).toBeTruthy();
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Mug' })).toHaveProperty(
      'value',
      '18',
    );
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('does not offer to tick an item open orders already cover, and says why', () => {
    mocks.withCovered = true;
    renderPage();
    const tick = screen.getByRole<HTMLInputElement>('checkbox', { name: 'Order Cup' });
    expect(tick.disabled).toBe(true);
    expect(tick.checked).toBe(false);
    expect(tick.title).toBe('Open orders already cover this item');
    expect(screen.getByText('covers the shortfall')).toBeTruthy();
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Order Mug' }).disabled).toBe(
      false,
    );
  });

  it('waits for the company currency before ordering at catalog cost', () => {
    mocks.currency = undefined;
    renderPage();
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('requires a valid edited cost and accepts a deliberately free item', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'po-free', order_number: 'PO-FREE' });
    renderPage();
    const price = screen.getByRole('spinbutton', { name: 'Unit cost of Mug' });
    const save = screen.getByRole('button', { name: 'Draft purchase order' });
    for (const value of ['-5', '']) {
      fireEvent.change(price, { target: { value } });
      expect(save).toHaveProperty('disabled', true);
      expect(screen.getByRole('alert').textContent).toContain('unit cost');
    }
    fireEvent.change(price, { target: { value: '0' } });
    fireEvent.click(save);
    await waitFor(() => expect(mocks.createEntity).toHaveBeenCalledTimes(1));
    expect(mocks.createEntity.mock.calls[0]?.[1]).toMatchObject({ items: [{ unit_price: 0 }] });
  });

  it('asks before the tab closes once a line is edited, not before', () => {
    renderPage();
    expect(leaving()).toBe(false);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '24' },
    });
    expect(leaving()).toBe(true);
  });

  it('moves focus to the drafted order once its Draft button is gone', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'po-9', order_number: 'PO-9' });
    renderPage();
    const draft = screen.getByRole('button', { name: 'Draft purchase order' });
    draft.focus();
    fireEvent.click(draft);
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Draft purchase order' })).toBeNull(),
    );
    expect(document.activeElement?.tagName).toBe('P');
    expect(document.activeElement?.textContent).toContain('Draft PO-9 created.');
    expect(screen.getByRole('link', { name: 'Review and submit' })).toBeTruthy();
    expect(leaving()).toBe(false);
  });

  it('shows a failed draft in its supplier group and keeps the lines', async () => {
    mocks.createEntity.mockRejectedValueOnce(new Error('Supplier is on hold'));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() => expect(screen.getByRole('alert').textContent).toBe('Supplier is on hold'));
    const group = screen
      .getByRole('table', { name: 'Items to order from Acme Supplies' })
      .closest('section');
    expect(group?.contains(screen.getByRole('alert'))).toBe(true);
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toHaveProperty(
      'disabled',
      false,
    );
  });
  it('drops the edits already drafted into an order on refresh', async () => {
    mocks.createEntity.mockResolvedValueOnce({ id: 'po-9', order_number: 'PO-9' });
    renderPage();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '24' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() => expect(screen.getByText('Draft PO-9 created.')).toBeTruthy());
    expect(mocks.createEntity).toHaveBeenCalledTimes(1);
    expect(mocks.createEntity.mock.calls[0]?.[1]).toMatchObject({
      currency: 'USD',
      items: [{ quantity: 24 }],
    });
    expect(leaving()).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toBeTruthy();
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Mug' })).toHaveProperty(
      'value',
      '18',
    );
    expect(leaving()).toBe(false);
  });

  it('keeps the suggestions under a quiet notice when a refresh fails', () => {
    mocks.error = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain(
      'Could not load the latest stock levels. Server unavailable',
    );
    expect(screen.getByRole('table', { name: 'Items to order from Acme Supplies' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledOnce();
  });
});
