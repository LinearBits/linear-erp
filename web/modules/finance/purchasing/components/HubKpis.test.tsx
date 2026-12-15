/** @vitest-environment happy-dom */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatMoney } from '@erp/kit/format';
import { HubKpis, type PurchaseMetrics } from './HubKpis';

afterEach(cleanup);

function renderKpis(metrics: PurchaseMetrics) {
  render(
    <MemoryRouter>
      <HubKpis
        metrics={metrics}
        error={null}
        loading={false}
        onRetry={vi.fn()}
        currency="USD"
        waiting={0}
        drafts={0}
        toReceive={0}
        late={0}
      />
    </MemoryRouter>,
  );
}

describe('HubKpis', () => {
  it('leaves out a currency whose orders are only drafts from the committed spend', () => {
    renderKpis({ total_amount: 1000, amounts_by_currency: { USD: 1000, EUR: 0 } });
    expect(screen.getByText(formatMoney(1000, 'USD'))).toBeTruthy();
    expect(screen.getByText('Approved orders, received or not')).toBeTruthy();
    expect(screen.queryByText(/other currenc/)).toBeNull();
  });

  it('headlines the committed currency when the company currency has only drafts', () => {
    renderKpis({ total_amount: 800, amounts_by_currency: { USD: 0, EUR: 800 } });
    expect(screen.getByText(formatMoney(800, 'EUR'))).toBeTruthy();
    expect(screen.queryByText(/other currenc/)).toBeNull();
  });
});
