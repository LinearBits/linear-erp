// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SellPanels } from './SellPanels';

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCurrency: () => 'USD',
  useErpRole: () => 'cashier',
}));
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));
vi.mock('./PaymentSheet', () => ({
  PaymentSheet: () => {
    throw new Error('boom');
  },
}));

afterEach(cleanup);

type Props = ComponentProps<typeof SellPanels>;

function panels(panel: Props['panel']) {
  const checkout = { dropApproval: vi.fn(), receipt: null, lastSaleId: '' };
  const onClose = vi.fn();
  const props = {
    panel,
    session: { id: 'sess-1' },
    lines: [],
    cartDiscount: null,
    customerId: '',
    pricing: {
      totals: { total: 20, subtotal: 20, lineDiscounts: 0 },
      units: [],
      currency: 'USD',
      decimals: 2,
      loyalty: null,
      tenders: { data: undefined },
      taxRates: null,
    },
    checkout,
    money: (n: number) => `$${n}`,
    onLineChange: vi.fn(),
    onLineRemove: vi.fn(),
    onCartDiscount: vi.fn(),
    onNewSale: vi.fn(),
    onClose,
    onTillClosed: vi.fn(),
    onOfflineCount: vi.fn(),
  } as unknown as Props;
  return { props, checkout, onClose };
}

describe('SellPanels', () => {
  it('drops a pending approval when a crashed payment panel is closed', () => {
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const { props, checkout, onClose } = panels({ kind: 'pay' });
    render(<SellPanels {...props} />);
    spy.mockRestore();
    const sheet = screen.getByRole('dialog', { name: 'Could not show this panel' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close the panel' }));
    expect(checkout.dropApproval).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('keeps the approval when another panel closes', () => {
    const { props, checkout, onClose } = panels({ kind: 'cart-discount' });
    render(<SellPanels {...props} />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(checkout.dropApproval).not.toHaveBeenCalled();
  });

  it('leaves the till open when closing it is called off', () => {
    const { props, onClose } = panels({ kind: 'close' });
    render(<SellPanels {...props} />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(props.onTillClosed).not.toHaveBeenCalled();
  });

  it('reports the shift just closed, though its till is no longer open', () => {
    const session = { id: 'sess-1', session_number: 'SES-1', register_name: 'Front' };
    const { props } = panels({ kind: 'z-report', session });
    render(<SellPanels {...props} session={null} />);
    expect(screen.getByRole('dialog', { name: /Z-Report/ })).toBeTruthy();
  });
});
