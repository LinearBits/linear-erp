// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const salesWithMixedAndBlankCurrencies = [
  { id: 's1', payment_method: 'card', status: 'completed', total: 40, currency: 'EUR' },
  { id: 's2', payment_method: 'card', status: 'completed', total: 60, currency: '   ' },
];

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('reports:pivot:sales')
      ? { items: salesWithMixedAndBlankCurrencies, total: 2, truncated: false }
      : undefined,
    loading: false,
    error: null,
    errorStatus: null,
    updatedAt: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>(), permissions: null } }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('../hooks/useSavedPivots', () => ({ useSavedPivots: () => [[], vi.fn()] }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import PivotPage from './PivotPage';

afterEach(cleanup);

describe('PivotPage drill-down currency formatting', () => {
  it('uses company currency instead of undefined moneyCurrency and tolerates blank row currencies', async () => {
    render(
      <MemoryRouter
        initialEntries={[
          '/erp/reports/pivot?entity=sales&rows=payment_method&cols=status&measure=sum:total',
        ]}
      >
        <PivotPage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: /Inspect Card × Completed/ }));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText('$60.00')).toBeTruthy();
    expect(within(sheet).getByText('€40.00')).toBeTruthy();
  });
});
