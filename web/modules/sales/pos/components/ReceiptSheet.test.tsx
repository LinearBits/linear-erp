// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReceiptSheet } from './ReceiptSheet';

const mods = vi.hoisted(() => ({ on: new Set(['pos']) }));
const SALE = vi.hoisted(() => ({
  id: 'sale-1',
  sale_number: 'POS-1',
  sale_date: '2026-11-18T10:00:00Z',
  status: 'completed',
  payment_method: 'cash',
  total: 10,
  items: [{ product_id: 'p1', product_name: 'Mug', quantity: 1, unit_price: 10 }],
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('entity:Sale:record:') ? SALE : undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(async () => null),
  fetchEntitiesById: vi.fn(async () => []),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('../lib/posApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/posApi')>()),
  previewReceipt: vi.fn(async () => ({
    html: '<html><body><p>Receipt POS-1</p></body></html>',
    kind: '',
    copyNumber: 0,
  })),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
  useErpCompany: () => undefined,
  useErpBootstrap: () => ({ data: { enabledModules: mods.on } }),
}));
vi.mock('@erp/hooks/useRefLabels', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useRefLabels')>()),
  useRefLabels: () => new Map(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(cleanup);

describe('ReceiptSheet', () => {
  it('says which rule of the company a sale made offline was booked against', () => {
    Object.assign(SALE, {
      raw_payload: {
        rule_objections: [
          {
            rule: 'record.sale.create',
            rule_title: 'Large sales',
            message: 'Ask a manager first.',
          },
        ],
      },
    });
    render(
      <MemoryRouter>
        <ReceiptSheet saleId="sale-1" currency="USD" onClose={vi.fn()} />
      </MemoryRouter>,
    );
    expect(
      screen.getByText(/against a rule of your company. Large sales: Ask a manager first./),
    ).toBeTruthy();
  });

  it('lands focus, ringed, on the receipt when the void form closes', () => {
    render(
      <MemoryRouter>
        <ReceiptSheet saleId="sale-1" currency="USD" onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Void sale' }));
    const keep = screen.getByRole('button', { name: 'Keep the sale' });
    keep.focus();
    fireEvent.click(keep);
    const landed = document.activeElement as HTMLElement;
    expect(screen.queryByRole('button', { name: 'Keep the sale' })).toBeNull();
    expect(landed.contains(screen.getByRole('article', { name: 'Receipt' }))).toBe(true);
    expect(landed.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('starts a return request for the sale when the company handles them', () => {
    const show = () =>
      render(
        <MemoryRouter>
          <ReceiptSheet saleId="sale-1" currency="USD" onClose={vi.fn()} />
        </MemoryRouter>,
      );
    show();
    expect(screen.queryByRole('link', { name: 'Ask for a return' })).toBeNull();
    cleanup();
    mods.on = new Set(['rma']);
    show();
    expect(screen.getByRole('link', { name: 'Ask for a return' }).getAttribute('href')).toBe(
      '/erp/returns/new?sale=sale-1',
    );
  });
});
