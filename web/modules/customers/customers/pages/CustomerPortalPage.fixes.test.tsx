/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import CustomerPortalPage from './CustomerPortalPage';

const answers: Record<string, unknown> = {
  'portal:customer:id:': { id: 'c1', full_name: 'Ana Silva', email: 'ana@example.com' },
  'portal:sales:': {
    items: [
      {
        id: 'sale-uuid-999',
        sale_number: 'SALE-0042',
        sale_date: '2026-11-05',
        total: 42,
        status: 'completed',
      },
    ],
    total: 1,
  },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const match = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    return {
      data: match ? answers[match] : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: match ? Date.now() : null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn(), erpRequest: vi.fn() }));
vi.mock('@/platform/session/authContext', () => ({ useAuth: () => ({ profile: null }) }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/RefPicker', () => ({ RefPicker: () => null }));
vi.mock('@erp/components/ErpRegistry', () => ({
  useBackendModuleOn: () => (mod: string) => mod === 'pos',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

afterEach(() => {
  cleanup();
});

describe('CustomerPortalPage purchases receipt fallback', () => {
  it('shows and searches sale_number when POS sale has no invoice_number', () => {
    render(
      <MemoryRouter initialEntries={['/erp/customers/portal?id=c1&tab=purchases']}>
        <CustomerPortalPage />
      </MemoryRouter>,
    );
    const table = screen.getByRole('table', { name: 'Recent purchases' });
    expect(within(table).getByText('SALE-0042')).toBeTruthy();
    expect(within(table).queryByText('sale-uuid-999')).toBeNull();

    const search = screen.getByRole('searchbox');
    fireEvent.change(search, { target: { value: 'SALE-0042' } });
    expect(within(table).getByText('SALE-0042')).toBeTruthy();
  });
});
